/**
 * 言語名の付いたコードブロック（```go など）を色分けする marked の拡張。
 *
 * 色分けには同梱の highlight.js（vendor/highlight.min.mjs。よく使う 36 言語入り）を使う。
 * 出力は <span class="hljs-xxx"> と <style> だけなので、スクリプトの無い公開 HTML でもそのまま色が付く。
 * highlight.js は言語名の付いたコードブロックのあるノートを描くときに初めて読み込む
 * （MarkedScript.parse が待つ）。言語名の無いブロックは色分けしない（言語の推測は遅いうえに外れる）。
 */

// 本体のほかの仕組みが描く言語。色分けしない
const SKIP = new Set(['mermaid', 'tex', 'latex', 'math', 'plaintext', 'text', 'txt']);

// 言語名の付いたコードブロックがありそうか。リストや引用の中の囲みも拾えるよう行頭は見ない
// （外れても highlight.js を読むだけで害は無い）
const FENCE = /(?:`{3,}|~{3,})[ \t]*([^\s`~]+)/g;

// 色分けした <code> に付けるクラスと、付ける <style> の ID
export const CODE_CLASS = 'hljs';
export const CODE_STYLE_ID = 'binder-code-style';

// 色は、明るい背景でも暗い背景でも読める中くらいの明るさの色を、文字色（currentColor）と 4:1 で混ぜて出す。
// 明るい背景では文字色が暗いので暗く、暗い背景では明るく寄り、どちらでもコントラスト比 4 前後以上になる。
// :where() で詳細度を 0 にしているので、テンプレートの CSS（highlight.js のテーマを含む）が必ず勝つ。
// 色だけ変えたいときは --binder-code-keyword などの変数を置けばよい。
const COLORS = {
    keyword: ['#b452cd', ['keyword', 'selector-tag', 'literal', 'doctag']],
    string: ['#3a9a3a', ['string', 'regexp', 'char', 'selector-attr', 'selector-pseudo', 'template-tag']],
    number: ['#c0720a', ['number', 'symbol', 'bullet', 'link']],
    comment: ['#868686', ['comment', 'quote']],
    title: ['#3d85d8', ['title', 'section', 'name', 'selector-id', 'selector-class']],
    type: ['#1d9a96', ['type', 'built_in', 'class', 'tag']],
    attr: ['#c0602c', ['attr', 'attribute', 'property', 'variable', 'template-variable', 'params']],
    meta: ['#a0782a', ['meta']],
    addition: ['#3a9a3a', ['addition']],
    deletion: ['#d24a4a', ['deletion']],
};

function buildCss() {
    const rules = Object.entries(COLORS).map(([name, [base, scopes]]) => {
        const sel = scopes.map((s) => `.hljs-${s}`).join(',');
        return `:where(code.${CODE_CLASS}) :where(${sel}){color:var(--binder-code-${name},color-mix(in srgb,${base} 80%,currentColor))}`;
    });
    rules.push(`:where(code.${CODE_CLASS}) :where(.hljs-comment,.hljs-quote,.hljs-emphasis){font-style:italic}`);
    rules.push(`:where(code.${CODE_CLASS}) :where(.hljs-strong,.hljs-section){font-weight:bold}`);
    return rules.join('');
}

const CSS = buildCss();

let hljs = null;
let loading = null;

function langName(s) {
    return String(s || '').trim().split(/\s+/)[0].toLowerCase();
}

/**
 * 本文に色分けしそうなコードブロック（言語名の付いたもの。mermaid・数式を除く）があるかを返す。
 * @param {string} md
 */
export function hasCodeFence(md) {
    const text = String(md || '');
    if (text.indexOf('```') < 0 && text.indexOf('~~~') < 0) return false;
    for (const m of text.matchAll(FENCE)) {
        if (!SKIP.has(langName(m[1]))) return true;
    }
    return false;
}

/**
 * highlight.js を読み込む（一度だけ）。失敗したら次に呼んだときに読み直す。
 * @returns {Promise<object>}
 */
export function loadHighlight() {
    if (hljs) return Promise.resolve(hljs);
    if (!loading) {
        loading = import('../../vendor/highlight.min.mjs')
            .then((m) => (hljs = m.default))
            .catch((err) => {
                loading = null;
                throw err;
            });
    }
    return loading;
}

function escapeAttr(s) {
    return s.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

/**
 * marked.use() に渡す拡張を返す。
 * highlight.js を読み込む前や、知らない言語のブロックは、いつものコードブロックのまま出る。
 */
export function codeHighlightExtension() {
    return {
        hooks: {
            // 色分けしたブロックがあるときだけ、本文の先頭に CSS を 1 つ付ける（プレビューにも公開した HTML にも効く）
            postprocess(html) {
                if (html.indexOf(`<code class="${CODE_CLASS} `) < 0 || html.indexOf(CODE_STYLE_ID) >= 0) return html;
                return `<style id="${CODE_STYLE_ID}">${CSS}</style>\n${html}`;
            },
        },
        renderer: {
            // marked 15 以降、code の token.text はエスケープ前の生の文字（escaped が立つのは他の拡張が済ませたとき）
            code(token) {
                if (!hljs || token.escaped) return false;
                const lang = String(token.lang || '').match(/^\S*/)[0];
                const key = lang.toLowerCase();
                if (!key || SKIP.has(key) || !hljs.getLanguage(key)) return false; // いつもの描画に戻す
                const code = token.text.replace(/\n$/, '') + '\n';
                const html = hljs.highlight(code, { language: key, ignoreIllegals: true }).value;
                // marked と同じ <pre><code class="language-xxx"> に hljs を足す。
                // data-highlighted はテンプレートで hljs.highlightAll() を動かしている場合に二度塗りさせないため
                return `<pre><code class="${CODE_CLASS} language-${escapeAttr(lang)}" data-highlighted="yes">${html}</code></pre>\n`;
            },
        },
    };
}
