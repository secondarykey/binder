import { describe, it, expect } from 'vitest';
import { isWork, isMergeWork, selectionOf, parseRange, shortSelection, restoreTargetOf, restoreTextKeys } from '../app/historyWork';

const commit = { hash: 'c'.repeat(40) };
const work = { hash: 'b'.repeat(40), work: 'w1', base: 'a'.repeat(40) };
const firstWork = { hash: 'b'.repeat(40), work: 'w0' };

describe('historyWork', () => {
  it('作業の件を見分ける', () => {
    expect(isWork(work)).toBe(true);
    expect(isWork(commit)).toBe(false);
    expect(isWork(undefined)).toBe(false);
  });

  it('作業を選んだ値は範囲になり、読み戻せる', () => {
    expect(selectionOf(commit)).toBe(commit.hash);
    expect(parseRange(commit.hash)).toBeNull();
    expect(parseRange(selectionOf(work))).toEqual({ from: work.base, to: work.hash });
    // 最初の記録から始まる作業は from が空
    expect(parseRange(selectionOf(firstWork))).toEqual({ from: '', to: firstWork.hash });
    expect(parseRange(null)).toBeNull();
  });

  it('範囲は短くして見せる', () => {
    expect(shortSelection(selectionOf(work))).toBe('aaaaaaa..bbbbbbb');
    expect(shortSelection(commit.hash)).toBe(commit.hash);
  });

  it('戻す先は作業の前の記録。無ければ戻せない', () => {
    expect(restoreTargetOf(commit)).toBe(commit.hash);
    expect(restoreTargetOf(work)).toBe(work.base);
    expect(restoreTargetOf(firstWork)).toBeNull();
  });

  it('取り込みの作業を見分け、戻すときの文を変える', () => {
    const merge = { ...work, workKind: 'merge' };
    expect(isMergeWork(merge)).toBe(true);
    expect(isMergeWork(work)).toBe(false);
    expect(isMergeWork({ ...commit, workKind: 'merge' })).toBe(false);
    expect(restoreTextKeys(merge).menu).toBe('overallHistory.restoreMerge');
    expect(restoreTextKeys(work).menu).toBe('overallHistory.restoreWork');
    expect(restoreTextKeys(commit).menu).toBe('overallHistory.restore');
    expect(restoreTextKeys(null).title).toBe('overallHistory.restoreTitle');
  });
});
