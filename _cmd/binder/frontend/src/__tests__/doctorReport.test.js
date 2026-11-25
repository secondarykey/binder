import { describe, it, expect, vi } from 'vitest';
import { doctorReportMessage } from '../app/doctorReport';

const t = (key, opts) => (opts ? `${key}:${opts.count}` : key);

describe('doctorReportMessage', () => {
  it('returns null when nothing was repaired', () => {
    expect(doctorReportMessage(null, t, () => {})).toBeNull();
    expect(doctorReportMessage({ items: [] }, t, () => {})).toBeNull();
    expect(doctorReportMessage({ items: null }, t, () => {})).toBeNull();
  });

  it('is info when no content was lost', () => {
    const msg = doctorReportMessage({
      items: [
        { id: 'a', typ: 'note', name: 'Alpha', kind: 'orphan' },
        { id: 'b', typ: 'note', name: '', kind: 'reparented' },
      ],
    }, t, () => {});
    expect(msg.type).toBe('info');
    expect(msg.body).toBe('doctor.repaired:2');
    // 名前が無ければ id を出す
    expect(msg.detail).toBe('「Alpha」doctor.orphan\n「b」doctor.reparented');
  });

  it('is a warning when a file was recreated (content lost)', () => {
    const msg = doctorReportMessage({
      items: [{ id: 'a', typ: 'note', name: 'Alpha', kind: 'recreated' }],
    }, t, () => {});
    expect(msg.type).toBe('warning');
    expect(msg.body).toBe('doctor.repairedLost:1');
  });

  it('tells commits made elsewhere, with the list in the detail', () => {
    const msg = doctorReportMessage({
      items: null,
      external: {
        count: 3,
        commits: [
          { hash: 'h1', message: 'ノート整理\n\n- 統合', author: 'agent', when: '2026-11-26T10:00:00Z' },
          { hash: 'h2', message: '図を追加', author: 'agent', when: '2026-11-26T09:00:00Z' },
        ],
        rewound: false,
        unrecorded: null,
        crashed: false,
      },
    }, t, () => {});
    expect(msg.type).toBe('info');
    expect(msg.body).toBe('external.commits:3');
    const lines = msg.detail.split('\n');
    expect(lines).toHaveLength(3);
    // 1 行目だけ・記録した人付き
    expect(lines[0]).toMatch(/ agent ノート整理$/);
    expect(lines[1]).toMatch(/ agent 図を追加$/);
    expect(lines[2]).toBe('external.more:1');
  });

  it('tells a rewind, and adds the note when Binder crashed last time', () => {
    const msg = doctorReportMessage({
      items: [],
      external: { count: 0, commits: null, rewound: true, unrecorded: null, crashed: true },
    }, t, () => {});
    expect(msg.body).toBe('external.rewound external.crashed');
  });

  it('puts external changes, recorded tables and repairs into one message', () => {
    const tj = (key, opts) => ({
      'external.commits': `ほかで ${opts?.count} 件記録されています。`,
      'external.unrecorded': `${opts?.count} 件記録しました。`,
      'external.unrecordedFiles': `記録したファイル: ${opts?.files}`,
      'doctor.repairedLost': `食い違いを ${opts?.count} 件直しました`,
    }[key] ?? key);
    const msg = doctorReportMessage({
      items: [{ id: 'a', typ: 'note', name: 'Alpha', kind: 'recreated' }],
      external: {
        count: 1,
        commits: [{ hash: 'h', message: 'm', author: 'agent', when: 'x' }],
        rewound: false,
        unrecorded: ['db/notes.csv', 'binder.json'],
        crashed: false,
      },
    }, tj, () => {});
    // 修復で本文が失われていれば warning
    expect(msg.type).toBe('warning');
    // 「。」のあとは空白を入れずにつなぐ
    expect(msg.body).toBe('ほかで 1 件記録されています。2 件記録しました。食い違いを 1 件直しました');
    expect(msg.detail).toBe('x agent m\n\n記録したファイル: db/notes.csv, binder.json\n\n「Alpha」doctor.recreated');
  });

  it('opens the history from the action', () => {
    const openHistory = vi.fn();
    const msg = doctorReportMessage({
      items: [{ id: 'a', typ: 'note', name: 'Alpha', kind: 'row' }],
    }, t, openHistory);
    expect(msg.action.label).toBe('common.history');
    msg.action.onClick();
    expect(openHistory).toHaveBeenCalledTimes(1);
  });
});
