import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, act } from '@testing-library/react';
import { Events } from '@wailsio/runtime';

vi.mock('../../bindings/binder/api/app', () => ({
  RunAgent: vi.fn(),
  StopAgent: vi.fn(() => Promise.resolve()),
}));
vi.mock('../agentBridge', () => ({
  request: vi.fn(),
  AgentHandover: 'binder:agent:handover',
  AgentReload: 'binder:agent:reload',
  AgentEnd: 'binder:agent:end',
}));

import { RunAgent, StopAgent } from '../../bindings/binder/api/app';
import { request } from '../agentBridge';
import AgentApp, { formatElapsed } from '../app/AgentApp';

const send = (text) => {
  fireEvent.change(screen.getByLabelText('agent.prompt'), { target: { value: text } });
  fireEvent.click(screen.getByRole('button', { name: 'send' }));
};

describe('AgentApp', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    request.mockResolvedValue({ ok: true, target: { mode: 'note', id: 'n1', selection: 'sel' } });
  });

  it('formatElapsed は m:ss にする', () => {
    expect(formatElapsed(0)).toBe('0:00');
    expect(formatElapsed(65)).toBe('1:05');
  });

  it('1 通目は続けずに、2 通目からは続けて起動し、やり取りを順に並べる。返事のたびに読み直してもらう', async () => {
    RunAgent.mockResolvedValueOnce({ output: '案は 3 つです', errorOutput: '', exitCode: 0, stopped: false })
      .mockResolvedValueOnce({ output: '2 番で直しました', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);

    send('どう分ける？');
    await screen.findByText('案は 3 つです');
    expect(request).toHaveBeenCalledWith('binder:agent:handover');
    expect(RunAgent).toHaveBeenLastCalledWith('どう分ける？', 'note', 'n1', 'sel', false);
    expect(Events.Emit).toHaveBeenCalledWith('binder:agent:reload');

    send('2 番で');
    await screen.findByText('2 番で直しました');
    expect(RunAgent).toHaveBeenLastCalledWith('2 番で', 'note', 'n1', 'sel', true);

    const roles = [...screen.getByTestId('agent-messages').querySelectorAll('[data-role]')].map((e) => e.dataset.role);
    expect(roles).toEqual(['user', 'agent', 'user', 'agent']);
  });

  it('会話を終えると書ける形に戻してもらい、やり取りを消して、次は新しい会話になる', async () => {
    RunAgent.mockResolvedValue({ output: 'ok', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);
    send('a');
    await screen.findByText('ok');

    fireEvent.click(screen.getByRole('button', { name: 'end' }));
    expect(Events.Emit).toHaveBeenCalledWith('binder:agent:end');
    expect(screen.queryByText('ok')).toBeNull();

    send('b');
    await screen.findByText('ok');
    expect(RunAgent).toHaveBeenLastCalledWith('b', 'note', 'n1', 'sel', false);
  });

  it('読み取り専用に切り替えられなければ起動しない', async () => {
    request.mockResolvedValue({ ok: false });
    render(<AgentApp />);
    send('a');
    await screen.findByText('agent.handoverFailed');
    expect(RunAgent).not.toHaveBeenCalled();
  });

  it('動いている間は止めるボタンを出し、止めたら止めたことと標準エラーを出す', async () => {
    let finish;
    RunAgent.mockImplementation(() => new Promise((res) => { finish = res; }));
    render(<AgentApp />);
    send('a');

    const stop = await screen.findByRole('button', { name: 'stop' });
    expect(screen.getByRole('button', { name: 'end' })).toBeDisabled();
    fireEvent.click(stop);
    expect(StopAgent).toHaveBeenCalled();

    await act(async () => finish({ output: '', errorOutput: 'killed', exitCode: 1, stopped: true }));
    await screen.findByText('agent.stopped');
    expect(screen.getByText('killed')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('button', { name: 'send' })).toBeInTheDocument());
  });

  it('起動のエラーをやり取りに出す', async () => {
    RunAgent.mockRejectedValue(new Error('not set'));
    render(<AgentApp />);
    send('a');
    await waitFor(() => expect(screen.getAllByText(/not set|unexpected/).length).toBeGreaterThan(0));
  });
});
