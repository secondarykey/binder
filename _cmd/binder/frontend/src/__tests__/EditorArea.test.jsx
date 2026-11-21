import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, act, fireEvent } from '@testing-library/react';
import EditorArea from '@shared/editor/EditorArea';

describe('EditorArea', () => {
  it('renders a textarea with the provided text', () => {
    render(<EditorArea text="Hello World" onChange={() => {}} />);
    expect(screen.getByRole('textbox')).toBeInTheDocument();
    expect(screen.getByDisplayValue('Hello World')).toBeInTheDocument();
  });

  it('renders line numbers by default', () => {
    render(<EditorArea text={"line1\nline2\nline3"} onChange={() => {}} />);
    const { container } = render(<EditorArea text={"a\nb\nc"} onChange={() => {}} />);
    const lineNumbers = container.querySelector('.editorLineNumbers');
    expect(lineNumbers).toBeInTheDocument();
  });

  it('hides line numbers when showLineNumbers is false', () => {
    const { container } = render(<EditorArea text="line1" showLineNumbers={false} onChange={() => {}} />);
    expect(container.querySelector('.editorLineNumbers')).toBeNull();
  });

  it('applies dropTarget attributes to the textarea', () => {
    render(<EditorArea text="" onChange={() => {}} dropTarget={{
      'data-file-drop-target': '',
      'data-wails-node-id': 'note-1',
      'data-wails-drop-kind': 'editor',
    }} />);
    const ta = screen.getByRole('textbox');
    expect(ta).toHaveAttribute('data-file-drop-target', '');
    expect(ta).toHaveAttribute('data-wails-node-id', 'note-1');
    expect(ta).toHaveAttribute('data-wails-drop-kind', 'editor');
  });

  it('is not a drop target without dropTarget', () => {
    render(<EditorArea text="" onChange={() => {}} />);
    expect(screen.getByRole('textbox')).not.toHaveAttribute('data-file-drop-target');
  });

  it('calls onScroll after syncing the line-number gutter', () => {
    const onScroll = vi.fn();
    const { container } = render(<EditorArea text={"a\nb\nc"} onChange={() => {}} onScroll={onScroll} />);
    const ta = screen.getByRole('textbox');
    ta.scrollTop = 40;
    fireEvent.scroll(ta);
    expect(onScroll).toHaveBeenCalledTimes(1);
    expect(container.querySelector('.editorLineNumbers').scrollTop).toBe(40);
  });
});

describe('EditorArea line wrap cache', () => {
  // jsdom はレイアウトを持たないため、計測に使う clientWidth / offsetHeight をスタブし、
  // 折り返し計測（ミラー DOM の body への appendChild）が走ったかどうかで検証する
  let rafQueue;
  let width;
  const origClientWidth = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'clientWidth');
  const origOffsetHeight = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetHeight');

  beforeEach(() => {
    rafQueue = [];
    width = 400;
    vi.stubGlobal('requestAnimationFrame', (cb) => { rafQueue.push(cb); return rafQueue.length; });
    vi.stubGlobal('cancelAnimationFrame', () => {});
    Object.defineProperty(HTMLTextAreaElement.prototype, 'clientWidth', { configurable: true, get: () => width });
    Object.defineProperty(HTMLElement.prototype, 'offsetHeight', { configurable: true, get: () => 20 });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    if (origClientWidth) {
      Object.defineProperty(HTMLTextAreaElement.prototype, 'clientWidth', origClientWidth);
    } else {
      delete HTMLTextAreaElement.prototype.clientWidth;
    }
    if (origOffsetHeight) {
      Object.defineProperty(HTMLElement.prototype, 'offsetHeight', origOffsetHeight);
    } else {
      delete HTMLElement.prototype.offsetHeight;
    }
  });

  const flushRaf = () => {
    while (rafQueue.length) {
      const q = rafQueue;
      rafQueue = [];
      q.forEach((cb) => act(() => { cb(); }));
    }
  };

  it('does not re-measure lines already in the cache', () => {
    const { rerender } = render(<EditorArea text={"aaa\nbbb"} onChange={() => {}} />);
    flushRaf();

    const spy = vi.spyOn(document.body, 'appendChild');
    // 既存行の並び替え・複製のみ → 全行キャッシュ済みでミラー計測は走らない
    rerender(<EditorArea text={"bbb\naaa\nbbb"} onChange={() => {}} />);
    flushRaf();
    expect(spy).not.toHaveBeenCalled();
    spy.mockRestore();
  });

  it('measures only lines missing from the cache', () => {
    const { rerender } = render(<EditorArea text={"aaa"} onChange={() => {}} />);
    flushRaf();

    const spy = vi.spyOn(document.body, 'appendChild');
    // 新しい行が 1 行 → ミラーが 1 回だけ作られる
    rerender(<EditorArea text={"aaa\nccc"} onChange={() => {}} />);
    flushRaf();
    expect(spy).toHaveBeenCalledTimes(1);
    spy.mockRestore();
  });

  it('clears the cache when measurement environment changes', () => {
    const { rerender } = render(<EditorArea text={"aaa"} onChange={() => {}} />);
    flushRaf();

    const spy = vi.spyOn(document.body, 'appendChild');
    // 幅が変わる（環境キー不一致）→ 同じテキストでも再計測される
    width = 300;
    rerender(<EditorArea text={"aaa"} style={{ color: 'red' }} onChange={() => {}} />);
    flushRaf();
    expect(spy).toHaveBeenCalledTimes(1);
    spy.mockRestore();
  });

  it('measures before paint when several lines are unknown (switching what is open)', () => {
    const { rerender, container } = render(<EditorArea text={"aaa"} onChange={() => {}} />);
    flushRaf();

    // 2 visual 行に折り返す行として測らせる（プローブ "X" は 20、それ以外は 40）
    Object.defineProperty(HTMLElement.prototype, 'offsetHeight', {
      configurable: true,
      get() { return this.textContent === 'X' ? 20 : 40; },
    });
    const spy = vi.spyOn(document.body, 'appendChild');
    // 測っていない行が複数 → 次のフレームを待たずに測り、行番号も折り返しぶん出ている
    rerender(<EditorArea text={"ppp\nqqq"} onChange={() => {}} />);
    expect(spy).toHaveBeenCalledTimes(1);
    expect(container.querySelectorAll('.editorLineNumber').length).toBe(4);
    spy.mockRestore();
  });
});
