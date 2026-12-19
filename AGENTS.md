# AGENTS.md

This file provides guidance to coding agents when working with code in this repository.

## プロジェクト概要

Binderは技術文書作成向けの実験的なデスクトップMarkdownエディタ。**Wails v3**（Go + React）でデスクトップアプリケーションを構築している。コンテンツはローカルgitリポジトリにファイルとして保存され、メタデータはCSVベースのSQLテーブル（csvq）で管理される。

同一リポジトリに軽量版の **Binder Lite**（git管理・DBなしの単体Markdown/Mermaidエディタ、`_cmd/lite/`）も含む。

## 詳細ドキュメントの場所

このファイルには全体像と必須ルールのみを置く。詳細は以下を参照する（ネストした AGENTS.md は該当ディレクトリのファイルを扱う際に自動で読み込まれるが、計画段階では能動的に Read してよい）。

| トピック | 参照先 |
|---|---|
| DB・ドメインエンティティ・マイグレーション・DAO生成 | `db/AGENTS.md` |
| fsパッケージ（パス規約・コミット/署名・Status・マージ） | `fs/AGENTS.md` |
| apiパッケージ（メソッド規約・ファイル別責務） | `api/AGENTS.md` |
| バインダーレベルマイグレーションの追加方法・各バージョンの移行内容 | `setup/convert/AGENTS.md` |
| Binderフロントエンド構成・テスト構成 | `_cmd/binder/frontend/AGENTS.md` |
| Binder Lite（アーキテクチャ・機能・タブ構造） | `_cmd/lite/AGENTS.md` |
| 共有エディタコンポーネント・オートコンプリート | `_cmd/shared/frontend/AGENTS.md` |
| ユーザ向けエラー（MessageError / userError / parseError） | `_docs/skills/binder-user-error/SKILL.md` |
| テーマ・言語・i18n（CSS変数・翻訳キー・settings.T） | `_docs/skills/binder-i18n-theme/SKILL.md` |
| バージョン変更手順 | `_docs/skills/binder-version-up/SKILL.md` |
| プラグイン（marked拡張）・ルートファイル（README等） | `_docs/skills/binder-plugin-rootfile/SKILL.md` |
| marked バージョン移行計画（0.14.0互換基盤→0.15.0/0.16.0でバンドル更新）・プラグイン互換設計 | `_docs/marked-migration.md` |
| mermaid 12 移行計画（0.17.0 で同梱版を更新・12 の破壊的変更・theme/look/layout の優先順位・残作業） | `_docs/mermaid12-migration.md` |
| mermaid 13 移行計画（同梱は 12.4.1。13 は URL の指定で 13 の見た目のまま使う方針・残りの段階・13 の破壊的変更・12.1.0 との描画比較・同梱の形の案・HTML ラベル・公開した .svg を XML にする直し・リリースノートの下書き） | `_docs/mermaid13-migration.md` |
| 読み取り専用で開く（別の Binder が開いているバインダー。開くときに書いているもの・書き込みを止める 2 段・画面で出さないもの・決めたこと・実装で変えたこと） | `_docs/readonly-open.md` |
| AI による編集（チャット画面は持たず外のエージェントに任せる方針・「開いている」印の穴と対策・外部の変更の知らせ・記録が細切れで戻す点が分からない問題（作業の印 Binder-Work と履歴で畳む見せ方・人の取り込みもまとめる）・MCP サーバ binder-mcp の設計と作ったこと・画面から CLI のエージェントを起動して頼む案とアプリの中の MCP を後にする理由・AI アシスタントを幾つも持ってバインダーで選ぶ・会話のウィンドウを閉じても続ける（やり取りの記録）・ファイルを渡す（写して渡す・${dir}）と発言・コードブロックのコピー・テンプレートを MCP で読み書きし関数の説明を `functions` で引く・ほかの CLI（Codex・Copilot・Gemini）に対応する案） | `_docs/ai-editing.md` |
| binder-mcp を試す（ビルド・aibow / Claude Code / Claude Desktop への足し方・頼み方・結果の確かめ方・うまくいかないとき） | `_docs/binder-mcp.md` |
| 構造の改善の残り（エディタ本体の分割など。済んだもの・実機で確かめること・進め方の案） | `_docs/structure-improvements.md` |
| 操作の途中で失敗したときに戻す案（CSV・実体ファイル・git のずれ・DB のトランザクション・ブランチに載せない仮コミットで戻す「ブランチトランザクション」。考え方だけで未実装） | `_docs/binder-transaction.md` |
| モバイル版の案（端末で完結するメモ帳で GitHub をつなげば共有できる・入口 2 つ・データは Binder で手触りは Lite・記録を自動にする・取り込めるなら自動で衝突したときだけ自分のブランチへ逃がす同期・Go のコアを端末で動かし画面は WebView・Wails v3 mobile と gomobile・認証・モバイルで外すもの（cgo の要る WebP 変換など）・動作確認の段階と端末向けクロスコンパイルの結果。構想だけで未実装） | `_docs/mobile.md` |
| フロントエンドの高速化（点滅対策・打鍵時の再描画・バインダーを開くときの mermaid と git status・起動時のフォント名の一覧と要らない呼び出し・ウィンドウの入口の分割（vite の 500kB の警告）で済んだもの・決めたこと・残りの候補・起動の JS より前の内訳（Go の現地時刻・WebView2・Wails の取り消しの準備）・DevTools の `runtime` の見方と起動の内訳を含む測り方） | `_docs/frontend-performance.md` |
| macOS の署名・notarization（Gatekeeper対策・必要なSecrets・検証手順） | `_docs/macos-signing.md` |
| 公開HTMLのデザイン構造（layout/content テンプレート・テンプレートに渡るデータ・CSSアセット・プレビューと公開の差） | `_docs/publish-design.md` |
| 公開サイトの国際化（ja/en の設計案比較・未決定の検討メモ） | `_docs/site-i18n.md` |
| 公開サイトのルートに置くファイル（robots.txt / .nojekyll / CNAME = alias 先頭 `/` のアセット）と 404 ページ（alias `/404` のノート・URL の基準・プレビューサーバ） | `_docs/site-root-files.md` |
| 配布するユーザ向けスキル（バインダー＝データディレクトリを編集する。アプリ本体の開発には使わない） | `_docs/skills/binder-organize/SKILL.md` |
| Wails v3 一般（セットアップ・移行・ログ・Bindings） | Skill: `wails3` |

