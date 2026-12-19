import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import MermaidScript, { isMermaid13, defaultOptsFor } from '@shared/editor/engines/Mermaid';
import Scripter from '@shared/editor/engines/Scripter';

describe('MermaidScript', () => {
  it('setVendorUrl stores the URL', () => {
    MermaidScript.setVendorUrl('/test/mermaid.js');
    expect(MermaidScript._vendorUrl).toBe('/test/mermaid.js');
  });

  it('isExists returns false when mermaid is not loaded', () => {
    delete globalThis.mermaid;
    expect(MermaidScript.isExists()).toBe(false);
  });

  it('reset clears globalThis.mermaid', () => {
    globalThis.mermaid = {};
    MermaidScript.reset();
    expect(globalThis.mermaid).toBeUndefined();
  });

  it('setStyleTemplate and getStylePrefix work together', () => {
    MermaidScript.setStyleTemplate('test-id', '{"theme":"dark"}');
    const prefix = MermaidScript.getStylePrefix('test-id');
    expect(prefix).toContain('%%{init:{"theme":"dark"}}%%');
  });

  it('getStylePrefix returns empty for unknown id', () => {
    expect(MermaidScript.getStylePrefix('nonexistent')).toBe('');
    expect(MermaidScript.getStylePrefix(null)).toBe('');
  });
});

describe('MermaidScript SVG cache', () => {
  const installMock = () => {
    const mock = {
      parse: vi.fn().mockResolvedValue(true),
      render: vi.fn().mockResolvedValue({ svg: '<svg/>' }),
    };
    globalThis.mermaid = mock;
    return mock;
  };

  it('does not re-render the same text twice', async () => {
    const mock = installMock();
    await MermaidScript.parse('graph TD; cacheA');
    await MermaidScript.parse('graph TD; cacheA');
    expect(mock.render).toHaveBeenCalledTimes(1);
    delete globalThis.mermaid;
  });

  it('re-renders after reset', async () => {
    let mock = installMock();
    await MermaidScript.parse('graph TD; cacheB');
    MermaidScript.reset();
    mock = installMock();
    await MermaidScript.parse('graph TD; cacheB');
    expect(mock.render).toHaveBeenCalledTimes(1);
    delete globalThis.mermaid;
  });

  it('misses the cache when style template content changes', async () => {
    const mock = installMock();
    MermaidScript.setStyleTemplate('cache-style', '{"theme":"dark"}');
    await MermaidScript.parse('graph TD; cacheC', 'cache-style');
    // スタイル内容が変わるとキー（fullTxt）が変わるため再レンダリングされる
    MermaidScript.setStyleTemplate('cache-style', '{"theme":"forest"}');
    await MermaidScript.parse('graph TD; cacheC', 'cache-style');
    expect(mock.render).toHaveBeenCalledTimes(2);
    delete globalThis.mermaid;
  });
});

