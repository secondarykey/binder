import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';

vi.mock('../../bindings/binder/api/app', () => ({
  SaveNote: vi.fn(() => Promise.resolve()),
  SaveDiagram: vi.fn(() => Promise.resolve()),
  SaveTemplate: vi.fn(() => Promise.resolve()),
}));

import { SaveNote } from '../../bindings/binder/api/app';
import { writeFn, flushSave } from '../components/editor/editor-save';

describe('editor-save', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('1 秒待ってから最後の本文だけを保存する', async () => {
    writeFn('note', 'n1', 'a');
    writeFn('note', 'n1', 'ab');
    expect(SaveNote).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1000);
    expect(SaveNote).toHaveBeenCalledTimes(1);
    expect(SaveNote).toHaveBeenCalledWith('n1', 'ab');
  });

  it('flushSave は待っている保存をすぐ行い、そのあとタイマーでもう一度保存しない', async () => {
    const p = writeFn('note', 'n1', 'abc');
    await flushSave();
    expect(SaveNote).toHaveBeenCalledWith('n1', 'abc');
    await p;
    await vi.advanceTimersByTimeAsync(2000);
    expect(SaveNote).toHaveBeenCalledTimes(1);
  });

  it('待っている保存が無ければ flushSave は何もしない', async () => {
    await flushSave();
    expect(SaveNote).not.toHaveBeenCalled();
  });
});
