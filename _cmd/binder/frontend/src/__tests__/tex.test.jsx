import { describe, it, expect, beforeAll, beforeEach } from 'vitest';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import Marked from '@shared/editor/engines/Marked';
import { hasTexFence, loadTemml, texExtension, TEX_STYLE_ID } from '@shared/editor/engines/Tex';

/**
 * ```tex / ```latex / ```math を本体の marked エンジンで MathML にする（engines/Tex.js）。
 * ほかの言語のコードブロックは触らない。
 */

const here = path.dirname(fileURLToPath(import.meta.url));
const vendorPath = path.resolve(here, '../../../../shared/frontend/vendor/marked.min.js');

const fence = (lang, body) => '```' + lang + '\n' + body + '\n```\n';

beforeAll(async () => {
  globalThis.marked = await import(pathToFileURL(vendorPath).href);
});

beforeEach(() => {
  // 別のエンジンに載せ替えたのと同じ状態から始める（use() した拡張を外し、本体の拡張を付け直させる）
  globalThis.marked.marked.setOptions(globalThis.marked.marked.getDefaults());
  Marked._markEngineSwapped();
});

describe('hasTexFence', () => {
  it.each([
    ['```tex\nx\n```', true],
    ['~~~latex\nx\n~~~', true],
    ['- item\n\n  ```math\n  x\n  ```', true],
    ['> ```TeX', true],
    ['```text\nx\n```', false],
    ['```mathematica\nx\n```', false],
    ['本文に tex と書いただけ', false],
    ['', false],
  ])('%j -> %s', (md, want) => {
    expect(hasTexFence(md)).toBe(want);
  });
});

describe('Marked.parse with math', () => {
  it.each(['tex', 'latex', 'math', 'TeX', 'tex title'])('renders ```%s as MathML', async (lang) => {
    const html = await Marked.parse(fence(lang, 'e^{i\\pi} + 1 = 0'));
    expect(html).toContain('<div class="binder-tex"><math display="block"');
    expect(html).toContain('<mi>π</mi>');
    expect(html).not.toContain('<pre>');
  });

  // 元の TeX は <annotation> に残る。中の < > & はエスケープされる
  it('keeps the source in annotation with escaping', async () => {
    const html = await Marked.parse(fence('tex', 'a < b \\text{<script>\\&}'));
    expect(html).toContain('<annotation encoding="application/x-tex">');
    expect(html).not.toContain('<script>');
    expect(html).toContain('&lt;script&gt;');
    expect(html).toContain('\\&amp;');
  });

  it('leaves other code blocks as they are', async () => {
    const html = await Marked.parse(fence('js', 'let a = 1 < 2;') + fence('', 'x^2'));
    // ```js はコードの色分け（CodeHighlight.js）が扱う
    expect(html).toContain('language-js');
    expect(html).toContain('<pre><code>x^2');
    expect(html).not.toContain('<math');
    expect(html).not.toContain(TEX_STYLE_ID);
  });

  // 書きかけは例外にせず、エラーを出す
  it('shows an error instead of throwing for broken input', async () => {
    const html = await Marked.parse(fence('tex', '\\frac{1}{'));
    expect(html).toContain('class="temml-error"');
    expect(html).toContain('ParseError');
  });

  // \href などのリンクは trust が無いので出さない（元の文字は annotation に残るだけ）
  it('does not emit links from \\href', async () => {
    const html = await Marked.parse(fence('tex', '\\href{javascript:alert(1)}{x}'));
    expect(html).not.toMatch(/href\s*=/);
  });

  // 揃えなどの CSS は数式があるときだけ、先頭に 1 つだけ付ける。フォントは参照しない
  it('adds the style once only when there is math', async () => {
    const html = await Marked.parse(fence('tex', 'a') + fence('math', 'b'));
    expect(html.match(new RegExp(`<style id="${TEX_STYLE_ID}">`, 'g'))).toHaveLength(1);
    expect(html.indexOf('<style')).toBe(0);
    expect(html).toContain('mtable');
    expect(html).not.toContain('woff');
    expect(html).not.toContain('@font-face');
  });

  // プレビューのスクロール同期の印が、数式を包む要素の直前に付く
  it('keeps the source line marker before the math', async () => {
    const html = await Marked.parseWithSourceLines('# h\n\n' + fence('tex', 'x'));
    expect(html).toMatch(/<!-- binder-line:3 -->\s*<div class="binder-tex">/);
  });

  // プラグインが同じコードブロックを扱うなら、そちらが勝つ（本体の拡張は先に通す）
  it('lets a plugin override math blocks', async () => {
    const plugin = `(function(){ return { renderer: { code: function(t){
      return t.lang === 'tex' ? '<my-tex></my-tex>' : false; } } }; })();`;
    Marked.applyPlugins([{ name: 'mytex', content: plugin }], { version: '18.0.7', major: 18, source: 'vendor' });
    const html = await Marked.parse(fence('tex', 'x') + fence('math', 'y'));
    expect(html).toContain('<my-tex></my-tex>');
    expect(html).toContain('<div class="binder-tex">');
  });
});

describe('texExtension without Temml', () => {
  // Temml を読む前（読めなかったとき）は、いつものコードブロックのまま出す。
  // モジュールの状態を持ち越さないよう、ここだけ別に読み込む
  it('falls back to a code block', async () => {
    const { texExtension: fresh } = await import('@shared/editor/engines/Tex.js?fresh');
    const inst = new globalThis.marked.Marked();
    inst.use(fresh());
    expect(inst.parse(fence('tex', 'x'))).toContain('<pre><code class="language-tex">x');
  });

  it('loads Temml only once', async () => {
    const a = await loadTemml();
    const b = await loadTemml();
    expect(a).toBe(b);
    expect(typeof a.renderToString).toBe('function');
    expect(typeof texExtension).toBe('function');
  });
});
