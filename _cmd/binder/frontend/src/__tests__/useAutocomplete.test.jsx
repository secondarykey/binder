import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent } from '@testing-library/react';
import { useAutocomplete } from '@shared/editor/useAutocomplete';

// jsdom の getComputedStyle は列挙できないので、ポップアップの位置は固定にする
vi.mock('@shared/editor/caret-position', () => ({
  getCaretPosition: () => ({ top: 0, left: 0, height: 20 }),
}));

const triggers = [{ trigger: '"', candidates: ['alpha', 'beta'] }];

function Editor() {
  const ac = useAutocomplete({ triggers, composingRef: { current: false }, onSelect: () => {} });
  return (
    <div>
      <textarea
        id="editor"
        defaultValue=""
        onChange={() => ac.handleInput()}
        onKeyUp={() => ac.handleCursorMove()}
        onClick={() => ac.handleCursorMove()}
      />
      {ac.isOpen && <div data-testid="popup" />}
    </div>
  );
}

function typeText(textarea, value) {
  fireEvent.change(textarea, { target: { value } });
  textarea.setSelectionRange(value.length, value.length);
  fireEvent.change(textarea, { target: { value } });
}

describe('useAutocomplete のカーソル移動', () => {
  it('入力のあとの keyup では閉じない', () => {
    const { container, queryByTestId } = render(<Editor />);
    const textarea = container.querySelector('#editor');
    typeText(textarea, 'x "');
    expect(queryByTestId('popup')).not.toBeNull();
    fireEvent.keyUp(textarea, { key: '"' });
    expect(queryByTestId('popup')).not.toBeNull();
  });

  it('矢印キー・クリックでカーソルが動いたら閉じる', () => {
    const { container, queryByTestId } = render(<Editor />);
    const textarea = container.querySelector('#editor');
    typeText(textarea, 'x "');
    expect(queryByTestId('popup')).not.toBeNull();
    textarea.setSelectionRange(1, 1);
    fireEvent.keyUp(textarea, { key: 'ArrowLeft' });
    expect(queryByTestId('popup')).toBeNull();

    typeText(textarea, 'y "');
    expect(queryByTestId('popup')).not.toBeNull();
    textarea.setSelectionRange(0, 0);
    fireEvent.click(textarea);
    expect(queryByTestId('popup')).toBeNull();
  });

  it('範囲を選んだら閉じる', () => {
    const { container, queryByTestId } = render(<Editor />);
    const textarea = container.querySelector('#editor');
    typeText(textarea, 'x "');
    textarea.setSelectionRange(0, 3);
    fireEvent.keyUp(textarea, { key: 'ArrowLeft', shiftKey: true });
    expect(queryByTestId('popup')).toBeNull();
  });
});
