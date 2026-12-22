# TODO

状態: ⬜ 未着手 / 🔧 作業中(済んだら行を消す)

| | 課題 | 資料 |
|---|---|---|
| ⬜ | AGENTS.md の bindings の生成コマンド `wails3 generate bindings -f '' -clean=true` は、Windows PowerShell 5.1 で打つと空の `''` が落ちて `-clean=true` が `-f` の値になり、`flag provided but not defined: -clean` で 0 件になる。Bash で打つ(PowerShell での渡し方は確かめてから)と書き添える | |
| ⬜ | mermaid 13.0.x が出たら、同梱の形（案 A〜C、12 と 13 の両方を同梱する案）を決めて同梱を差し替える。前の版で、共有しているバインダーには 12 の URL を指定するよう案内しておく | `_docs/mermaid13-migration.md` の「方針」「段階」 |
| 🔧 | リリースを PR の `release` のラベルで動く release.yml に移す（`_cmd/build.go` への統合は済み）。残り: GitHub に `release` のラベルを作る・使わなくなる secret `MY_GITHUB_TOKEN` を消す・初回はラベルなしでマージしてタグだけ打たれるのを見る | `_docs/skills/binder-version-up/SKILL.md` の「リリースの流れ」 |
| ⬜ | バグ: サブディレクトリを指定して公開データを送信すると、非公開・削除・名前の変更で `docs/` から消えたページが公開先に残り続ける（指定しない送信では消える）。`fs.PushDocs` が一時リポジトリの作業ツリーから消すだけで、索引から消していないため。直したら `fs/pushdocs_test.go` の `TestPushDocs` に「消した」場合を足す | `fs/git.go` の `PushDocs`・`removeAllFromMemFS` |
