# TODO

状態: ⬜ 未着手 / 🔧 作業中(済んだら行を消す)

| | 課題 | 資料 |
|---|---|---|
| ⬜ | AGENTS.md の bindings の生成コマンド `wails3 generate bindings -f '' -clean=true` は、Windows PowerShell 5.1 で打つと空の `''` が落ちて `-clean=true` が `-f` の値になり、`flag provided but not defined: -clean` で 0 件になる。Bash で打つ(PowerShell での渡し方は確かめてから)と書き添える | |
| ⬜ | CI の版の指定をそろえる:`.github/variables` の `GO_VERSION=1.27` をパッチまで書く(ローカルの `go version` に合わせる。ほかのアプリは `1.27.0`)。パッチを省くと setup-go がその時点の最新を入れ、ローカルとずれる。Node は `release.yml` に `'22'` の直書きなので、`NODE_VERSION` を足して `${{ env.NODE_VERSION }}` にする。Node は特に理由が無ければ最新の LTS にする(2026-12-19 時点で 26。22 にした理由はコミットにも workflow にも見当たらない) | wails3 スキル `references/versioning.md` |
