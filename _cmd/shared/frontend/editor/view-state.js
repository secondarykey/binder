/**
 * textarea の見えている位置（カーソル・選択範囲・スクロール）を取り出す・戻す。
 *
 * Lite は 1 つの textarea を全タブで使い回し、中身だけを入れ替える。
 * そのままだとタブを切り替えるたびにカーソルとスクロールが失われるので、
 * タブごとにこれで覚えておき、戻ったときに戻す。
 */

/**
 * @param {HTMLTextAreaElement} el
 * @returns {{ start: number, end: number, direction: string, scrollTop: number, scrollLeft: number }}
 */
export function captureViewState(el) {
  return {
    start: el.selectionStart,
    end: el.selectionEnd,
    direction: el.selectionDirection || 'none',
    scrollTop: el.scrollTop,
    scrollLeft: el.scrollLeft,
  };
}

/**
 * 覚えていた位置へ戻す。state が無ければ（初めて開いたタブ）先頭へ。
 * 本文が覚えたときより短くなっていても、カーソルは末尾に収める。
 *
 * @param {HTMLTextAreaElement} el
 * @param {ReturnType<typeof captureViewState> | undefined} state
 */
export function restoreViewState(el, state) {
  const len = el.value.length;
  const start = Math.min(state?.start ?? 0, len);
  const end = Math.min(state?.end ?? 0, len);
  el.setSelectionRange(start, Math.max(start, end), state?.direction || 'none');
  // setSelectionRange がカーソルの見える位置へスクロールすることがあるので、スクロールは最後に戻す
  el.scrollTop = state?.scrollTop ?? 0;
  el.scrollLeft = state?.scrollLeft ?? 0;
}