`_docs/skills/` にはスキル形式の手順書を置く。特定のエージェントに依存しない参考資料として置いており、
内容の更新は `_docs/skills/` 側で行う。エージェント固有のスキル置き場（`.claude/skills/` 等）で使いたい場合は、
手元でリンクやコピーをするだけにし、そちらはコミットしない。

- アプリ本体の開発用: `binder-user-error` / `binder-i18n-theme` / `binder-version-up` / `binder-plugin-rootfile`。トピックに該当する作業の前に Read する
- ユーザへ配布する用: `binder-organize`（README.md の Skills から案内している）。バインダーを編集するスキルで、アプリ開発には使わない

## ビルド・開発コマンド

### 前提条件
- Go 1.26+（ルート・`_cmd`・`_cmd/gen`・`_cmd/preset`・`_cmd/binder`・`_cmd/lite`・`_cmd/mcp` の go.mod はすべて 1.26.0。CI が使う版は `.github/variables` の `GO_VERSION`）
- Node.js + npm
- Wails v3 CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`)
- Task (`go install github.com/go-task/task/v3/cmd/task@latest`)

OS固有のビルド依存（Wails v3 は cgo で各OSのネイティブWebViewをリンクする）。
`wails3 doctor` で不足を確認できる。ユーザ向けの記載は README.md にある。

| OS | ビルドに必要なもの |
|---|---|
| Linux | `build-essential` `pkg-config` `libgtk-4-dev` `libwebkitgtk-6.0-dev` `libayatana-appindicator3-dev` `librsvg2-dev`（Ubuntu 24.04 / Debian 13以降。CIと同じ構成 → `.github/workflows/release.yml`） |
| macOS | macOS 12.0+ と Xcode Command Line Tools（`xcode-select --install`）。署名・notarize には `xcrun notarytool` |
| Windows | WebView2 ランタイム（Windows 11 はプリインストール） |

実行時（配布物を動かすだけ）に必要なものは別。Linux は `libgtk-4-1` `libwebkitgtk-6.0-4`、
macOS は 12.0+、Windows は WebView2 ランタイム。
**リリースzipは `wails3 build` の素のバイナリを固めているだけで deb/rpm ではないため、
`_cmd/binder/build/linux/nfpm/nfpm.yaml` の `depends` は配布物に効かない**（実行時依存の告知先は README.md のみ）。

### 開発・ビルド
```bash
# 開発モードで起動（_cmd/binder/ から実行。Lite は _cmd/lite/ から同じコマンド）
cd _cmd/binder && task dev

