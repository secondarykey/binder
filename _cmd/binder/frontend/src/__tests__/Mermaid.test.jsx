import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import MermaidScript from '@shared/editor/engines/Mermaid';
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
