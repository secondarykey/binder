# TODO

状態: ⬜ 未着手 / 🔧 作業中(済んだら行を消す)

| | 課題 | 資料 |
|---|---|---|
| ⬜ | AGENTS.md の bindings の生成コマンド `wails3 generate bindings -f '' -clean=true` は、Windows PowerShell 5.1 で打つと空の `''` が落ちて `-clean=true` が `-f` の値になり、`flag provided but not defined: -clean` で 0 件になる。Bash で打つ(PowerShell での渡し方は確かめてから)と書き添える | |
| ⬜ | mermaid 13.0.x が出たら、同梱の形（案 A〜C、12 と 13 の両方を同梱する案）を決めて同梱を差し替える。前の版で、共有しているバインダーには 12 の URL を指定するよう案内しておく | `_docs/mermaid13-migration.md` の「方針」「段階」 |
| ⬜ | 版上げ・ビルド・リリースを wails3 スキルの標準に移す(2026-12-20):`_cmd/version.go`・`install.go`・`buildinfo.go`、3 つの `Taskfile.local.yml`(binder・lite・mcp)、`versionup.yml`、タグの push で動く `release.yml` を、`_cmd/build.go` と PR の `release` のラベルで動く release.yml に置き換える。apps に binder・lite を並べ、Wails でない mcp は Extras か別の扱いを決める(`_cmd/` に go.mod があるので `go run ./_cmd/build.go` が動くかも確かめる)。README の OS ごとの注意は `INSTALL.md` へ移す。`MY_GITHUB_TOKEN` の secret は要らなくなる | wails3 スキルの `references/build-go.md`(ひな形は `templates/`。実例は brender) |
