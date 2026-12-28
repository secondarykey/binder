import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, act, within } from '@testing-library/react';
import { Browser, Events } from '@wailsio/runtime';

vi.mock('../../bindings/binder/api/app', () => ({
  RunAgent: vi.fn(),
  StopAgent: vi.fn(() => Promise.resolve()),
  GetAgentDirs: vi.fn(() => Promise.resolve([])),
  SaveAgentDirs: vi.fn(() => Promise.resolve()),
  GetAgents: vi.fn(() => Promise.resolve([{ id: 'a', name: 'Claude', program: 'claude' }])),
  GetBinderAgentID: vi.fn(() => Promise.resolve('')),
  SaveBinderAgentID: vi.fn(() => Promise.resolve()),
  GetAgentConversation: vi.fn(() => Promise.resolve(null)),
  EndAgentConversation: vi.fn(() => Promise.resolve()),
  AttachAgentFiles: vi.fn((paths) => Promise.resolve(paths.map((p) => ({ path: `F:/files/${p.split('/').pop()}`, name: p.split('/').pop(), size: 10 })))),
  AttachAgentData: vi.fn((name) => Promise.resolve({ path: `F:/files/${name}`, name, size: 4 })),
  RemoveAgentFile: vi.fn(() => Promise.resolve()),
}));
vi.mock('../../bindings/main/window', () => ({
  SelectFolder: vi.fn(() => Promise.resolve('')),
  SelectFiles: vi.fn(() => Promise.resolve([])),
}));
// Markdown は、太字だけを <b> にする簡単な変換で代える（本物の変換は agentMarkdown.test.js）。
// コードブロック（```）は、本物と同じ形でコピーのボタンを置く
vi.mock('../agentMarkdown', () => ({
  loadMarked: vi.fn(() => Promise.resolve({})),
  createMarkdown: () => (text) => text.replace(/\*\*(.+?)\*\*/g, '<b>$1</b>').replace(/\[(.+?)\]\((.+?)\)/g, '<a href="$2">$1</a>')
    .replace(/```\n([\s\S]*?)```/g, '<div class="agentCode"><button type="button" class="agentCodeCopy" aria-label="code-copy"></button><pre><code>$1</code></pre></div>'),
  agentCodeText: (b) => b.closest('.agentCode').querySelector('code').textContent.replace(/\n$/, ''),
}));
vi.mock('../clipboard', () => ({
  copyClipboard: vi.fn(() => Promise.resolve()),
}));
vi.mock('../agentBridge', () => ({
  request: vi.fn(),
  AgentHandover: 'binder:agent:handover',
  AgentReload: 'binder:agent:reload',
  AgentEnd: 'binder:agent:end',
}));

import {
  RunAgent, StopAgent, GetAgentDirs, SaveAgentDirs, GetAgents, GetBinderAgentID, SaveBinderAgentID,
  GetAgentConversation, EndAgentConversation, AttachAgentFiles, AttachAgentData, RemoveAgentFile,
} from '../../bindings/binder/api/app';
import { SelectFolder, SelectFiles } from '../../bindings/main/window';
import { request } from '../agentBridge';
import { copyClipboard } from '../clipboard';
import AgentApp, {
  formatElapsed, dirLabel, agentMessage, conversationMessages, parseTime, formatTime, replyMeta, formatSize, pastedName,
} from '../app/AgentApp';

const send = (text) => {
  fireEvent.change(screen.getByLabelText('agent.prompt'), { target: { value: text } });
  fireEvent.click(screen.getByRole('button', { name: 'send' }));
};

