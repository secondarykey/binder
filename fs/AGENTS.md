# fs パッケージ（Gitバックのファイルシステム）

go-gitリポジトリのラッパー。バインダー内の全コンテンツ変更はここを経由し、gitコミットされる。
`billy.Filesystem` 抽象により OSファイルシステム（osfs）とインメモリ（memfs）の両方をサポートする（テストは `NewMemory()` を使用）。

import してよい binder パッケージは `log` と `entity` だけ（`api/json` も import しない）。`db` と `settings` は import しない（層の図では `db` と並び。
`go list -f '{{join .Imports "
"}}' ./fs | grep ^binder` で確かめられる）。必要なものは使う側から渡す（下の「コミットと署名」と `db.go`）。

## FileSystem の生成

- `New(dir)` / `NewWithBranch(dir, branch)` — git init して新規作成
- `NewMemory()` — インメモリ（テスト用）
- `Load(dir)` — 既存バインダーを開く
- `Clone(dir, url, branch, info)` — リモートからクローン。SingleBranch クローン後に fetch refspec をワイルドカードへ戻す処理を含む

## バインダー内のファイルレイアウト（path.go）

パス生成は必ず `path.go` の関数を使う（ハードコードしない）。パスは常に `/` 区切りへ正規化される（`ConvertPaths` / `convertPaths`）。

**private（編集ソース、IDがファイル名）**:
```
notes/{note_id}.md
diagrams/{diagram_id}.md
assets/{asset_id}              ← 0.2.2以降フラット構造
assets/meta/{note_id}          ← 0.4.8以降のメタファイル
layers/{layer_id}.json
templates/{template_id}.tmpl
plugins/{engine}/*.js
db/*.csv                       ← csvqテーブル（db.goがパス解決）
binder.json                    ← BinderMeta（meta.go）
user_data.enc                  ← 暗号化git認証情報（.gitignore対象）
```

**public（公開HTML、aliasがファイル名）**: `docs/`（`publishDir`、`SetPublishDirectory()` で変更可）
```
docs/index.html                ← id "index" のノート
docs/404.html                  ← alias が "/404" のノート（404 ページ）
docs/pages/{note_alias}.html
docs/images/{diagram_alias}.svg
docs/images/meta/{note_alias}  ← "/404" は "/" を外して 404
docs/assets/{asset_alias}
docs/{asset_alias から "/" を外したもの} ← alias が "/" で始まるアセット（robots.txt・.nojekyll 等）
docs/layers/{layer_alias}.svg
```

