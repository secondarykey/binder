# ローカルデプロイ（個人用・任意）

手元でビルドしたものを、普段使う場所へ入れる。`_cmd/build.go` の `install` を使う（リポジトリルートから）。

```bash
go run ./_cmd/build.go install                     # Binder → Binder Lite → binder-mcp をビルドしてからコピー
go run ./_cmd/build.go install -only binder-mcp    # 1 つだけ（binder / binder-lite / binder-mcp）
go run ./_cmd/build.go install -dest D:/tmp        # コピー先を変える
```

コピー先は git 管理外の `_cmd/local.env` に書く（使う人が置く）。`-dest` > `DEPLOY_DEST_<名前>` > `DEPLOY_DEST` の順に使い、どれも無ければビルドの前に止まる。

```
DEPLOY_DEST=D:/Program Files/Binder
# アプリごとに変えるとき（名前の大文字。- は _）
DEPLOY_DEST_BINDER_LITE=D:/Tools/lite
```

- ビルドは `wails3 build LOCAL=true`。リリース済みの版のままなら patch を 1 つ上げた版で、`+Local` とコミットを埋め込む
  （`version` ファイルは書き換えない。コミットもしない。仕組みは `_cmd/README.md` の「exe に埋め込む版」）
- 選んだアプリを全部ビルドしてからコピーする。ビルドが 1 つでも失敗すれば、何もコピーしない
- 起動中のアプリは止めてから上書きする（binder-mcp も止めるので、つないでいたエージェントはつなぎ直す）
- `npm install` が走ることがある（package.json が変わったとき・初回）。**ワークツリーでは動かない**
  （node_modules の Junction を壊すため、build.go が止める。`AGENTS.md` の「ワークツリー開発の必須手順」）
- 版を上げるのは `versionup`（`_docs/skills/binder-version-up/SKILL.md`）。タグは CI が打つので、手元では打たない。
  build.go の `deploy` は CI の無いリポジトリ用で、ここではエラーになる

## 以前のやり方から移す

2026-12-22 に `Taskfile.local.yml`（`local:install` / `local:deploy`）と `_cmd/install.go` をやめた。`Taskfile.yml` はもう `Taskfile.local.yml` を読まない。

1. `_cmd/binder/Taskfile.local.yml` の `DEPLOY_DEST` の値を、`_cmd/local.env` に `DEPLOY_DEST=<値>` と書く
2. `_cmd/binder`・`_cmd/lite`・`_cmd/mcp` の `Taskfile.local.yml` を消す

| 以前 | 今 |
|---|---|
| `wails3 task local:install`・`go run ./_cmd/install.go` | `go run ./_cmd/build.go install` |
| `wails3 task local:build-info` | `go run ./_cmd/build.go sync` |
| `wails3 task local:deploy` | `go run ./_cmd/build.go versionup` のあと `install` |
