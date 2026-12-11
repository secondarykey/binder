import { describe, it, expect, vi } from 'vitest';
import { render, screen, act, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router';
import Event, { EventContext } from '../Event';
import { ExistData } from '../../bindings/binder/api/app';
import MermaidScript from '../components/editor/engines/Mermaid';
import { mermaidUrlChanged } from '../engineInit';

// テストからページを移るための navigate
let navigate = null;

// 今の URL と、エディタが読み直す印（restoredAt）を出す
vi.mock('../app/Content', () => ({
  default: () => {
    const loc = useLocation();
    navigate = useNavigate();
    return <div data-testid="loc" data-path={loc.pathname} data-restored={loc.state?.restoredAt ?? ''} />;
  },
}));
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
  GetConfig: vi.fn(() => Promise.resolve({})),
  GetVersionInfo: vi.fn(() => Promise.resolve({})),
  CloseBinder: vi.fn(() => Promise.resolve()),
  LoadBinder: vi.fn(() => Promise.resolve('/b')),
  LoadBinderReadOnly: vi.fn(() => Promise.resolve('/b')),
  CheckCompat: vi.fn(() => Promise.resolve({ status: 0 })),
  Convert: vi.fn(() => Promise.resolve()),
  SaveLastData: vi.fn(() => Promise.resolve()),
  GetAutoSave: vi.fn(() => Promise.resolve({ enabled: false, intervalMinutes: 30, onClose: true })),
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

describe('App のバインダーの開き直し', () => {
  // AI アシスタントの返事のあと・会話を終えたとき・読み取り専用の読み直しは、どれも同じバインダーを開き直して今のページへ戻る。
  // 同じ URL でもエディタが本文を読み直すように、毎回新しい restoredAt を付けて移ること
  it('同じページへ戻るときも restoredAt を付け直す', async () => {
    const evt = new Event();
    render(
      <EventContext.Provider value={evt}>
        <MemoryRouter>
          <App />
        </MemoryRouter>
      </EventContext.Provider>
    );

    await act(async () => { evt.openBinder('/b'); });
    await waitFor(() => expect(screen.getByTestId('loc').dataset.path).toBe('/editor/note/index'));
    const first = screen.getByTestId('loc').dataset.restored;
    expect(first).not.toBe('');

    // 同じ ms にならないように少し待ってから開き直す
    await new Promise((r) => setTimeout(r, 5));
    await act(async () => { evt.openBinder('/b'); });
    await waitFor(() => expect(screen.getByTestId('loc').dataset.restored).not.toBe(first));
    expect(screen.getByTestId('loc').dataset.path).toBe('/editor/note/index');
  });

  // App は見ていたページをバインダーごとにモジュールの中に覚えるので、テストごとに別のバインダーにする
  const renderApp = () => {
    const evt = new Event();
    render(
      <EventContext.Provider value={evt}>
        <MemoryRouter>
          <App />
        </MemoryRouter>
      </EventContext.Provider>
    );
    return evt;
  };

  it('見ていたページがまだあれば、そこへ戻る', async () => {
    const evt = renderApp();
    await act(async () => { evt.openBinder('/b'); });
    await waitFor(() => expect(screen.getByTestId('loc').dataset.path).toBe('/editor/note/index'));
    await act(async () => { navigate('/editor/note/kept'); });

    ExistData.mockImplementation(() => Promise.resolve(true));
    await act(async () => { evt.openBinder('/b'); });
    await waitFor(() => expect(ExistData).toHaveBeenCalledWith('note', 'kept'));
    await waitFor(() => expect(screen.getByTestId('loc').dataset.path).toBe('/editor/note/kept'));
  });

  // AI アシスタントが見ていたノートを消したあと、返事で開き直したとき
  it('見ていたページが消えていれば、index へ移る', async () => {
    const evt = renderApp();
    await act(async () => { evt.openBinder('/c'); });
    await waitFor(() => expect(screen.getByTestId('loc').dataset.path).toBe('/editor/note/index'));
    await act(async () => { navigate('/editor/note/gone'); });

    ExistData.mockImplementation(() => Promise.resolve(false));
    await act(async () => { evt.openBinder('/c'); });
    await waitFor(() => expect(ExistData).toHaveBeenCalledWith('note', 'gone'));
    await waitFor(() => expect(screen.getByTestId('loc').dataset.path).toBe('/editor/note/index'));
  });

  // mermaid（約 5MB）は同じバインダーの開き直しでは読み直さない。CDN の指定が変わったときと、別のバインダーでは捨てる
  it('同じバインダーを開き直しても、CDN の指定が同じなら mermaid を捨てない', async () => {
    const evt = renderApp();
    await act(async () => { evt.openBinder('/m1'); });
    await waitFor(() => expect(screen.getByTestId('loc').dataset.path).toBe('/editor/note/index'));

    MermaidScript.reset.mockClear();
    mermaidUrlChanged.mockClear();
    mermaidUrlChanged.mockImplementation(() => Promise.resolve(false));
    await act(async () => { evt.openBinder('/m1'); });
    await waitFor(() => expect(mermaidUrlChanged).toHaveBeenCalled());
    expect(MermaidScript.reset).not.toHaveBeenCalled();

    mermaidUrlChanged.mockImplementation(() => Promise.resolve(true));
    await act(async () => { evt.openBinder('/m1'); });
    await waitFor(() => expect(MermaidScript.reset).toHaveBeenCalledTimes(1));

    MermaidScript.reset.mockClear();
    mermaidUrlChanged.mockClear();
    await act(async () => { evt.openBinder('/m2'); });
    await waitFor(() => expect(MermaidScript.reset).toHaveBeenCalledTimes(1));
    expect(mermaidUrlChanged).not.toHaveBeenCalled();
  });
});
