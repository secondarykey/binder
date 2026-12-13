# api パッケージ（Wails v3 APIレイヤー）

`App` 構造体を Wails v3 Service として登録し、フロントエンドにメソッドを公開する薄い層。
ビジネスロジックは持たず、`a.current`（開いている `*binder.Binder`）への委譲が原則。

## App 構造体と初期化（api.go / setup.go）

- `App{ current, version, devMode, SearchEmitter, WindowCloser, ... }`
- `SearchEmitter` / `BinderWindowCloser` はインターフェース。Wails依存の実装は `_cmd/binder/` 側で注入する（api パッケージは wails のイベント発火・ウィンドウ操作に直接依存しない）
- 初期化フロー: `main()` が `api.New(version)` → `application.NewService(app)` で登録 → 開発モード判定後に **`app.Setup()`** を直接呼ぶ（`setup.EnsureExists()`＝アプリレベルマイグレーション含む）。Wails の `ServiceStartup` は実装していない
- `CheckCompat(dir)` / `Convert(dir)` — バインダーレベルマイグレーションの入口。panic を recover してエラーに変換する

## API メソッドの規約

新しいバインドメソッドは以下のパターンに従う:

```go
func (a *App) DoSomething(id string) (*json.Xxx, error) {
	defer log.PrintTrace(log.Func("DoSomething()"))

	rtn, err := a.current.DoSomething(id)
	if err != nil {
		log.PrintStackTrace(err)
		return nil, userError(err)  // ユーザ向けエラーへ変換（_docs/skills/binder-user-error/SKILL.md）
	}
	return rtn, nil
}
```

- 入出力のモデル型は `api/json/` を使う（`db/model` を直接公開しない）。ノートなどバインダーの中身の型は実体が `binder/entity` にあり、`api/json` がエイリアスで見せている（`json.Note`）。画面との受け渡しだけの型を足すときは `api/json` に、下の層（`db`・`fs`・`setup`）でも使う型を足すときは `entity` に置いてエイリアスを足す
- **メソッドを追加・変更したらフロントエンドバインディングを再生成する**（`cd _cmd/binder && wails3 task common:generate:bindings`）
- **公開メソッドを足したら `readonly_test.go` の分類に入れる**（読む / 書く / アプリの設定 / 開く閉じる）。入れないと `TestReadOnlyMethodsClassified` が落ちる。
  書くものは `readOnlyWriteMethods` に入れると、読み取り専用で開いたバインダーで呼んでも何も書かないことを `TestReadOnlyWritesNothing` が確かめる。
  バインダーを閉じて開き直す操作は `runClosed` を通す（読み取り専用なら閉じる前に断る）
- バインダー未オープンで呼ばれ得るメソッドは `a.current == nil` を確認する（例: `SearchBinder`）

## ファイル別の責務

- **api.go** — `App` 本体、`GetVersionInfo`、非同期検索（`SearchBinder`）、`Address` / `EnsureAddress`（HTTPサーバ遅延起動）
- **binder.go** — バインダーの Load/Create/Close/CreateRemote、公開（`Generate` / `GenerateAll` / `Unpublish*`）。`LoadBinder` はクラッシュ検出フラグ `StartupOk` の管理も行う。
  `LoadBinderReadOnly` / `IsReadOnly` は読み取り専用で開く（`_docs/readonly-open.md`）。移行が要るバインダーは `ErrReadOnlyIncompatible` で開かない。
  `LoadBinder` は切り替え前のバインダーを閉じる（フロントは切り替えで `CloseBinder` を呼ばない）。`holdOpen` は閉じて開き直す操作の間も「開いている」印を持ち続ける（`fs/AGENTS.md`）。
  `GetUnreferenced` はどこからも参照されていない図・アセット・レイヤーを返す（ルートの `unreferenced.go`。参照はノート本文・テンプレート・テキストのアセットに書いた ID か、エイリアスの公開 URL のパスで数える）。
  `TakeDoctorReport` は開いたときに知らせることを一度だけ返す（`json.DoctorReport`。整合性修復の `items` と、外部の変更の `external`。フロントは `app/doctorReport.js` で 1 つのスナックバーに出す）
