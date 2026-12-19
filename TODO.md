# TODO

状態: ⬜ 未着手 / 🔧 作業中(済んだら行を消す)

| | 課題 | 資料 |
|---|---|---|
| ⬜ | AGENTS.md の bindings の生成コマンド `wails3 generate bindings -f '' -clean=true` は、Windows PowerShell 5.1 で打つと空の `''` が落ちて `-clean=true` が `-f` の値になり、`flag provided but not defined: -clean` で 0 件になる。Bash で打つ(PowerShell での渡し方は確かめてから)と書き添える | |
| ⬜ | CI の版の指定をそろえる:`.github/variables` の `GO_VERSION=1.27` をパッチまで書く(ローカルの `go version` に合わせる。ほかのアプリは `1.27.0`)。パッチを省くと setup-go がその時点の最新を入れ、ローカルとずれる。Node は `release.yml` に `'22'` の直書きなので、`NODE_VERSION` を足して `${{ env.NODE_VERSION }}` にする。Node は特に理由が無ければ最新の LTS にする(2026-12-19 時点で 26。22 にした理由はコミットにも workflow にも見当たらない) | wails3 スキル `references/versioning.md` |
| ⬜ | mermaid 13.0.x が出たら、同梱の形（案 A〜C、12 と 13 の両方を同梱する案）を決めて同梱を差し替える。前の版で、共有しているバインダーには 12 の URL を指定するよう案内しておく | `_docs/mermaid13-migration.md` の「方針」「段階」 |
