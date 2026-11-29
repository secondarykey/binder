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

/**
 * marked（loadMarked の結果）から、Markdown を HTML にする関数を作る。
 */
export function createMarkdown(markedModule) {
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
  return (text) => md.parse(text ?? '');
}