# プロダクションビルド
cd _cmd/binder && task build

# Wails v3 フロントエンドバインディング再生成
cd _cmd/binder && wails3 task common:generate:bindings

# DAO再生成（db/model/*.go 変更時、リポジトリルートから実行）
go run ./_cmd/gen/main.go

# バインダーを新規作成のテンプレートとして書き出す（リポジトリルートから。詳細は _cmd/README.md）
go run ./_cmd/preset/main.go -from <バインダー> -builtin blog

# バージョン変更（詳細・注意点は _docs/skills/binder-version-up/SKILL.md）
go run ./_cmd/version.go 0.0.0
```

`_cmd/` の中身（各ディレクトリ・スクリプトが何か）は `_cmd/README.md` に一覧がある。足したり消したりしたらそこも直す。
`_cmd/` 直下の `*.go`（`version.go`・`install.go`）は、
それぞれが `main()` を持つ 1 ファイル完結のスクリプト。`go run ./_cmd/<ファイル>.go` のようにファイルを指定して動かす
（`_cmd` をパッケージとして `go build` / `go vet .` はできない）。`_cmd`・`_cmd/gen`・`_cmd/preset`・`_cmd/binder`・`_cmd/lite`・`_cmd/mcp` は
それぞれ別モジュール（`module main` + `replace binder`）で、ルートの `go test ./...` の対象には入らない。
`_cmd/gen`・`_cmd/preset` はルートから `go run ./_cmd/<名前>/main.go` とファイルを指定して動かす（`go run ./_cmd/<名前>` は別モジュールなので通らない）。
ルートの go.mod で依存を上げたら、`_cmd/gen`・`_cmd/preset` でも `go mod tidy` を掛けて揃える
（`_cmd` 直下のスクリプトは今は標準ライブラリだけを使う。binder のパッケージを import するものを足したら `_cmd` でも掛ける）。

### ローカルデプロイ（個人用・任意）

手元でビルドしたものを普段使う場所へ入れるタスク。`_cmd/binder/Taskfile.yml`・`_cmd/lite/Taskfile.yml`・`_cmd/mcp/Taskfile.yml` は
`Taskfile.local.yml` を `optional: true` で読み込むので、置いた人にだけ `local:` のタスクが増える（無くても他のタスクは動く）。
`Taskfile.local.yml` は git 管理外で、使う人が `_cmd/binder/`・`_cmd/lite/`・`_cmd/mcp/` に置く（中身は同じでよい）。
binder-mcp は Wails のアプリではないが、`wails3 build` は読み込む側の `build` タスクを呼ぶだけなので（`_cmd/mcp` では `go build`）、同じ中身で動く。
ひな形はリポジトリに置いていない。wails3 の local-deploy の標準テンプレートを元に、このリポジトリでは次のように変えている:

- `build-info` は版が共通なので両アプリの `update build-assets` を CI（versionup.yml）と同じフラグで行い、nfpm.yaml の homepage を直す（Windows に sed は無いので PowerShell）
- `version.go` と同じくリポジトリルートで動かし（`dir: ../..`）、コミットの対象は両アプリのビルド情報のファイルと `_cmd/mcp/version`（`version.go` が一緒に書き換える）。アイコン（`icons.icns` / `icon.ico`）は入れない
- `TAG_VERSION` の既定は `"false"`（タグは CI が打つ）
- `install`・`deploy` のビルドは `wails3 build LOCAL=true`。リリース済みの版のままなら patch を 1 つ上げた版で、`+Local` とコミットを埋め込む
  （`version` ファイルは書き換えない。Dev も次の版で動く。仕組みは `_cmd/README.md` の `buildinfo.go`）

```bash
cd _cmd/binder   # Lite は _cmd/lite、binder-mcp は _cmd/mcp
wails3 task local:install                       # ビルドしてコピーするだけ（版上げ・コミットはしない）
wails3 task local:deploy                        # patch の自動 bump → ビルド情報の反映 → ビルド → ビルド情報のコミット → コピー
wails3 task local:build-info                    # ビルド情報の反映だけ（version.go と両アプリの update build-assets。CI と同じフラグ）
wails3 task local:install DEPLOY_DEST="D:/tmp"  # コピー先を変える（既定は %LOCALAPPDATA%/Programs/<APP_NAME>）

