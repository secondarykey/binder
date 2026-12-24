# AGENTS.md

This file provides guidance to coding agents when working with code in this repository.

## プロジェクト概要

Binderは技術文書作成向けの実験的なデスクトップMarkdownエディタ。**Wails v3**（Go + React）でデスクトップアプリケーションを構築している。コンテンツはローカルgitリポジトリにファイルとして保存され、メタデータはCSVベースのSQLテーブル（csvq）で管理される。

同一リポジトリに軽量版の **Binder Lite**（git管理・DBなしの単体Markdown/Mermaidエディタ、`_cmd/lite/`）も含む。

## 詳細ドキュメントの場所

このファイルには全体像と、どの作業でも守るルールだけを置く。詳細は以下を参照する。
ネストした AGENTS.md は該当ディレクトリのファイルを扱う際に自動で読み込まれるが、計画段階では能動的に Read してよい。
各資料に何が書いてあるか（範囲）は `_docs/README.md` の索引にある。資料を足したら、この表と索引の両方を直す。

| トピック | 参照先 |
|---|---|
| DB・エンティティ・マイグレーション・DAO生成 | `db/AGENTS.md` |
| fs（パス規約・コミット/署名・Status・マージ） | `fs/AGENTS.md` |
| api（メソッド規約・ファイル別責務） | `api/AGENTS.md` |
| バインダーレベルマイグレーション | `setup/convert/AGENTS.md` |
| setup / setup/defaults | `setup/AGENTS.md` |
| mcptool（MCP のツール） | `mcptool/AGENTS.md` |
| log（書き方・置き場所・crash） | `log/AGENTS.md` |
| `_cmd` の Go（別モジュール・テスト・`dialog.Path`・OS のビルド依存） | `_cmd/AGENTS.md`・`_cmd/README.md` |
| Binder フロントエンド（構成・テスト・操作の導線） | `_cmd/binder/frontend/AGENTS.md` |
| Binder Lite | `_cmd/lite/AGENTS.md` |
| 共有エディタコンポーネント・オートコンプリート | `_cmd/shared/frontend/AGENTS.md` |
| marked・mermaid のエンジン・数式・コードの色分け・Alerts と脚注 | `_cmd/shared/frontend/editor/engines/AGENTS.md` |
| 主要な型の詳しい説明 | `_docs/architecture.md` |
| ローカルデプロイ（個人用・任意） | `_docs/local-deploy.md` |
| ユーザ向けエラー | `_docs/skills/binder-user-error/SKILL.md` |
| テーマ・言語・i18n | `_docs/skills/binder-i18n-theme/SKILL.md` |
| バージョン変更手順 | `_docs/skills/binder-version-up/SKILL.md` |
| プラグイン・ルートファイル | `_docs/skills/binder-plugin-rootfile/SKILL.md` |
| marked の移行 | `_docs/marked-migration.md` |
| mermaid 12 の移行 | `_docs/mermaid12-migration.md` |
| mermaid 13 の移行 | `_docs/mermaid13-migration.md` |
| 読み取り専用で開く | `_docs/readonly-open.md` |
| AI による編集・binder-mcp・AI アシスタント | `_docs/ai-editing.md` |
| binder-mcp を試す | `_docs/binder-mcp.md` |
| 構造の改善の残り | `_docs/structure-improvements.md` |
| 失敗したときに戻す案（未実装） | `_docs/binder-transaction.md` |
| モバイル版の案（未実装） | `_docs/mobile.md` |
| フロントエンドの高速化・測り方 | `_docs/frontend-performance.md` |
| macOS の署名・notarization | `_docs/macos-signing.md` |
| 公開HTMLのデザイン構造 | `_docs/publish-design.md` |
| 公開サイトの国際化（検討中） | `_docs/site-i18n.md` |
| 公開サイトのルートに置くファイル・404 ページ | `_docs/site-root-files.md` |
| 配布するユーザ向けスキル（アプリ開発には使わない） | `_docs/skills/binder-organize/SKILL.md` |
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
- OS固有のビルド依存は `wails3 doctor` で不足を確認できる。一覧と実行時の依存は `_cmd/AGENTS.md`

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

# 版上げ・ビルド情報の反映・コミット（patch +1。minor / major / 0.0.0 も書ける。タグは CI が打つ。詳細は _docs/skills/binder-version-up/SKILL.md）
go run ./_cmd/build.go versionup

