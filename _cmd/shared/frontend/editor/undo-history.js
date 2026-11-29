/**
 * エディタの元に戻す（Ctrl+Z）・やり直す（Ctrl+Y）の記録。
 *
 * ブラウザの textarea が持つ記録は、本文をプログラムから差し替える（ノート・タブを切り替える）と捨てられる。
 * 切り替えても戻せるように、本文ごと（docKey ごと）にアプリ側で記録を持つ。
 *
 * - 残すのは差分（どこから removed を消して inserted を入れたか）だけ。本文を丸ごとは残さない
 * - 続けて打った 1 文字ずつの入力・削除は 1 回分にまとめる（空白・改行の手前と、少し手が止まったところで区切る）
 * - 上限: 1 つの本文につき maxSteps 回分・maxChars 文字分（差分の文字数の合計）。記録を持つ本文は最近の maxDocs 個まで
 * - 本文ごとに、最後に記録したときの本文（text）を持つ。戻ってきたときにこれと違っていたら（外で変わっていたら）
 *   その本文の記録は捨てる。古い差分を当てると本文が壊れるため
 *
 * DOM・React には依存しない（フックは useUndoHistory.js）。メモリの中だけに持ち、どこにも書かない。
 */

// 続けて打った入力をまとめる間隔（これより手が止まったら別の回にする）
export const MERGE_INTERVAL_MS = 1000;

const isSpace = (c) => c === ' ' || c === '\t' || c === '\n' || c === '\r' || c === '　';

/**
 * before から after への変更を、1 か所の置き換え { start, removed, inserted } にする。
 * 同じなら null。
 *
 * caret（変更後のカーソル位置）を渡すと、変わった範囲がカーソルより後ろへ伸びないようにする。
 * 同じ文字が続くところ（"aa" に "a" を打つなど）で、打った位置を変わった範囲にするため。
 *
 * @param {string} before
 * @param {string} after
 * @param {number} [caret]
 * @returns {{ start: number, removed: string, inserted: string } | null}
 */
export function diffText(before, after, caret) {
  if (before === after) return null;
  const minLen = Math.min(before.length, after.length);
  // 後ろの同じ部分。カーソルより前には入り込ませない
  let suffixMax = minLen;
  if (typeof caret === 'number' && caret >= 0 && caret <= after.length) {
    suffixMax = Math.min(suffixMax, after.length - caret);
  }
  let suffix = 0;
  while (suffix < suffixMax && before[before.length - 1 - suffix] === after[after.length - 1 - suffix]) suffix++;
  // 前の同じ部分（後ろの同じ部分と重ならない範囲で）
  const prefixMax = minLen - suffix;
  let prefix = 0;
  while (prefix < prefixMax && before[prefix] === after[prefix]) prefix++;
  return {
    start: prefix,
    removed: before.substring(prefix, before.length - suffix),
    inserted: after.substring(prefix, after.length - suffix),
  };
}

/**
 * 直前の回（prev）に、続けて打った 1 文字（step）をまとめられるなら、まとめた回を返す。まとめられなければ null。
 */
function mergeTyping(prev, step) {
  // 1 文字の入力
  if (step.removed === '' && step.inserted.length === 1) {
    if (prev.removed !== '' || prev.inserted === '') return null;
    if (step.start !== prev.start + prev.inserted.length) return null;
    // 空白・改行は単語の区切り。空白でない文字のあとに打った空白から、新しい回にする
    const last = prev.inserted[prev.inserted.length - 1];
    if (isSpace(step.inserted) && !isSpace(last)) return null;
    return { ...prev, inserted: prev.inserted + step.inserted };
  }
  // 1 文字の削除
  if (step.inserted === '' && step.removed.length === 1) {
    if (prev.inserted !== '' || prev.removed === '') return null;
    // Backspace（前へ消していく）
    if (step.start + 1 === prev.start) {
      return { ...prev, start: step.start, removed: step.removed + prev.removed };
    }
    // Delete（同じ位置で後ろを消していく）
    if (step.start === prev.start) {
      return { ...prev, removed: prev.removed + step.removed };
    }
  }
  return null;
}

const stepChars = (s) => s.removed.length + s.inserted.length;

/**
 * 本文ごとの元に戻す記録。
 */
export class UndoStore {
  /**
   * @param {{ maxDocs?: number, maxSteps?: number, maxChars?: number, now?: () => number }} [opts]
   */
  constructor({ maxDocs = 20, maxSteps = 500, maxChars = 500000, now = () => Date.now() } = {}) {
    this.maxDocs = maxDocs;
    this.maxSteps = maxSteps;
    this.maxChars = maxChars;
    this.now = now;
    // key → { text, undo: step[], redo: step[], chars, lastTime, merging }
    // Map の並びを使った LRU（open するたびに末尾へ回す）
    this.docs = new Map();
  }

