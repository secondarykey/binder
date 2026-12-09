/**
 * 箇条書き（「- 」）を行の頭に付ける・外す。
 *
 * - 対象は選んでいる範囲にかかる行すべて（選んでいなければカーソルの行）。行の途中から選んでいても行ごと扱う
 * - 選びの終わりが行の頭（直前が改行）なら、その行は含めない（行を下までドラッグしたとき）
 * - 空の行は飛ばす。ただし対象が空の 1 行だけなら「- 」を付ける（これから書く行）
 * - 対象の行がすべて箇条書き（- / * / +）なら外す。そうでなければ、まだ箇条書きでない行に「- 」を付ける
 * - 字下げはそのまま残し、記号は字下げの後ろに付ける
 */

// 行頭の字下げ・記号・後ろの空白 1 つ
const BULLET = /^([ \t]*)([-*+])[ \t]/;
const INDENT = /^[ \t]*/;

/**
 * @param {string} value - 本文
 * @param {number} start - 選択の始まり
 * @param {number} end - 選択の終わり
 * @returns {{start: number, end: number, text: string, selectionStart: number, selectionEnd: number} | null}
 *   start〜end を text に置き換え、selectionStart〜selectionEnd を選び直す。変えるものが無ければ null
 */
export function toggleBulletList(value, start, end) {
  const lineStart = value.lastIndexOf('\n', start - 1) + 1;
  const last = end > start && value[end - 1] === '\n' ? end - 1 : end;
  let lineEnd = value.indexOf('\n', Math.max(last, lineStart));
  if (lineEnd < 0) lineEnd = value.length;

  const lines = value.substring(lineStart, lineEnd).split('\n');
  let targets = lines.map((l, i) => (l.trim() ? i : -1)).filter((i) => i >= 0);
  if (targets.length === 0) {
    if (lines.length !== 1) return null;
    targets = [0];
  }
  const remove = targets.every((i) => BULLET.test(lines[i]));

  // 行ごとの変更（本文の中の位置・消す長さ・入れる文字）。選択範囲を付け替えるのに使う
  const edits = [];
  let offset = lineStart;
  const out = lines.map((line, i) => {
    const at = offset;
    offset += line.length + 1;
    if (!targets.includes(i)) return line;
    if (remove) {
      const m = line.match(BULLET);
      const len = m[0].length - m[1].length;
      edits.push({ pos: at + m[1].length, removed: len, inserted: 0 });
      return m[1] + line.substring(m[0].length);
    }
    if (BULLET.test(line)) return line;
    const indent = line.match(INDENT)[0];
    edits.push({ pos: at + indent.length, removed: 0, inserted: 2 });
    return indent + '- ' + line.substring(indent.length);
  });

  // 付けた記号のちょうど前にある位置は、記号の後ろへ送る（カーソルは本文の前に残す）。
  // ただし選択の始まりは送らない（付けた記号も選んだままにして、もう一度押せば外せるように）
  const map = (p, keepBefore) => {
    let shift = 0;
    for (const e of edits) {
      if (e.removed) {
        if (p >= e.pos + e.removed) shift -= e.removed;
        else if (p > e.pos) shift -= p - e.pos;
      } else if (p > e.pos || (p === e.pos && !keepBefore)) {
        shift += e.inserted;
      }
    }
    return p + shift;
  };

  return {
    start: lineStart,
    end: lineEnd,
    text: out.join('\n'),
    selectionStart: map(start, start !== end),
    selectionEnd: map(end, false),
  };
}