describe('AgentApp', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    GetAgents.mockResolvedValue([{ id: 'a', name: 'Claude', program: 'claude' }]);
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
    expect(RunAgent).toHaveBeenLastCalledWith('どう分ける？', 'note', 'n1', 'sel', false, []);
    expect(Events.Emit).toHaveBeenCalledWith('binder:agent:reload');

    send('2 番で');
    await screen.findByText('2 番で直しました');
    expect(RunAgent).toHaveBeenLastCalledWith('2 番で', 'note', 'n1', 'sel', true, []);

    const roles = [...screen.getByTestId('agent-messages').querySelectorAll('[data-role]')].map((e) => e.dataset.role);
    expect(roles).toEqual(['user', 'agent', 'user', 'agent']);
  });

  it('返事と待っている間は、頭に選んでいる AI アシスタントの名前を出す', async () => {
    let resolve;
    RunAgent.mockImplementationOnce(() => new Promise((r) => { resolve = r; }));
    render(<AgentApp />);
    await waitFor(() => expect(GetAgents).toHaveBeenCalled());
    send('a');
    const list = screen.getByTestId('agent-messages');
    await waitFor(() => expect(list.querySelector('.agentNameText')).toHaveTextContent('Claude'));
    await act(async () => resolve({ output: 'ok', errorOutput: '', exitCode: 0, stopped: false }));
    await screen.findByText('ok');
    const names = [...list.querySelectorAll('.agentNameText')].map((e) => e.textContent);
    expect(names).toEqual(['Claude']);
    // 自分の言葉の下に送った時刻、返事の下に返ってきた時刻とかかった時間とコピー（名前は頭のまま、横には出さない）
    const times = [...list.querySelectorAll('.agentTime')].map((e) => e.textContent);
    expect(times).toHaveLength(2);
    expect(times[0]).toMatch(/^\d{1,2}:\d{2}$/);
    expect(times[1]).toMatch(/^\d{1,2}:\d{2} · \d+:\d{2}$/);
    const turn = list.querySelector('.agentTurn');
    expect(turn.querySelector('.agentName .agentTime')).toBeNull();
    expect(turn.lastElementChild).toHaveClass('agentReplyMeta');
    expect(turn.lastElementChild.querySelector('.agentTime')).toHaveTextContent(times[1]);
    expect(within(turn.lastElementChild).getByRole('button', { name: 'copy' })).toBeInTheDocument();
  });

  it('前の会話の記録の時刻を、自分の言葉と返事に出す', async () => {
    const sent = new Date(2026, 0, 2, 9, 5, 0);
    const back = new Date(2026, 0, 2, 9, 6, 5);
    GetAgentConversation.mockResolvedValueOnce({ agentId: 'a', messages: [
      { role: 'user', text: '前', time: sent.toISOString() },
      { role: 'agent', text: '前の返事', time: back.toISOString() },
    ] });
    render(<AgentApp />);
    await screen.findByText('前の返事');
    const times = [...screen.getByTestId('agent-messages').querySelectorAll('.agentTime')].map((e) => e.textContent);
    expect(times).toEqual([formatTime(sent.getTime()), `${formatTime(back.getTime())} · 1:05`]);
  });

  it('formatTime は今日なら時刻だけ、今年なら月日も、それより前なら年も付ける', () => {
    const now = new Date(2026, 11, 5, 18, 0).getTime();
    expect(formatTime(new Date(2026, 11, 5, 9, 3).getTime(), now)).toBe('9:03');
    expect(formatTime(new Date(2026, 11, 3, 14, 32).getTime(), now)).toBe('12/3 14:32');
    expect(formatTime(new Date(2025, 0, 9, 7, 0).getTime(), now)).toBe('2025/1/9 7:00');
  });

  it('replyMeta は時刻に、すぐ前の頼んだ文からかかった時間を添える', () => {
    const now = new Date(2026, 11, 5, 18, 0).getTime();
    const sent = new Date(2026, 11, 5, 14, 32, 0).getTime();
    const back = sent + 65 * 1000;
    expect(replyMeta({ role: 'agent', time: back }, { role: 'user', time: sent }, now)).toBe('14:33 · 1:05');
    // 頼んだ文の時刻が分からなければ時刻だけ。返事の時刻が無ければ何も出さない
    expect(replyMeta({ role: 'agent', time: back }, { role: 'user' }, now)).toBe('14:33');
    expect(replyMeta({ role: 'agent', time: back }, undefined, now)).toBe('14:33');
    expect(replyMeta({ role: 'agent' }, { role: 'user', time: sent }, now)).toBe('');
  });

  it('parseTime は Go のゼロ値や読めない値を null にする', () => {
    expect(parseTime('0001-01-01T00:00:00Z')).toBeNull();
    expect(parseTime('')).toBeNull();
    expect(parseTime('x')).toBeNull();
    expect(parseTime('2026-12-05T05:32:00Z')).toBe(Date.UTC(2026, 11, 5, 5, 32));
  });

  it('スプリットバーを上へ引くと入力欄が大きくなり、ダブルクリックで中身に合わせる高さへ戻る', async () => {
    render(<AgentApp />);
    const bar = screen.getByTestId('agent-splitter');
    const box = screen.getByTestId('agent-input');
    const pointer = (type, clientY) => fireEvent(bar, new PointerEvent(type, { bubbles: true, clientY }));
    expect(box.style.height).toBe('');

    // jsdom の offsetHeight は 0 なので、引いた分（200px）がそのまま高さになる
    pointer('pointerdown', 500);
    pointer('pointermove', 300);
    pointer('pointerup', 300);
    expect(box.style.height).toBe('200px');
    expect(box).toHaveClass('fixed');

    // 下限より小さくはならない。離したあとは動かしても変わらない
    pointer('pointerdown', 300);
    pointer('pointermove', 2000);
    pointer('pointerup', 2000);
    expect(box.style.height).toBe('72px');
    pointer('pointermove', 0);
    expect(box.style.height).toBe('72px');

    fireEvent.doubleClick(bar);
    expect(box.style.height).toBe('');
    expect(box).not.toHaveClass('fixed');
  });

  it('まだやり取りが無いときだけ最初の言葉を出す', async () => {
    RunAgent.mockResolvedValue({ output: 'ok', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);
    expect(screen.getByTestId('agent-welcome')).toHaveTextContent('agent.welcome');
    send('a');
    await screen.findByText('ok');
    expect(screen.queryByTestId('agent-welcome')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'new' }));
    expect(screen.getByTestId('agent-welcome')).toBeInTheDocument();
  });

  it('新しい会話にすると書ける形に戻してもらい、やり取りを消して、次は新しい会話になる', async () => {
    RunAgent.mockResolvedValue({ output: 'ok', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);
    send('a');
    await screen.findByText('ok');

    fireEvent.click(screen.getByRole('button', { name: 'new' }));
    expect(Events.Emit).toHaveBeenCalledWith('binder:agent:end');
    expect(screen.queryByText('ok')).toBeNull();

    send('b');
    await screen.findByText('ok');
    expect(RunAgent).toHaveBeenLastCalledWith('b', 'note', 'n1', 'sel', false, []);
    // 記録も消す
    expect(EndAgentConversation).toHaveBeenCalledTimes(1);
  });

  it('閉じるボタンのバルーンで、閉じても会話が残ることを言い、閉じても記録は消さない', async () => {
    const { Window } = await import('@wailsio/runtime');
    Window.Close = vi.fn();
    render(<AgentApp />);
    const close = screen.getByRole('button', { name: 'close' });
    fireEvent.mouseOver(close);
    expect(await screen.findByRole('tooltip')).toHaveTextContent('agent.close');
    fireEvent.click(close);
    expect(Window.Close).toHaveBeenCalled();
    expect(EndAgentConversation).not.toHaveBeenCalled();
  });

  it('前の会話の記録があれば、開いたときに並べて、続きから頼む', async () => {
    GetAgentConversation.mockResolvedValueOnce({
      agentId: 'a',
      messages: [
        { role: 'user', text: '前に頼んだこと' },
        { role: 'agent', text: '前の返事' },
        { role: 'user', text: '失敗したこと' },
        { role: 'agent', text: '', errorOutput: 'boom', exitCode: 2 },
      ],
    });
    RunAgent.mockResolvedValue({ output: '続きの返事', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);

    await screen.findByText('前の返事');
    expect(screen.getByText('前に頼んだこと')).toBeInTheDocument();
    expect(screen.getByText('agent.failed')).toBeInTheDocument();
    expect(screen.getByText('boom')).toBeInTheDocument();
    expect(screen.queryByTestId('agent-welcome')).toBeNull();
    // 会話の途中なので、使うものは替えられない・終えられる
    expect(screen.getByRole('button', { name: 'new' })).toBeEnabled();

    send('続けて');
    await screen.findByText('続きの返事');
    expect(RunAgent).toHaveBeenLastCalledWith('続けて', 'note', 'n1', 'sel', true, []);
    const roles = [...screen.getByTestId('agent-messages').querySelectorAll('[data-role]')].map((e) => e.dataset.role);
    expect(roles).toEqual(['user', 'agent', 'user', 'agent', 'user', 'agent']);
  });

  it('前の会話の記録を読む前に送っても、読み終えてから続きとして頼む', async () => {
    let resolve;
    GetAgentConversation.mockImplementationOnce(() => new Promise((r) => { resolve = r; }));
    RunAgent.mockResolvedValue({ output: '新しい返事', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);

    send('すぐ送る');
    await act(async () => resolve({ agentId: 'a', messages: [{ role: 'user', text: '前' }, { role: 'agent', text: '前の返事' }] }));
    await screen.findByText('新しい返事');
    expect(RunAgent).toHaveBeenLastCalledWith('すぐ送る', 'note', 'n1', 'sel', true, []);
    const texts = [...screen.getByTestId('agent-messages').querySelectorAll('[data-role]')].map((e) => e.textContent);
    expect(texts).toEqual(['前', '前の返事', 'すぐ送る', '新しい返事']);
  });

  it('前の会話の記録が読めなければ、新しい会話から', async () => {
    GetAgentConversation.mockRejectedValueOnce(new Error('x'));
    RunAgent.mockResolvedValue({ output: 'ok', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);
    send('a');
    await screen.findByText('ok');
    expect(RunAgent).toHaveBeenLastCalledWith('a', 'note', 'n1', 'sel', false, []);
  });

  it('agentMessage は止めた・失敗したときだけ標準エラーを足す', () => {
    const t = (k, o) => (o ? `${k}:${o.code}` : k);
    expect(agentMessage({ output: 'a', errorOutput: 'e', exitCode: 0 }, t)).toEqual({ role: 'agent', text: 'a', status: undefined });
    expect(agentMessage({ output: 'a', errorOutput: 'e', exitCode: 3 }, t)).toEqual({ role: 'agent', text: 'a\n\ne', status: 'agent.failed:3' });
    expect(agentMessage({ text: '', errorOutput: 'k', stopped: true }, t)).toEqual({ role: 'agent', text: 'k', status: 'agent.stopped' });
    expect(conversationMessages(null, t)).toEqual([]);
    expect(conversationMessages({ messages: [{ role: 'user', text: 'u' }] }, t)).toEqual([{ role: 'user', text: 'u' }]);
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
    expect(screen.getByRole('button', { name: 'new' })).toBeDisabled();
    fireEvent.click(stop);
    expect(StopAgent).toHaveBeenCalled();

    await act(async () => finish({ output: '', errorOutput: 'killed', exitCode: 1, stopped: true }));
    await screen.findByText('agent.stopped');
    expect(screen.getByText('killed')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('button', { name: 'send' })).toBeInTheDocument());
  });

  it('Enter で送り、Shift+Enter と IME の変換中の Enter では送らない', async () => {
    RunAgent.mockResolvedValue({ output: 'ok', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);
    const input = screen.getByLabelText('agent.prompt');
    fireEvent.change(input, { target: { value: 'a' } });

    fireEvent.keyDown(input, { key: 'Enter', shiftKey: true });
    fireEvent.compositionStart(input);
    fireEvent.keyDown(input, { key: 'Enter' });
    fireEvent.compositionEnd(input);
    fireEvent.keyDown(input, { key: 'Enter', keyCode: 229 });
    expect(request).not.toHaveBeenCalled();

    fireEvent.keyDown(input, { key: 'Enter' });
    await screen.findByText('ok');
    expect(RunAgent).toHaveBeenCalledTimes(1);
  });

  it('返事は Markdown として描き、リンクはウィンドウの中で開かずに http(s) だけをブラウザで開く', async () => {
    RunAgent.mockResolvedValue({ output: '**太字** と [サイト](https://example.com) と [js](javascript:alert(1))', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);
    send('a');
    const bold = await screen.findByText('太字');
    expect(bold.tagName).toBe('B');
    // 頼んだ文は Markdown にしない
    expect(screen.getByText('a').tagName).not.toBe('B');

    const ev1 = fireEvent.click(screen.getByText('サイト'));
    expect(ev1).toBe(false); // preventDefault された
    expect(Browser.OpenURL).toHaveBeenCalledWith('https://example.com');
    Browser.OpenURL.mockClear();
    fireEvent.click(screen.getByText('js'));
    expect(Browser.OpenURL).not.toHaveBeenCalled();
  });

  it('dirLabel はフォルダの名前だけにする', () => {
    expect(dirLabel('D:\\Go\\Projects\\myapp')).toBe('myapp');
    expect(dirLabel('D:/Go/Projects/myapp/')).toBe('myapp');
    expect(dirLabel('/home/u/docs')).toBe('docs');
    expect(dirLabel('D:\\')).toBe('D:');
  });

  it('読ませるフォルダを入力欄の上に名前で出し（フルパスはバルーン）、足す・外すと保存する', async () => {
    GetAgentDirs.mockResolvedValueOnce([{ path: 'D:\\Go\\src', description: '' }]);
    render(<AgentApp />);
    // 開いたときから出ている（ボタンを押さなくてよい）
    const chip = await screen.findByLabelText('D:\\Go\\src');
    expect(chip).toHaveTextContent('src');
    expect(screen.queryByText('D:\\Go\\src')).toBeNull();

    SelectFolder.mockResolvedValueOnce('E:/docs');
    GetAgentDirs.mockResolvedValueOnce([{ path: 'D:\\Go\\src', description: '' }, { path: 'E:/docs', description: '' }]);
    fireEvent.click(screen.getByRole('button', { name: 'add' }));
    await screen.findByLabelText('E:/docs');
    expect(SaveAgentDirs).toHaveBeenLastCalledWith([{ path: 'D:\\Go\\src', description: '' }, { path: 'E:/docs', description: '' }]);

    GetAgentDirs.mockResolvedValueOnce([{ path: 'E:/docs', description: '' }]);
    fireEvent.click(screen.getByLabelText('D:\\Go\\src').querySelector('.MuiChip-deleteIcon'));
    await waitFor(() => expect(screen.queryByLabelText('D:\\Go\\src')).toBeNull());
    expect(SaveAgentDirs).toHaveBeenLastCalledWith([{ path: 'E:/docs', description: '' }]);

    // ダイアログを取り消したら保存しない
    SaveAgentDirs.mockClear();
    SelectFolder.mockResolvedValueOnce('');
    fireEvent.click(screen.getByRole('button', { name: 'add' }));
    await waitFor(() => expect(SelectFolder).toHaveBeenCalledTimes(2));
    expect(SaveAgentDirs).not.toHaveBeenCalled();
  });

  it('札をクリックすると説明を書け、保存すると札の絵が変わる。取り消し・変えていないときは保存しない', async () => {
    GetAgentDirs.mockResolvedValueOnce([{ path: 'D:\\Go\\src', description: '' }, { path: 'E:/docs', description: '資料' }]);
    render(<AgentApp />);
    const chip = await screen.findByLabelText('D:\\Go\\src');
    expect(chip).not.toHaveAttribute('data-described');
    expect(screen.getByLabelText('E:/docs')).toHaveAttribute('data-described', 'true');

    // 取り消すと保存しない
    fireEvent.click(chip);
    const edit = await screen.findByTestId('agent-dir-edit');
    fireEvent.change(edit.querySelector('textarea'), { target: { value: '捨てる' } });
    fireEvent.click(screen.getByRole('button', { name: 'common.cancel' }));
    await waitFor(() => expect(screen.queryByTestId('agent-dir-edit')).toBeNull());
    expect(SaveAgentDirs).not.toHaveBeenCalled();

    // 書いて保存する
    fireEvent.click(chip);
    const edit2 = await screen.findByTestId('agent-dir-edit');
    expect(edit2.querySelector('textarea').value).toBe('');
    GetAgentDirs.mockResolvedValueOnce([{ path: 'D:\\Go\\src', description: 'アプリのソース' }, { path: 'E:/docs', description: '資料' }]);
    fireEvent.change(edit2.querySelector('textarea'), { target: { value: 'アプリのソース' } });
    fireEvent.click(screen.getByRole('button', { name: 'common.save' }));
    await waitFor(() => expect(screen.getByLabelText('D:\\Go\\src')).toHaveAttribute('data-described', 'true'));
    expect(SaveAgentDirs).toHaveBeenLastCalledWith([{ path: 'D:\\Go\\src', description: 'アプリのソース' }, { path: 'E:/docs', description: '資料' }]);

    // 前の説明が入っていて、変えずに Ctrl+Enter なら保存しない
    SaveAgentDirs.mockClear();
    fireEvent.click(screen.getByLabelText('E:/docs'));
    const edit3 = await screen.findByTestId('agent-dir-edit');
    expect(edit3.querySelector('textarea').value).toBe('資料');
    fireEvent.keyDown(edit3.querySelector('textarea'), { key: 'Enter', ctrlKey: true });
    await waitFor(() => expect(screen.queryByTestId('agent-dir-edit')).toBeNull());
    expect(SaveAgentDirs).not.toHaveBeenCalled();
  });

  it('起動のエラーをやり取りに出す', async () => {
    RunAgent.mockRejectedValue(new Error('not set'));
    render(<AgentApp />);
    send('a');
    await waitFor(() => expect(screen.getAllByText(/not set|unexpected/).length).toBeGreaterThan(0));
  });

  // アプリ設定に 1 つ以上あれば、このバインダーで使うものをタイトルに出して選べる
  const twoAgents = [{ id: 'a', name: 'Claude', program: 'claude' }, { id: 'b', name: 'Other', program: 'o', default: true }];

  it('AI アシスタントを選べ、選ぶと保存して知らせる', async () => {
    GetAgents.mockResolvedValue(twoAgents);
    render(<AgentApp />);
    const select = await screen.findByRole('combobox', { name: 'agent.select' });
    await waitFor(() => expect(select).toHaveTextContent('agent.selectDefault'));
    expect(Events.On).toHaveBeenCalledWith('binder:agent:changed', expect.any(Function));

    fireEvent.mouseDown(select);
    const options = within(screen.getByRole('listbox')).getAllByRole('option');
    expect(options.map((o) => o.textContent)).toEqual(['agent.selectDefault', 'Claude', 'Other']);
    fireEvent.click(options[1]);
    await waitFor(() => expect(SaveBinderAgentID).toHaveBeenCalledWith('a'));
    await waitFor(() => expect(Events.Emit).toHaveBeenCalledWith('binder:agent:changed'));
    expect(select).toHaveTextContent('Claude');
  });

  it('選んでいるものを出し、一覧から消えたものは既定として出す', async () => {
    GetAgents.mockResolvedValue(twoAgents);
    GetBinderAgentID.mockResolvedValueOnce('b');
    const { unmount } = render(<AgentApp />);
    expect(await screen.findByRole('combobox', { name: 'agent.select' })).toHaveTextContent('Other');
    unmount();

    GetBinderAgentID.mockResolvedValueOnce('gone');
    render(<AgentApp />);
    const select = await screen.findByRole('combobox', { name: 'agent.select' });
    await waitFor(() => expect(select).toHaveTextContent('agent.selectDefault'));
  });

  it('保存に失敗したら元に戻し、やり取りに出す', async () => {
    GetAgents.mockResolvedValue(twoAgents);
    SaveBinderAgentID.mockRejectedValueOnce(new Error('save failed'));
    render(<AgentApp />);
    const select = await screen.findByRole('combobox', { name: 'agent.select' });
    await waitFor(() => expect(select).toHaveTextContent('agent.selectDefault'));
    fireEvent.mouseDown(select);
    fireEvent.click(within(screen.getByRole('listbox')).getAllByRole('option')[2]);
    await waitFor(() => expect(screen.getAllByText(/save failed|unexpected/).length).toBeGreaterThan(0));
    expect(select).toHaveTextContent('agent.selectDefault');
    expect(Events.Emit).not.toHaveBeenCalledWith('binder:agent:changed');
  });

  it('会話が始まったら替えられず、新しい会話にすると替えられる', async () => {
    GetAgents.mockResolvedValue(twoAgents);
    let resolve;
    RunAgent.mockReturnValueOnce(new Promise((r) => { resolve = r; }));
    render(<AgentApp />);
    const select = await screen.findByRole('combobox', { name: 'agent.select' });
    expect(select).not.toHaveAttribute('aria-disabled');
    send('a');
    await waitFor(() => expect(select).toHaveAttribute('aria-disabled', 'true'));
    // 返事が来たあとも、会話の途中は替えられない
    await act(async () => resolve({ output: 'ok', errorOutput: '', exitCode: 0, stopped: false }));
    await screen.findByText('ok');
    expect(select).toHaveAttribute('aria-disabled', 'true');
    expect(select).toHaveTextContent('agent.selectDefault');

    fireEvent.click(screen.getByRole('button', { name: 'new' }));
    await waitFor(() => expect(select).not.toHaveAttribute('aria-disabled'));
  });

  it('AI アシスタントが 1 つでも使うものを出す', async () => {
    render(<AgentApp />);
    const select = await screen.findByRole('combobox', { name: 'agent.select' });
    await waitFor(() => expect(select).toHaveTextContent('agent.selectDefault'));
  });

  it('AI アシスタントが無ければ選ぶ欄を出さない', async () => {
    GetAgents.mockResolvedValue([]);
    render(<AgentApp />);
    await waitFor(() => expect(GetBinderAgentID).toHaveBeenCalled());
    expect(screen.queryByRole('combobox', { name: 'agent.select' })).toBeNull();
  });
  // ファイルを渡す（_docs/ai-editing.md の「ファイルを渡す」）

  const dropFiles = async (paths) => {
    const call = Events.On.mock.calls.find((c) => c[0] === 'binder:agent:files');
    expect(call).toBeTruthy();
    await act(async () => call[1]({ data: paths }));
  };

  it('選んだファイルを添付し、送ると RunAgent に渡して自分の言葉の下に札を出す。送ったら添付の段は消える', async () => {
    SelectFiles.mockResolvedValueOnce(['C:/docs/spec.md', 'C:/docs/fig.png']);
    RunAgent.mockResolvedValueOnce({ output: '読みました', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);

    fireEvent.click(screen.getByRole('button', { name: 'attach' }));
    await waitFor(() => expect(AttachAgentFiles).toHaveBeenCalledWith(['C:/docs/spec.md', 'C:/docs/fig.png']));
    const pending = await screen.findByTestId('agent-files');
    expect(within(pending).getByLabelText('spec.md')).toBeInTheDocument();
    expect(within(pending).getByLabelText('fig.png')).toBeInTheDocument();

    send('読んで');
    await screen.findByText('読みました');
    expect(RunAgent).toHaveBeenLastCalledWith('読んで', 'note', 'n1', 'sel', false, ['F:/files/spec.md', 'F:/files/fig.png']);
    expect(screen.queryByTestId('agent-files')).toBeNull();
    const user = screen.getByTestId('agent-messages').querySelector('.agentUserTurn');
    expect(within(user).getByLabelText('spec.md')).toBeInTheDocument();
  });

  it('落としたファイルを添付し、× で外すと消してもらう', async () => {
    render(<AgentApp />);
    await dropFiles(['C:/docs/a.txt']);
    const pending = await screen.findByTestId('agent-files');
    const chip = within(pending).getByLabelText('a.txt');
    fireEvent.click(chip.querySelector('.MuiChip-deleteIcon'));
    expect(RemoveAgentFile).toHaveBeenCalledWith('F:/files/a.txt');
    await waitFor(() => expect(screen.queryByTestId('agent-files')).toBeNull());
  });

  it('添付のエラー（フォルダを落としたなど）は添付の段に出す', async () => {
    AttachAgentFiles.mockRejectedValueOnce(new Error('folder'));
    render(<AgentApp />);
    await dropFiles(['C:/docs']);
    expect(await within(screen.getByTestId('agent-files')).findByText('folder')).toBeInTheDocument();
  });

  it('切り替えられなくて CLI に渡らなかった添付は、次に送る分へ戻す', async () => {
    request.mockResolvedValueOnce({ ok: false });
    render(<AgentApp />);
    await dropFiles(['C:/docs/a.txt']);
    await screen.findByTestId('agent-files');
    send('a');
    await screen.findByText('agent.handoverFailed');
    expect(RunAgent).not.toHaveBeenCalled();
    expect(within(screen.getByTestId('agent-files')).getByLabelText('a.txt')).toBeInTheDocument();
  });

  it('入力欄に貼り付けた画像を書いてもらう。文字も一緒なら、いつもの貼り付けにする', async () => {
    render(<AgentApp />);
    const input = screen.getByLabelText('agent.prompt');
    const img = new File([new Uint8Array([1, 2, 3])], 'image.png', { type: 'image/png' });
    fireEvent.paste(input, { clipboardData: { files: [img], getData: () => 'text' } });
    expect(AttachAgentData).not.toHaveBeenCalled();

    fireEvent.paste(input, { clipboardData: { files: [img], getData: () => '' } });
    await waitFor(() => expect(AttachAgentData).toHaveBeenCalledWith(expect.stringMatching(/^pasted-\d{8}-\d{6}\.png$/), 'AQID'));
    expect(await screen.findByTestId('agent-files')).toBeInTheDocument();
  });

  it('記録の添付は、自分の言葉の下に名前で並べる', () => {
    const list = conversationMessages({ messages: [{ role: 'user', text: 'a', files: ['F:\\files\\spec.md'] }] }, (k) => k);
    expect(list[0].files).toEqual([{ path: 'F:\\files\\spec.md', name: 'spec.md' }]);
  });

  it('formatSize・pastedName', () => {
    expect(formatSize(10)).toBe('10 B');
    expect(formatSize(2048)).toBe('2 KB');
    expect(formatSize(3 * 1024 * 1024)).toBe('3.0 MB');
    const now = new Date(2026, 11, 14, 9, 5, 7);
    expect(pastedName({ name: 'image.png', type: 'image/jpeg' }, now)).toBe('pasted-20261214-090507.jpg');
    expect(pastedName({ name: 'memo.txt', type: 'text/plain' }, now)).toBe('memo.txt');
  });

  // コピー

  it('発言のコピーは元の文（返事は Markdown のまま）を写す', async () => {
    RunAgent.mockResolvedValueOnce({ output: '**太字**です', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);
    send('頼む');
    await screen.findByText('太字');
    const [userCopy, agentCopy] = screen.getAllByRole('button', { name: 'copy' });
    fireEvent.click(agentCopy);
    expect(copyClipboard).toHaveBeenLastCalledWith('**太字**です');
    fireEvent.click(userCopy);
    expect(copyClipboard).toHaveBeenLastCalledWith('頼む');
  });

  it('コードブロックのコピーは中身だけを写す', async () => {
    RunAgent.mockResolvedValueOnce({ output: '例です\n```\n# 見出し\n本文\n```\nどうぞ', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);
    send('書いて');
    const btn = await screen.findByRole('button', { name: 'code-copy' });
    fireEvent.click(btn);
    expect(copyClipboard).toHaveBeenLastCalledWith('# 見出し\n本文');
    await waitFor(() => expect(btn).toHaveClass('copied'));
  });

  it('新しい会話を押したら、続けて打てるよう入力欄へフォーカスを移す', async () => {
    RunAgent.mockResolvedValueOnce({ output: 'ok', errorOutput: '', exitCode: 0, stopped: false });
    render(<AgentApp />);
    send('a');
    await screen.findByText('ok');
    const btn = screen.getByRole('button', { name: 'new' });
    btn.focus();
    fireEvent.click(btn);
    expect(screen.getByLabelText('agent.prompt')).toHaveFocus();
  });

  it('フォルダの説明を閉じたら（保存・取り消し・外をクリック）、札ではなく入力欄へフォーカスを戻す', async () => {
    GetAgentDirs.mockResolvedValueOnce([{ path: 'E:/docs', description: '資料' }]);
    render(<AgentApp />);
    const chip = await screen.findByLabelText('E:/docs');
    const closers = [
      () => fireEvent.click(screen.getByRole('button', { name: 'common.save' })),
      () => fireEvent.click(screen.getByRole('button', { name: 'common.cancel' })),
      () => fireEvent.click(document.querySelector('.MuiBackdrop-root')),
    ];
    for (const close of closers) {
      chip.focus();
      fireEvent.click(chip);
      const edit = await screen.findByTestId('agent-dir-edit');
      expect(edit.querySelector('textarea')).toHaveFocus();
      close();
      // 閉じるアニメーションの間も、残っている幕がクリックを受けない
      expect(document.querySelector('.MuiPopover-root')).toHaveStyle({ pointerEvents: 'none' });
      await waitFor(() => expect(document.querySelector('.MuiPopover-root')).toBeNull());
      expect(screen.getByLabelText('agent.prompt')).toHaveFocus();
    }
  });

  it('ウィンドウに戻ったとき、ボタンや札にあったフォーカスも入力欄へ移す。説明を書いている途中は動かさない', async () => {
    GetAgentDirs.mockResolvedValueOnce([{ path: 'E:/docs', description: '' }]);
    render(<AgentApp />);
    const chip = await screen.findByLabelText('E:/docs');
    const windowFocus = () => act(async () => {
      Events.On.mock.calls.filter(([name]) => name === 'binder:agent:focus').at(-1)[1]();
      await new Promise((resolve) => { requestAnimationFrame(resolve); });
    });

    for (const el of [chip, screen.getByRole('button', { name: 'attach' })]) {
      el.focus();
      expect(el).toHaveFocus();
      await windowFocus();
      expect(screen.getByLabelText('agent.prompt')).toHaveFocus();
    }

    fireEvent.click(chip);
    const edit = await screen.findByTestId('agent-dir-edit');
    await windowFocus();
    expect(edit.querySelector('textarea')).toHaveFocus();
    // 説明の欄のボタンにあるときも、ポップオーバーの外へは出さない
    const save = screen.getByRole('button', { name: 'common.save' });
    save.focus();
    await windowFocus();
    expect(save).toHaveFocus();
  });
});
