import { describe, it, expect } from 'vitest';
import { diffText, UndoStore, MERGE_INTERVAL_MS } from '@shared/editor/undo-history';

// 時刻を進められる UndoStore
function storeAt(opts = {}) {
  let t = 1000;
  const store = new UndoStore({ now: () => t, ...opts });
  return { store, tick: (ms) => { t += ms; } };
}

// 1 文字ずつ打つ（カーソルは入れた文字の後ろ）
function type(store, key, text, at, str) {
  let cur = text;
  let pos = at;
  for (const ch of str) {
    cur = cur.substring(0, pos) + ch + cur.substring(pos);
    pos++;
    store.record(key, cur, { caret: pos });
  }
  return cur;
}

describe('diffText', () => {
  it('入れた・消した・置き換えた範囲を返す', () => {
    expect(diffText('abc', 'abXc')).toEqual({ start: 2, removed: '', inserted: 'X' });
    expect(diffText('abc', 'ac')).toEqual({ start: 1, removed: 'b', inserted: '' });
    expect(diffText('hello world', 'hello there')).toEqual({ start: 6, removed: 'world', inserted: 'there' });
    expect(diffText('same', 'same')).toBeNull();
  });

  it('同じ文字が続くところは、カーソルの位置を入れた範囲にする', () => {
    // "aa" の先頭に "a" を打った（カーソルは 1）
    expect(diffText('aa', 'aaa', 1)).toEqual({ start: 0, removed: '', inserted: 'a' });
    // 末尾に打った（カーソルは 3）
    expect(diffText('aa', 'aaa', 3)).toEqual({ start: 2, removed: '', inserted: 'a' });
  });
});

describe('UndoStore', () => {
  it('続けて打った文字は 1 回で戻り、やり直せる', () => {
    const { store } = storeAt();
    store.open('a', '');
    const t1 = type(store, 'a', '', 0, 'abc');
    expect(t1).toBe('abc');
    const u = store.undo('a', t1);
    expect(u).toEqual({ text: '', selectionStart: 0, selectionEnd: 0 });
    const r = store.redo('a', u.text);
    expect(r).toEqual({ text: 'abc', selectionStart: 3, selectionEnd: 3 });
  });

  it('空白の手前で区切る', () => {
    const { store } = storeAt();
    store.open('a', '');
    const t1 = type(store, 'a', '', 0, 'ab cd');
    const u1 = store.undo('a', t1);
    expect(u1.text).toBe('ab');
    const u2 = store.undo('a', u1.text);
    expect(u2.text).toBe('');
  });

  it('手が止まったら区切る', () => {
    const { store, tick } = storeAt();
    store.open('a', '');
    let t1 = type(store, 'a', '', 0, 'ab');
    tick(MERGE_INTERVAL_MS + 1);
    t1 = type(store, 'a', t1, 2, 'cd');
    expect(store.undo('a', t1).text).toBe('ab');
  });

  it('離れた場所の入力は別の回にする', () => {
    const { store } = storeAt();
    store.open('a', 'xy');
    let t1 = type(store, 'a', 'xy', 2, 'b');
    t1 = type(store, 'a', t1, 0, 'a');
    expect(t1).toBe('axyb');
    expect(store.undo('a', t1).text).toBe('xyb');
  });

  it('Backspace を続けたら 1 回で戻り、消した文字を選ぶ', () => {
    const { store } = storeAt();
    store.open('a', 'abcd');
    store.record('a', 'abc', { caret: 3 });
    store.record('a', 'ab', { caret: 2 });
    const u = store.undo('a', 'ab');
    expect(u).toEqual({ text: 'abcd', selectionStart: 2, selectionEnd: 4 });
  });

  it('複数文字の挿入はまとめない', () => {
    const { store } = storeAt();
    store.open('a', '');
    store.record('a', 'a', { caret: 1 });
    store.record('a', 'a****', { caret: 5 });
    store.record('a', 'a****b', { caret: 6 });
    let cur = 'a****b';
    cur = store.undo('a', cur).text;
    expect(cur).toBe('a****');
    cur = store.undo('a', cur).text;
    expect(cur).toBe('a');
  });

  it('merge=false の変更はまとめない', () => {
    const { store } = storeAt();
    store.open('a', '');
    store.record('a', 'a', { caret: 1 });
    store.record('a', 'ab', { caret: 2, merge: false });
    expect(store.undo('a', 'ab').text).toBe('a');
  });

  it('新しく変えたら、やり直しの記録は捨てる', () => {
    const { store } = storeAt();
    store.open('a', '');
    store.record('a', 'abc', { caret: 3 });
    const u = store.undo('a', 'abc');
    store.record('a', 'x', { caret: 1 });
    expect(store.redo('a', 'x')).toBeNull();
    expect(u.text).toBe('');
  });

  it('本文を切り替えて戻ってきても戻せる', () => {
    const { store } = storeAt();
    store.open('a', 'A');
    store.record('a', 'A1', { caret: 2 });
    store.open('b', 'B');
    store.record('b', 'B2', { caret: 2 });
    store.open('a', 'A1');
    expect(store.undo('a', 'A1').text).toBe('A');
    store.open('b', 'B2');
    expect(store.undo('b', 'B2').text).toBe('B');
  });

  it('戻ってきたとき本文が違っていたら（外で変わっていたら）記録を捨てる', () => {
    const { store } = storeAt();
    store.open('a', 'A');
    store.record('a', 'A1', { caret: 2 });
    store.open('b', 'B');
    store.open('a', 'changed outside');
    expect(store.undo('a', 'changed outside')).toBeNull();
  });

  it('戻すとき本文が記録と違っていたら、当てずに記録を捨てる', () => {
    const { store } = storeAt();
    store.open('a', 'A');
    store.record('a', 'A1', { caret: 2 });
    expect(store.undo('a', 'other')).toBeNull();
    expect(store.get('a').undo).toEqual([]);
  });

  it('回数の上限を超えたら古い回から捨てる', () => {
    const { store } = storeAt({ maxSteps: 3 });
    store.open('a', '');
    let cur = '';
    for (const s of ['aa', 'bb', 'cc', 'dd', 'ee']) {
      cur += s;
      store.record('a', cur, { caret: cur.length });
    }
    expect(store.get('a').undo.length).toBe(3);
    cur = store.undo('a', cur).text;
    cur = store.undo('a', cur).text;
    cur = store.undo('a', cur).text;
    expect(cur).toBe('aabb');
    expect(store.undo('a', cur)).toBeNull();
  });

  it('文字数の上限を超えたら古い回から捨てる（いちばん新しい回は残す）', () => {
    const { store } = storeAt({ maxChars: 10 });
    store.open('a', '');
    store.record('a', 'x'.repeat(6), { caret: 6 });
    store.record('a', 'x'.repeat(6) + 'y'.repeat(6), { caret: 12 });
    expect(store.get('a').undo.length).toBe(1);
    store.record('a', 'z'.repeat(30), { caret: 30 });
    expect(store.get('a').undo.length).toBe(1);
    expect(store.get('a').chars).toBe(42);
  });

  it('記録を持つ本文は最近のものに限る', () => {
    const { store } = storeAt({ maxDocs: 2 });
    store.open('a', 'A');
    store.open('b', 'B');
    store.open('a', 'A');
    store.open('c', 'C');
    expect(store.get('b')).toBeUndefined();
    expect(store.get('a')).toBeDefined();
    expect(store.get('c')).toBeDefined();
  });
});
