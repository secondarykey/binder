/**
 * 脚注（本文の [^id] と、行頭の [^id]: 説明）を描く marked の拡張。
 *
 * 出力の HTML は同梱のプラグイン（setup/defaults/_assets/plugins/marked/footnotes.js）と同じ形
 * （本文は <sup id="fnref-id"><a href="#fn-id">[1]</a></sup>、末尾に <hr> と <ol class="footnotes">）。
 * プラグイン用に書いたテンプレートの CSS が、プラグインを外してもそのまま効くようにするため。
 * プラグインは本体の拡張より後に通るので、バインダーにプラグインがあればその読み取りが先に効き、
 * ここは何も読み取らない（脚注の一覧も足さない）。
 *
 * プラグインとの違い:
 * - 説明の中の Markdown（**強調** やリンク）を本文と同じように描く（プラグインは書いたまま出す）
 * - 説明の無い [^id] は脚注にせず、書いたまま出す（GitHub と同じ）
 * - 同じ脚注を何度参照しても、本文の id が重ならない
 */

// 行頭の [^id]: 説明（1 行）
const DEF = /^\[\^([^\]\s]+)\]:[ \t]+([^\n]*\S[^\n]*)(?:\n|$)/;
// 本文の [^id]
const REF = /^\[\^([^\]\s]+)\]/;
// 本文に説明のある id を先に集める（参照が説明より前にあっても脚注にできるように）
const DEFINED = /^[ \t]*\[\^([^\]\s]+)\]:[ \t]+\S/gm;

function escapeAttr(s) {
    return String(s).replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

/**
 * marked.use() に渡す拡張を返す。
 */
export function footnotesExtension() {
    // parse ごとに作り直す状態
    let defined = new Set(); // 説明のある id
    let defs = {};           // id → 説明の HTML
    let refs = [];           // 本文に出てきた順の id
    let counts = {};         // id → 参照した回数

    return {
        hooks: {
            preprocess(src) {
                defined = new Set(Array.from(String(src).matchAll(DEFINED), (m) => m[1].toLowerCase()));
                defs = {};
                refs = [];
                counts = {};
                return src;
            },
            postprocess(html) {
                if (refs.length === 0) return html;
                const items = refs.map((id, i) => {
                    const a = escapeAttr(id);
                    const text = id in defs ? defs[id] : a;
                    return `<li id="fn-${a}" value="${i + 1}">${text} <a href="#fnref-${a}" class="footnote-backref">&#8617;</a></li>`;
                });
                return `${html}<hr>\n<ol class="footnotes">\n${items.join('\n')}\n</ol>\n`;
            },
        },
        extensions: [
            {
                name: 'binderFootnoteDefinition',
                level: 'block',
                start(src) {
                    const m = src.match(/^\[\^[^\]\s]+\]:/m);
                    return m ? m.index : undefined;
                },
                tokenizer(src) {
                    const m = DEF.exec(src);
                    if (!m) return undefined;
                    return {
                        type: 'binderFootnoteDefinition',
                        raw: m[0],
                        id: m[1].toLowerCase(),
                        tokens: this.lexer.inlineTokens(m[2].trim()),
                    };
                },
                // 説明はその場には出さず、末尾の一覧で出す
                renderer(token) {
                    defs[token.id] = this.parser.parseInline(token.tokens);
                    return '';
                },
            },
            {
                name: 'binderFootnoteRef',
                level: 'inline',
                start(src) {
                    const m = src.match(/\[\^[^\]\s]+\]/);
                    return m ? m.index : undefined;
                },
                tokenizer(src) {
                    const m = REF.exec(src);
                    if (!m || !defined.has(m[1].toLowerCase())) return undefined;
                    return { type: 'binderFootnoteRef', raw: m[0], id: m[1].toLowerCase() };
                },
                renderer(token) {
                    const id = token.id;
                    if (!refs.includes(id)) refs.push(id);
                    const n = refs.indexOf(id) + 1;
                    counts[id] = (counts[id] || 0) + 1;
                    const a = escapeAttr(id);
                    // 2 回目からは id を付けない（戻るリンクは 1 回目へ）
                    const idAttr = counts[id] === 1 ? ` id="fnref-${a}"` : '';
                    return `<sup${idAttr}><a href="#fn-${a}">[${n}]</a></sup>`;
                },
            },
        ],
    };
}
