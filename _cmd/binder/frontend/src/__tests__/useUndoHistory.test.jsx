import { describe, it, expect, vi } from 'vitest';
import { useState } from 'react';
import { render, fireEvent, act } from '@testing-library/react';
import { useUndoHistory } from '@shared/editor/useUndoHistory';
import { UndoStore } from '@shared/editor/undo-history';
import { handleMarkdownKeyDown } from '@shared/editor/markdown-keys';

// Lite のように、1 つの textarea を本文（タブ）ごとに使い回すエディタ
function Editor({ store, onApplied, readOnly = false }) {
  const [docs, setDocs] = useState({ a: 'A', b: 'B' });
  const [key, setKey] = useState('a');
  const text = docs[key];
  const setText = (v) => setDocs((d) => ({ ...d, [key]: v }));
  useUndoHistory({
    docKey: key,
    text,
    readOnly,
    store,
    onApply: (v) => { setText(v); onApplied?.(v); },
  });
  return (
    <div>
      <textarea
        id="editor"
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => handleMarkdownKeyDown(e, { current: false }, setText)}
      />
      <button data-testid="a" onClick={() => setKey('a')} />
      <button data-testid="b" onClick={() => setKey('b')} />
      {/* 外で書き換わる（外部エディタ・ファイルの読み直しなど） */}
      <button data-testid="outside" onClick={() => setDocs((d) => ({ ...d, a: 'OUTSIDE' }))} />
    </div>
  );
}

const setup = (props = {}) => {
  const store = new UndoStore();
  const utils = render(<Editor store={store} {...props} />);
  const editor = () => utils.container.querySelector('#editor');
  // 打鍵（末尾に足す）
  const typeAtEnd = (str) => {
    for (const ch of str) {
      const v = editor().value + ch;
      editor().setSelectionRange(editor().value.length, editor().value.length);
      fireEvent.change(editor(), { target: { value: v, selectionStart: v.length, selectionEnd: v.length } });
    }
  };
  const key = (init) => fireEvent.keyDown(editor(), init);
  return { ...utils, store, editor, typeAtEnd, key };
};

describe('useUndoHistory', () => {
  it('Ctrl+Z で戻し、Ctrl+Y と Ctrl+Shift+Z でやり直す', () => {
    const { editor, typeAtEnd, key } = setup();
    typeAtEnd('xyz');
    expect(editor().value).toBe('Axyz');
    key({ key: 'z', ctrlKey: true });
    expect(editor().value).toBe('A');
    key({ key: 'y', ctrlKey: true });
    expect(editor().value).toBe('Axyz');
    key({ key: 'z', ctrlKey: true });
    key({ key: 'Z', ctrlKey: true, shiftKey: true });
    expect(editor().value).toBe('Axyz');
    // ⌘Z（macOS）
    key({ key: 'z', metaKey: true });
    expect(editor().value).toBe('A');
  });

  it('切り替えて戻ってきても、その本文の記録で戻せる', () => {
    const { editor, typeAtEnd, key, getByTestId } = setup();
    typeAtEnd('1');
    fireEvent.click(getByTestId('b'));
    expect(editor().value).toBe('B');
    typeAtEnd('2');
    fireEvent.click(getByTestId('a'));
    expect(editor().value).toBe('A1');
    key({ key: 'z', ctrlKey: true });
    expect(editor().value).toBe('A');
    fireEvent.click(getByTestId('b'));
    key({ key: 'z', ctrlKey: true });
    expect(editor().value).toBe('B');
    // 記録が無くなったら何もしない
    key({ key: 'z', ctrlKey: true });
    expect(editor().value).toBe('B');
  });

  it('戻した本文を onApply で知らせる', () => {
    const onApplied = vi.fn();
    const { typeAtEnd, key } = setup({ onApplied });
    typeAtEnd('x');
    key({ key: 'z', ctrlKey: true });
    expect(onApplied).toHaveBeenCalledWith('A');
  });

  it('Enter などのキー操作も戻せる', () => {
    const { editor, key } = setup();
    editor().setSelectionRange(1, 1);
    key({ key: 'Tab' });
    expect(editor().value).toBe('A    ');
    key({ key: 'z', ctrlKey: true });
    expect(editor().value).toBe('A');
  });

  it('外で書き換わったものも 1 回分として戻せる', () => {
    const { editor, key, getByTestId } = setup();
    fireEvent.click(getByTestId('outside'));
    expect(editor().value).toBe('OUTSIDE');
    key({ key: 'z', ctrlKey: true });
    expect(editor().value).toBe('A');
  });

  it('IME の変換中は残さず、確定したときに 1 回分として残す', () => {
    const { editor, key } = setup();
    fireEvent.compositionStart(editor());
    fireEvent.change(editor(), { target: { value: 'Aか' } });
    fireEvent.change(editor(), { target: { value: 'Aかん' } });
    fireEvent.change(editor(), { target: { value: 'A漢' } });
    fireEvent.compositionEnd(editor());
    expect(editor().value).toBe('A漢');
    // 変換中の Ctrl+Z は IME に任せる
    fireEvent.compositionStart(editor());
    key({ key: 'z', ctrlKey: true, isComposing: true });
    fireEvent.compositionEnd(editor());
    expect(editor().value).toBe('A漢');
    key({ key: 'z', ctrlKey: true });
    expect(editor().value).toBe('A');
  });

  it('メニューからの元に戻す（historyUndo）も同じ記録で戻す', () => {
    const { editor, typeAtEnd } = setup();
    typeAtEnd('x');
    const ev = new InputEvent('beforeinput', { inputType: 'historyUndo', bubbles: true, cancelable: true });
    act(() => { editor().dispatchEvent(ev); });
    expect(ev.defaultPrevented).toBe(true);
    expect(editor().value).toBe('A');
  });

  it('読み取り専用の間は戻さない', () => {
    const { editor, typeAtEnd, key, rerender, store } = setup();
    typeAtEnd('x');
    rerender(<Editor store={store} readOnly />);
    key({ key: 'z', ctrlKey: true });
    expect(editor().value).toBe('Ax');
  });

  it('ブラウザの元に戻すは使わない（キーの既定の動作を止める）', () => {
    const { editor } = setup();
    const ev = new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true });
    act(() => { editor().dispatchEvent(ev); });
    expect(ev.defaultPrevented).toBe(true);
  });
});
