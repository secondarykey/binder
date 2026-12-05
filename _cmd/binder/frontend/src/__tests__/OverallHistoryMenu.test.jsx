import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import Event, { EventContext } from '../Event';

vi.mock('../../bindings/binder/api/app', () => ({
  IsReadOnly: vi.fn(() => Promise.resolve(false)),
  GetOverallHistory: vi.fn(() => Promise.resolve([])),
  GetOverallHistoryByPath: vi.fn(() => Promise.resolve([])),
  GetModifiedIds: vi.fn(() => Promise.resolve([])),
  RestoreToCommit: vi.fn(() => Promise.resolve()),
  RestoreToCommitByPath: vi.fn(() => Promise.resolve()),
  GetCleanupInfo: vi.fn(() => Promise.resolve({})),
  SquashHistory: vi.fn(() => Promise.resolve()),
  RunGC: vi.fn(() => Promise.resolve({})),
}));

import { GetOverallHistory, RestoreToCommit } from '../../bindings/binder/api/app';
import OverallHistoryMenu from '../app/OverallHistoryMenu';

const renderMenu = (props = {}) => {
  const evt = new Event();
  evt.register('test', Event.ShowMessage, () => {});
  evt.register('test', Event.RefreshTree, () => {});
  return render(
    <EventContext.Provider value={evt}>
      <MemoryRouter>
        <OverallHistoryMenu {...props} />
      </MemoryRouter>
    </EventContext.Provider>
  );
};

const when = '2026-12-05T14:00:00+09:00';
// 新しい順: 作業 w1（2 件）→ 記録 1 つ → 最初の記録から始まる作業 w0
const page = {
  entries: [
    {
      hash: 'b'.repeat(40), message: 'AI がまとめた', when, work: 'w1', base: 'c'.repeat(40),
      commits: [
        { hash: 'b'.repeat(40), message: 'AI がまとめた', when },
        { hash: 'a'.repeat(40), message: 'ノートを作った', when },
      ],
    },
    { hash: 'c'.repeat(40), message: '手で直した', when },
    {
      hash: 'd'.repeat(40), message: '最初の作業', when, work: 'w0',
      commits: [{ hash: 'd'.repeat(40), message: '最初の作業', when }],
    },
  ],
  hasMore: false,
};

describe('OverallHistoryMenu', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('renders without crashing', () => {
    const { container } = renderMenu();
    expect(container).toBeTruthy();
  });

  it('作業は畳んだ 1 行で出し、広げると中の記録が出る', async () => {
    GetOverallHistory.mockResolvedValueOnce(page);
    renderMenu({ selectedHash: null, onSelect: () => {}, onClose: () => {} });

    expect(await screen.findByText('AI がまとめた')).toBeTruthy();
    expect(screen.getByText('手で直した')).toBeTruthy();
    expect(screen.queryByText('ノートを作った')).toBeNull();

    const toggles = screen.getAllByRole('button', { expanded: false });
    fireEvent.click(toggles[0]);
    expect(screen.getByText('ノートを作った')).toBeTruthy();
  });

  it('作業を選ぶと「作業の前..いちばん新しい記録」を渡す', async () => {
    GetOverallHistory.mockResolvedValueOnce(page);
    const onSelect = vi.fn();
    renderMenu({ selectedHash: null, onSelect, onClose: () => {} });

    fireEvent.click(await screen.findByText('AI がまとめた'));
    expect(onSelect).toHaveBeenCalledWith('c'.repeat(40) + '..' + 'b'.repeat(40));

    fireEvent.click(screen.getByText('手で直した'));
    expect(onSelect).toHaveBeenLastCalledWith('c'.repeat(40));
  });

  it('作業の右クリックは作業の前の記録へ戻す', async () => {
    GetOverallHistory.mockResolvedValueOnce(page);
    renderMenu({ selectedHash: null, onSelect: () => {}, onClose: () => {} });

    fireEvent.contextMenu(await screen.findByText('AI がまとめた'));
    fireEvent.click(await screen.findByText('overallHistory.restoreWork'));
    await waitFor(() => expect(RestoreToCommit).toHaveBeenCalledWith('c'.repeat(40)));
  });

  it('取り込みの作業は取り込みのアイコンで出し、右クリックは「取り込む前に戻す」', async () => {
    GetOverallHistory.mockResolvedValueOnce({
      entries: [{
        hash: 'f'.repeat(40), message: 'DB Merge Log : x', when, work: 'm1', workKind: 'merge', base: 'e'.repeat(40),
        commits: [
          { hash: 'f'.repeat(40), message: 'DB Merge Log : x', when },
          { hash: '9'.repeat(40), message: 'Merge remote branch', when },
        ],
      }, ...page.entries],
      hasMore: false,
    });
    renderMenu({ selectedHash: null, onSelect: () => {}, onClose: () => {} });

    await screen.findByText('DB Merge Log : x');
    expect(screen.getAllByTestId('work-merge')).toHaveLength(1);
    expect(screen.getAllByTestId('work-agent')).toHaveLength(2);

    fireEvent.contextMenu(screen.getByText('DB Merge Log : x'));
    fireEvent.click(await screen.findByText('overallHistory.restoreMerge'));
    await waitFor(() => expect(RestoreToCommit).toHaveBeenCalledWith('e'.repeat(40)));
  });

  it('最初の記録から始まる作業は戻す先が無いので、右クリックのメニューを出さない', async () => {
    GetOverallHistory.mockResolvedValueOnce(page);
    renderMenu({ selectedHash: null, onSelect: () => {}, onClose: () => {} });

    fireEvent.contextMenu(await screen.findByText('最初の作業'));
    expect(screen.queryByText('overallHistory.restoreWork')).toBeNull();
  });
});
