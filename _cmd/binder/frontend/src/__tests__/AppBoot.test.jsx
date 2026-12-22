import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, act, waitFor } from '@testing-library/react';
import { HashRouter, useLocation } from 'react-router';
import Event, { EventContext } from '../Event';
import { GetPath, LoadBinder } from '../../bindings/binder/api/app';

// 描かれた画面（左メニュー・本文）の URL を、描かれた順に残す
const painted = vi.hoisted(() => []);

vi.mock('../app/Content', () => ({
  default: () => {
    const { pathname } = useLocation();
    painted.push('content:' + pathname);
    return <div data-testid="content" data-path={pathname} />;
  },
}));
vi.mock('../app/Menu', () => ({
  default: () => {
    const { pathname } = useLocation();
    painted.push('menu:' + pathname);
    return <div data-testid="menu" />;
  },
}));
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
  GetPath: vi.fn(),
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
  CloseAgentWindow: vi.fn(() => Promise.resolve()),
}));

import App from '../app/App';

// App は見ていたページをバインダーごとに覚えるので、テストごとに別のバインダーにする
const autoOpen = (dir) => ({
  runWithOpen: true, openWithItem: true, histories: [dir], lastDataType: 'note', lastNoteId: 'n1',
});

// react-router の画面の切り替え（startTransition）を配布版と同じにするため HashRouter を使う
const renderApp = () => render(
  <EventContext.Provider value={new Event()}>
    <HashRouter>
      <App />
    </HashRouter>
  </EventContext.Provider>
);

describe('App の起動', () => {
  beforeEach(() => {
    window.location.hash = '#/';
    painted.length = 0;
  });

  it('自動オープンでは、ホームの画面を一度も描かずにエディタを出す', async () => {
    GetPath.mockResolvedValue(autoOpen('C:\\work\\boot-a'));
    let opened;
    LoadBinder.mockReturnValue(new Promise((r) => { opened = r; }));
    renderApp();

    // 開いている間はバインダーの名前だけ
    expect(await screen.findByText('boot-a')).toBeTruthy();
    expect(screen.queryByTestId('menu')).toBeNull();
    expect(screen.queryByTestId('content')).toBeNull();
    expect(screen.queryByText('Binder 1.2.3')).toBeNull();

    // act で囲まない（囲むと、先に描かれるはずの履歴一覧がまとめられて見えなくなる）
    opened('/work/boot-a');
    await waitFor(() => expect(screen.getByTestId('content').dataset.path).toBe('/editor/note/n1'));
    expect(screen.getByTestId('menu')).toBeTruthy();
    expect(screen.queryByText('boot-a')).toBeNull();
    expect(painted.filter((p) => p.endsWith(':/'))).toEqual([]);
  });

  it('開けなければ、ホームの画面に戻る', async () => {
    GetPath.mockResolvedValue(autoOpen('/work/boot-b'));
    LoadBinder.mockRejectedValue(new Error('failed'));
    renderApp();

    await waitFor(() => expect(screen.getByTestId('content').dataset.path).toBe('/'));
    expect(screen.getByTestId('menu')).toBeTruthy();
    expect(screen.queryByText('boot-b')).toBeNull();
  });

  it('自動オープンしない設定なら、ホームの画面を出す', async () => {
    GetPath.mockResolvedValue({ runWithOpen: false, histories: ['/work/boot-c'] });
    renderApp();

    await waitFor(() => expect(screen.getByTestId('content').dataset.path).toBe('/'));
    expect(screen.getByTestId('menu')).toBeTruthy();
    expect(await screen.findByText('Binder 1.2.3')).toBeTruthy();
  });

  it('自動オープンのあとホームに戻ると、履歴一覧が出る', async () => {
    GetPath.mockResolvedValue(autoOpen('/work/boot-d'));
    LoadBinder.mockResolvedValue('/work/boot-d');
    renderApp();
    await waitFor(() => expect(screen.getByTestId('content').dataset.path).toBe('/editor/note/n1'));

    await act(async () => { screen.getByLabelText('home').click(); });
    await waitFor(() => expect(screen.getByTestId('content').dataset.path).toBe('/'));
  });
});