// 先読み・エディタの候補・初回 parse() が重なっても、本体（約 5MB）を 1 回だけ読む。
// バインダーを切り替えて reset() したら、読み込み中だった前のバインダーの結果は使わない
describe('MermaidScript ensureInit', () => {
  const fakeMermaid = () => ({ initialize: vi.fn() });
  let origInit;

  beforeEach(() => {
    origInit = MermaidScript.init;
    MermaidScript.reset();
  });
  afterEach(() => {
    MermaidScript.init = origInit;
    vi.restoreAllMocks();
    MermaidScript.reset();
  });

  it('重なった呼び出しは 1 回の読み込みを共有する', async () => {
    let finish;
    const m = fakeMermaid();
    const load = vi.spyOn(Scripter, 'loadScript').mockImplementation(
      () => new Promise((res) => { finish = () => res(m); })
    );
    const a = MermaidScript.ensureInit();
    const b = MermaidScript.ensureInit();
    expect(MermaidScript.isLoading()).toBe(true);
    // loadScript まで進むのを待ってから終わらせる
    await vi.waitFor(() => expect(load).toHaveBeenCalled());
    finish();
    await Promise.all([a, b]);
    expect(load).toHaveBeenCalledTimes(1);
    expect(m.initialize).toHaveBeenCalledTimes(1);
    expect(globalThis.mermaid).toBe(m);
    expect(MermaidScript.isLoading()).toBe(false);
    expect(MermaidScript.getRequestedUrl()).toBe(null);
  });

  it('読み込み中に reset() したら、その結果は使わない', async () => {
    let finish;
    const m = fakeMermaid();
    const load = vi.spyOn(Scripter, 'loadScript').mockImplementation(
      () => new Promise((res) => { finish = () => {
        // UMD は読み込んだ時点で globalThis.mermaid に入る
        globalThis.mermaid = m;
        res(m);
      }; })
    );
    const p = MermaidScript.ensureInit();
    await vi.waitFor(() => expect(load).toHaveBeenCalled());
    MermaidScript.reset();
    expect(MermaidScript.isLoading()).toBe(false);
    finish();
    await p;
    expect(globalThis.mermaid).toBeUndefined();
    expect(m.initialize).not.toHaveBeenCalled();
  });

  it('アプリの init が見送ったら（バインダー未オープン）、次の呼び出しで改めて読む', async () => {
    const m = fakeMermaid();
    let open = false;
    MermaidScript.init = vi.fn(async () => {
      if (!open) return false;
      globalThis.mermaid = m;
      return true;
    });
    await MermaidScript.ensureInit();
    expect(globalThis.mermaid).toBeUndefined();
    open = true;
    await MermaidScript.ensureInit();
    expect(MermaidScript.init).toHaveBeenCalledTimes(2);
    expect(globalThis.mermaid).toBe(m);
  });
});

// 読み込んだ mermaid の版で initialize に渡す設定を変える。
// 13 は 12 の default テーマを classic と呼び、look を廃止し、mermaidAPI を削除した
describe('MermaidScript 版ごとの初期設定', () => {
  const m12 = () => ({ initialize: vi.fn(), render: vi.fn(), mermaidAPI: {} });
  const m13 = () => ({ initialize: vi.fn(), render: vi.fn(), registerPlugins: vi.fn() });

  beforeEach(() => MermaidScript.reset());
  afterEach(() => {
    vi.restoreAllMocks();
    MermaidScript.reset();
  });

  it('mermaidAPI の有無で 13 以降かを見分ける', () => {
    expect(isMermaid13(m12())).toBe(false);
    expect(isMermaid13(m13())).toBe(true);
    expect(isMermaid13(null)).toBe(false);
    expect(isMermaid13({})).toBe(false);
  });

  it('12 には今までの設定を渡す', () => {
    const o = defaultOptsFor(m12());
    expect(o.theme).toBe('default');
    expect(o.look).toBe('classic');
    expect(o.layout).toBe('dagre');
  });

  it('13 には 12 の見た目に寄せた設定を渡す（look は渡さない）', () => {
    const o = defaultOptsFor(m13());
    expect(o.theme).toBe('classic');
    expect(o).not.toHaveProperty('look');
    expect(o.layout).toBe('layered');
    expect(o.flowchart.curve).toBe('basis');
    expect(o.fontFamily).toContain('trebuchet ms');
    expect(o.startOnLoad).toBe(false);
  });

  it('ベンダー版で読んだときは、読んだ版の設定で initialize する', async () => {
    const m = m13();
    vi.spyOn(Scripter, 'loadScript').mockResolvedValue(m);
    await MermaidScript.ensureInit();
    expect(m.initialize).toHaveBeenCalledWith(defaultOptsFor(m));
  });

  it('CDN の URL を確かめるときも、読んだ版の設定で initialize する', async () => {
    const m = m13();
    vi.spyOn(Scripter, 'import').mockResolvedValue({ default: m });
    const r = await MermaidScript.loadAndValidate('https://example.com/mermaid.esm.min.mjs');
    expect(r.success).toBe(true);
    expect(m.initialize).toHaveBeenCalledWith(defaultOptsFor(m));
  });

  it('初期化の設定を渡されたら、それを使う', async () => {
    const m = m12();
    vi.spyOn(Scripter, 'loadScript').mockResolvedValue(m);
    const opts = { startOnLoad: false, theme: 'forest' };
    await MermaidScript.init(null, opts);
    expect(m.initialize).toHaveBeenCalledWith(opts);
  });
});

