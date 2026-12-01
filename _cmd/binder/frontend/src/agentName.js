/**
 * AI アシスタント（settings.Agent）を画面に出すときの名前。
 * 名前が空ならプログラムのファイル名（拡張子なし）、それも空なら「名前なし」。
 */
export function agentLabel(agent, t) {
  const name = String(agent?.name ?? '').trim();
  if (name) return name;
  const program = String(agent?.program ?? '').trim();
  if (program) {
    const parts = program.split(/[\\/]+/).filter(Boolean);
    const file = parts.length > 0 ? parts[parts.length - 1] : program;
    return file.replace(/\.exe$/i, '');
  }
  return t("setting.agentUntitled");
}

/**
 * 一覧の中で既定として使われるものの位置。Default が立っているもの、無ければ先頭（Go の settings.ResolveAgent と同じ）。
 * 空なら -1。
 */
export function defaultAgentIndex(agents) {
  if (!agents || agents.length === 0) return -1;
  const i = agents.findIndex((a) => a?.default);
  return i >= 0 ? i : 0;
}