# Binder・Lite・binder-mcp の local:install を続けて（リポジトリルートから。Binder → Lite → binder-mcp の順）
go run ./_cmd/install.go
go run ./_cmd/install.go -only mcp              # 1 つだけ（binder / lite / mcp）
```

- `_cmd/install.go` は、残りの引数（`KEY=VALUE`）をどの task へもそのまま渡す。1 つが失敗しても、残りは動かしてから結果を並べ、失敗があれば exit 1。
  `Taskfile.local.yml` が 1 つでも無ければ、どれも動かさずに止める。ワークツリーでも止める（`git rev-parse` の `--git-dir` と `--git-common-dir` が違うとき）

- 普段は `local:install` を使う。起動中のアプリは止めてから上書きする（binder-mcp も止めるので、つないでいたエージェントはつなぎ直す）
- `local:deploy` は、`v` + 今の版のタグ（= CI がリリース済み）があれば patch を上げる（`go run _cmd/version.go -auto`）。
  版は Binder と Lite で共通なので、どちらで deploy しても両アプリのビルド情報を反映し、そのファイルだけをコミットする
  （作業中の他の変更は巻き込まない）。タグは versionup.yml が打つので手元では打たない（`TAG_VERSION` の既定は `false`）。
  上げた版は、`main` へマージしたときに CI がそのままの番号でリリースする。リリース後は `git fetch --tags` しておくと次の deploy で上がる
- Binder・Lite は `wails3 build` を通すので `npm install` が走ることがある（package.json が変わったとき・初回）。**ワークツリーでは実行しない**（Junction を壊す。下の「ワークツリー開発の必須手順」）
- 共有の Taskfile.yml から `local:` のタスクを呼ばない（置いていない環境で落ちる）

### テスト
```bash
# 全Goテスト実行
go test ./...

# パッケージ単位・単一テスト
go test ./fs/...
go test ./fs/ -run TestAssetRead

# フロントエンドテスト実行
cd _cmd/binder/frontend && npx vitest run

# ファイルダイアログの結果を揃える部分（_cmd は別モジュールなのでルートの go test ./... に入らない）
cd _cmd/binder && go test ./dialog
cd _cmd/lite && go test ./dialog

