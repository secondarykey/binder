import { describe, it, expect, vi } from 'vitest';
import { render, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import Event, { EventContext } from '../Event';

vi.mock('../../bindings/binder/api/app', () => ({
  EditDiagram: vi.fn(() => Promise.resolve()),
  GetDiagram: vi.fn(() => Promise.resolve({})),
  GetHTMLTemplates: vi.fn(() => Promise.resolve([])),
  RemoveDiagram: vi.fn(() => Promise.resolve()),
}));
vi.mock('../../bindings/main/window', () => ({
  OpenSearchWindowWithQuery: vi.fn(),
}));
vi.mock('../clipboard', () => ({ copyClipboard: vi.fn(() => Promise.resolve()) }));

import DiagramMetaDialog from '../dialogs/DiagramMetaDialog';
import { GetHTMLTemplates } from '../../bindings/binder/api/app';

describe('DiagramMetaDialog', () => {
  it('renders without crashing when open', () => {
    const evt = new Event();
    evt.register('test', Event.ShowMessage, () => {});
    const { container } = render(
      <EventContext.Provider value={evt}>
        <MemoryRouter>
          <DiagramMetaDialog open={true} id="test-id" onClose={() => {}} />
        </MemoryRouter>
      </EventContext.Provider>
    );
    expect(container).toBeTruthy();
  });

  // ツリーは閉じたこのダイアログを最初から置いている。置いただけでは何も取らない
  it('閉じている間はテンプレートの一覧を取らず、開いたときに取る', async () => {
    GetHTMLTemplates.mockClear();
    const evt = new Event();
    evt.register('test', Event.ShowMessage, () => {});
    const ui = (open) => (
      <EventContext.Provider value={evt}>
        <MemoryRouter>
          <DiagramMetaDialog open={open} id="d1" onClose={() => {}} />
        </MemoryRouter>
      </EventContext.Provider>
    );
    const { rerender } = render(ui(false));
    expect(GetHTMLTemplates).not.toHaveBeenCalled();
    rerender(ui(true));
    await waitFor(() => expect(GetHTMLTemplates).toHaveBeenCalledTimes(1));
  });
});
