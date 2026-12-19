import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import MermaidScript, { isMermaid13, defaultOptsFor, completeSvg, withStyleTemplate, selectDiagramTypes, mermaidWarnings } from '@shared/editor/engines/Mermaid';
import { mermaidKnownKeywords, buildMermaidCandidates } from '@shared/editor/mermaid-candidates';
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

  it('setStyleTemplate and applyStyleTemplate work together', () => {
    MermaidScript.setStyleTemplate('test-id', '{"theme":"dark"}');
    expect(MermaidScript.applyStyleTemplate('pie\n "a": 1', 'test-id'))
      .toBe('%%{init:{"theme":"dark"}}%%pie\n "a": 1');
  });

  it('applyStyleTemplate returns the text as is for unknown id', () => {
    expect(MermaidScript.applyStyleTemplate('pie', 'nonexistent')).toBe('pie');
    expect(MermaidScript.applyStyleTemplate('pie', null)).toBe('pie');
  });
});

// frontmatter の後ろに、改行を入れずに 1 行で付ける。
// 前に付けると 12 は frontmatter を読めず、改行を入れると 13 のエラーの行がずれる
describe('withStyleTemplate', () => {
  it.each([
    ['テンプレート無し', 'flowchart TD\n A-->B', '', 'flowchart TD\n A-->B'],
    ['先頭に付ける', 'flowchart TD\n A-->B', '{"theme":"dark"}', '%%{init:{"theme":"dark"}}%%flowchart TD\n A-->B'],
    ['複数行のテンプレートは 1 行にする', 'pie', '{\r\n  "theme": "dark"\n}', '%%{init:{   "theme": "dark" }}%%pie'],
    ['frontmatter の後ろに付ける', '---\ntitle: T\n---\nflowchart TD', '{}', '---\ntitle: T\n---\n%%{init:{}}%%flowchart TD'],
    ['CRLF の frontmatter', '---\r\ntitle: T\r\n---\r\nflowchart TD', '{}', '---\r\ntitle: T\r\n---\r\n%%{init:{}}%%flowchart TD'],
    ['途中の --- は frontmatter ではない', 'flowchart TD\n---\nA\n---\n', '{}', '%%{init:{}}%%flowchart TD\n---\nA\n---\n'],
  ])('%s', (_name, txt, tpl, want) => {
    expect(withStyleTemplate(txt, tpl)).toBe(want);
  });

  it('行数を変えない（エラーの行が図の行とずれない）', () => {
    const txt = '---\ntitle: T\n---\nsequenceDiagram\n A->>B: hi';
    expect(withStyleTemplate(txt, '{\n"theme": "dark"\n}').split('\n').length).toBe(txt.split('\n').length);
  });
});

