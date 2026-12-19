# TODO

状態: ⬜ 未着手 / 🔧 作業中(済んだら行を消す)

| | 課題 | 資料 |
|---|---|---|
| ⬜ | AGENTS.md の bindings の生成コマンド `wails3 generate bindings -f '' -clean=true` は、Windows PowerShell 5.1 で打つと空の `''` が落ちて `-clean=true` が `-f` の値になり、`flag provided but not defined: -clean` で 0 件になる。Bash で打つ(PowerShell での渡し方は確かめてから)と書き添える | |
| ⬜ | mermaid 13 を URL で使う人向けの残り: 13 のエラーの出し方（`shortMessage` か複数行か）、補完候補を読んだ版に合わせる（`-beta` 付きと無しの二重・json / yaml / `c4-beta`）、`getStylePrefix` の `%%%%`、mermaid の警告を図の警告に出すか。13.0.x を待たずにできる | `_docs/mermaid13-migration.md` の「5. エラー表示」「6. その他」 |
| ⬜ | mermaid 13.0.x が出たら、同梱の形（案 A〜C、12 と 13 の両方を同梱する案）を決めて同梱を差し替える。前の版で、共有しているバインダーには 12 の URL を指定するよう案内しておく | `_docs/mermaid13-migration.md` の「方針」「段階」 |
