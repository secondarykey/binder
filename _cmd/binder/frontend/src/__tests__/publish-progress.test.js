import { describe, it, expect, vi } from 'vitest';
import { Events } from '@wailsio/runtime';
import Event from '../Event';
import { Phase, PublishProgressEvent, progressView, withPublishProgress } from '../publish-progress';

describe('progressView', () => {
  it('maps render to the first half', () => {
    expect(progressView({ phase: Phase.Render, current: 0, total: 4 }).value).toBe(0);
    expect(progressView({ phase: Phase.Render, current: 4, total: 4 }).value).toBe(50);
  });

  it('maps write to the second half', () => {
    expect(progressView({ phase: Phase.Write, current: 0, total: 4 }).value).toBe(50);
    expect(progressView({ phase: Phase.Write, current: 2, total: 4 }).value).toBe(75);
    expect(progressView({ phase: Phase.Write, current: 4, total: 4 }).value).toBe(100);
  });

  it('shows record as indeterminate', () => {
    const v = progressView({ phase: Phase.Record, current: 4, total: 4 });
    expect(v.value).toBeNull();
    expect(v.label).toBe('publishModal.progressRecord');
  });

  it('treats a missing phase as render and a zero total as 0', () => {
    expect(progressView({ current: 0, total: 0 }).value).toBe(0);
    expect(progressView({ current: 1, total: 2 }).label).toBe('publishModal.progressRender');
  });
});

describe('withPublishProgress', () => {
  it('relays Go progress while running and stops after', async () => {
    let handler = null;
    const off = vi.fn();
    Events.On.mockImplementationOnce((name, cb) => {
      expect(name).toBe(PublishProgressEvent);
      handler = cb;
      return off;
    });
    const evt = { raise: vi.fn() };

    const result = await withPublishProgress(evt, async () => {
      handler({ data: [{ phase: 'write', current: 1, total: 3 }] });
      handler({ data: { phase: 'record', current: 3, total: 3 } });
      return ['warn'];
    });

    expect(result).toEqual(['warn']);
    expect(evt.raise).toHaveBeenNthCalledWith(1, Event.PublishProgress, { running: true, phase: 'write', current: 1, total: 3 });
    expect(evt.raise).toHaveBeenNthCalledWith(2, Event.PublishProgress, { running: true, phase: 'record', current: 3, total: 3 });
    expect(off).toHaveBeenCalledTimes(1);
  });

  it('stops listening when the call fails', async () => {
    const off = vi.fn();
    Events.On.mockImplementationOnce(() => off);
    await expect(withPublishProgress({ raise: vi.fn() }, async () => { throw new Error('x'); })).rejects.toThrow('x');
    expect(off).toHaveBeenCalledTimes(1);
  });
});
