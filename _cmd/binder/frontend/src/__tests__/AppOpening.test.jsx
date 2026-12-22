import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, act, fireEvent, waitFor } from '@testing-library/react';
import { HashRouter, useLocation } from 'react-router';
import Event, { EventContext } from '../Event';
import { LoadBinder, LoadBinderReadOnly, CheckCompat, GetHistories } from '../../bindings/binder/api/app';

// 描かれた履歴一覧の openingDir を、描かれた順に残す
const painted = vi.hoisted(() => []);

// ホームでは本物の履歴一覧を出す
vi.mock('../app/Content', async () => {
  const { default: BinderHistory } = await import('../components/BinderHistory');
  return {
    default: (props) => {
      const { pathname } = useLocation();
      if (pathname !== '/') return <div data-testid="editor" data-path={pathname} />;
      painted.push(props.openingDir);
      return <BinderHistory openingDir={props.openingDir} />;
    },
  };
});
vi.mock('../app/Menu', () => ({ default: () => <div>Menu</div> }));
vi.mock('../dialogs/CommitModal', () => ({ default: () => null }));
vi.mock('../dialogs/PublishModal', () => ({ default: () => null }));
vi.mock('../dialogs/SettingModal', () => ({ default: () => null }));
vi.mock('../dialogs/BinderModal', () => ({ default: () => null }));
vi.mock('../app/BranchHistoryModal', () => ({ default: () => null }));
vi.mock('../dialogs/components/ConvertDialog', () => ({
  default: () => null,
  NeedUpdateDialog: () => null,
  TooOldDialog: () => null,
  BinderTooOldDialog: () => null,
}));
vi.mock('../components/editor/engines/Marked', () => ({
  default: { reset: vi.fn(), ensureInit: vi.fn(() => Promise.resolve()) },
}));
vi.mock('../components/editor/engines/Mermaid', () => ({
  default: { reset: vi.fn(), ensureInit: vi.fn(() => Promise.resolve()) },
}));
vi.mock('../engineInit', () => ({
  mermaidUrlChanged: vi.fn(() => Promise.resolve(false)),
}));
vi.mock('../../bindings/binder/api/app', () => ({
  GetPath: vi.fn(() => Promise.resolve({})),
  GetHistories: vi.fn(),
  GetConfig: vi.fn(() => Promise.resolve({ name: 'メモ' })),
  GetVersionInfo: vi.fn(() => Promise.resolve({ version: '1.2.3' })),
  CloseBinder: vi.fn(() => Promise.resolve()),
  LoadBinder: vi.fn(),
  LoadBinderReadOnly: vi.fn(() => Promise.resolve('/b')),
  CheckCompat: vi.fn(() => Promise.resolve({ status: 0 })),
  Convert: vi.fn(() => Promise.resolve()),
  SaveLastData: vi.fn(() => Promise.resolve()),
  GetAutoSave: vi.fn(() => Promise.resolve({ enabled: false })),
  AutoSave: vi.fn(() => Promise.resolve(0)),
  GetModifiedIds: vi.fn(() => Promise.resolve([])),
  TakeDoctorReport: vi.fn(() => Promise.resolve(null)),
  ExistData: vi.fn(() => Promise.resolve(true)),
}));
vi.mock('../../bindings/main/window', () => ({
  SavePosition: vi.fn(() => Promise.resolve()),
  Terminate: vi.fn(() => Promise.resolve()),
  OpenSyslogWindow: vi.fn(),
  OpenOverallHistoryWindow: vi.fn(),
  CloseAgentWindow: vi.fn(() => Promise.resolve()),
}));

import App from '../app/App';

const renderApp = async (dirs) => {
  GetHistories.mockResolvedValue(dirs);
  render(
    <EventContext.Provider value={new Event()}>
      <HashRouter>
        <App />
      </HashRouter>
    </EventContext.Provider>
  );
  await screen.findByText(dirs[0]);
};
const row = (dir) => screen.getByText(dir).closest('.MuiListItemButton-root');
const deferred = () => {
  const d = {};
  d.promise = new Promise((resolve, reject) => { d.resolve = resolve; d.reject = reject; });
  return d;
};

// App は見ていたページをバインダーごとに覚えるので、テストごとに別のバインダーにする
describe('履歴一覧からバインダーを開く', () => {
  beforeEach(() => {
    window.location.hash = '#/';
    painted.length = 0;
    LoadBinder.mockReset();
    LoadBinderReadOnly.mockClear();
    CheckCompat.mockClear();
  });

  it('押した行にすぐ印を出し、続けて押しても 1 回しか開かない', async () => {
    const load = deferred();
    LoadBinder.mockReturnValue(load.promise);
    await renderApp(['/work/open-a', '/work/open-b']);

    fireEvent.click(row('/work/open-a'));
    expect(row('/work/open-a').getAttribute('aria-busy')).toBe('true');
    expect(row('/work/open-b').getAttribute('aria-busy')).toBe('false');

    fireEvent.click(row('/work/open-a'));
    fireEvent.click(row('/work/open-b'));
    await waitFor(() => expect(LoadBinder).toHaveBeenCalled());
    fireEvent.click(row('/work/open-a'));

    // act で囲まない（囲むと、途中の描画がまとめられて見えなくなる）
    const from = painted.length;
    load.resolve('/work/open-a');
    await waitFor(() => expect(screen.getByTestId('editor').dataset.path).toBe('/editor/note/index'));
    expect(CheckCompat).toHaveBeenCalledTimes(1);
    expect(LoadBinder).toHaveBeenCalledTimes(1);
    // エディタに変わる前に、印だけが消えた一覧を描かない
    expect(painted.slice(from).filter((d) => d !== '/work/open-a')).toEqual([]);
  });

  it('開けなければ印を消し、押し直せる', async () => {
    LoadBinder.mockRejectedValueOnce(new Error('failed')).mockResolvedValueOnce('/work/open-c');
    await renderApp(['/work/open-c']);

    fireEvent.click(row('/work/open-c'));
    await waitFor(() => expect(row('/work/open-c').getAttribute('aria-busy')).toBe('false'));

    fireEvent.click(row('/work/open-c'));
    await waitFor(() => expect(screen.getByTestId('editor')).toBeTruthy());
    expect(LoadBinder).toHaveBeenCalledTimes(2);
  });

  it('ダイアログで止まったときも、押し直せる', async () => {
    CheckCompat.mockResolvedValueOnce({ status: 1 });
    LoadBinder.mockResolvedValue('/work/open-d');
    await renderApp(['/work/open-d']);

    fireEvent.click(row('/work/open-d'));
    await waitFor(() => expect(row('/work/open-d').getAttribute('aria-busy')).toBe('false'));
    expect(LoadBinder).not.toHaveBeenCalled();

    fireEvent.click(row('/work/open-d'));
    await waitFor(() => expect(LoadBinder).toHaveBeenCalledTimes(1));
  });

  it('ホームに戻ったあと、また開ける', async () => {
    LoadBinder.mockResolvedValue('/work/open-e');
    await renderApp(['/work/open-e']);
    fireEvent.click(row('/work/open-e'));
    await waitFor(() => expect(screen.getByTestId('editor')).toBeTruthy());

    await act(async () => { screen.getByLabelText('home').click(); });
    await screen.findByText('/work/open-e');
    expect(row('/work/open-e').getAttribute('aria-busy')).toBe('false');
    fireEvent.click(row('/work/open-e'));
    await waitFor(() => expect(LoadBinder).toHaveBeenCalledTimes(2));
  });
});
