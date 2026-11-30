import { describe, it, expect, vi } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { Browser, Events } from '@wailsio/runtime';
import Event, { EventContext } from '../Event';
import { DialogErrorContext } from '../dialogs/components/DialogError';

vi.mock('../../bindings/binder/api/app', () => ({
  GetAgent: vi.fn(() => Promise.resolve({ program: 'claude', args: '-p ${prompt}', continueArgs: '-p ${prompt} --continue' })),
  SaveAgent: vi.fn(() => Promise.resolve()),
}));
vi.mock('../../bindings/main/window', () => ({
  SelectFile: vi.fn(() => Promise.resolve('')),
}));

import { SaveAgent } from '../../bindings/binder/api/app';
import AgentSetting from '../dialogs/AgentSetting';
import { MANUAL_AI_URL } from '../manual';

describe('AgentSetting', () => {
  it('読み込んだ設定を出し、保存すると SaveAgent を呼んで左メニューへ知らせる', async () => {
    const evt = new Event();
    evt.register('test', Event.ShowMessage, () => {});
    const ctx = { setMsg: vi.fn(), clearMsg: vi.fn() };
    render(
      <EventContext.Provider value={evt}>
        <DialogErrorContext.Provider value={ctx}>
          <AgentSetting />
        </DialogErrorContext.Provider>
      </EventContext.Provider>
    );

    await waitFor(() => expect(screen.getByDisplayValue('claude')).toBeInTheDocument());
    fireEvent.change(screen.getByDisplayValue('claude'), { target: { value: ' claude2 ' } });
    fireEvent.click(screen.getByLabelText('common.save').querySelector('button'));

    await waitFor(() => expect(SaveAgent).toHaveBeenCalledWith({ program: 'claude2', args: '-p ${prompt}', continueArgs: '-p ${prompt} --continue' }));
    await waitFor(() => expect(Events.Emit).toHaveBeenCalledWith('binder:agent:changed'));
  });

  it('binder-mcp のパスの欄は出さない（アプリの中の MCP を使う）', async () => {
    const evt = new Event();
    const ctx = { setMsg: vi.fn(), clearMsg: vi.fn() };
    render(
      <EventContext.Provider value={evt}>
        <DialogErrorContext.Provider value={ctx}>
          <AgentSetting />
        </DialogErrorContext.Provider>
      </EventContext.Provider>
    );
    await waitFor(() => expect(screen.getByDisplayValue('claude')).toBeInTheDocument());
    expect(screen.queryByText('setting.agentMcpPath')).not.toBeInTheDocument();
    expect(screen.getAllByRole('textbox')).toHaveLength(3);
  });

  it('マニュアルのボタンで AI アシスタントのページをブラウザで開く', async () => {
    const evt = new Event();
    const ctx = { setMsg: vi.fn(), clearMsg: vi.fn() };
    render(
      <EventContext.Provider value={evt}>
        <DialogErrorContext.Provider value={ctx}>
          <AgentSetting />
        </DialogErrorContext.Provider>
      </EventContext.Provider>
    );
    fireEvent.click(screen.getByRole('button', { name: 'manual' }));
    expect(Browser.OpenURL).toHaveBeenCalledWith(MANUAL_AI_URL);
    expect(MANUAL_AI_URL).toMatch(/^https:\/\/secondarykey\.github\.io\/binder\/pages\/.+\.html$/);
  });
});