- **git.go** — 記録（`Commit` / `CommitFiles` / `AutoSave`）、リモートCRUD・Push・PushDocs、マージ（`MergeFromRemote` / `MergeFromLocal` / `ApplyMergeResolution`）、履歴・復元（全体の履歴は作業を 1 件にまとめる。`GetWorkFiles` は作業全体の差。`_docs/ai-editing.md` の穴 4）、ブランチ操作、`*ByPath` 系（バインダーを開かずにディレクトリ指定で履歴操作）、クリーンアップ（`SquashHistory` / `RunGC`）。
  **`fs.Load` を直接呼ばない**。閉じたバインダーへの操作の中身は `binder.Repository`（ルートの `repository.go`）にあり、ここは次の 2 つだけを行う:
  - `runClosed(op)` — 開いているバインダーを閉じ、`binder.OpenRepository` で開いて `op` を実行し、開き直す。結果は `closedResult`（`success` / `error`＝操作が失敗・開き直せた / `reload_error`＝開き直せなかった）。取り込み・復元・ブランチ切替・履歴の整理はすべてこれを通す
  - 結果を `json.MergeResult` / `BranchResult` / `CleanupResult` に詰め替える
  
  テストは `closed_test.go`。`LoadBinder` が履歴を `setting.json` へ保存するので、`TestMain` で設定の保存先（`USERPROFILE` / `HOME`）を一時ディレクトリへ向けている。`App` にバインダーを開かせるテストを足すときは、この `TestMain` の下（`api` パッケージ内）に置く

  バインダーを開いていないときの書き込み（`RestoreToCommitByPath` / `SwitchBranchByPath`）は `binder.LockRepository` で「開いている」印を立てる
- **note.go / diagram.go / assets.go / layer.go / template.go / structure.go** — エンティティ別 CRUD・コンテンツの読み書き
- **tree.go** — 各種ツリー取得（Binder/Template/Modified/Unpublished/Published）と `MoveNode`
- **html.go** — プレビュー・公開用HTMLの生成（`CreateNoteHTML` / `Parse*`）
- **download.go** — エクスポート（docs一括・単一ノート）
- **config.go** — バインダー設定（binder.json）と git 認証情報（`GetUserInfo` / `EditUserInfo`）
- **setting.go** — アプリ設定（`settings` パッケージへの委譲）。テーマ・言語・フォント・エディタ設定等
- **agent.go** — Binder から頼む（`_docs/ai-editing.md` の「Binder から頼む」）。設定の CLI を、読み取り専用で開いたバインダーを作業フォルダにして起動し、終わるまで待つ（`RunAgent` / `StopAgent`）。起動するのはバインダーで選んだもの（無ければ既定。`settings.ResolveAgent`）。止め方は OS ごとに `agent_windows.go` / `agent_other.go`。
  1 回の頼みごとに作業の ID（`_docs/ai-editing.md` の穴 4）を作り、アプリの中の MCP の記録に付け、CLI には環境変数 `BINDER_WORK`（`AgentWorkEnv`）で渡す。
  やり取りはバインダーごとにアプリの側へ記録し（`settings.AgentConversation`）、続けるかはその記録で決める。会話のウィンドウを閉じても残り、`EndAgentConversation` で消す（`_docs/ai-editing.md` の「会話を閉じても続ける」）
- **agent_mcp.go** — アプリの中の MCP（`_docs/ai-editing.md` の「アプリの中の MCP」）。`RunAgent` の間だけ、`mcptool` を Streamable HTTP（`127.0.0.1`・その都度のポート・Bearer トークン・クロスオリジンを断る）で立て、`${mcpConfig}` にその URL とトークンを書く。
  バインダーは持ち主 `AgentToolName`（`binder-ai-assistant`）で開くので、会話の間に画面が書ける形で開くと断られる（`fs.AcquireOpenAs`）。AI アシスタントは binder-mcp（exe）を使わない
- **snippet.go** — スニペット設定の読み書き（アプリレベル、`settings` へ委譲）
- **setup.go** — `Setup` / `CheckCompat` / `Convert`
- **error.go / message.go** — `userError` / `MessageError` / `MarshalError`（詳細は `_docs/skills/binder-user-error/SKILL.md`）
- **plugin.go / app_plugin.go / rootfile.go** — プラグイン・ルートファイル・ルートファイルの雛形（`ListRootFileTemplates` / `ReadRootFileTemplate`）（詳細は `_docs/skills/binder-plugin-rootfile/SKILL.md`）

## サブパッケージ

- **json/** — API入出力用のモデル型（`db/model` とは別物。フロントエンドと受け渡す形）
- **lite/** — Binder Lite の Service（fs/db に依存しない。詳細は `_cmd/lite/AGENTS.md`）
- **shared/** — Binder/Lite 共通の第3 Service（テーマ・言語・フォント一覧）
