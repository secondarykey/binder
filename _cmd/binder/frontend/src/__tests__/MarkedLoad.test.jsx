import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import MarkedScript from '@shared/editor/engines/Marked';
import Scripter from '@shared/editor/engines/Scripter';

// CDN の URL は ESM → UMD の順に試す。
// UMD（marked.umd.js・15 までの marked.min.js）も import() 自体は通るが export が無い
describe('MarkedScript.tryLoadUrl', () => {
  const URL_ = 'https://cdn.example.com/marked.umd.js';
  const fake = () => ({ marked: vi.fn(() => '<p>x</p>'), Lexer: function Lexer() {} });

  beforeEach(() => { delete globalThis.marked; });
  afterEach(() => {
    vi.restoreAllMocks();
    delete globalThis.marked;
  });

  it('ESM なら名前空間を使う', async () => {
    const m = fake();
    vi.spyOn(Scripter, 'import').mockResolvedValue(m);
    const load = vi.spyOn(Scripter, 'loadScript');
    expect(await MarkedScript.tryLoadUrl(URL_)).toBe(true);
    expect(globalThis.marked).toBe(m);
    expect(load).not.toHaveBeenCalled();
  });

  it('UMD を import() して globalThis.marked に入ったら、それを使う（空の名前空間で上書きしない）', async () => {
    const m = fake();
    vi.spyOn(Scripter, 'import').mockImplementation(async () => {
      globalThis.marked = m;
      return {};
    });
    const load = vi.spyOn(Scripter, 'loadScript');
    expect(await MarkedScript.tryLoadUrl(URL_)).toBe(true);
    expect(globalThis.marked).toBe(m);
    expect(load).not.toHaveBeenCalled();
  });

  it('import() しても何も入らなければ <script> で読み直す', async () => {
    const m = fake();
    vi.spyOn(Scripter, 'import').mockResolvedValue({});
    const load = vi.spyOn(Scripter, 'loadScript').mockImplementation(async () => {
      globalThis.marked = m;
      return m;
    });
    expect(await MarkedScript.tryLoadUrl(URL_)).toBe(true);
    expect(load).toHaveBeenCalledWith(URL_, 'marked');
    expect(globalThis.marked).toBe(m);
  });

  it('ESM として読めなければ <script> で読む', async () => {
    const m = fake();
    vi.spyOn(Scripter, 'import').mockRejectedValue(new SyntaxError('x'));
    vi.spyOn(Scripter, 'loadScript').mockImplementation(async () => {
      globalThis.marked = m;
      return m;
    });
    expect(await MarkedScript.tryLoadUrl(URL_)).toBe(true);
  });

  it('marked でないものを読んだら失敗にして、何も残さない', async () => {
    vi.spyOn(Scripter, 'import').mockResolvedValue({ foo: 1 });
    vi.spyOn(Scripter, 'loadScript').mockImplementation(async () => {
      globalThis.marked = { bar: 2 };
      return globalThis.marked;
    });
    expect(await MarkedScript.tryLoadUrl(URL_)).toBe(false);
    expect(globalThis.marked).toBeUndefined();
  });

  it('読めなければ、設定の確認は失敗になり同梱版を使う', async () => {
    const vendor = fake();
    MarkedScript.setVendorUrl('/vendor/marked.min.js');
    vi.spyOn(Scripter, 'import').mockImplementation(async (url) => (url === URL_ ? {} : vendor));
    vi.spyOn(Scripter, 'loadScript').mockRejectedValue(new Error('Failed to load script'));
    const r = await MarkedScript.loadAndValidate(URL_);
    expect(r.success).toBe(false);
    expect(globalThis.marked).toBe(vendor);
  });
});