// SVG の文字列を使うところ（プレビュー・公開・ダウンロード）のために、ラベルの入った XML の文字列にして返す。
// 13 の HTML ラベルは DOM に入れて bindFunctions を呼んだときに入る
describe('completeSvg', () => {
  const m12 = { initialize: vi.fn(), render: vi.fn(), mermaidAPI: {} };
  const m13 = { initialize: vi.fn(), render: vi.fn() };
  const svg = '<svg xmlns="http://www.w3.org/2000/svg"><foreignObject width="10" height="10"></foreignObject></svg>';
  // mermaid-max の bindFunctions のように、foreignObject の中へラベルの HTML を入れる
  const fillLabel = vi.fn((el) => {
    const fo = el.querySelector('foreignObject');
    const div = document.createElementNS('http://www.w3.org/1999/xhtml', 'div');
    div.innerHTML = '<span style="color:red">赤</span><br>二行目';
    fo.appendChild(div);
  });

  afterEach(() => fillLabel.mockClear());

  it('13 なら bindFunctions で入ったラベルを SVG の文字列に入れる', () => {
    const out = completeSvg(m13, { svg, bindFunctions: fillLabel });
    expect(fillLabel).toHaveBeenCalledTimes(1);
    expect(out.svg).toContain('<span style="color:red">赤</span>');
    expect(out.svg).toContain('二行目');
  });

  it('.svg のファイルにもなるので XML として書き出す', () => {
    const out = completeSvg(m13, { svg, bindFunctions: fillLabel });
    expect(out.svg).toContain('<br />');
    expect(() => {
      const doc = new DOMParser().parseFromString(out.svg, 'image/svg+xml');
      if (doc.querySelector('parsererror')) throw new Error('not XML');
    }).not.toThrow();
  });

  it('画面の外の要素は後に残さない', () => {
    const n = document.body.childElementCount;
    completeSvg(m13, { svg, bindFunctions: fillLabel });
    expect(document.body.childElementCount).toBe(n);
  });

  it('12 では bindFunctions を呼ばない', () => {
    completeSvg(m12, { svg, bindFunctions: fillLabel });
    expect(fillLabel).not.toHaveBeenCalled();
  });

  // 12 の SVG は HTML の書き方の文字列で、<img> で読む公開の .svg では XML として読めず画像ごと出なかった。
  // jsdom は xmlns を書いた要素を書き出すと xmlns を 2 回出す（ブラウザは出さない）ので、入力には書かない
  it.each([
    ['<br>', '<foreignObject><div><p>1行目<br>2行目</p></div></foreignObject>', '<br />'],
    ['&nbsp;', '<foreignObject><div><p>a&nbsp;b</p></div></foreignObject>', 'a\u00a0b'],
    ['<img>', '<foreignObject><div><p><img src="a.png" width="20"></p></div></foreignObject>', '<img src="a.png" width="20" />'],
    ['click のリンク', '<a xlink:href="https://example.com/"><text>B</text></a>', 'https://example.com/'],
  ])('12 の SVG でも %s を含む図を XML として読める文字列にする', (_, inner, expected) => {
    const out = completeSvg(m12, { svg: `<svg xmlns="http://www.w3.org/2000/svg">${inner}</svg>` });
    expect(out.svg).toContain(expected);
    const doc = new DOMParser().parseFromString(out.svg, 'image/svg+xml');
    expect(doc.querySelector('parsererror')).toBeNull();
  });

  it('bindFunctions が無くても XML として書き出す', () => {
    const out = completeSvg(m13, { svg: '<svg xmlns="http://www.w3.org/2000/svg"><g><text>A</text></g></svg>' });
    expect(out.svg).toBe('<svg xmlns="http://www.w3.org/2000/svg"><g><text>A</text></g></svg>');
  });

  it('SVG で無いものはそのまま返す', () => {
    const data = { svg: '' };
    expect(completeSvg(m12, data)).toBe(data);
    expect(completeSvg(m12, null)).toBe(null);
  });

  it('parse() はラベルの入った SVG を返し、それをキャッシュする', async () => {
    const m = {
      initialize: vi.fn(),
      parse: vi.fn().mockResolvedValue(true),
      render: vi.fn().mockResolvedValue({ svg, bindFunctions: fillLabel }),
    };
    globalThis.mermaid = m;
    try {
      const a = await MermaidScript.parse('flowchart LR; completeA');
      const b = await MermaidScript.parse('flowchart LR; completeA');
      expect(a.svg).toContain('赤');
      expect(b).toBe(a);
      expect(m.render).toHaveBeenCalledTimes(1);
    } finally {
      delete globalThis.mermaid;
    }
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
// 12 には 11 の見た目を固定する設定、13 には見た目の設定を渡さない（13 は look を廃止し、mermaidAPI を削除した）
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

  it('13 には見た目の設定を渡さず（13 の見た目のまま）、HTML ラベルだけ有効にする', () => {
    const o = defaultOptsFor(m13());
    expect(o).toEqual({ startOnLoad: false, htmlLabels: true });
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

// 補完に出す図の種類。detectType の結果は 12.4.1・13.0.0 で実際に測ったもの（2026-12-20）
describe('selectDiagramTypes', () => {
  const known = mermaidKnownKeywords;
  // 12.4.1: -beta 無しは xychart などの一部だけ通る。13 で増えた json・yaml・c4-beta は通らない
  const d12 = {
    graph: 'flowchart-v2', flowchart: 'flowchart-v2', sequenceDiagram: 'sequence', classDiagram: 'classDiagram',
    'stateDiagram-v2': 'stateDiagram', stateDiagram: 'stateDiagram', erDiagram: 'er', gantt: 'gantt', pie: 'pie',
    gitGraph: 'gitGraph', journey: 'journey', mindmap: 'mindmap', timeline: 'timeline', quadrantChart: 'quadrantChart',
    'xychart-beta': 'xychart', xychart: 'xychart', 'sankey-beta': 'sankey', sankey: 'sankey', 'block-beta': 'block', block: 'block',
    'packet-beta': 'packet', packet: 'packet', kanban: 'kanban', 'architecture-beta': 'architecture', architecture: 'architecture',
    requirementDiagram: 'requirement', requirement: 'requirement',
    C4Context: 'c4', C4Container: 'c4', C4Component: 'c4', C4Dynamic: 'c4', C4Deployment: 'c4',
    'radar-beta': 'radar', 'treemap-beta': 'treemap', treemap: 'treemap', 'treeView-beta': 'treeView', 'wardley-beta': 'wardley',
    ishikawa: 'ishikawa', 'venn-beta': 'venn', eventmodeling: 'eventmodeling', 'cynefin-beta': 'cynefin', 'swimlane-beta': 'swimlane',
    'railroad-ebnf-beta': 'railroadEbnf', 'railroad-abnf-beta': 'railroadAbnf', 'railroad-peg-beta': 'railroadPeg', 'railroad-beta': 'railroad',
    'usecase-beta': 'usecase', 'agentflow-beta': 'agentflow', agentflow: 'agentflow',
    error: 'error', '---': '---', 'flowchart-elk': 'flowchart-elk', info: 'info', 'flowchart-v2': 'flowchart-v2',
  };
  const r12 = ['error', '---', 'flowchart-elk', 'mindmap', 'architecture', 'agentflow', 'c4', 'kanban', 'classDiagram', 'er', 'gantt',
    'info', 'pie', 'requirement', 'sequence', 'swimlane', 'flowchart-v2', 'timeline', 'gitGraph', 'stateDiagram', 'journey',
    'quadrantChart', 'sankey', 'packet', 'xychart', 'block', 'eventmodeling', 'treeView', 'radar', 'ishikawa', 'treemap',
    'railroad', 'railroadEbnf', 'railroadAbnf', 'railroadPeg', 'venn', 'wardley', 'cynefin', 'usecase'];
  // 13.0.0: -beta 付きも無しも通る
  const d13 = {
    ...d12, zenuml: 'zenuml', json: 'json', yaml: 'yaml', 'c4-beta': 'c4beta',
    radar: 'radar', treeView: 'treeView', wardley: 'wardley', venn: 'venn', cynefin: 'cynefin', swimlane: 'swimlane',
    'railroad-ebnf': 'railroadEbnf', 'railroad-abnf': 'railroadAbnf', 'railroad-peg': 'railroadPeg', railroad: 'railroad', usecase: 'usecase',
  };
  delete d13['---'];
  const r13 = [...r12.filter(id => id !== '---'), 'c4beta', 'json', 'yaml', 'zenuml'];
  const detectOf = (map) => (kw) => map[kw] ?? null;

  it('12 は今までのキーワードのまま、図ではない名前と重複を出さない', () => {
    const types = selectDiagramTypes(known, r12, detectOf(d12), false);
    expect(types).toContain('xychart-beta');
    expect(types).toContain('venn-beta');
    expect(types).toContain('flowchart-elk');
    for (const kw of ['error', '---', 'info', 'flowchart-v2', 'xychart', 'architecture', 'requirement', 'stateDiagram', 'agentflow', 'json', 'c4-beta']) {
      expect(types, kw).not.toContain(kw);
    }
    // 同じ図でも書き方が違うものは残す
    expect(types).toEqual(expect.arrayContaining(['graph', 'flowchart', 'C4Context', 'C4Deployment']));
    expect(new Set(types).size).toBe(types.length);
  });

  it('13 は -beta を外した名前を出し、13 で増えた図も出す', () => {
    const types = selectDiagramTypes(known, r13, detectOf(d13), true);
    for (const kw of ['xychart', 'sankey', 'architecture', 'treeView', 'venn', 'swimlane', 'railroad', 'railroad-ebnf', 'usecase', 'agentflow', 'json', 'yaml', 'zenuml', 'c4-beta']) {
      expect(types, kw).toContain(kw);
    }
    expect(types.filter(kw => kw.endsWith('-beta'))).toEqual(['c4-beta']);
    for (const kw of ['error', 'info', 'flowchart-v2', 'c4beta', 'requirement']) {
      expect(types, kw).not.toContain(kw);
    }
  });

  it('どの候補にもラベルが付く', () => {
    for (const [map, reg, bare] of [[d12, r12, false], [d13, r13, true]]) {
      for (const c of buildMermaidCandidates(selectDiagramTypes(known, reg, detectOf(map), bare), (id) => id)) {
        expect(c.detail, c.label).toMatch(/^autocomplete\.mermaid\./);
      }
    }
  });
});

// 13 の render() の警告。Binder が渡した設定から出たもの（source: initialize）は出さない
describe('mermaidWarnings', () => {
  it('利用者が直せる警告だけを文字列にする', () => {
    const data = {
      warnings: [
        { code: 'CONFIG_REMOVED_KEY', message: 'Config key "htmlLabels" was removed', path: 'htmlLabels', source: 'initialize' },
        { code: 'HTML_NOT_RENDERED', message: 'HTML in labels is not rendered' },
        { code: 'CONFIG_SECURE_KEY', message: 'Config key "securityLevel" can only be set by the integrator', source: 'directive' },
      ],
    };
    expect(mermaidWarnings(data)).toEqual([
      'mermaid HTML_NOT_RENDERED: HTML in labels is not rendered',
      'mermaid CONFIG_SECURE_KEY: Config key "securityLevel" can only be set by the integrator',
    ]);
  });

  it('12（警告が無い）と変な値では空', () => {
    expect(mermaidWarnings({ svg: '<svg/>' })).toEqual([]);
    expect(mermaidWarnings(undefined)).toEqual([]);
    expect(mermaidWarnings({ warnings: [null, { message: 'x' }] })).toEqual(['mermaid: x']);
  });
});