alias は公開先のパスを兼ねるため、保存時に `alias.go` で検証する（`ValidateAssetAlias` / `ValidateNoteAlias`）。
`/` で始まる alias（サイトのルート）を持てるのは、アセット（1 階層・予約名以外）と、ノートの `/404` だけ。
それ以外の `/` `\` `..` は docs の外に書き出せてしまうため拒否する（`ErrInvalidAlias` / `ErrInvalidNoteAlias` / `ErrReservedAlias`）。
予約名は `IsReservedPublicRootName`（`index.html` `404.html` `pages` `images` `assets` `layers`）。
設計は `_docs/site-root-files.md`。

## コミットと署名（git.go）

- `Commit(m, files...)` — **ユーザ署名**でコミット。バインダー固有署名（`SetUserSig`）> 既定の署名の優先順。
  既定の署名は `SetDefaultUser` で渡された関数から取る（fs は設定を読まない）。アプリの設定（`settings.Get().Git`）から取る関数を
  `setup/signature.go` の `init` が渡している。渡されていなければ名前もメールも空になる
- `AutoCommit(m, files...)` / `CommitAll(m)` — **システム署名**（"Binder System" <binder@localhost>）。自動処理・マイグレーション用
- `CommitSnapshot(m)` — システム署名で作業ツリーを丸ごと（**未追跡ファイル込み**、`add -A` 相当）コミット。更新なしなら `UpdatedFilesError`。
  `CommitAll` は go-git の `commit -a` 相当で**未追跡ファイルを拾わない**一方、
  go-git の `reset --hard` は本家 git と違い**未追跡ファイルも削除する**。
  「現状を保全して失敗したら戻す」用途（移行前スナップショット）では必ずこちらを使うこと。
  `CommitAll` を使うと、未記録のルートファイルだけがある状態で
  「`Status()` は変更ありなのにコミットするものが無い」→ 空コミットエラーになる
- `M(header, name)` — "DB {header} : {name}" 形式のコミットメッセージ生成
- ステージング: `AddFile` / `RemoveFile` / `AddDBFiles`（全CSVテーブル）/ `SchemaCommit`（スキーマ変更＋全テーブルコミット）

## Status とキャッシュ（git.go）

- `Status()` → `ModifiedFiles`（`[]*Modified{Id, Typ, Status}`）。型別フィルタ: `.Notes()` / `.Diagrams()` / `.Assets()` / `.Layers()` / `.Templates()` / `.Files()`
- `getModelType(path)` がパス先頭ディレクトリから種別（note/diagram/asset/layer/template）を判定。ルート直下のユーザーファイルは `"file"`。`db/`・`binder.json`・予約ファイル・`assets/meta/` は管理外として無視
- **blobハッシュ検証**: go-gitはWindowsでmtime不一致等により未変更ファイルを変更ありと誤検知するため、HEADのblobハッシュと実内容を比較して実変更のみ返す
- **短TTLキャッシュ（2秒）**: フルstatus＋ハッシュ比較は重いためキャッシュする。ワークツリー・インデックスを変更する操作の後は必ず `invalidateStatus()` を呼ぶこと（アプリ外のgit操作との不整合はTTLで自然解消）
- **素の git status は `worktreeStatus()` の 1 つだけ**: `Status()` も 1 件ずつの状態確認（`getStatus`）もここを通す。`w.Status()` を直接呼ばない。
  走査中に重なった呼び出しは、最後の無効化より後に始まった走査なら相乗りする（`rawCall`。開いた直後のツリーとエディタ）。
  走査中に無効化されたら、その結果はキャッシュしない（`statusGen`）

## ファイル別の責務

- **fs.go** — `FileSystem` 本体、生成、低レベルI/O（create時に自動 git add）
- **git.go** — git操作全般: リモートCRUD・`Fetch`・`MergeFFOnly`・`Push`・`PushDocs`（docs/のみの公開push）・ブランチ操作・`ResetHard(To)`・履歴（`GetOverallHistory` / `GetFileHistory` / `GetNowPatch` / `GetHistoryPatch`）・復元（`RestoreToCommit` / `RestoreFile`）
- **note.go / diagram.go / asset.go / layer.go / template.go** — エンティティ別ファイル操作（Create/Read/Write/Delete/Publish/Unpublish/Rename）。テンプレートは `AddTemplateFrame` / `StripTemplateFrame` で編集用フレームを付脱
- **rootfile.go / plugin.go** — ルートファイル・プラグイン（詳細は `_docs/skills/binder-plugin-rootfile/SKILL.md`）
- **meta.go** — `BinderMeta`（binder.json）: version / minAppVersion / name / detail / markedUrl / mermaidUrl / optimizeImage / publishOnly / publishBranch / publishSubDir / previewColorScheme。`Schema` フィールドは0.3.2未満との後方互換用（非推奨）
- **db.go** — `db/` 配下CSVテーブルのパス解決・ステージング。CSV のファイル名（`notes.csv` など）は fs が定数で持つ。`db.Tables()` と揃っていることはルートの `table_files_test.go` が確かめる
- **user.go / crypt.go** — `user_data.enc`（暗号化された `UserInfo`: git署名＋認証情報。`AuthType`: basic / token / ssh_key / ssh_agent）
- **merge.go / merge_csv.go / diff3.go** — 3-wayマージ。CSVは行単位マージ（`MergeAnalysis` / `MergeLog`）。マージ後の整合性回復: dangling parent の index直下への救済（`RepairDanglingParents`）、structure行が失われた実体ファイルの復元
- **diff.go** — 差分・パッチ生成ヘルパー
- **filehistory.go** — 1 つのファイルを変えた記録を辿る（`GetFileHistory`・`getLastCommit`）。go-git の `PathFilter` は記録ごとに全体の差を調べて遅いので使わない
- **cleanup.go** — 履歴圧縮: `GetCleanupInfo`（統計）→ squash 実行で `.git/objects` を削減
- **search.go** — 未実装スタブ
- **index_recovery.go** — `Load()` 時の gitインデックス破損検出・自動復旧（詳細下記トラブルシュート節）
- **openmark.go**（+ `openmark_windows.go` / `openmark_unix.go`）— 「開いている」印（下記）
- **lastclose.go** — 外部の変更の知らせ（`_docs/ai-editing.md` の穴 3）。`.git/binder-last.json`（前に Binder が印を下ろしたときのブランチと HEAD）、
  `CommitsSince`（そこから増えた記録。システム署名は数えない。取り込みが無ければ増えた分しか読まない）、`UnrecordedTableFiles` / `CommitUnrecordedTables`（記録されていない `db/*.csv`・`binder.json`）。
  `binder-last.json` は `ReleaseOpen` の最後で書くが、`binder.Load` が `TakeOpenStart` で開いたときの様子を取り出したとき（か比べる相手がまだ無いとき）だけ。
  バインダーを開かずに書く操作で書くと、まだ知らせていない外部の変更が消えるため
- **work.go** — 1 回の作業（`_docs/ai-editing.md` の穴 4）。`SetWork(id)` の間の記録は、メッセージの末尾に trailer `Binder-Work: <id>` が付く（`commit` / `CommitSnapshot`）。
  `ParseWork` が外し、`CommitInfo.Work` に入れる（履歴のメッセージには trailer を出さない）。`GetOverallHistoryRows` は同じ ID が続くところを 1 行にまとめて行で数える。
  `GetWorkFiles(from, to)` は作業全体の差。区切るのは `mcptool.Manager`（書けるように開いてから閉じるまで）と api の取り込み。
  取り込みは種類 `Binder-Work-Kind: merge` を添え（`SetWorkMark`）、取り込みの記録（`merge.go`）にも付ける。開き直したバインダーへは `SetPendingWork` / `TakePendingWork`（`binder.LoadAs` が取り出す）で渡す
- **readonly.go** — 読み取り専用で開く（`LoadReadOnly`）。書き込みを `ErrReadOnly` で断る `billy.Filesystem`（`readOnlyFS`）で開くので、
  ワークツリーも `.git` も一番下で止まる。billy を通らずに `os` で書く処理を足すときは、先頭で `checkWritable()` を呼ぶ（今は `merge.go` の取り込みの解決だけ）。
  エラーは `%w` で包む（`fmt.Errorf("...%+v")` で包むと `errors.Is(err, ErrReadOnly)` が届かず、画面に「異常が発生しました」が出る）

## 「開いている」印（openmark.go）

アプリがバインダーを開いている間、`.git/binder-open.lock`（OS のファイルロックを掛けたまま開いておく）と
`.git/binder-open.json`（pid / host / app / openedAt。表示用）を置く。外部のツール
（`_docs/skills/binder-organize` の Preflight / Validate）が、ロックファイルを排他で開けるかどうかで
アプリが開いているかを判定する。go-git は `.git/index` を lock ファイル無しで書くため、`index.lock` では判定できない。

- `IsOpenedElsewhere(dir)` — 別のプロセスがロックを持っているか。印を立てずにロックを試してすぐ外す（ロックファイルが無ければ作らない）。読み取り専用で開いているときに、相手が閉じたかを確かめるのに使う
- `AcquireOpen(dir)` / `ReleaseOpen(dir)` — 対で呼ぶ。同じプロセスの中では参照カウント（ByPath 系 API が開いているバインダーを再度 `binder.Load()` するため）。
  `AcquireOpenAs(dir, tool)`（`binder.LoadAs`）は印に持ち主を持たせる。**同じプロセスの中でも、持ち主の違う呼び出しは `ErrOpenedElsewhere`**（アプリの中の MCP〔AI アシスタント、持ち主 `binder-ai-assistant`〕が書いている間に、画面が書ける形で開かないように）。
  `IsOpenedElsewhere` は持ち主の違う印を「ほかで開いている」と答え、インデックスの自動復旧（`holdsOpen`）は持ち主の違う印では動かない
  別のプロセスがロックを持っていれば `*OpenedElsewhereError`（`Dir` と `Info` を持ち、`errors.Is(err, ErrOpenedElsewhere)` に当たる）。
  API 層はバインダーのパスを本文に入れる（`go.error.openedElsewhereAt`。バインダー一覧もパスで並んでいるため、名前ではなくパス）。
  起動時に前回のバインダーを自動で開いたときは、画面にどのバインダーかが出ていないため。`.git` が無ければ何もしない
- 立てる場所: `binder.Load()` の先頭（インデックス復旧・スキーマ修復・doctor より前）と `Binder.Close()`。
  `Load()` を通らずに書き込む API（`Convert`、`RestoreToCommitByPath` / `SwitchBranchByPath`）は自分で立てる。
  閉じて `fs.Load()` で書いてから開き直す API（復元・ブランチ切替・取り込み・履歴の整理）は `api.App.holdOpen` で間も持ち続ける
- 最後の `ReleaseOpen` で両方のファイルを消す（消せなくてもロックが外れていれば「開いていない」と判定される）
- クラッシュで残ったファイルはロックされていないので「開いている」とは判定されない（次に開くときに書き換える）
- ロックは Windows が `LockFileEx`（中身の読み取りを妨げないよう遠いオフセットの 1 バイト）、それ以外が `flock`
- **外部のツールも同じロックを持つ**: binder-organize スキル（`scripts/Lock.ps1`）は書いている間だけ同じ範囲をロックし、`binder-open.json` の `tool`（`OpenInfo.Tool`）に自分の名前を書く。
  Binder は `tool` を書かない（アプリの中の MCP は `AcquireOpenAs` の持ち主 `binder-ai-assistant` を書き、画面では「AI アシスタント」と出す）。Binder のコードでバインダーを開く別のプログラム（binder-mcp）は、起動したときに `SetOpenTool(名前)` を呼ぶと、そのプロセスが立てる印に `tool` が入る。`tool` があれば API 層は「{{tool}} が編集しています」（`go.error.openedByToolAt`）を出す。ロックの範囲を変えるとスキルとぶつからなくなるので、変えるならスキル（`OpenMarker.ps1` の `$BinderLockStart`）も直す（`_docs/ai-editing.md` の穴 1）

## トラブルシュート: gitインデックス破損（index file corrupt）

- **症状**: バインダーの全操作が「An unexpected error occurred」になる。git CLI では
  `error: index uses <文字化け> extension, which we do not understand` /
  `fatal: index file corrupt` と表示される
- **原因**: go-git はインデックス（`.git/index`）を lock ファイルや一時ファイル経由の
  リネームを使わず truncate + 直接書き込みで更新するため、書き込みの交錯・中断で壊れる。
  アプリ内の並行書き込みは `lockedStorage`（storage.go）と `gitMu`（fs.go）で防いでいるが、
  **書き込み中の電源断・プロセス強制終了・外部ツールの干渉では今後も起こりうる**
- **自動復旧（index_recovery.go）**: このプロセスが「開いている」印（`AcquireOpen`）を持っているときだけ行う。
  印を持たない `Load()`（バインダーを開かずに履歴を見る `*ByPath` の読み取り）では、別の Binder が書き直している最中の
  インデックスを読み、古い前半と新しい後半が混ざって `ErrInvalidChecksum` になることがある。それを直すと相手のインデックスを本当に壊すため。
  `Load()` 直後に一度だけ `repo.Storer.Index()` を読み、
  エラーが `plumbing/format/index` の sentinel（`ErrMalformedSignature` / `ErrInvalidChecksum` /
  `ErrUnknownExtension` / `ErrMalformedIndexFile`）に該当する場合のみ復旧する（それ以外の
  エラーでは何もしない）。壊れた `.git/index` は `.git/index.broken` に退避したうえで、
  空インデックスへ置換 → HEAD があれば `worktree.Reset(MixedReset)` で再構築する。
  HEAD が無い新規リポジトリ（unborn branch）では空インデックスのまま終える。
  処置ごとに `log.Warn` で記録し、復旧に失敗してもロード自体は継続する
  （doctor と同じ「Load 時一回だけ検査・修復」パターン。毎回自動修復するとバグを覆い隠すため不可）
- **手動復旧手順**（自動復旧が効かない場合のフォールバック）:
  インデックスは HEAD から再構築できる派生物であり、削除してもコンテンツは失われない
  1. Binder を終了し、バインダーのディレクトリで `.git/index` を削除する（念のためコピーを取っておく）
  2. `git reset` を実行する（HEAD からインデックスを再構築。ワークツリーのファイルはそのまま）
  3. 破損時に書き込まれかけたファイルが未記録として残るため、アプリを開き未記録一覧から記録する
  4. 二重操作が原因だった場合は作りかけのゴミデータ（ノート等）が残ることがあるので、確認して削除する

## エラー sentinel

- `UpdatedFilesError`（更新ファイルなし）— API層で Info 扱い（`_docs/skills/binder-user-error/SKILL.md` 参照）
- `NoUpdated`

## テスト

`go test ./fs/...`。テストは `NewMemory()`（インメモリgit）ベースで実ディスク不要。パッケージ内部へのアクセスは `export_test.go` 経由。
