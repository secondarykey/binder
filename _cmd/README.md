# _cmd

アプリの入口（Binder・Binder Lite）と、開発で使うスクリプト・生成器を置くディレクトリ。
頭の `_` は、ルートの `go test ./...` / `go build ./...` の対象から外すため（Go は `_` で始まるディレクトリを `./...` に含めない）。

`_cmd`・`gen`・`binder`・`lite`・`mcp` はそれぞれ別の Go モジュール（`module main` + `replace binder => <ルート>`）。
コマンドは特に書いていなければリポジトリルートから動かす。

| 名前 | 何か |
|---|---|
| [`binder/`](#binder) | Binder 本体のアプリ（Wails v3） |
| [`lite/`](#lite) | Binder Lite のアプリ（Wails v3） |
| [`shared/`](#shared) | Binder と Lite が共有するフロントエンドの部品 |
| [`mcp/`](#mcp) | binder-mcp（バインダーを MCP のツールとしてエージェントに見せる exe） |
| [`gen/`](#gen) | DAO（`db/*_dao.go`）の生成器 |
| [`preset/`](#preset) | バインダーを新規作成のテンプレートとして書き出す |
| [`build.go`](#buildgo) | 版上げ・ビルド情報の反映・ローカルへのインストール・配布物づくり・npm audit・exe に埋め込む版 |
| `local.env` | 個人の値（インストール先の `DEPLOY_DEST`）。git 管理外で、使う人が置く（`_docs/local-deploy.md`） |
| `go.mod` | `build.go` のためのモジュール。標準ライブラリだけを使う |

## binder/

Binder 本体。Go の入口とウィンドウ操作、React のフロントエンド、Wails のビルド設定。

| 名前 | 何か |
|---|---|
| `main.go` | 入口。設定・ログ・i18n の初期化、Service（`api.App` / `Window` / `shared.Shared`）の登録、ウィンドウの作成 |
| `window.go` | 第 2 Service の `Window`。ウィンドウの位置・大きさ、別ウィンドウ（履歴・プレビュー・検索・ログ）、ファイルダイアログ、ダウンロード、外部エディタ、クリップボード、ログの表示 |
| `dialog/` | ファイルダイアログの結果を揃える `dialog.Path`（Windows で取り消すと返るエラーを空文字にする）。テストできるようにサブパッケージにしている |
| `build_dev.go` / `build_production.go` | `isDev` の切り替え。`wails3 build` は `-tags production` を付け、`wails3 dev` は付けない |
| `version` | バージョンの実体（`main.go` が `//go:embed` で読む）。変えるのは `build.go versionup` から |
| `frontend/` | React（Vite・MUI）のフロントエンド。構成とテストは `frontend/AGENTS.md`。`frontend/bindings/` は生成物でコミットしない |
| `build/` | Wails のビルド設定（`config.yml`）と OS ごとのアセット（アイコン・`Info.plist`・`info.json`・nfpm など）。版とアプリ名は `wails3 update build-assets` で反映する |
| `Taskfile.yml` | `task dev` / `task build` など |

```bash
cd _cmd/binder && task dev     # 開発モード
cd _cmd/binder && task build   # ビルド（bin/ に出る）
```

## lite/

Binder Lite。git 管理・DB を持たない単体の Markdown / Mermaid エディタ。構成は `binder/` とほぼ同じで、詳しくは `lite/AGENTS.md`。

| 名前 | 何か |
|---|---|
| `main.go` | 入口。起動引数のファイル、すでに動いている Lite へファイルを渡すかどうか、ウィンドウの作成 |
| `window.go` | 第 2 Service の `Window`。ファイルダイアログ・新規ファイル・別ウィンドウで開く・クリップボード・ウィンドウの位置・終了 |
| `dialog/` | `binder/dialog/` と同じもの（Lite は binder 側のパッケージを import しないため 2 つある） |
| `ipc/` | 起動中の Lite へ開くファイルを渡す（Windows の名前付きパイプ `\\.\pipe\binder-lite`） |
| `build_dev.go` / `build_production.go` | `binder/` と同じ `isDev` の切り替え |
| `version` | バージョンの実体。Binder と同じ版 |
| `frontend/` | React のフロントエンド（タブ・エディタ・プレビュー） |
| `build/` / `Taskfile.yml` | `binder/` と同じ |
| `AGENTS.md` | Lite の構成・機能・決めごと |

```bash
cd _cmd/lite && task dev
```

## shared/

`shared/frontend/` に、Binder と Lite のフロントエンドが共有する部品を置く（Go のモジュールではない）。
両方の `vite.config.js` が `@shared` の別名で読む。詳しくは `shared/frontend/AGENTS.md`。

| 名前 | 何か |
|---|---|
| `frontend/editor/` | エディタの部品（`EditorArea`・検索・プレビューの `HTMLFrame`・Marked / Mermaid のエンジンなど） |
| `frontend/vendor/` | 同梱の `marked.min.js` / `mermaid.min.js` と、その版の定数（`index.js`）。Binder と Lite で 1 組 |
| `frontend/error-message.js` | Wails から返ったエラーを画面に出す文字列にする（Lite 用） |
| `frontend/file-path.js` | 2 つのパスが同じファイルかを返す（Lite のタブの重なりの判定） |
| `frontend/licenses.js` | ルートの `LICENSE` / `THIRD_PARTY_LICENSES` をビルド時に取り込む |

テストは Binder 側（`binder/frontend/src/__tests__/`）にある。

## mcp/

binder-mcp。エージェント（aibow・Claude Desktop・Claude Code など）が子プロセスとして起動し、標準入出力（stdio）でつなぐ MCP のサーバ。
ツールの中身はルートの `mcptool`。設計と決めたことは `_docs/ai-editing.md` の「MCP サーバにする場合」。

| 名前 | 何か |
|---|---|
| `main.go` | 入口。ログ（ファイルだけ。標準出力はプロトコル専用）、`fs.SetOpenTool`、`mcptool` の `Manager` とサーバを作って stdio で動かす。`-binder` で既定のバインダー |
| `version` | 版（`main.go` が `//go:embed` で読む。Binder・Lite と同じ番号で、`build.go versionup` が一緒に書き換える）。移行が要るバインダー・新しすぎるバインダーを断るのに使う |
| `Taskfile.yml` | `build` タスク（`go build`）。Wails のアプリではないが、`wails3 build` を Binder・Lite と同じように使えるようにしている。macOS 用の `sign:notarize`（Developer ID 署名と notarize。`build.go dist` が使う）もここ |

```bash
cd _cmd/mcp && wails3 build    # bin/binder-mcp.exe に出る（中身は go build -trimpath -buildvcs=false -ldflags="-w -s"）
```

**`-ldflags="-w"` は外さない**。ルートのパッケージが cgo（`chai2010/webp`）を使うので外部リンカ（MinGW）を通り、Go のデバッグ情報（DWARF）を残すと、
Windows が「この OS で実行できるアプリケーションではない」として起動しない（`binder/build/windows/Taskfile.yml` の BUILD_FLAGS と同じ理由）。
テストはルートで `go test ./mcptool/`。

## gen/

`db/model/*.go` の構造体から DAO（`db/*_dao.go`）を作る生成器。`db/model` を変えたら動かし直す。
生成した `*_dao.go` は手で直さない。

| 名前 | 何か |
|---|---|
| `main.go` | `db/model` の構造体を reflect で読み、テンプレートに流して `db/` へ書き出す（出力先は go.mod の位置で決める） |
| `dao.tmpl` | DAO のテンプレート |

```bash
go run ./_cmd/gen/main.go
```

## preset/

画面で作り込んだバインダーを、新規作成のテンプレート（`manifest.json` とファイルの組）として書き出す。
中身は `setup.ExportPreset`。組み込み（`setup/_assets/install/<種類>/`）を作り直すときは `-builtin`、
ユーザー定義（`~/.binder/install/<名前>/`。新規作成の一覧に `-name` / `-description` で出る）にするときは `-to`。

```bash
go run ./_cmd/preset/main.go -from <バインダー> -builtin blog
go run ./_cmd/preset/main.go -from <バインダー> -to ~/.binder/install/mine -name "Mine" -description "..."
```

- ID・alias・親子・兄弟の順・非公開・テンプレートの割り当て・メタ画像はそのまま写す。公開日時と履歴は写さない
- ダイアグラムのスタイルが組み込みの `shared/diagram_style.tmpl` と同じなら、写さずにそれを指す
- 同じ親の下でノート・ダイアグラム・アセットが混ざって並んでいれば、その子に `seq` を書いて順を保つ
- 写せないもの（レイヤー・ルートファイル・プラグイン・`binder.json` の設定）は書き出さずに一覧で出す
- `-builtin` は書き出し先の中身を消してから書く。差分は `git diff setup/_assets/install/` で見る

## build.go

版上げ・ビルド・インストール・配布物づくりを 1 本にまとめたもの（wails3 スキルの標準のひな形が元。ひな形との差はファイルの先頭に書いてある）。
`wails3`・`npm`・`git` はここから呼ぶ。どこから呼んでもリポジトリルートに移ってから動く。扱うアプリは先頭の `apps` の表（binder・binder-lite・binder-mcp）。

```bash
go run ./_cmd/build.go version             # 今の版（-next で次の版、-all でタグの有無と versionup で上がる先）
go run ./_cmd/build.go versionup           # 版を上げ、ビルド情報を反映してコミット（v+今の版のタグがあれば patch +1、無ければ今の版のまま反映）
go run ./_cmd/build.go versionup minor     # 最後に出した版から数えて minor を上げる（major・1.2.3 も書ける）
go run ./_cmd/build.go sync                # 版を上げずにビルド情報を反映（コミットしない）
go run ./_cmd/build.go check               # ビルド情報が version にそろっているか（CI がタグの前に使う）
go run ./_cmd/build.go install             # ビルド → 起動中のものを止める → コピー（-only <名前>・-dest <dir>。_docs/local-deploy.md）
go run ./_cmd/build.go dist                # 配布物の zip を dist/ に作る（CI の release.yml が呼ぶ）
go run ./_cmd/build.go audit               # npm audit fix → package.json・lock だけをコミット（-check は見るだけ）
go run ./_cmd/build.go ldflags -commit     # exe に埋め込む -X（Taskfile から呼ぶ）
```

- 版の実体は `binder/version`。`versionup`・`sync` が `lite/version`・`mcp/version`・両アプリの `build/config.yml`・`frontend/package.json`・`package-lock.json` へ写し、
  `wails3 update build-assets` で OS ごとのファイル（`info.json`・`Info.plist`・`nfpm.yaml` など）を作り直す。手順と注意は `_docs/skills/binder-version-up/SKILL.md`
- `versionup` はビルド情報のファイルだけをコミットする（作業中のほかの変更は巻き込まない）。途中で失敗したら、書き換えたビルド情報を元に戻す。タグは CI が打つ
- `package-lock.json` がビルドで書き換わっていたら、`versionup`・`audit` が止まる。意図した変更ならコミット、そうでなければ `git checkout -- <パス>` で戻す
- `install`・`dist`・`audit` はワークツリーでは動かない（`wails3 build` の npm install が node_modules の Junction を壊すため）
- `dist` の zip は `binder-<版>_<OS>_<arch>.zip`（Binder と Binder Lite）と `binder-mcp-<版>_<OS>_<arch>.zip` の 2 つ。
  macOS では、環境変数 `SIGN_IDENTITY` と `KEYCHAIN_PROFILE` が両方あれば Developer ID の署名と notarize をする（`_docs/macos-signing.md`）
- `deploy` は CI の無いリポジトリ用で、ここではエラーになる

### exe に埋め込む版（`ldflags`）

ビルドのときに exe へ埋め込む値を、`go build -ldflags` に渡す `-X main.xxx=...` の並びで出す。ファイルは書き換えない。
各アプリの `build/<OS>/Taskfile.yml`（binder-mcp は `Taskfile.yml`）の `BUILD_INFO` が呼び、`LDFLAGS` に足して `go build` にだけ渡す
（`BUILD_FLAGS` は bindings の生成にも渡るので入れない）。

| ビルド | 渡すもの | 埋め込まれるもの |
|---|---|---|
| Dev（`wails3 build DEV=true`。`task dev` が呼ぶ） | `-next` | 次の版（表示は `0.19.1 DEV`） |
| ローカル（`wails3 build LOCAL=true`。`build.go install` が呼ぶ） | `-next -label Local -commit` | 次の版・印・コミット（表示は `0.19.1+Local`） |
| それ以外（`build.go dist`・CI のリリース・素の `wails3 build`） | `-commit` | コミットだけ（表示は今の版のまま） |

- 次の版: `v` + `version` のタグがある（= リリース済み）なら patch を 1 つ上げた版、無ければ `version` の版。判定は `versionup` と同じ。
  CI のリリースはタグを打ったコミットでビルドするので、`-next` を付けない
- タグはビルドのときにだけ見る。入れた exe はリポジトリの外で動き、バインダー自体も git リポジトリなので、実行中には見に行かない
- コミットはログにだけ出す（`Binder Build` / `Binder Lite Build` / `binder-mcp: 始めます` の行）。追跡しているファイルに記録していない変更があれば `-dirty` を付ける。Dev は今のソースなので埋め込まない
- 印（`Local`）が付いた Binder は、Dev と同じく起動のたびに既定のテーマ・言語を入れ直す（`api/setup.go`）。
  次の版の番号が設定の `appVersion` に残るので、あとで同じ番号のリリースを入れたときに入れ直しが飛ばないようにするため

```bash
go run ./_cmd/build.go ldflags -next -label Local -commit
# -X main.buildVersion=0.19.1 -X main.buildLabel=Local -X main.buildCommit=59e675d6
```
