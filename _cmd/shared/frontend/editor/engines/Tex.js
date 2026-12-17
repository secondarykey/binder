import temmlCss from '../../vendor/Temml-Local.css?raw';

/**
 * ```tex / ```latex / ```math のコードブロックを数式（MathML）として描く marked の拡張。
 *
 * 変換には同梱の Temml（vendor/temml.min.mjs）を使う。出力は MathML なので、
 * 公開した HTML にもフォントやアセットを足さずにそのまま出る。
 * Temml は数式のあるノートを描くときに初めて読み込む（MarkedScript.parse が待つ）。
 * `$...$` の書き方は「$100 と $200」のような普通の文章を巻き込むので扱わない。
 */

// 数式として扱う言語名。```math は GitHub と同じ書き方
const LANGS = new Set(['tex', 'latex', 'math']);

// 数式のコードブロックがありそうか。リストや引用の中の囲みも拾えるよう行頭は見ない
// （外れても Temml を読むだけで害は無い）
const FENCE = /(?:`{3,}|~{3,})[ \t]*(?:tex|latex|math)(?![\w-])/i;

// 描いた数式を包む要素のクラス名と、付ける <style> の ID
export const TEX_CLASS = 'binder-tex';
export const TEX_STYLE_ID = 'binder-tex-style';

// Temml の CSS（vendor/Temml-Local.css）から @font-face（Temml.woff2 は同梱しない）と
// コメントを除いたもの。Chromium の MathML は列の揃え（columnalign）などの属性を見ないため、
// Temml は CSS で補う。無いと aligned の列が揃わない
const CSS = temmlCss
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/@font-face\s*\{[^}]*\}/g, '')
    .replace(/\s*\n\s*/g, ' ')
    .replace(/\s{2,}/g, ' ')
    .trim();

let temml = null;
let loading = null;

/**
 * 本文に数式のコードブロックがありそうかを返す。
 * @param {string} md
 */
export function hasTexFence(md) {
    return FENCE.test(String(md || ''));
}

/**
 * Temml を読み込む（一度だけ）。失敗したら次に呼んだときに読み直す。
 * @returns {Promise<object>}
 */
export function loadTemml() {
    if (temml) return Promise.resolve(temml);
    if (!loading) {
        loading = import('../../vendor/temml.min.mjs')
            .then((m) => (temml = m.default))
            .catch((err) => {
                loading = null;
                throw err;
            });
    }
    return loading;
}

// ```tex title のように後ろに続く語は見ない
function langOf(token) {
    return String(token.lang || '').trim().split(/\s+/)[0].toLowerCase();
}

/**
 * marked.use() に渡す拡張を返す。
 * Temml を読み込む前に描いた数式は、いつものコードブロックのまま出る。
 */
export function texExtension() {
    return {
        hooks: {
            // 数式があるときだけ、本文の先頭に CSS を 1 つ付ける（プレビューにも公開した HTML にも効く）
            postprocess(html) {
                if (html.indexOf(`class="${TEX_CLASS}"`) < 0 || html.indexOf(TEX_STYLE_ID) >= 0) return html;
                return `<style id="${TEX_STYLE_ID}">${CSS}</style>\n${html}`;
            },
        },
        renderer: {
            // marked 15 以降、code の token.text はエスケープ前の生の文字
            code(token) {
                if (!temml || !LANGS.has(langOf(token))) return false; // いつもの描画に戻す
                const html = temml.renderToString(token.text, {
                    displayMode: true,
                    annotate: true,      // 元の TeX を <annotation> に残す（コピー・読み上げ用）
                    throwOnError: false, // 書きかけでも例外にせず、赤字のエラーを出す
                });
                // 1 つの要素で包み、プレビューの行の印（data-src-line）がここに付くようにする
                return `<div class="${TEX_CLASS}">${html}</div>\n`;
            },
        },
    };
}
