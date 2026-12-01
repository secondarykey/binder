import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, within } from '@testing-library/react';
import { Events } from '@wailsio/runtime';
import Event, { EventContext } from '../Event';
import { DialogErrorContext } from '../dialogs/components/DialogError';

vi.mock('../../bindings/binder/api/app', () => ({
  GetAgents: vi.fn(() => Promise.resolve([
    { id: 'a', name: 'A', program: 'a' },
    { id: 'b', name: 'B', default: true, program: 'b' },
  ])),
  GetBinderAgentID: vi.fn(() => Promise.resolve('')),
  SaveBinderAgentID: vi.fn(() => Promise.resolve()),
}));

import { GetBinderAgentID, SaveBinderAgentID } from '../../bindings/binder/api/app';
import BinderAgentSetting from '../dialogs/BinderAgentSetting';

function renderSetting() {
  const evt = new Event();
  evt.register('test', Event.ShowMessage, () => {});
  const ctx = { setMsg: vi.fn(), clearMsg: vi.fn() };
  return render(
    <EventContext.Provider value={evt}>
      <DialogErrorContext.Provider value={ctx}>
        <BinderAgentSetting />
      </DialogErrorContext.Provider>
    </EventContext.Provider>
  );
}

describe('BinderAgentSetting', () => {
  beforeEach(() => {
    SaveBinderAgentID.mockClear();
    Events.Emit.mockClear();
  });

  it('選んでいなければ既定を出し、選んで保存すると SaveBinderAgentID を呼んで知らせる', async () => {
    renderSetting();
    const select = await screen.findByRole('combobox', { name: 'binder.agentSelect' });
    await waitFor(() => expect(select).toHaveTextContent('binder.agentDefault'));

    fireEvent.mouseDown(select);
    const options = within(screen.getByRole('listbox')).getAllByRole('option');
    expect(options.map((o) => o.textContent)).toEqual(['binder.agentDefault', 'A', 'B']);
    fireEvent.click(options[1]);
    expect(select).toHaveTextContent('A');

    fireEvent.click(screen.getByLabelText('common.save').querySelector('button'));
    await waitFor(() => expect(SaveBinderAgentID).toHaveBeenCalledWith('a'));
    await waitFor(() => expect(Events.Emit).toHaveBeenCalledWith('binder:agent:changed'));
  });

  it('一覧から消えたものを選んでいたら既定として出す', async () => {
    GetBinderAgentID.mockResolvedValueOnce('gone');
    renderSetting();
    const select = await screen.findByRole('combobox', { name: 'binder.agentSelect' });
    await waitFor(() => expect(select).toHaveTextContent('binder.agentDefault'));
  });

  it('選んでいるものを出す', async () => {
    GetBinderAgentID.mockResolvedValueOnce('b');
    renderSetting();
    const select = await screen.findByRole('combobox', { name: 'binder.agentSelect' });
    await waitFor(() => expect(select).toHaveTextContent('B'));
  });
});
