import { describe, it, expect, afterEach } from 'vitest';
import { captureViewState, restoreViewState } from '@shared/editor/view-state';

// Lite のタブごとのカーソル・スクロール位置（_cmd/shared/frontend/editor/view-state.js）
describe('view-state', () => {
  let ta;
  const make = (value) => {
    ta = document.createElement('textarea');
    ta.value = value;
    document.body.appendChild(ta);
    return ta;
  };
  afterEach(() => ta?.remove());

  it('captures and restores the selection and scroll', () => {
    const el = make('line1\nline2\nline3');
    el.setSelectionRange(6, 11);
    el.scrollTop = 30;
    el.scrollLeft = 5;
    const state = captureViewState(el);
    expect(state).toMatchObject({ start: 6, end: 11, scrollTop: 30, scrollLeft: 5 });

    // 別のタブの中身に入れ替わったあと、戻ってきた
    el.value = 'other';
    el.value = 'line1\nline2\nline3';
    restoreViewState(el, state);
    expect(el.selectionStart).toBe(6);
    expect(el.selectionEnd).toBe(11);
    expect(el.scrollTop).toBe(30);
    expect(el.scrollLeft).toBe(5);
  });

  it('goes to the top when nothing was saved (a newly opened tab)', () => {
    const el = make('abc\ndef');
    el.setSelectionRange(7, 7);
    el.scrollTop = 20;
    restoreViewState(el, undefined);
    expect(el.selectionStart).toBe(0);
    expect(el.selectionEnd).toBe(0);
    expect(el.scrollTop).toBe(0);
  });

  it('keeps the caret inside the text when it got shorter', () => {
    const el = make('ab');
    restoreViewState(el, { start: 10, end: 20, direction: 'none', scrollTop: 0, scrollLeft: 0 });
    expect(el.selectionStart).toBe(2);
    expect(el.selectionEnd).toBe(2);
  });
});
