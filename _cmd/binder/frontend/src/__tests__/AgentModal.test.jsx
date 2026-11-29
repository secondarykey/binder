import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, act } from '@testing-library/react';
import Event, { EventContext } from '../Event';

const calls = [];

vi.mock('../../bindings/binder/api/app', () => ({
  AutoSave: vi.fn(() => { calls.push('AutoSave'); return Promise.resolve(1); }),
  RunAgent: vi.fn(),
  StopAgent: vi.fn(() => Promise.resolve()),
}));
vi.mock('../components/editor/editor-save', () => ({
  flushSave: vi.fn(() => { calls.push('flushSave'); return Promise.resolve(); }),
}));

import { AutoSave, RunAgent, StopAgent } from '../../bindings/binder/api/app';
import AgentModal, { formatElapsed } from '../dialogs/AgentModal';

function renderModal(props) {
  const evt = new Event();
  evt.register('test', Event.ShowMessage, () => {});
  evt.register('test', Event.CommitDone, () => {});
  return render(
    <EventContext.Provider value={evt}>
      <AgentModal open onClose={() => {}} target={{ mode: 'note', id: 'n1', selection: 'sel' }} {...props} />
    </EventContext.Provider>
  );
}

// ActionButton は名前を Tooltip（外側の span の aria-label）で持つ
const actionButton = (label) => screen.getByLabelText(label).querySelector('button');
const findActionButton = async (label) => (await screen.findByLabelText(label)).querySelector('button');

const typeAndRun = (text) => {
  fireEvent.change(screen.getByLabelText('agent.prompt'), { target: { value: text } });
  fireEvent.click(actionButton('agent.run'));
};

describe('AgentModal', () => {
  beforeEach(() => {
    calls.length = 0;
    vi.clearAllMocks();
  });

  it('formatElapsed は m:ss にする', () => {
    expect(formatElapsed(0)).toBe('0:00');
    expect(formatElapsed(65)).toBe('1:05');
  });

  it('保存 → 記録 → 読み取り専用に切り替え → 起動 → 開き直す の順に動き、返事を出す', async () => {
    RunAgent.mockImplementation((...args) => { calls.push(['RunAgent', ...args]); return Promise.resolve({ output: '分けました', errorOutput: '', exitCode: 0, stopped: false }); });
    const onHandOver = vi.fn(() => { calls.push('handOver'); return Promise.resolve(true); });
    const onReopen = vi.fn(() => { calls.push('reopen'); return Promise.resolve(true); });
    renderModal({ onHandOver, onReopen });

    typeAndRun('章ごとに分けて');

    await waitFor(() => expect(screen.getByTestId('agent-output')).toHaveTextContent('分けました'));
    expect(calls).toEqual(['flushSave', 'AutoSave', 'handOver', ['RunAgent', '章ごとに分けて', 'note', 'n1', 'sel'], 'reopen']);
  });

  it('読み取り専用に切り替えられなければ起動しない・開き直さない', async () => {
    const onHandOver = vi.fn(() => Promise.resolve(false));
    const onReopen = vi.fn(() => Promise.resolve(true));
    renderModal({ onHandOver, onReopen });

    typeAndRun('x');

    await waitFor(() => expect(onHandOver).toHaveBeenCalled());
    await waitFor(() => expect(actionButton('agent.run')).toBeInTheDocument());
    expect(RunAgent).not.toHaveBeenCalled();
    expect(onReopen).not.toHaveBeenCalled();
  });

  it('起動に失敗しても開き直す', async () => {
    RunAgent.mockImplementation(() => Promise.reject(new Error('not set')));
    const onReopen = vi.fn(() => Promise.resolve(true));
    renderModal({ onHandOver: () => Promise.resolve(true), onReopen });

    typeAndRun('x');

    await waitFor(() => expect(onReopen).toHaveBeenCalled());
  });

  it('動いている間は止めるボタンを出し、押すと StopAgent を呼ぶ。止めたら止めたことと標準エラーを出す', async () => {
    let finish;
    RunAgent.mockImplementation(() => new Promise((res) => { finish = res; }));
    renderModal({ onHandOver: () => Promise.resolve(true), onReopen: () => Promise.resolve(true) });

    typeAndRun('x');

    const stop = await findActionButton('agent.stop');
    // 動いている間は閉じるボタンを出さない
    expect(screen.queryByRole('button', { name: 'close' })).toBeNull();
    fireEvent.click(stop);
    expect(StopAgent).toHaveBeenCalled();

    await act(async () => finish({ output: '', errorOutput: 'killed', exitCode: 1, stopped: true }));
    await waitFor(() => expect(screen.getByText('agent.stopped')).toBeInTheDocument());
    expect(screen.getByTestId('agent-output')).toHaveTextContent('killed');
    expect(screen.getByRole('button', { name: 'close' })).toBeInTheDocument();
  });

  it('空のときは頼めない', () => {
    renderModal({ onHandOver: vi.fn(), onReopen: vi.fn() });
    expect(actionButton('agent.run')).toBeDisabled();
    expect(AutoSave).not.toHaveBeenCalled();
  });
});
