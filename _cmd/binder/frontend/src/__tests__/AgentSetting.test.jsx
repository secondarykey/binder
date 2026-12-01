import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, within } from '@testing-library/react';
import { Browser, Events } from '@wailsio/runtime';
import Event, { EventContext } from '../Event';
import { DialogErrorContext } from '../dialogs/components/DialogError';

const claude = { id: 'a', name: 'Claude Code', default: false, program: 'claude', args: '-p ${prompt}', continueArgs: '${args} --continue' };
const other = { id: 'b', name: '', default: true, program: 'C:\\tools\\other.exe', args: '${prompt}', continueArgs: '' };

vi.mock('../../bindings/binder/api/app', () => ({
  GetAgents: vi.fn(() => Promise.resolve([])),
  SaveAgents: vi.fn(() => Promise.resolve()),
}));
vi.mock('../../bindings/main/window', () => ({
  SelectFile: vi.fn(() => Promise.resolve('')),
}));

import { GetAgents, SaveAgents } from '../../bindings/binder/api/app';
import AgentSetting from '../dialogs/AgentSetting';
import { MANUAL_AI_URL } from '../manual';
import { agentLabel, defaultAgentIndex } from '../agentName';

function renderSetting() {
  const evt = new Event();
  evt.register('test', Event.ShowMessage, () => {});
  const ctx = { setMsg: vi.fn(), clearMsg: vi.fn() };
  return render(
    <EventContext.Provider value={evt}>
      <DialogErrorContext.Provider value={ctx}>
        <AgentSetting />
      </DialogErrorContext.Provider>
    </EventContext.Provider>
  );
}

const save = () => fireEvent.click(screen.getAllByLabelText('common.save').at(-1).querySelector('button'));
const listItems = () => within(screen.getByTestId('agent-list')).getAllByRole('listitem');

describe('AgentSetting', () => {
  beforeEach(() => {
    GetAgents.mockReset();
    GetAgents.mockResolvedValue([claude, other]);
    SaveAgents.mockClear();
    Events.Emit.mockClear();
  });

  it('一覧を出し、先頭を選んで欄に出す。名前が空ならプログラムの名前', async () => {
    renderSetting();
    await waitFor(() => expect(screen.getByDisplayValue('claude')).toBeInTheDocument());
    const items = listItems();
    expect(items).toHaveLength(2);
    expect(items[0]).toHaveTextContent('Claude Code');
    expect(items[1]).toHaveTextContent('other');
    // 既定は星が付く（2 つ目）
    expect(within(items[1]).getByRole('button', { name: 'default' })).toBeInTheDocument();
    expect(within(items[0]).getByRole('button', { name: 'make-default' })).toBeInTheDocument();
    // binder-mcp のパスの欄は出さない（アプリの中の MCP を使う）
    expect(screen.queryByText('setting.agentMcpPath')).not.toBeInTheDocument();
    expect(screen.getAllByRole('textbox')).toHaveLength(4);
  });

  it('直して保存すると一覧ごと SaveAgents を呼び、左メニューへ知らせる', async () => {
    renderSetting();
    await waitFor(() => expect(screen.getByDisplayValue('claude')).toBeInTheDocument());
    fireEvent.change(screen.getByDisplayValue('claude'), { target: { value: ' claude2 ' } });
    // 2 つ目を選んで名前を付ける
    fireEvent.click(within(listItems()[1]).getByText('other'));
    fireEvent.change(screen.getByDisplayValue('C:\\tools\\other.exe'), { target: { value: 'other2' } });
    save();

    await waitFor(() => expect(SaveAgents).toHaveBeenCalledWith([
      { id: 'a', name: 'Claude Code', default: false, program: 'claude2', args: '-p ${prompt}', continueArgs: '${args} --continue' },
      { id: 'b', name: '', default: true, program: 'other2', args: '${prompt}', continueArgs: '' },
    ]));
    await waitFor(() => expect(Events.Emit).toHaveBeenCalledWith('binder:agent:changed'));
  });

  it('足す・既定にする・消す', async () => {
    renderSetting();
    await waitFor(() => expect(screen.getByDisplayValue('claude')).toBeInTheDocument());

    fireEvent.click(screen.getByLabelText('common.add').querySelector('button'));
    expect(listItems()).toHaveLength(3);
    expect(listItems()[2]).toHaveTextContent('setting.agentUntitled');
    // 足したものを選んでいる（欄が空）
    expect(screen.getAllByRole('textbox').every((e) => e.value === '')).toBe(true);
    fireEvent.change(screen.getAllByRole('textbox')[0], { target: { value: 'New' } });
    fireEvent.change(screen.getAllByRole('textbox')[1], { target: { value: 'new.exe' } });

    // 1 つ目を既定にする
    fireEvent.click(within(listItems()[0]).getByRole('button', { name: 'make-default' }));
    // 2 つ目を消す
    fireEvent.click(within(listItems()[1]).getByRole('button', { name: 'common.delete' }));
    expect(listItems()).toHaveLength(2);

    save();
    await waitFor(() => expect(SaveAgents).toHaveBeenCalledWith([
      { id: 'a', name: 'Claude Code', default: true, program: 'claude', args: '-p ${prompt}', continueArgs: '${args} --continue' },
      { id: '', name: 'New', default: false, program: 'new.exe', args: '', continueArgs: '' },
    ]));
  });

  it('1 つも無ければ欄を出さない', async () => {
    GetAgents.mockResolvedValue([]);
    renderSetting();
    await waitFor(() => expect(GetAgents).toHaveBeenCalled());
    expect(screen.queryAllByRole('textbox')).toHaveLength(0);
  });

  it('マニュアルのボタンで AI アシスタントのページをブラウザで開く', async () => {
    renderSetting();
    fireEvent.click(screen.getByRole('button', { name: 'manual' }));
    expect(Browser.OpenURL).toHaveBeenCalledWith(MANUAL_AI_URL);
    expect(MANUAL_AI_URL).toMatch(/^https:\/\/secondarykey\.github\.io\/binder\/pages\/.+\.html$/);
  });
});

describe('agentName', () => {
  const t = (k) => k;
  it('agentLabel は名前 → プログラムのファイル名 → 名前なし', () => {
    expect(agentLabel({ name: ' A ', program: 'x' }, t)).toBe('A');
    expect(agentLabel({ name: '', program: 'C:\\x\\claude.EXE' }, t)).toBe('claude');
    expect(agentLabel({ name: '', program: '/usr/bin/codex' }, t)).toBe('codex');
    expect(agentLabel({}, t)).toBe('setting.agentUntitled');
  });
  it('defaultAgentIndex は既定 → 先頭', () => {
    expect(defaultAgentIndex([])).toBe(-1);
    expect(defaultAgentIndex([{}, {}])).toBe(0);
    expect(defaultAgentIndex([{}, { default: true }])).toBe(1);
  });
});
