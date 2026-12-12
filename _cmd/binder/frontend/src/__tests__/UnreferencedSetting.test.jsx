import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Routes, Route, useLocation } from 'react-router';
import Event, { EventContext } from '../Event';
import { DialogErrorContext } from '../dialogs/components/DialogError';
import { ReadOnlyContext } from '../readOnly';

vi.mock('../../bindings/binder/api/app', () => ({
  GetUnreferenced: vi.fn(() => Promise.resolve([])),
  RemoveDiagram: vi.fn(() => Promise.resolve()),
  RemoveAsset: vi.fn(() => Promise.resolve()),
  RemoveLayer: vi.fn(() => Promise.resolve()),
}));

import { GetUnreferenced, RemoveDiagram, RemoveAsset, RemoveLayer } from '../../bindings/binder/api/app';
import UnreferencedSetting from '../dialogs/UnreferencedSetting';

const ITEMS = [
  { id: 'd1', type: 'diagram', name: 'Flow', parentId: 'n1', parentName: 'Note1' },
  { id: 'a1', type: 'asset', name: 'base.png', parentId: 'n1', parentName: 'Note1', hasLayers: true },
  { id: 'l1', type: 'layer', name: 'Marks', parentId: 'a1', parentName: 'base.png' },
];

// 今のパスを画面に出す（開いたとき・消したときの移り先を見る）
function Where() {
  const loc = useLocation();
  return <div data-testid="where">{loc.pathname}</div>;
}

function renderSetting({ readOnly = false, path = '/editor/note/index', onClose = vi.fn() } = {}) {
  const evt = new Event();
  evt.register('test', Event.ShowMessage, () => {});
  const selected = vi.fn();
  const refreshed = vi.fn();
  evt.register('test', Event.SelectTree, selected);
  evt.register('test', Event.ReloadTree, refreshed);
  const ctx = { setMsg: vi.fn(), clearMsg: vi.fn() };
  render(
    <EventContext.Provider value={evt}>
      <DialogErrorContext.Provider value={ctx}>
        <ReadOnlyContext.Provider value={readOnly}>
          <MemoryRouter initialEntries={[path]}>
            <Routes>
              <Route path="*" element={<><UnreferencedSetting onClose={onClose} /><Where /></>} />
            </Routes>
          </MemoryRouter>
        </ReadOnlyContext.Provider>
      </DialogErrorContext.Provider>
    </EventContext.Provider>
  );
  return { onClose, selected, refreshed };
}

describe('UnreferencedSetting', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    GetUnreferenced.mockImplementation(() => Promise.resolve(ITEMS));
  });

  it('lists unreferenced items with their place', async () => {
    renderSetting();
    expect(await screen.findByText('Flow')).toBeTruthy();
    expect(screen.getByText('Marks')).toBeTruthy();
    expect(screen.getAllByText('Note1').length).toBe(2);
    expect(screen.getByText('unreferenced.layer')).toBeTruthy();
  });

  it('shows the empty message when nothing is floating', async () => {
    GetUnreferenced.mockImplementation(() => Promise.resolve([]));
    renderSetting();
    expect(await screen.findByText('unreferenced.empty')).toBeTruthy();
  });

  it('opens the item in the editor and closes the modal', async () => {
    const { onClose, selected } = renderSetting();
    fireEvent.click(await screen.findByText('base.png', { selector: 'span' }));
    expect(screen.getByTestId('where').textContent).toBe('/editor/assets/a1');
    expect(selected).toHaveBeenCalledWith('a1');
    expect(onClose).toHaveBeenCalled();
  });

  it('deletes after confirming and checks again', async () => {
    const { refreshed } = renderSetting({ path: '/editor/layer/l1' });
    await screen.findByText('Marks');
    const buttons = screen.getAllByRole('button', { name: 'delete' });
    // 並びは ITEMS の順。レイヤーを消す
    fireEvent.click(buttons[2]);
    const dialog = await screen.findByRole('dialog');
    fireEvent.click(within(dialog).getByLabelText('common.delete').querySelector('button'));
    await waitFor(() => expect(RemoveLayer).toHaveBeenCalledWith('l1'));
    expect(RemoveDiagram).not.toHaveBeenCalled();
    expect(RemoveAsset).not.toHaveBeenCalled();
    // 開いていたレイヤーを消したので、置き場所のアセットへ移る
    await waitFor(() => expect(screen.getByTestId('where').textContent).toBe('/editor/assets/a1'));
    expect(refreshed).toHaveBeenCalled();
    await waitFor(() => expect(GetUnreferenced).toHaveBeenCalledTimes(2));
  });

  it('cannot delete an asset that has layers', async () => {
    renderSetting();
    await screen.findByText('Flow');
    const buttons = screen.getAllByRole('button', { name: 'delete' });
    expect(buttons[0].disabled).toBe(false);
    expect(buttons[1].disabled).toBe(true);
  });

  it('does not offer deleting when read-only', async () => {
    renderSetting({ readOnly: true });
    await screen.findByText('Flow');
    expect(screen.queryAllByRole('button', { name: 'delete' }).length).toBe(0);
  });
});
