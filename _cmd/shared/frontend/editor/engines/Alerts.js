/**
 * GitHub Alerts（> [!NOTE] など）を囲みとして描く marked の拡張。
 *
 * 出力の HTML は同梱のプラグイン（setup/defaults/_assets/plugins/marked/github-alerts.js）と同じにしている。
 * プラグイン用に書いたテンプレートの CSS が、プラグインを外してもそのまま効くようにするため。
 * プラグインは本体の拡張より後に通るので、バインダーにプラグインがあればそちらが勝つ
 * （プラグインの blockquote は false を返さないので、ここは呼ばれない）。
 *
 * 見出しは GitHub と同じく英語に固定する。アプリの言語に合わせると、公開した文書の言葉が
 * 公開した人のアプリの言語で変わってしまうため。訳したいときはプラグインを置く。
 */

// 囲みの種類。順とアイコンは editor/alerts.js の ALERT_TYPES と同じ
const TYPES = {
    NOTE: { title: 'Note', icon: 'ℹ️', className: 'alert-note', color: '#3d85d8' },
    TIP: { title: 'Tip', icon: '💡', className: 'alert-tip', color: '#3a9a3a' },
    IMPORTANT: { title: 'Important', icon: '❗', className: 'alert-important', color: '#a05ad0' },
    WARNING: { title: 'Warning', icon: '⚠️', className: 'alert-warning', color: '#c0820a' },
    CAUTION: { title: 'Caution', icon: '🛑', className: 'alert-caution', color: '#d24a4a' },
};

// "<p>[!TYPE] 見出し" の後に改行・<br>・段落の終わりが続くもの
const MARKER = /^<p>\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\][ \t]*(.*?)(?:\n|<br\s*\/?>\n?|(?=<\/p>))/;

export const ALERT_CLASS = 'binder-alert';
export const ALERT_STYLE_ID = 'binder-alert-style';

// 初期の見た目。:where() で詳細度を 0 にしているので、テンプレートの CSS が必ず勝つ。
// 色は --binder-alert-note などの変数で変えられる。見出しの色はコードの色分けと同じく文字色と混ぜ、
// 明るい背景でも暗い背景でも読めるようにする
function buildCss() {
    const rules = [
        `:where(.${ALERT_CLASS}){margin:1em 0;padding:.5em 1em;border-left:.25em solid var(--binder-alert-accent)}`,
        `:where(.${ALERT_CLASS}-title){margin:0 0 .25em;font-weight:600;color:color-mix(in srgb,var(--binder-alert-accent) 80%,currentColor)}`,
        `:where(.${ALERT_CLASS}) > :where(:last-child){margin-bottom:0}`,
    ];
    for (const [type, t] of Object.entries(TYPES)) {
        rules.push(`:where(.${ALERT_CLASS}.${t.className}){--binder-alert-accent:var(--binder-alert-${type.toLowerCase()},${t.color})}`);
    }
    return rules.join('');
}

const CSS = buildCss();

/**
 * marked.use() に渡す拡張を返す。
 */
export function alertsExtension() {
    // この parse で本体が囲みを描いたか（プラグインが描いたときは CSS を付けない＝今までの見た目のまま）
    let drawn = false;

    return {
        hooks: {
            preprocess(src) {
                drawn = false;
                return src;
            },
            postprocess(html) {
                if (!drawn || html.indexOf(ALERT_STYLE_ID) >= 0) return html;
                return `<style id="${ALERT_STYLE_ID}">${CSS}</style>\n${html}`;
            },
        },
        renderer: {
            blockquote(token) {
                const body = this.parser.parse(token.tokens);
                const match = body.match(MARKER);
                if (!match) return false; // いつもの引用に戻す

                const type = TYPES[match[1]];
                const title = match[2].trim() || type.title;

                // 1 つめの段落の残りは本文に残す。印だけの段落なら消す
                let content = ('<p>' + body.substring(match[0].length)).replace(/^<p>\s*<\/p>\s*/, '');
                if (content.replace(/<p>\s*<\/p>/g, '').trim() === '') content = '';

                drawn = true;
                return `<div class="${ALERT_CLASS} ${type.className}">`
                    + `<p class="${ALERT_CLASS}-title">`
                    + `<span class="${ALERT_CLASS}-icon">${type.icon}</span> `
                    + title
                    + '</p>'
                    + content
                    + '</div>\n';
            },
        },
    };
}
