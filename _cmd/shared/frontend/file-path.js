/**
 * 2 つのファイルパスが同じファイルを指すかを返す（Lite のタブの重なりの判定に使う）。
 *
 * Windows のパス（`C:\` / `C:/` / `\\server\`）は大文字・小文字と `\` `/` の違いを無視して比べる。
 * それ以外（macOS・Linux）は文字列のまま比べる。Linux では `\` もファイル名に使えるため置き換えない。
 * シンボリックリンクなど、ファイルシステムを見ないとわからない同一は扱わない。
 *
 * @param {string|null|undefined} a
 * @param {string|null|undefined} b
 * @returns {boolean}
 */
export function samePath(a, b) {
  if (!a || !b) return false;
  if (a === b) return true;
  return normalize(a) === normalize(b);
}

function isWindowsPath(p) {
  return /^[A-Za-z]:[\\/]/.test(p) || /^[\\/]{2}[^\\/]/.test(p);
}

function normalize(p) {
  if (!isWindowsPath(p)) return p;
  return p.replace(/\\/g, '/').toLowerCase();
}

export default samePath;
