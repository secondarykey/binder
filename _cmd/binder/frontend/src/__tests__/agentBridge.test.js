import { describe, it, expect, vi, beforeEach } from 'vitest';

// ウィンドウ間のイベントを、同じプロセスの中で配る代わり
const listeners = new Map();
vi.mock('@wailsio/runtime', () => ({
  Events: {
    On: (name, fn) => {
      if (!listeners.has(name)) listeners.set(name, new Set());
      listeners.get(name).add(fn);
      return () => listeners.get(name).delete(fn);
    },
    Emit: (name, data) => {
      for (const fn of [...(listeners.get(name) ?? [])]) setTimeout(() => fn({ name, data }), 0);
    },
  },
}));

import { request, answer } from '../agentBridge';

describe('agentBridge', () => {
  beforeEach(() => listeners.clear());

  it('request はメインウィンドウの答えを待ち、同じ頼みの答えだけを受け取る', async () => {
    const off = answer('x', async (d) => ({ ok: true, echo: d.v }));
    const [a, b] = await Promise.all([request('x', { v: 1 }), request('x', { v: 2 })]);
    expect(a).toMatchObject({ ok: true, echo: 1 });
    expect(b).toMatchObject({ ok: true, echo: 2 });
    off();
  });

  it('答える側が失敗したら ok: false で答える', async () => {
    answer('y', () => { throw new Error('boom'); });
    expect(await request('y')).toMatchObject({ ok: false });
  });

  it('答えが来なければ時間切れで ok: false', async () => {
    vi.useFakeTimers();
    const p = request('nobody');
    await vi.advanceTimersByTimeAsync(61 * 1000);
    expect(await p).toEqual({ ok: false });
    vi.useRealTimers();
  });
});
