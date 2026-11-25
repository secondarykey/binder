/**
 * バインダーを開いたときに知らせること（TakeDoctorReport の結果）からメッセージを作る。
 *
 * 知らせるのは 2 つ（スナックバーは 1 つずつしか出せないので 1 つにまとめる）:
 * - 外部の変更（report.external）— 前に閉じたあとに外部のツールで記録されたもの、
 *   記録されていなかったので開いたときに記録したテーブル（_docs/ai-editing.md の穴 3）
 * - 整合性の修復（report.items）— 外部のツールで編集した後の書き損じなどを、開いた時点で直したもの
 *
 * どちらも記録に残るので、履歴から確かめて戻せる。
 * 本文が失われたもの（recreated）があれば warning、無ければ info。
 * 1 件ずつの内容は詳細（スナックバーのダブルクリックで開くダイアログ）に並べる。
 *
 * @param {{items: {id: string, typ: string, name: string, kind: string}[]|null,
 *          external?: {count: number, commits: {hash: string, message: string, author: string, when: string}[]|null,
 *                      rewound: boolean, unrecorded: string[]|null, crashed: boolean}|null}|null} report
 * @param {(key: string, opts?: object) => string} t
 * @param {() => void} openHistory 「履歴」を押したときに履歴を開く
 * @returns {object|null} Event.showMessage に渡すメッセージ。知らせることが無ければ null
 */
export function doctorReportMessage(report, t, openHistory) {
  const items = report?.items ?? [];
  const ext = report?.external ?? null;
  const commits = ext?.commits ?? [];
  const unrecorded = ext?.unrecorded ?? [];
  const hasCommits = (ext?.count ?? 0) > 0;
  const rewound = !!ext?.rewound;

  const bodies = [];
  const details = [];

  if (hasCommits || rewound) {
    bodies.push(hasCommits ? t('external.commits', { count: ext.count }) : t('external.rewound'));
    if (ext.crashed) {
      bodies.push(t('external.crashed'));
    }
    for (const c of commits) {
      details.push(`${formatWhen(c.when)} ${c.author} ${firstLine(c.message)}`);
    }
    if (hasCommits && ext.count > commits.length) {
      details.push(t('external.more', { count: ext.count - commits.length }));
    }
  }

  if (unrecorded.length > 0) {
    bodies.push(t('external.unrecorded', { count: unrecorded.length }));
    if (details.length > 0) {
      details.push('');
    }
    details.push(t('external.unrecordedFiles', { files: unrecorded.join(', ') }));
  }

  const lost = items.some((i) => i.kind === 'recreated');
  if (items.length > 0) {
    bodies.push(t(lost ? 'doctor.repairedLost' : 'doctor.repaired', { count: items.length }));
    if (details.length > 0) {
      details.push('');
    }
    for (const i of items) {
      details.push(`「${i.name || i.id}」${t('doctor.' + i.kind)}`);
    }
  }

  if (bodies.length === 0) {
    return null;
  }
  return {
    type: lost ? 'warning' : 'info',
    body: joinSentences(bodies),
    detail: details.join('\n'),
    debug: '',
    action: { label: t('common.history'), onClick: openHistory },
  };
}

// 文をつなぐ。全角の句点で終わる文（日本語）のあとは空白を入れない
function joinSentences(list) {
  return list.reduce((acc, s) => {
    if (acc === '') {
      return s;
    }
    return /[。！？]$/.test(acc) ? acc + s : acc + ' ' + s;
  }, '');
}

function firstLine(message) {
  return (message ?? '').split('\n')[0];
}

// 全体履歴（OverallHistoryMenu）と同じ書き方
function formatWhen(when) {
  const d = new Date(when);
  if (isNaN(d.getTime())) {
    return when ?? '';
  }
  return d.toLocaleDateString() + ' ' + d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}
