import { describe, it, expect, vi } from 'vitest';
import { Events } from '@wailsio/runtime';
import { render, screen, waitFor, fireEvent } from '@testing-library/react';
import Event, { EventContext } from '../Event';
import { DialogErrorContext } from '../dialogs/components/DialogError';

const config = vi.fn(() => Promise.resolve({}));
const trusted = vi.fn(() => Promise.resolve(false));
const setTrusted = vi.fn(() => Promise.resolve());
const agents = vi.fn(() => Promise.resolve([]));

vi.mock('../../bindings/binder/api/app', () => ({
  GetConfig: vi.fn(() => config()),
  EditConfig: vi.fn(() => Promise.resolve()),
  GetUserInfo: vi.fn(() => Promise.resolve({})),
  EditUserInfo: vi.fn(() => Promise.resolve()),
  GetAllowedCDNs: vi.fn(() => Promise.resolve([])),
  IsBinderTrusted: vi.fn(() => trusted()),
  SetBinderTrusted: vi.fn((v) => setTrusted(v)),
  GetAgents: vi.fn(() => agents()),
}));
vi.mock('../../bindings/main/window', () => ({
  SelectFileContent: vi.fn(() => Promise.resolve('')),
}));
vi.mock('../dialogs/PluginSetting', () => ({ default: () => <div>PluginSetting</div> }));
vi.mock('../dialogs/RootFileSetting', () => ({ default: () => <div>RootFileSetting</div> }));
vi.mock('../dialogs/BinderAgentSetting', () => ({ default: () => <div>BinderAgentSetting</div> }));

import Binder from '../dialogs/Binder';
import MarkedScript from '../components/editor/engines/Marked';

function renderBinder() {
  const evt = new Event();
  evt.register('test', Event.ShowMessage, () => {});
  const ctx = { setMsg: vi.fn(), clearMsg: vi.fn() };
  return render(
    <EventContext.Provider value={evt}>
      <DialogErrorContext.Provider value={ctx}>
        <Binder isModal />
      </DialogErrorContext.Provider>
    </EventContext.Provider>
  );
}

// スクリプトタブへ切り替える（バージョン表示はここにある）
async function openScriptSection() {
  const nav = await screen.findByText('binder.script');
  fireEvent.click(nav);
}

describe('Binder', () => {
  it('renders without crashing', () => {
    const { container } = renderBinder();
    expect(container).toBeTruthy();
  });

  // 表示は URL の記載ではなく実際に動いている版に従う必要がある。
  // 読み込みに失敗してベンダー版で動いているのに URL 由来の版を出すと、
  // バージョン固定できているように見えてしまう。
  it('CDN 指定が読み込めずベンダー版で動作中なら失敗として表示する', async () => {
    const url = 'https://cdn.jsdelivr.net/npm/marked@14.1.4/lib/marked.esm.js';
    config.mockResolvedValueOnce({ markedUrl: url });
    vi.spyOn(MarkedScript, 'ensureInit').mockResolvedValue(undefined);
    vi.spyOn(MarkedScript, 'getMarkedInfo').mockReturnValue({
      version: '18.0.7', major: 18, source: 'vendor',
    });

    renderBinder();
    await openScriptSection();

    await waitFor(() => expect(screen.getByText('binder.versionCdnFallback')).toBeTruthy());
    // URL に書かれた版を「動いている版」として出してはいけない
    expect(screen.queryByText('binder.versionCdn')).toBeNull();
    expect(screen.queryByText('binder.versionCdnDetected')).toBeNull();

    vi.restoreAllMocks();
  });

  it('CDN で実際に動いていればその版を表示する', async () => {
    const url = 'https://cdn.jsdelivr.net/npm/marked@18.0.7/lib/marked.esm.js';
    config.mockResolvedValueOnce({ markedUrl: url });
    vi.spyOn(MarkedScript, 'ensureInit').mockResolvedValue(undefined);
    vi.spyOn(MarkedScript, 'getMarkedInfo').mockReturnValue({
      version: '18.0.7', major: 18, source: 'cdn',
    });

    renderBinder();
    await openScriptSection();

    await waitFor(() => expect(screen.getByText('binder.versionCdn')).toBeTruthy());

    vi.restoreAllMocks();
  });

  // プレビューのスクリプトは既定で止め、信頼したバインダーだけ動かす
  it('プレビューのスクリプト設定を読み込み、保存するとプレビューへ知らせる', async () => {
    trusted.mockResolvedValueOnce(true);

    renderBinder();
    const sw = await screen.findByRole('switch', { name: 'binder.previewScripts' });
    await waitFor(() => expect(sw.checked).toBe(true));

    fireEvent.click(sw);
    expect(sw.checked).toBe(false);
    fireEvent.click(screen.getByLabelText('common.save').querySelector('button'));

    await waitFor(() => expect(setTrusted).toHaveBeenCalledWith(false));
    await waitFor(() => expect(Events.Emit).toHaveBeenCalledWith('binder:preview:trustChanged', false));
  });

  // AI アシスタントのタブは、アプリ設定に足したものがあるときだけ出す
  it('AI アシスタントがあるときだけ選ぶタブを出す', async () => {
    renderBinder();
    await waitFor(() => expect(agents).toHaveBeenCalled());
    expect(screen.queryByText('binder.agent')).toBeNull();
  });

  it('AI アシスタントのタブで選ぶ画面を出す', async () => {
    agents.mockResolvedValueOnce([{ id: 'a', name: 'A', program: 'a' }]);
    renderBinder();
    fireEvent.click(await screen.findByText('binder.agent'));
    expect(screen.getByText('BinderAgentSetting')).toBeTruthy();
  });
});