# Lite の起動中のプロセスへファイルを渡す部分（Windows の名前付きパイプ）
cd _cmd/lite && go test ./ipc
```

`_cmd` の各モジュールは名前が `main` なので、`package main` に置いたテストはビルドできない（`cannot import "main"`）。
テストしたい部分は `dialog` / `ipc` のようにサブパッケージへ分ける。

ファイルダイアログ（`Dialog.OpenFile()` / `SaveFile()`）の結果は、必ず `dialog.Path`（`_cmd/binder/dialog` / `_cmd/lite/dialog`。同じものが 2 つある）を通す。
Wails v3.0.0 では Windows だけ、取り消すと `cancelled by user` のエラーが返る。`dialog.Path` はこれだけを空文字にし、ほかのエラーはそのまま返す
（「結果が空ならエラーを捨てる」と書くと、ダイアログが開けなかったような本当のエラーまで黙って消える）。Wails を上げたら、Windows で 1 回取り消して確かめる。

**テスト実行は必須**: Go・フロントエンドいずれの変更でも、コミット前に関連テストを実行してパスを確認すること。全テストがパスする状態を維持する。テストが壊れたまま放置しない。

## アーキテクチャ

### レイヤー構成

```
Reactフロントエンド (JSX, MUI, Vite)
    ↓ Wails v3 バインディング (frontend/bindings/binder/api/app.js)
api/ — Go APIレイヤー（App構造体をWails v3 Serviceとしてバインドし、JSにメソッドを公開）
    ↓
ルートパッケージ (binder.go, note.go, diagram.go 等) — コアビジネスロジック（Binder構造体）
    ↓
db/  — CSVベースのSQLデータベース（csvq-driver）、DAO
fs/  — Gitバックのファイルシステム（go-git）、ファイルI/O、コミット管理
    ↓（db と fs は並び。互いを import しない）
