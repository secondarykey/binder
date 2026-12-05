// 全体の履歴の作業（_docs/ai-editing.md の穴 4）。
// GetOverallHistory は同じ作業の記録が続くところを 1 件にまとめて返す（work・workKind・base・commits を持つ）。
// 作業は AI の作業（workKind が空）と人の取り込み（workKind が merge）。
// 作業の件を選んだときは、右側に作業全体で変わったファイルを出す。選んだものは「base..hash」の形の文字で持つ
// （OverallHistoryApp の /overall/detail/:hash と、モーダルの selectedHash をそのまま使うため）。

const RANGE = '..';

/** 作業の件か */
export const isWork = (entry) => !!entry?.work;

/** 人の取り込みの作業か（workKind が merge。無ければ AI の作業） */
export const isMergeWork = (entry) => isWork(entry) && entry.workKind === 'merge';

/**
 * 戻すときの文の翻訳キー（右クリックのメニュー・確かめるダイアログの題と本文）。
 * 取り込みの作業・AI の作業・記録 1 つで変える
 */
export const restoreTextKeys = (entry) => {
  if (isMergeWork(entry)) {
    return { menu: 'overallHistory.restoreMerge', title: 'overallHistory.restoreMergeTitle', warning: 'overallHistory.restoreMergeWarning' };
  }
  if (isWork(entry)) {
    return { menu: 'overallHistory.restoreWork', title: 'overallHistory.restoreWorkTitle', warning: 'overallHistory.restoreWorkWarning' };
  }
  return { menu: 'overallHistory.restore', title: 'overallHistory.restoreTitle', warning: 'overallHistory.restoreWarning' };
};

/** 作業の件を選んだときの値（作業の前の記録..いちばん新しい記録）。作業でなければ記録のハッシュ */
export const selectionOf = (entry) => (isWork(entry) ? `${entry.base ?? ''}${RANGE}${entry.hash}` : entry.hash);

/**
 * 選んだ値が作業全体なら { from, to } を返す（from が空ならバインダーの最初の記録から始まる作業）。記録 1 つなら null
 * @param {string} value
 */
export const parseRange = (value) => {
  if (!value || !value.includes(RANGE)) return null;
  const [from, to] = value.split(RANGE);
  return { from, to };
};

/** 表示用に短くする（作業全体なら「abc1234..def5678」） */
export const shortSelection = (value) => {
  const r = parseRange(value);
  if (!r) return value;
  return `${r.from.slice(0, 7)}${RANGE}${r.to.slice(0, 7)}`;
};

/** 戻す先。作業の件は作業の前の記録（無ければ null = 戻せない）、記録 1 つならその記録 */
export const restoreTargetOf = (entry) => (isWork(entry) ? (entry.base || null) : entry.hash);
