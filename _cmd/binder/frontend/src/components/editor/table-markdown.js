// Markdown の表まわりの変換（貼り付けたタブ区切りを表にする・カーソル位置の表を見つける・
// 行から新しい表を作る・表のダイアログとの受け渡し）。

/**
 * 表の 1 行をセルに分ける。「\|」はセルの区切りでなく「|」として扱う
 * @param {string} line
 * @returns {string[]}
 */
function splitRow(line) {
  let s = line.trim();
  if (s.startsWith('|')) s = s.substring(1);
  if (s.endsWith('|') && !s.endsWith('\\|')) s = s.substring(0, s.length - 1);
  const cells = [];
  let cur = '';
  for (let i = 0; i < s.length; i++) {
    if (s[i] === '\\' && s[i + 1] === '|') {
      cur += '|';
      i++;
    } else if (s[i] === '|') {
      cells.push(cur);
      cur = '';
    } else {
      cur += s[i];
    }
  }
  cells.push(cur);
  return cells;
}

/**
 * マークダウンテーブルをパースする（2 行目は区切り行）
 * @param {string[]} lines
 * @returns {{ rows: string[][], aligns: string[] }}
 */
export function parseMarkdownTable(lines) {
  const parseAlign = (sep) => {
    const t = sep.trim();
    if (t.startsWith(":") && t.endsWith(":")) return "center";
    if (t.endsWith(":")) return "right";
    return "left";
  };

  const aligns = splitRow(lines[1]).map(parseAlign);

  // セパレータ行（lines[1]）を除いた全行をパースし、列数を aligns に揃える（短い行は空文字で補完）
  const colCount = aligns.length;
  const rows = lines
    .filter((_, i) => i !== 1)
    .map((line) => {
      const r = splitRow(line).map((c) => c.trim().replace(/<br>/gi, "\n"));
      while (r.length < colCount) r.push("");
      return r.slice(0, colCount);
    });

  return { rows, aligns };
}

/**
 * rows と aligns からマークダウンテーブル文字列を生成する。
 * セルの「|」は「\|」に、改行は <br> にする
 * @param {string[][]} rows
 * @param {string[]} aligns
 * @returns {string}
 */
export function generateMarkdownTable(rows, aligns) {
  const escape = (s) => s.replace(/\|/g, "\\|").replace(/\n/g, "<br>");

  const serializeRow = (cells) =>
    "| " + cells.map(escape).join(" | ") + " |";

  const makeAlign = (a) => {
    if (a === "center") return ":---:";
    if (a === "right") return "---:";
    return "---";
  };
  const sepRow = "| " + aligns.map(makeAlign).join(" | ") + " |";

  return [
    serializeRow(rows[0]),
    sepRow,
    ...rows.slice(1).map(serializeRow),
  ].join("\n");
}

/**
 * 表の外で表のボタンを押したときに作る、新しい表。
 *
 * - 選んでいる範囲にかかる行（選んでいなければカーソルの行）を、1 列の表の行にする。空の行は飛ばす
 * - 頭に空の見出しの行を足す。行が無ければ空の行を 1 つ置く
 * - 前後の行に字があれば、表との間に空の行を入れる（つながって段落になるのを避ける）
 * - 「|」で始まる行がある（区切り行の無い書きかけの表など）ときは作らない
 *
 * @param {string} value - 本文
 * @param {number} start - 選択の始まり
 * @param {number} end - 選択の終わり
 * @returns {{ start: number, end: number, prefix: string, suffix: string, lines: string[] } | null}
 *   start〜end を prefix + 表 + suffix に置き換える。lines は表のダイアログに渡す行
 */
export function newTableAt(value, start, end) {
  const lineStart = value.lastIndexOf('\n', start - 1) + 1;
  const last = end > start && value[end - 1] === '\n' ? end - 1 : end;
  let lineEnd = value.indexOf('\n', Math.max(last, lineStart));
  if (lineEnd < 0) lineEnd = value.length;

  const lines = value.substring(lineStart, lineEnd).split('\n');
  if (lines.some((l) => l.trimStart().startsWith('|'))) return null;
  const cells = lines.map((l) => l.trim()).filter((l) => l);
  const rows = [[''], ...(cells.length ? cells.map((c) => [c]) : [['']])];

  const before = value.substring(0, Math.max(lineStart - 1, 0));
  const prevLine = before.substring(before.lastIndexOf('\n') + 1);
  const nextLine = value.substring(lineEnd + 1).split('\n')[0];
  return {
    start: lineStart,
    end: lineEnd,
    prefix: lineStart > 0 && prevLine.trim() ? '\n' : '',
    suffix: lineEnd < value.length && nextLine.trim() ? '\n' : '',
    lines: generateMarkdownTable(rows, ['left']).split('\n'),
  };
}

/**
 * タブ区切りテキストをMarkdownテーブルに変換する
 * Excel等からの貼り付けデータを想定。
 * 判定条件: 2行以上、各行にタブが1つ以上、全行のタブ数（列数）が一致
 * @param {string} text
 * @returns {string|null} Markdownテーブル文字列。タブ区切りでなければ null
 */
export function tsvToMarkdownTable(text) {
  const lines = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n').trimEnd().split('\n');
  if (lines.length < 2) return null;

  const tabCounts = lines.map(line => (line.match(/\t/g) || []).length);
  if (tabCounts[0] === 0) return null;
  if (!tabCounts.every(c => c === tabCounts[0])) return null;

  const rows = lines.map(line => line.split('\t').map(cell => cell.trim()));
  const colCount = rows[0].length;

  const header = '| ' + rows[0].join(' | ') + ' |';
  const separator = '| ' + rows[0].map(() => '---').join(' | ') + ' |';
  const body = rows.slice(1).map(row => {
    while (row.length < colCount) row.push('');
    return '| ' + row.join(' | ') + ' |';
  });

  return [header, separator, ...body].join('\n');
}

/**
 * カーソル位置からマークダウンテーブルの範囲を検出する
 * @param {string} fullText
 * @param {number} cursorPos
 * @returns {{ startOffset: number, endOffset: number, lines: string[] } | null}
 */
export function detectTableAt(fullText, cursorPos) {
  const allLines = fullText.split("\n");
  let offset = 0;
  let cursorLineIdx = -1;

  for (let i = 0; i < allLines.length; i++) {
    const lineEnd = offset + allLines[i].length;
    if (cursorPos <= lineEnd) {
      cursorLineIdx = i;
      break;
    }
    offset = lineEnd + 1;
  }

  if (cursorLineIdx < 0) return null;
  if (!allLines[cursorLineIdx].trimStart().startsWith("|")) return null;

  let startLine = cursorLineIdx;
  while (startLine > 0 && allLines[startLine - 1].trimStart().startsWith("|")) {
    startLine--;
  }

  let endLine = cursorLineIdx;
  while (endLine < allLines.length - 1 && allLines[endLine + 1].trimStart().startsWith("|")) {
    endLine++;
  }

  const tableLines = allLines.slice(startLine, endLine + 1);
  if (tableLines.length < 2) return null;
  if (!/^\|[-:| ]+\|$/.test(tableLines[1].trim())) return null;

  const startOffset =
    allLines.slice(0, startLine).join("\n").length + (startLine > 0 ? 1 : 0);
  const endOffset = startOffset + tableLines.join("\n").length;

  return { startOffset, endOffset, lines: tableLines };
}