# 手元の常用の場所へ入れる（コピー先は git 管理外の _cmd/local.env。詳細は _docs/local-deploy.md）
go run ./_cmd/build.go install
```

`_cmd/` の中身は `_cmd/README.md` に一覧がある（足したり消したりしたらそこも直す）。
`_cmd` 配下は別モジュールでルートの `go test ./...` に入らない。`_cmd` 直下のスクリプトの動かし方・`go mod tidy` の揃え方は `_cmd/AGENTS.md`。

`_cmd/build.go` のほかのサブコマンド（`version`・`sync`・`check`・`dist`・`audit`）は `_cmd/README.md`。
`install`・`dist`・`audit` は**ワークツリーでは動かない**（`wails3 build` の `npm install` が Junction を壊すので、build.go が止める）。
リリースは、版を上げた PR に `release` のラベルを付けて `main` へマージする（CI がタグを打ち、ビルドしてリリースの下書きを作る）。

### テスト
```bash
# 全Goテスト実行
go test ./...

# パッケージ単位・単一テスト
go test ./fs/...
go test ./fs/ -run TestAssetRead

# フロントエンドテスト実行
cd _cmd/binder/frontend && npx vitest run
```

`_cmd` の Go（`dialog` / `ipc`）のテストは `_cmd/AGENTS.md`。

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

詳しい説明（`Binder` の `Load()` で行う修復・外部の記録の取り込み・読み取り専用など）は `_docs/architecture.md`。

- **`Binder`** (binder.go) — 中心的なオーケストレータ。ライフサイクル: `Load()` → 使用 → `Close()`。開いている間は `.git/binder-open.lock` にロックを掛ける
- **`Repository`** (repository.go) — バインダーを開かずに（DB を読まずに）リポジトリへ直接行う操作（取り込み・復元・ブランチ・履歴の整理）
- **`api.App`** (api/api.go) — Wails v3 の Service。初期化（`Setup()`）は `main()` から直接呼ぶ。`Binder`に委譲
- **`Window`** (_cmd/binder/window.go) — 第2 Service。ウィンドウ操作
- **`shared.Shared`** (api/shared/shared.go) — Binder/Lite 共通の第3 Service。`binder`（ルート）・`db`・`fs` を import しない
- **`mcptool`** (mcptool/) — バインダーを MCP のツールとしてエージェントに見せる層
- **`setup/defaults`** — テーマ・言語・同梱プラグインなどを `~/.binder` へ配置する。`settings` と `log` だけに依存する
- **`fs.FileSystem`** (fs/fs.go) — go-gitリポジトリのラッパー。全コンテンツ変更はここを経由し、gitコミットされる
- **`fs.BinderMeta`** (fs/meta.go) — `binder.json` の読み書き
- **`db.Instance`** (db/db.go) — csvqを使用したCSVファイルへのSQLインターフェース
- **`internal.Version`** (internal/version.go) — セマンティックバージョンのパース・比較
- **`settings`の i18n 機能** (settings/languages.go) — Go側UI文字列の翻訳（`InitI18n(code)` / `T(key)` 等）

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

左メニュー・履歴・未公開一覧などの画面の導線は `_cmd/binder/frontend/AGENTS.md` の「主要な操作の導線」。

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
- ロギングは `log/` パッケージ（`binder/log`）から出す（標準の `log`・`slog`・wenteasy/log を直接使わない）。
  書き方は `log.Info("保存しました", "path", p)`（メッセージ + キーと値）と `log.Infof("失敗:\n%+v", err)`（printf）の 2 つで、混ぜない（`log.Info` に書式を渡すと整形されない）。
  ログの置き場所・片付け・crash ログ・`log/` の作り方は `log/AGENTS.md`
- IDはUUID v7（`github.com/google/uuid`）
- Wailsアプリのエントリーポイントは`_cmd/binder/`（アンダースコアプレフィックスに注意）
- コードベース全体に日本語コメントあり
- コミットメッセージはConventional Commits形式（`fix:`, `feat:`, `docs:`）。末尾に「Glory to mankind.」を付ける
- バインダーの中身を表す型と定数は `entity/`（`binder/entity`）に置く: `Note` / `Diagram` / `Asset` / `Layer` / `Template` / `Structure`、公開の状態（`Status`）、テンプレートの種類（`TemplateType`）、404 ページの alias（`ErrorPageAlias`）。全層から使う型なので、`entity` 自身は他の binder パッケージを import しない。`db/model/`（テーブルの行）とは別で、`db/model` の `To()` / `ConvertXxx()` が相互に変換する
- `api/json/`パッケージは画面との受け渡しの型（取り込みの結果・履歴・ツリー・設定など）。`entity` の型は同じ名前のエイリアスで見せている（`json.Note` = `entity.Note`）ので、`api` とルートパッケージは `json.Note` と書いてよい。**`db`・`db/model`・`fs`・`setup` は `api/json` を import しない**（`binder/entity` を直接使う。下の層が api 配下に依存しないため）
- DAOファイルは`_dao.go`サフィックスを使用（自動生成、手動編集不可）
- `fs`パッケージはOSファイルシステムとインメモリファイルシステム（billy）の両方をサポート（テスト用）
- セマンティックバージョン操作は`internal.Version`を使用（直接文字列比較は不可）
