import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent, screen } from '@testing-library/react';
import Event, { EventContext } from '../Event';

vi.mock('../dialogs/components/DialogError', () => ({
  DialogErrorContext: { Provider: ({ children }) => children, Consumer: ({ children }) => children(null) },
  useDialogMessage: () => ({ showError: vi.fn(), showWarning: vi.fn() }),
}));

import TableDialog from '../dialogs/TableDialog';

function setup(props) {
  const onClose = vi.fn();
  render(
    <EventContext.Provider value={new Event()}>
      <TableDialog open={true} onClose={onClose} {...props} />
    </EventContext.Provider>
  );
  return onClose;
}

describe('TableDialog', () => {
  it('renders without crashing when open', () => {
    const evt = new Event();
    const { container } = render(
      <EventContext.Provider value={evt}>
        <TableDialog open={true} onClose={() => {}} onInsert={() => {}} />
      </EventContext.Provider>
    );
    expect(container).toBeTruthy();
  });

  it('新しく作るときは ✕ で閉じたら表にしない', () => {
    const onClose = setup({ isNew: true, tableLines: ['|  |', '| --- |', '| one |'] });
    fireEvent.click(screen.getByLabelText('close'));
    expect(onClose).toHaveBeenCalledWith(null);
  });

  it('新しく作るときは見出しのセルを選んで開き、挿入で表を返す', () => {
    const onClose = setup({ isNew: true, tableLines: ['|  |', '| --- |', '| one |'] });
    const input = screen.getByRole('textbox');
    expect(input.disabled).toBe(false);
    fireEvent.change(input, { target: { value: 'Head' } });
    // ActionButton はツールチップの文言を包む span に持つ
    fireEvent.click(screen.getByLabelText('tableDialog.insert').querySelector('button'));
    expect(onClose).toHaveBeenCalledWith('| Head |\n| --- |\n| one |');
  });

  it('既にある表を直すときは ✕ で閉じても表を返す', () => {
    const onClose = setup({ tableLines: ['| a |', '| --- |', '| 1 |'] });
    expect(screen.getByLabelText('tableDialog.updateCell')).toBeTruthy();
    fireEvent.click(screen.getByLabelText('close'));
    expect(onClose).toHaveBeenCalledWith('| a |\n| --- |\n| 1 |');
  });
});
