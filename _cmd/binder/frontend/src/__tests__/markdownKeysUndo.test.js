import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { replaceTextareaValue, handleMarkdownKeyDown } from '@shared/editor/markdown-keys';

// キー操作（Enter / Tab / Ctrl+B など）が元に戻す（Ctrl+Z）の対象になるように、
// 本文を execCommand で変えていることを確かめる。jsdom には execCommand が無いので、
// ブラウザと同じく「選択範囲を置き換えて input を出す」ものを差し替える
function fakeExecCommand() {
  return vi.fn((cmd, _ui, str) => {
    const ta = document.activeElement;
    const insert = cmd === 'delete' ? '' : str;
    ta.setRangeText(insert, ta.selectionStart, ta.selectionEnd, 'end');
    ta.dispatchEvent(new Event('input', { bubbles: true }));
    return true;
  });
}

describe('replaceTextareaValue', () => {
  let ta;
  let original;
  beforeEach(() => {
    original = document.execCommand;
    ta = document.createElement('textarea');
    document.body.appendChild(ta);
  });
  afterEach(() => {
    document.execCommand = original;
    ta.remove();
  });

  it('違う範囲だけを execCommand で入れる', () => {
    document.execCommand = fakeExecCommand();
    ta.value = 'abc\ndef';
    replaceTextareaValue(ta, 'abc\n- x\ndef');
    expect(document.execCommand).toHaveBeenCalledTimes(1);
    expect(document.execCommand).toHaveBeenCalledWith('insertText', false, '- x\n');
    expect(ta.value).toBe('abc\n- x\ndef');
  });

  it('消すだけのときは delete を使う', () => {
    document.execCommand = fakeExecCommand();
    ta.value = '- item\n- ';
    replaceTextareaValue(ta, '- item\n');
    expect(document.execCommand).toHaveBeenCalledWith('delete', false);
    expect(ta.value).toBe('- item\n');
  });

  it('同じ本文なら何もしない', () => {
    document.execCommand = fakeExecCommand();
    ta.value = 'same';
    replaceTextareaValue(ta, 'same');
    expect(document.execCommand).not.toHaveBeenCalled();
  });

  it('input イベントを外へ出さない（onChange・オートコンプリートに届かない）', () => {
    document.execCommand = fakeExecCommand();
    const onInput = vi.fn();
    document.body.addEventListener('input', onInput);
    ta.value = 'a';
    replaceTextareaValue(ta, 'ab');
    document.body.removeEventListener('input', onInput);
    expect(ta.value).toBe('ab');
    expect(onInput).not.toHaveBeenCalled();
    // 止めるのはこの呼び出しの間だけ（あとの打鍵は届く）
    document.body.addEventListener('input', onInput);
    ta.dispatchEvent(new Event('input', { bubbles: true }));
    document.body.removeEventListener('input', onInput);
    expect(onInput).toHaveBeenCalledTimes(1);
  });

  it('execCommand が無いときは代入する', () => {
    document.execCommand = undefined;
    ta.value = 'a';
    replaceTextareaValue(ta, 'b');
    expect(ta.value).toBe('b');
  });

  it('execCommand が効かなかったときは代入する', () => {
    document.execCommand = vi.fn(() => false);
    ta.value = 'a';
    replaceTextareaValue(ta, 'ab');
    expect(document.execCommand).toHaveBeenCalled();
    expect(ta.value).toBe('ab');
  });
});

describe('handleMarkdownKeyDown（元に戻す）', () => {
  let ta;
  let original;
  beforeEach(() => {
    original = document.execCommand;
    document.execCommand = fakeExecCommand();
    ta = document.createElement('textarea');
    document.body.appendChild(ta);
    ta.focus();
  });
  afterEach(() => {
    document.execCommand = original;
    ta.remove();
  });

  const keyEvent = (init) => ({
    preventDefault: () => {},
    target: ta,
    nativeEvent: {},
    ctrlKey: false, metaKey: false, shiftKey: false, altKey: false,
    ...init,
  });

  it('Enter のリストの続きは execCommand で入る', () => {
    // 1 行目のリストは続けない（前からの挙動）ので、前に 1 行置く
    ta.value = 'a\n- item';
    ta.setSelectionRange(8, 8);
    const onChange = vi.fn();
    handleMarkdownKeyDown(keyEvent({ key: 'Enter' }), { current: false }, onChange);
    expect(document.execCommand).toHaveBeenCalledWith('insertText', false, '\n- ');
    expect(ta.value).toBe('a\n- item\n- ');
    expect(onChange).toHaveBeenCalledWith('a\n- item\n- ');
    expect(ta.selectionStart).toBe(11);
  });

  it('Tab のインデントは execCommand で入る', () => {
    ta.value = 'abc';
    ta.setSelectionRange(0, 0);
    const onChange = vi.fn();
    handleMarkdownKeyDown(keyEvent({ key: 'Tab' }), { current: false }, onChange, 2);
    expect(document.execCommand).toHaveBeenCalledWith('insertText', false, '  ');
    expect(ta.value).toBe('  abc');
    expect(onChange).toHaveBeenCalledWith('  abc');
  });

  it('Ctrl+B の太字は execCommand で入り、プレースホルダを選ぶ', () => {
    ta.value = '';
    ta.setSelectionRange(0, 0);
    const onChange = vi.fn();
    handleMarkdownKeyDown(keyEvent({ key: 'b', ctrlKey: true }), { current: false }, onChange);
    expect(document.execCommand).toHaveBeenCalledWith('insertText', false, '**text**');
    expect(ta.value).toBe('**text**');
    expect([ta.selectionStart, ta.selectionEnd]).toEqual([2, 6]);
  });
});
