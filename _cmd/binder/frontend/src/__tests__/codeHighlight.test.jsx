import { describe, it, expect, beforeAll, beforeEach } from 'vitest';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import Marked from '@shared/editor/engines/Marked';
import { hasCodeFence, loadHighlight, CODE_STYLE_ID } from '@shared/editor/engines/CodeHighlight';

/**
 * 言語名の付いたコードブロックを本体の marked エンジンで色分けする（engines/CodeHighlight.js）。
 * 言語名の無いもの・知らない言語・mermaid・数式は触らない。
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

describe('hasCodeFence', () => {
  it.each([
    ['```go\nx\n```', true],
    ['~~~js\nx\n~~~', true],
    ['- item\n\n  ```python\n  x\n  ```', true],
    ['```mermaid\ngraph TD\n```', false],
    ['```tex\nx\n```\n```math\ny\n```', false],
    ['```\nno lang\n```', false],
    ['```text\nx\n```', false],
    ['```mermaid\nx\n```\n```sql\ny\n```', true],
    ['本文に go と書いただけ', false],
    ['', false],
  ])('%j -> %s', (md, want) => {
    expect(hasCodeFence(md)).toBe(want);
  });
});

describe('Marked.parse with code highlighting', () => {
  it('highlights ```html', async () => {
    const html = await Marked.parse(fence('html', '<a href="x">y</a>'));
    expect(html).toContain('<span class="hljs-name">a</span>');
    expect(html).toContain('<span class="hljs-attr">href</span>');
  });

  it.each(['go', 'js', 'javascript', 'TypeScript', 'py', 'sh', 'yml', 'go title'])('highlights ```%s', async (lang) => {
    const html = await Marked.parse(fence(lang, 'if x { return "a" } // c'));
    const name = lang.split(' ')[0];
    expect(html).toContain(`<pre><code class="hljs language-${name}" data-highlighted="yes">`);
    expect(html).toContain('<span class="hljs-');
  });

  it('marks keywords, strings and comments', async () => {
    const html = await Marked.parse(fence('go', 'func main() {\n\ts := "hi" // greet\n}'));
    expect(html).toContain('<span class="hljs-keyword">func</span>');
    expect(html).toContain('<span class="hljs-string">&quot;hi&quot;</span>');
    expect(html).toContain('<span class="hljs-comment">// greet</span>');
  });

  // 中の < > & はエスケープされ、HTML として効かない
  it('escapes the source', async () => {
    const html = await Marked.parse(fence('js', 'const s = "<script>alert(1)</script>" && a < b;'));
    expect(html).not.toContain('<script>');
    expect(html).toContain('&lt;script&gt;');
    expect(html).toContain('&amp;&amp;');
  });

  // 文字の中身は変わらない（コピーボタンは textContent を写す）
  it('keeps the text content', async () => {
    const src = 'func main() {\n\ts := "a < b" // x\n}';
    const html = await Marked.parse(fence('go', src));
    const div = document.createElement('div');
    div.innerHTML = html;
    expect(div.querySelector('pre > code').textContent).toBe(src + '\n');
  });

  it('leaves blocks without a known language as they are', async () => {
    const html = await Marked.parse(fence('', 'x < 1') + fence('nosuchlang', 'y') + fence('text', 'z'));
    expect(html).toContain('<pre><code>x &lt; 1');
    expect(html).toContain('<pre><code class="language-nosuchlang">y');
    expect(html).toContain('<pre><code class="language-text">z');
    expect(html).not.toContain('hljs');
    expect(html).not.toContain('<style');
  });

  // mermaid は図に、数式は MathML になる（ここでは色分けしない）
  it('does not touch mermaid or math blocks', async () => {
    const html = await Marked.parse(fence('mermaid', 'graph TD; A-->B') + fence('tex', 'x^2') + fence('go', 'var a int'));
    expect(html).toContain('<pre><code class="language-mermaid">graph TD; A--&gt;B');
    expect(html).toContain('<div class="binder-tex">');
    expect(html).toContain('<code class="hljs language-go"');
  });

  // 色の CSS は色分けしたときだけ、先頭に 1 つだけ付ける。詳細度 0 で、変数で上書きできる
  it('adds the style once only when highlighted', async () => {
    const html = await Marked.parse(fence('go', 'var a int') + fence('sql', 'select 1'));
    expect(html.match(new RegExp(`<style id="${CODE_STYLE_ID}">`, 'g'))).toHaveLength(1);
    expect(html.indexOf('<style')).toBe(0);
    expect(html).toContain(':where(code.hljs) :where(');
    expect(html).toContain('var(--binder-code-keyword,');
    expect(html).toContain('currentColor');
  });

  // プレビューのスクロール同期の印が、コードブロックの直前に付く
  it('keeps the source line marker before the code block', async () => {
    const html = await Marked.parseWithSourceLines('# h\n\n' + fence('go', 'var a int'));
    expect(html).toMatch(/<!-- binder-line:3 -->\s*<pre><code class="hljs language-go"/);
  });

  // 別名（c++ → cpp）でも、クラスには書いたままの言語名を出す（marked と同じ）
  it('keeps the written language name in the class', async () => {
    const html = await Marked.parse(fence('c++', 'int a;'));
    expect(html).toContain('<code class="hljs language-c++"');
  });

  // プラグインが同じコードブロックを扱うなら、そちらが勝つ（本体の拡張は先に通す）
  it('lets a plugin override code blocks', async () => {
    const plugin = `(function(){ return { renderer: { code: function(t){
      return t.lang === 'go' ? '<my-go></my-go>' : false; } } }; })();`;
    Marked.applyPlugins([{ name: 'mygo', content: plugin }], { version: '18.0.7', major: 18, source: 'vendor' });
    const html = await Marked.parse(fence('go', 'x') + fence('js', 'y'));
    expect(html).toContain('<my-go></my-go>');
    expect(html).toContain('<code class="hljs language-js"');
  });
});

describe('codeHighlightExtension without highlight.js', () => {
  // highlight.js を読む前（読めなかったとき）は、いつものコードブロックのまま出す。
  // モジュールの状態を持ち越さないよう、ここだけ別に読み込む
  it('falls back to a code block', async () => {
    const { codeHighlightExtension: fresh } = await import('@shared/editor/engines/CodeHighlight.js?fresh');
    const inst = new globalThis.marked.Marked();
    inst.use(fresh());
    expect(inst.parse(fence('go', 'x'))).toContain('<pre><code class="language-go">x');
  });

  it('loads highlight.js only once', async () => {
    const a = await loadHighlight();
    const b = await loadHighlight();
    expect(a).toBe(b);
    expect(typeof a.highlight).toBe('function');
  });
});