  /**
   * key の本文を開く。記録があっても、その本文（text）と今の本文が違えば捨てて作り直す。
   * @returns {object} その本文の記録
   */
  open(key, text) {
    let doc = this.docs.get(key);
    if (doc) this.docs.delete(key);
    if (!doc || doc.text !== text) {
      doc = { text, undo: [], redo: [], chars: 0, lastTime: 0, merging: false };
    }
    // 続けて打った入力のまとめは、開き直したら切る
    doc.merging = false;
    this.docs.set(key, doc);
    while (this.docs.size > this.maxDocs) {
      const oldest = this.docs.keys().next().value;
      this.docs.delete(oldest);
    }
    return doc;
  }

  /** key の記録（無ければ undefined） */
  get(key) {
    return this.docs.get(key);
  }

  /** key の記録を捨てる */
  forget(key) {
    this.docs.delete(key);
  }

  /** 続けて打った入力のまとめを切る（次の入力は新しい回になる） */
  breakMerge(key) {
    const doc = this.docs.get(key);
    if (doc) doc.merging = false;
  }

  /**
   * key の本文が after になったことを記録する。
   * @param {string} key
   * @param {string} after 変わったあとの本文
   * @param {{ caret?: number, merge?: boolean }} [opts] merge=false なら、続けて打った入力とまとめない
   * @returns {boolean} 記録したら true
   */
  record(key, after, { caret, merge = true } = {}) {
    const doc = this.docs.get(key);
    if (!doc) return false;
    const step = diffText(doc.text, after, caret);
    doc.text = after;
    if (!step) return false;
    const now = this.now();

    // やり直しの記録は、新しく変えたら捨てる
    if (doc.redo.length) {
      for (const s of doc.redo) doc.chars -= stepChars(s);
      doc.redo = [];
    }

    const prev = doc.undo[doc.undo.length - 1];
    const merged = merge && doc.merging && prev && now - doc.lastTime <= MERGE_INTERVAL_MS
      ? mergeTyping(prev, step) : null;
    if (merged) {
      doc.chars += stepChars(merged) - stepChars(prev);
      doc.undo[doc.undo.length - 1] = merged;
    } else {
      doc.undo.push(step);
      doc.chars += stepChars(step);
    }
    // 1 文字の入力・削除のあとだけ、次をまとめてよい
    doc.merging = merge && (
      (step.removed === '' && step.inserted.length === 1) ||
      (step.inserted === '' && step.removed.length === 1));
    doc.lastTime = now;
    this.trim(doc);
    return true;
  }

  /** 上限を超えた分を、古い回から捨てる（いちばん新しい回は残す） */
  trim(doc) {
    while (doc.undo.length > 1 &&
      (doc.undo.length + doc.redo.length > this.maxSteps || doc.chars > this.maxChars)) {
      doc.chars -= stepChars(doc.undo.shift());
    }
  }

  /**
   * 1 回分戻す。current は今の本文。記録した本文と違えば（記録の外で変わっていれば）記録を捨てて null。
   * @returns {{ text: string, selectionStart: number, selectionEnd: number } | null}
   */
  undo(key, current) {
    const doc = this.checked(key, current);
    if (!doc || !doc.undo.length) return null;
    const s = doc.undo.pop();
    doc.redo.push(s);
    doc.merging = false;
    const text = current.substring(0, s.start) + s.removed + current.substring(s.start + s.inserted.length);
    doc.text = text;
    // 消した文字を戻したときはその範囲を選ぶ。入れた文字を消しただけならカーソルを置く
    return { text, selectionStart: s.start, selectionEnd: s.start + s.removed.length };
  }

  /**
   * 戻した 1 回分をやり直す。
   * @returns {{ text: string, selectionStart: number, selectionEnd: number } | null}
   */
  redo(key, current) {
    const doc = this.checked(key, current);
    if (!doc || !doc.redo.length) return null;
    const s = doc.redo.pop();
    doc.undo.push(s);
    doc.merging = false;
    const text = current.substring(0, s.start) + s.inserted + current.substring(s.start + s.removed.length);
    doc.text = text;
    const caret = s.start + s.inserted.length;
    return { text, selectionStart: caret, selectionEnd: caret };
  }

  /** 記録した本文が current と同じなら記録を返す。違えば記録を作り直して null */
  checked(key, current) {
    const doc = this.docs.get(key);
    if (!doc) return null;
    if (doc.text !== current) {
      doc.text = current;
      doc.undo = [];
      doc.redo = [];
      doc.chars = 0;
      doc.merging = false;
      return null;
    }
    return doc;
  }
}