entity/ — バインダーの中身を表す型と定数（Note・Diagram・Asset 等）。全層から使い、何も import しない
```

### 主要な型

- **`Binder`** (binder.go) — 中心的なオーケストレータ。FileSystem、DB、HTTPサーバーへの参照を保持。ライフサイクル: `Load()` → 使用 → `Close()`。開いている間は `.git/binder-open.lock` にロックを掛け、外部のツールに「開いている」ことを示す（`fs/AGENTS.md`）。`Load()` 時に整合性修復（`RunDoctor`、doctor.go: structures ↔ 実体テーブル ↔ 実体ファイルのズレを検査・修復）を自動実行する。修復した内容は `TakeDoctorReport()` で一度だけ取り出せ、フロントが開いた直後にスナックバーで知らせる（`app/doctorReport.js`）。
  同じく `Load()` 時に、前に閉じたあとの外部の記録（`.git/binder-last.json` と比べる）を集め、記録されていない `db/*.csv`・`binder.json` を記録する（external.go。`TakeExternalReport()`。`_docs/ai-editing.md` の穴 3）。知らせは Doctor と 1 つにまとめる
  別の Binder が開いているバインダーは `LoadReadOnly()` で読み取り専用で開ける（ロックを取らず、何も書かない。`_docs/readonly-open.md`）
- **`Repository`** (repository.go) — バインダーを開かずに（DB を読まずに）リポジトリへ直接行う操作。取り込み（`Merge` / `ApplyMergeResolution`。取り込み元のバージョン確認とその場での移行を含む）・復元・ブランチ・履歴の整理。作業ツリーや pack を丸ごと入れ替える操作は DB を開いたままできないので、`api.App` がバインダーを閉じてからこれを使い、開き直す（`api/AGENTS.md` の `runClosed`）。移行に失敗して開けないバインダーの履歴・ブランチ操作（`*ByPath`）もここ
- **`api.App`** (api/api.go) — Wails v3 の Service として登録される構造体。初期化（`Setup()`）は Wails の Service ライフサイクルとは独立しており、`main()` から直接呼び出される。フロントエンドからのメソッド呼び出しを受け、`Binder`に委譲
- **`Window`** (_cmd/binder/window.go) — Wails v3 の第2 Service。ウィンドウ操作（サイズ変更・移動・最小化・最大化）を担当
- **`shared.Shared`** (api/shared/shared.go) — Binder/Lite 共通の第3 Service。テーマ・言語・フォント一覧の取得。Lite からも使うので `binder`（ルート）・`db`・`fs` を import しない
- **`mcptool`** (mcptool/) — バインダーを MCP のツールとしてエージェントに見せる層（`_docs/ai-editing.md` の「MCP サーバにする場合」）。つなぎ方を知らず、`Register` で `*mcp.Server` に載せる。中身は `binder.Binder` のメソッド。exe は `_cmd/mcp`（`binder-mcp`。stdio。外のチャットツール向け）。開いている間の印に `tool = binder-mcp` を入れ（`fs.SetOpenTool`。exe が起動したときに呼ぶ）、閉じるときに `binder-last.json` を書かない。
  Binder の AI アシスタントは exe を使わず、同じツールをアプリの中で HTTP で立てる（`api/agent_mcp.go`。印の持ち主は `binder-ai-assistant`）
- **`setup/defaults`** — テーマ・言語・Lite のプレビュー・同梱プラグインを `~/.binder` へ配置する（アセットは `setup/defaults/_assets/`）。Binder（`setup` 経由）と Lite が使う。`settings` と `log` だけに依存する。バインダーの作成・移行は `setup` 側（アセットは `setup/_assets/`）
- **`fs.FileSystem`** (fs/fs.go) — go-gitリポジトリのラッパー。全コンテンツ変更はここを経由し、gitコミットされる
- **`fs.BinderMeta`** (fs/meta.go) — `binder.json` の読み書きを担当。アプリバージョン・name・detail を保持。`Schema` フィールドは後方互換用（非推奨）
- **`db.Instance`** (db/db.go) — csvqを使用したCSVファイルへのSQLインターフェース。テーブル: notes, diagrams, assets, templates, structures
- **`internal.Version`** (internal/version.go) — セマンティックバージョンのパース・比較。`NewVersion(buf)`, `Lt()`, `Gt()`, `Eq()` 等
- **`settings`の i18n 機能** (settings/languages.go) — Go側UI文字列の翻訳。`InitI18n(code)` / `T(key)` 等（`_docs/skills/binder-i18n-theme/SKILL.md` 参照）

### Wails v3 固有の注意点

- `api.App` は `application.NewService(app)` で登録されるが、`ServiceStartup` インターフェースは実装していない。初期化は `main()` から `app.Setup()` を直接呼ぶ
- アプリ取得: サービス内から `application.Get()` で `*application.App` を取得
- ウィンドウ作成: `app.Window.NewWithOptions(opts)` / ダイアログ: `app.Dialog.OpenFile()...` / ブラウザ: `app.Browser.OpenURL(url)`
- フロントエンドバインディング: `frontend/bindings/binder/api/app.js`（Goパッケージパスに対応、手動編集不可）
- ビルド設定: `_cmd/binder/Taskfile.yml` + `_cmd/binder/build/config.yml`（Wails v2 の `wails.json` は無い）
- バージョン: `_cmd/binder/main.go` が `//go:embed version` で `_cmd/binder/version` ファイルからバージョン文字列を取得

### データフロー

全ての変更操作（ノート・ダイアグラム・アセットの作成/編集/削除）は以下のパターンに従う:
1. フロントエンドがWailsバインディング経由で`api.App`のメソッドを呼び出す
2. `api.App`が`Binder`のビジネスロジックに委譲する
3. `Binder`が`fs`でファイルシステムに書き込み、`db`でメタデータを更新する
4. `fs`が変更をgitコミットする
5. JSONレスポンスをフロントエンドに返す

例外: ルートファイル（`_docs/skills/binder-plugin-rootfile/SKILL.md`）は保存時にコミットせず、未記録一覧から記録する。

### 設定

ユーザー設定はホームディレクトリの`binder/setting.json`に保存（ウィンドウ位置、git設定、外観）。`settings/`パッケージで管理。

## UI用語

UIではGit用語を隠蔽し、ユーザーフレンドリーな表現を使用する。
コード内部の変数名・イベント名・ファイル名は元の語（`commit` / `merge` / `push` 等）のまま維持し、
言語ファイル（`setup/defaults/_assets/languages/`）の表示ラベルのみ置き換える:

- **コミット → 記録**（Record） / **未コミット → 未記録**（Unrecorded）
- **マージ → 取り込み**（Bring In）。`share.*` 配下
- **Push → 送信**（Send）。全体送信と公開データ（docs/）のみ送信の2種
- **GC → 不要データの削除**。`overallHistory.gc*` 配下

「Git」というラベル自体もUIには出さない（バインダー設定のタブは「個人情報設定」= `binder.userInfo`）。

## 主要な操作の導線

- **左メニュー**（`app/Menu.jsx`）— Binder表示 / 検索 / テンプレート設定 ｜ AI アシスタント（コマンドを設定したときだけ）｜ 未記録一覧 / 未公開一覧(Publish) ｜ 履歴 / バインダー設定
- **履歴** — 全体履歴・ブランチ操作・取り込みをまとめた画面。アプリ内モーダル（`BranchHistoryModal`）と別ウィンドウ（`OverallHistoryApp`）があり、右ペインは `OverallHistoryRight` で共用する。
  バインダー未オープン（`binderPath` 指定）では取り込みタブを出さない — `MergeFromLocal` / `MergeFromRemote` / `RemoteList` に `ByPath` 版が無いため
- **未公開一覧(Publish)** — 公開データの生成（`GenerateForm`）と送信（`SendForm`）をタブで並べる。生成後は閉じずに送信タブへ切り替わる。
  テンプレート一括公開・下層公開で開いた場合は生成のみが目的のため送信タブを出さない

## ワークツリー開発の必須手順

ワークツリーを作成したら、**他の作業より先に**以下を順番に実行すること。

### 1. node_modules の Junction 作成（必須・最優先）

ワークツリーには node_modules が存在しない。メインリポジトリの node_modules への Junction を作成する。

```powershell
# binder
New-Item -ItemType Junction -Path "_cmd\binder\frontend\node_modules" -Target "D:\Go\Projects\binder\_cmd\binder\frontend\node_modules"
# lite
New-Item -ItemType Junction -Path "_cmd\lite\frontend\node_modules" -Target "D:\Go\Projects\binder\_cmd\lite\frontend\node_modules"
```

**禁止: ワークツリー内での `npm install`**。Junction が実体ディレクトリに上書きされ、メインリポジトリ側の node_modules を破壊する。

Junction の安全な解除は `cmd /c rmdir <link>`。`Remove-Item -Recurse` はリンク先の実体を削除する危険があるため使わない。

### 2. フロントエンドバインディング生成（必須）

```bash
cd _cmd/binder && wails3 task common:generate:bindings
```

Go API やフロントエンドを触る作業では、バインディングがないとビルドもテストも通らない。API 変更を行った場合はその都度再生成する。

**注意: `api/` を変えても task が生成を飛ばすことがある**。`generate:bindings` は `_cmd/binder/` 配下のファイルしか見ていないため、ルートの `api/` だけを変えると「up to date」で何もしない。API を足した・変えたときは `_cmd/binder` で生成コマンドを直接実行し、`frontend/bindings/binder/api/app.js` に出たことを確かめる。

```bash
cd _cmd/binder && wails3 generate bindings -f '' -clean=true
```

生成のあとで `_cmd/binder/go.sum` が書き換わることがある（`go mod tidy` が走るため）。作業と関係なければコミットに含めない。

**禁止: バインディングのコミット**。`_cmd/binder/frontend/bindings/` は `.gitignore` 対象の生成物であり、`git add` や `git add -f` でステージングしてはならない。バインディングはローカルでのビルド・テスト用に生成するもので、各環境で都度生成される前提。

### 注意: task dev と Junction

`wails3 dev`（`task dev`）の Taskfile は `install:frontend:deps` ステップで `npm install` を実行するため、Junction が削除される。dev 実行後に再度 Junction が必要な場合は作り直すこと。ただし `wails3 dev` は bindings を自動生成するため、dev 時の bindings 不足は問題にならない。

## コーディング規約

- エラーラッピングは`golang.org/x/xerrors`を使用（`xerrors.Errorf("context: %w", err)`）
- ロギングは `log/` パッケージ（`binder/log`）から出す（標準の `log`・`slog`・wenteasy/log を直接使わない）。`log/` の中身は [`github.com/wenteasy/log`](https://github.com/wenteasy/log)（ハンドラ・日ごとのファイル）
  - 書き方は 2 つで混ぜない: `log.Info("保存しました", "path", p)`（slog と同じメッセージ + キーと値）と `log.Infof("失敗:\n%+v", err)`（printf）。`log.Info` に書式を渡すと整形されない
  - ほかに `log.PrintTrace(log.Func(...))` / `log.PrintStackTrace(err)` / `defer log.NoneStop()`
  - ログは `os.TempDir()\binder\binder_<日付>.log`（環境変数 `BINDER_LOG_DIR` で変えられる。試しに起動するときは普段のログと混ぜない）。フォルダは共通で、ファイルはアプリごとに分ける（Lite は `binder-lite_<日付>.log`、binder-mcp は `binder-mcp_<日付>.log`。`log.Options.Prefix` に `log.FilePrefix` / `LiteFilePrefix` / `MCPFilePrefix` を渡す。異常終了の記録も同じ頭で分かれる）。開発中（`wails3 dev`）はコンソールにも出る。古いログの片付けは wenteasy/log の `RollingFileWriter` に任せている（最初に書いたときと日付が変わったときに別の goroutine で動く）。3 日（`log.DefaultCompressDays`）より古いものは `.log.gz` に圧縮し、90 日（`log.DefaultKeepDays`）より古いものは消す。頭に `binder_` の無い旧形式のファイルと、空の `<頭>_crash_pid*.log`（自分のアプリのもの）だけは `log.Init` が消す
  - 拾われなかった panic は同じフォルダの `binder_crash_<日時>.log` に残る（`log.CatchCrash`。書いている間は `binder_crash_pid<ID>.log`。Lite は `binder-lite_crash_...`）
- `log/` の作り方の決まりごとの正は wenteasy/log の README「使う側のやり方（自分の log パッケージを作る）」（ひな形・よくある間違い）。`log/` はそのひな形（アプリだけの形。`SetLogger` は持たない）に揃えている。残りは `log/TODO.md`
- IDはUUID v7（`github.com/google/uuid`）
- Wailsアプリのエントリーポイントは`_cmd/binder/`（アンダースコアプレフィックスに注意）
- コードベース全体に日本語コメントあり
- コミットメッセージはConventional Commits形式（`fix:`, `feat:`, `docs:`）。末尾に「Glory to mankind.」を付ける
- バインダーの中身を表す型と定数は `entity/`（`binder/entity`）に置く: `Note` / `Diagram` / `Asset` / `Layer` / `Template` / `Structure`、公開の状態（`Status`）、テンプレートの種類（`TemplateType`）、404 ページの alias（`ErrorPageAlias`）。全層から使う型なので、`entity` 自身は他の binder パッケージを import しない。`db/model/`（テーブルの行）とは別で、`db/model` の `To()` / `ConvertXxx()` が相互に変換する
- `api/json/`パッケージは画面との受け渡しの型（取り込みの結果・履歴・ツリー・設定など）。`entity` の型は同じ名前のエイリアスで見せている（`json.Note` = `entity.Note`）ので、`api` とルートパッケージは `json.Note` と書いてよい。**`db`・`db/model`・`fs`・`setup` は `api/json` を import しない**（`binder/entity` を直接使う。下の層が api 配下に依存しないため）
- DAOファイルは`_dao.go`サフィックスを使用（自動生成、手動編集不可）
- `fs`パッケージはOSファイルシステムとインメモリファイルシステム（billy）の両方をサポート（テスト用）
- セマンティックバージョン操作は`internal.Version`を使用（直接文字列比較は不可）
