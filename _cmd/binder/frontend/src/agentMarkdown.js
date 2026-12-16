import { markedVendorUrl } from '@shared/vendor';

/**
 * Binder から頼む会話のウィンドウ（app/AgentApp.jsx）で、エージェントの返事（Markdown）を HTML にする。
 *
 * 同梱の marked（@shared/vendor。ES モジュール）をこのウィンドウで import し、プラグインも Binder の関数も通さない別のインスタンスで変換する。
 * Binder のプレビュー（globalThis.marked。プラグインを足す）とは混ぜない。
 * 返事はバインダーの中身を読んで書かれるので、次のものはそのまま描かない:
 * - 生の HTML（<script> など）は文字として出す
 * - 画像は読み込まず、代わりの文字（alt か URL）を出す（外のサーバへ取りに行かない）
 * リンクはこのウィンドウの中で開かない（呼ぶ側がクリックを止めて、http(s) だけをブラウザで開く）。
 */

let loading = null;

/** 同梱の marked を読み込む（一度だけ） */
export function loadMarked() {
  if (!loading) {
    loading = import(/* @vite-ignore */ markedVendorUrl).then((m) => {
      if (!m?.Marked) throw new Error('marked is not loaded');
      return m;
    }).catch((err) => {
      loading = null;
      throw err;
    });
  }
  return loading;
}

export const escapeHTML = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => (
  { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]
));

// コードブロックの右上に置くコピーのボタンの絵（MUI の ContentCopy と Check）。押すと .copied を付けて Check に替える
const COPY_ICON = '<svg class="agentCodeCopyIcon" viewBox="0 0 24 24" aria-hidden="true"><path d="M16 1H4c-1.1 0-2 .9-2 2v14h2V3h12zm3 4H8c-1.1 0-2 .9-2 2v14c0 1.1.9 2 2 2h11c1.1 0 2-.9 2-2V7c0-1.1-.9-2-2-2m0 16H8V7h11z"/></svg>'
  + '<svg class="agentCodeCopiedIcon" viewBox="0 0 24 24" aria-hidden="true"><path d="M9 16.17 4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/></svg>';

/**
 * コードブロック（<pre>）を囲み、右上にコピーのボタンを置く。
 * 生の HTML は文字にしているので、ここにある <pre> は marked がコードブロックから作ったものだけ。
 * ボタンを押したときのコピーは呼ぶ側がする（agentCodeText でコードの中身を取る）。
 */
export function addCodeCopyButtons(html, label = '') {
  const l = escapeHTML(label);
  return String(html ?? '')
    .replace(/<pre>/g, `<div class="agentCode"><button type="button" class="agentCodeCopy" title="${l}" aria-label="${l}">${COPY_ICON}</button><pre>`)
    .replace(/<\/pre>/g, '</pre></div>');
}

/**
 * コピーのボタンから、そのコードブロックの中身（Markdown の ``` の内側そのまま）を返す。
 * marked はコードの最後に改行を 1 つ足すので落とす。
 */
export function agentCodeText(button) {
  const pre = button?.closest?.('.agentCode')?.querySelector('pre');
  if (!pre) return '';
  const code = pre.querySelector('code') ?? pre;
  return (code.textContent ?? '').replace(/\n$/, '');
}

/**
 * marked（loadMarked の結果）から、Markdown を HTML にする関数を作る。
 * copyLabel はコードブロックのコピーのボタンのバルーン。
 */
export function createMarkdown(markedModule, copyLabel = '') {
  const md = new markedModule.Marked({ gfm: true, breaks: true });
  md.use({
    renderer: {
      html(token) {
        return escapeHTML(token.text ?? token.raw);
      },
      image(token) {
        return escapeHTML(token.text || token.href);
      },
    },
  });
  return (text) => addCodeCopyButtons(md.parse(text ?? ''), copyLabel);
}
