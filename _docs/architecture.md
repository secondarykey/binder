# 主要な型

ルートの `AGENTS.md` の「主要な型」の詳しい説明。レイヤー構成とデータフローは `AGENTS.md` にある。

- **`Binder`** (binder.go) — 中心的なオーケストレータ。FileSystem、DB、HTTPサーバーへの参照を保持。ライフサイクル: `Load()` → 使用 → `Close()`。開いている間は `.git/binder-open.lock` にロックを掛け、外部のツールに「開いている」ことを示す（`fs/AGENTS.md`）。`Load()` 時に整合性修復（`RunDoctor`、doctor.go: structures ↔ 実体テーブル ↔ 実体ファイルのズレを検査・修復）を自動実行する。修復した内容は `TakeDoctorReport()` で一度だけ取り出せ、フロントが開いた直後にスナックバーで知らせる（`app/doctorReport.js`）。
  同じく `Load()` 時に、前に閉じたあとの外部の記録（`.git/binder-last.json` と比べる）を集め、記録されていない `db/*.csv`・`binder.json` を記録する（external.go。`TakeExternalReport()`。`_docs/ai-editing.md` の穴 3）。知らせは Doctor と 1 つにまとめる
  別の Binder が開いているバインダーは `LoadReadOnly()` で読み取り専用で開ける（ロックを取らず、何も書かない。`_docs/readonly-open.md`）
- **`Repository`** (repository.go) — バインダーを開かずに（DB を読まずに）リポジトリへ直接行う操作。取り込み（`Merge` / `ApplyMergeResolution`。取り込み元のバージョン確認とその場での移行を含む）・復元・ブランチ・履歴の整理。作業ツリーや pack を丸ごと入れ替える操作は DB を開いたままできないので、`api.App` がバインダーを閉じてからこれを使い、開き直す（`api/AGENTS.md` の `runClosed`）。移行に失敗して開けないバインダーの履歴・ブランチ操作（`*ByPath`）もここ
- **`api.App`** (api/api.go) — Wails v3 の Service として登録される構造体。初期化（`Setup()`）は Wails の Service ライフサイクルとは独立しており、`main()` から直接呼び出される。フロントエンドからのメソッド呼び出しを受け、`Binder`に委譲
- **`Window`** (_cmd/binder/window.go) — Wails v3 の第2 Service。ウィンドウ操作（サイズ変更・移動・最小化・最大化）を担当
- **`shared.Shared`** (api/shared/shared.go) — Binder/Lite 共通の第3 Service。テーマ・言語・フォント一覧の取得。Lite からも使うので `binder`（ルート）・`db`・`fs` を import しない
- **`mcptool`** (mcptool/) — バインダーを MCP のツールとしてエージェントに見せる層。詳しくは `mcptool/AGENTS.md`
- **`setup/defaults`** — テーマ・言語・Lite のプレビュー・同梱プラグインを `~/.binder` へ配置する。詳しくは `setup/AGENTS.md`
- **`fs.FileSystem`** (fs/fs.go) — go-gitリポジトリのラッパー。全コンテンツ変更はここを経由し、gitコミットされる
- **`fs.BinderMeta`** (fs/meta.go) — `binder.json` の読み書きを担当。アプリバージョン・name・detail を保持。`Schema` フィールドは後方互換用（非推奨）
- **`db.Instance`** (db/db.go) — csvqを使用したCSVファイルへのSQLインターフェース。テーブル: notes, diagrams, assets, templates, structures
- **`internal.Version`** (internal/version.go) — セマンティックバージョンのパース・比較。`NewVersion(buf)`, `Lt()`, `Gt()`, `Eq()` 等
- **`settings`の i18n 機能** (settings/languages.go) — Go側UI文字列の翻訳。`InitI18n(code)` / `T(key)` 等（`_docs/skills/binder-i18n-theme/SKILL.md` 参照）