// CDN の URL は ESM → UMD の順に試す。UMD（mermaid.min.js）も import() 自体は通るが default が無い
describe('MermaidScript.tryLoadUrl', () => {
  const URL_ = 'https://cdn.example.com/mermaid.min.js';
  const fake = () => ({ initialize: vi.fn(), render: vi.fn() });

  beforeEach(() => MermaidScript.reset());
  afterEach(() => {
    vi.restoreAllMocks();
    MermaidScript.reset();
  });

  it('ESM なら default を使う', async () => {
    const m = fake();
    vi.spyOn(Scripter, 'import').mockResolvedValue({ default: m });
    const load = vi.spyOn(Scripter, 'loadScript');
    expect(await MermaidScript.tryLoadUrl(URL_)).toBe(m);
    expect(load).not.toHaveBeenCalled();
  });

  it('UMD を import() して globalThis.mermaid に入ったら、それを使う', async () => {
    const m = fake();
    vi.spyOn(Scripter, 'import').mockImplementation(async () => {
      globalThis.mermaid = m;
      return {};
    });
    const load = vi.spyOn(Scripter, 'loadScript');
    expect(await MermaidScript.tryLoadUrl(URL_)).toBe(m);
    expect(load).not.toHaveBeenCalled();
  });

  it('import() しても何も入らなければ <script> で読み直す', async () => {
    const m = fake();
    vi.spyOn(Scripter, 'import').mockResolvedValue({});
    const load = vi.spyOn(Scripter, 'loadScript').mockResolvedValue(m);
    expect(await MermaidScript.tryLoadUrl(URL_)).toBe(m);
    expect(load).toHaveBeenCalledWith(URL_, 'mermaid');
  });

  it('ESM として読めなければ <script> で読む', async () => {
    const m = fake();
    vi.spyOn(Scripter, 'import').mockRejectedValue(new SyntaxError('x'));
    vi.spyOn(Scripter, 'loadScript').mockResolvedValue(m);
    expect(await MermaidScript.tryLoadUrl(URL_)).toBe(m);
  });

  it('mermaid でないものを読んだら null', async () => {
    vi.spyOn(Scripter, 'import').mockResolvedValue({ default: { foo: 1 } });
    vi.spyOn(Scripter, 'loadScript').mockResolvedValue({ bar: 2 });
    expect(await MermaidScript.tryLoadUrl(URL_)).toBe(null);
  });

  it('どちらでも読めなければ、設定の確認は失敗になり同梱版で描く', async () => {
    const vendor = fake();
    vi.spyOn(Scripter, 'import').mockResolvedValue({});
    vi.spyOn(Scripter, 'loadScript').mockImplementation(async (url) => {
      if (url === URL_) throw new Error('Failed to load script');
      return vendor;
    });
    const r = await MermaidScript.loadAndValidate(URL_);
    expect(r.success).toBe(false);
    expect(globalThis.mermaid).toBe(vendor);
  });

  it('UMD の URL を確かめると、その URL の mermaid で描く', async () => {
    const m = fake();
    vi.spyOn(Scripter, 'import').mockImplementation(async () => {
      globalThis.mermaid = m;
      return {};
    });
    const r = await MermaidScript.loadAndValidate(URL_);
    expect(r.success).toBe(true);
    expect(globalThis.mermaid).toBe(m);
    expect(MermaidScript.getRequestedUrl()).toBe(URL_);
  });
});
