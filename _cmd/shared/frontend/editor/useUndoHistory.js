import { useEffect, useLayoutEffect, useRef } from 'react';
import { UndoStore } from './undo-history';
import { scrollCaretIntoView } from './markdown-keys';

/**
 * ウィンドウで 1 つの記録。エディタの部品を作り直しても（ルートが変わっても）記録を残すため、モジュールに置く
 */
export const editorUndoStore = new UndoStore();

const defaultTextarea = () => document.querySelector('#editor');

/**
 * エディタの元に戻す（Ctrl+Z）・やり直す（Ctrl+Y / Ctrl+Shift+Z）を、本文ごとの記録で行う。
 * ノート・タブを切り替えて戻ってきても、その本文の記録で戻せる（記録の中身は undo-history.js）。
 *
 * - 記録は text（textarea に出している本文）が変わるたびに、前の本文との差分で残す。
 *   打鍵・貼り付け・挿入・キー操作・外部エディタからの反映のどれでも、呼び出し側が text を変えれば残る
 * - IME の変換中は残さず、確定（compositionend）したときに 1 回分として残す
 * - docKey が変わったら、その本文の記録に切り替える。記録したときの本文と今の本文が違えば記録を捨てる。
 *   docKey が null の間（読み込み中など）は何も残さない
 * - Ctrl+Z などのキーと、メニューからの元に戻す（beforeinput の historyUndo / historyRedo）は、
 *   ブラウザの記録を使わずにここで処理する（ブラウザの記録は切り替えると捨てられ、こちらとずれるため）
 * - 戻したら textarea の本文を差し替え、onApply(text) を呼ぶ。呼び出し側は打鍵と同じように state と保存へ反映する
 *
 * @param {{
 *   docKey: string|null,           // 今の本文を表す鍵（ノートなら種類と ID、Lite ならタブの ID）
 *   text: string,                  // textarea に出している本文
 *   readOnly?: boolean,            // 立っている間は戻さない
 *   onApply: (text: string) => void,
 *   getTextarea?: () => HTMLTextAreaElement|null,
 *   store?: UndoStore,             // テスト用
 * }} p
 */
export function useUndoHistory({
  docKey, text, readOnly = false, onApply,
  getTextarea = defaultTextarea, store = editorUndoStore,
}) {
  // いま記録している本文の鍵（null の間は残さない）
  const keyRef = useRef(null);
  const composingRef = useRef(false);
  const readOnlyRef = useRef(readOnly);
  readOnlyRef.current = readOnly;
  const onApplyRef = useRef(onApply);
  onApplyRef.current = onApply;
  const getTextareaRef = useRef(getTextarea);
  getTextareaRef.current = getTextarea;

  // 本文が変わったら残す。DOM に反映したあとに見るので、textarea の値は text と同じになっている
  useLayoutEffect(() => {
    if (docKey == null) {
      keyRef.current = null;
      return;
    }
    if (keyRef.current !== docKey || !store.get(docKey)) {
      keyRef.current = docKey;
      store.open(docKey, text);
      return;
    }
    // 変換中の本文は残さない（確定したときに残す）
    if (composingRef.current) return;
    const ta = getTextareaRef.current();
    const caret = ta && ta.value === text ? ta.selectionEnd : undefined;
    store.record(docKey, text, { caret });
  }, [docKey, text, store]);

  useEffect(() => {
    const editorOf = (e) => {
      const ta = getTextareaRef.current();
      return ta && e.target === ta ? ta : null;
    };

    const run = (action, ta) => {
      const key = keyRef.current;
      if (key == null || readOnlyRef.current) return;
      // まだ記録していない変更（次のフレームで反映するものなど）があれば、先に 1 回分として残す
      store.record(key, ta.value, { caret: ta.selectionEnd, merge: false });
      const r = action === 'undo' ? store.undo(key, ta.value) : store.redo(key, ta.value);
      if (!r) return;
      ta.value = r.text;
      ta.setSelectionRange(r.selectionStart, r.selectionEnd);
      scrollCaretIntoView(ta);
      onApplyRef.current?.(r.text);
    };

    const onKeyDown = (e) => {
      const ta = editorOf(e);
      if (!ta) return;
      if (e.isComposing || e.keyCode === 229 || composingRef.current) return;
      if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
      const k = (e.key || '').toLowerCase();
      let action = null;
      if (k === 'z') action = e.shiftKey ? 'redo' : 'undo';
      else if (k === 'y' && !e.shiftKey) action = 'redo';
      if (!action) return;
      // ブラウザの元に戻すは使わない（こちらの記録とずれる）。ほかのキーの処理にも渡さない
      e.preventDefault();
      e.stopPropagation();
      run(action, ta);
    };

    // メニュー（右クリック・macOS の「編集」）からの元に戻す・やり直す
    const onBeforeInput = (e) => {
      if (e.inputType !== 'historyUndo' && e.inputType !== 'historyRedo') return;
      const ta = editorOf(e);
      if (!ta) return;
      e.preventDefault();
      run(e.inputType === 'historyUndo' ? 'undo' : 'redo', ta);
    };

    const onCompositionStart = (e) => {
      if (editorOf(e)) composingRef.current = true;
    };
    const onCompositionEnd = (e) => {
      const ta = editorOf(e);
      if (!ta) return;
      composingRef.current = false;
      // 確定した分を 1 回分として残す。text がまだ追いついていなければ、追いついたときに残りを残す
      const key = keyRef.current;
      if (key == null) return;
      store.record(key, ta.value, { caret: ta.selectionEnd, merge: false });
    };

    // 捕捉の段階で受ける。textarea の中で input を止める処理（replaceTextareaValue）や、
    // React のキー処理より先に Ctrl+Z を取るため
    document.addEventListener('keydown', onKeyDown, true);
    document.addEventListener('beforeinput', onBeforeInput, true);
    document.addEventListener('compositionstart', onCompositionStart, true);
    document.addEventListener('compositionend', onCompositionEnd, true);
    return () => {
      document.removeEventListener('keydown', onKeyDown, true);
      document.removeEventListener('beforeinput', onBeforeInput, true);
      document.removeEventListener('compositionstart', onCompositionStart, true);
      document.removeEventListener('compositionend', onCompositionEnd, true);
    };
  }, [store]);
}
