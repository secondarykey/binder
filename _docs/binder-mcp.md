# binder-mcp を試す（aibow・Claude Code・Claude Desktop）

binder-mcp は、バインダーを MCP のツールとしてエージェントに見せる exe（`_cmd/mcp`）。
エージェントはスキルを読まずに、プロンプトで頼まれたとおりにバインダーを読み書きする。
設計と決めたことは [ai-editing.md](ai-editing.md) の「MCP サーバにする場合」。ここは試すための手順。

## 1. ビルドする

リリース（0.18.3 の次の版から）には、本体とは別に `binder-mcp-<版>_<OS>_<arch>.zip` が並ぶ。それを落として展開するなら、ビルドは要らない。
Binder と同じ版のものを使う。Binder が移行や `minAppVersion` を上げた版で開いたバインダーは、それより古い binder-mcp が断る（`needs a newer binder-mcp`）。
Binder を上げるたびに入れ替える必要はなく、この表示が出たときと、直したい不具合がリリースノートにあるときでよい。
逆に Binder より新しい binder-mcp は使わない（`minAppVersion` が上がっていると、触ったバインダーを手元の Binder で開けなくなる）。

自分でビルドするなら、`main` に入れたあと、リポジトリのフォルダで:

```powershell
cd _cmd/mcp; wails3 build
```

- 中身は `go build -ldflags="-w -s"`（`_cmd/mcp/Taskfile.yml`）。手で `go build` するときも `-ldflags="-w"` は外さない。外すと Windows で「この OS で実行できるアプリケーションではない」となり起動しない（`_cmd/README.md`）
- できた exe の場所（例 `D:/Go/Projects/binder/_cmd/mcp/bin/binder-mcp.exe`）を、下の設定に書く
- ローカルデプロイ（[local-deploy.md](local-deploy.md)）を使っているなら、`go run ./_cmd/build.go install` で Binder・Lite と同じ場所へ入る。設定にはそちらのパスを書いてもよい
- 確かめるなら `bin/binder-mcp.exe -h`（`-binder` と `-debug` が出る）

## 2. 試し用のバインダーを用意する

- 普段のバインダーではなく、コピーか新しく作ったものを使う
- **Binder（この版）で一度開いて閉じておく**。移行が要るバインダーは binder-mcp が開かない（「needs migration」）。
  また、閉じたときに `.git/binder-last.json` が書かれるので、あとで Binder で開いたときに binder-mcp での記録が知らされる
- 試している間は、そのバインダーを Binder で開かない（開いていると、binder-mcp は読むだけになり、書く依頼を断る）

## 3. aibow に足す

設定の画面の「MCP」のタブで「JSON を貼る」に、次を貼る（パスは自分のものに変える。`\` は `/` にするか `\\` と書く）:

```json
{
  "binder": {
    "command": "D:/Go/Projects/binder/_cmd/mcp/bin/binder-mcp.exe",
    "args": ["-binder", "D:/binders/試し用"]
  }
}
```

- 「接続テスト」でツールが 13 個（`create_diagram` … `write_text`）出ることを確かめてから保存する
- `-binder` は既定のバインダー。書かなければ、モデルが `list_binders`（Binder で開いた履歴）から選ぶか、パスを聞いてくる

### 会話の作業フォルダをバインダーにする

aibow は `args` の `${workdir}` を会話の作業フォルダに置き換える。バインダーのフォルダを作業フォルダにした会話で、そのバインダーを扱える:

```json
{
  "binder": {
    "command": "D:/Go/Projects/binder/_cmd/mcp/bin/binder-mcp.exe",
    "args": ["-binder", "${workdir}"]
  }
}
```

- `${workdir}` は引用符で囲まない（`"\"${workdir}\""` としない）。aibow は args を 1 つずつそのまま渡すので、フォルダに空白があっても要らない。
  囲んでも binder-mcp は前後の引用符を外して読む（2026-11-28 まではパスが「作業フォルダ\"作業フォルダ"」と重なって失敗した）
- 作業フォルダは、`binder.json` のあるフォルダ（バインダーそのもの）にする。その親のフォルダや、バインダーでないフォルダだと、ツールが「... is not a binder (no binder.json)」で断る
- aibow は作業フォルダごとに binder-mcp を起動する。作業フォルダを決めていない会話では、このサーバーは使えない
- 「接続テスト」では、aibow が空の一時フォルダを渡す。binder-mcp はバインダーを最初に使うときまで確かめないので、ツールの一覧はそのまま出る
- 作業フォルダの外のバインダーも、モデルがパスを渡せば扱える（`list_binders` にも出る）
- ツールの名前は aibow では `binder__get_tree` のように頭に `binder__` が付く
- 足したばかりのサーバーは「選べば使える」なので、会話の入力欄の上のレンチから `binder` を選ぶ（いつも使うならプロファイルで「最初から使う」）
- aibow は MCP のツールを全部、実行する前に確認する。読むだけのツール（`list_binders`・`get_tree`・`read`・`search`・`functions`・`history`）は「確認しない」にしておくと楽。
  書くツールは確認を残しておくと、何をしようとしているかが見える

### サーバの説明（instructions）が渡っているか

binder-mcp は、Binder の使い方（ツリーの形・本文で使える `{{drawDiagram "ID"}}` などの関数・終わったら `record` で記録する・消すのは頼まれたときだけ）を、
MCP のサーバの説明（instructions）としてクライアントに渡している。

aibow は、0.10.0 の次の版からこの説明をモデルに渡す（aibow の仕様 0066。2026-11-26 に aibow の `features` に入った）。
会話で `binder` のツールを選んでいれば、システムプロンプトのいちばん後ろに `# MCP server instructions` → `## binder` として入る。
渡ったかは、会話の「モデルに渡した文字列」で見る。

0.10.0 までの aibow は説明を渡さない。その版で使うときは、`mcptool/instructions.go` の `Instructions` の文をそのまま、会話かプロファイルのシステムプロンプトに貼る。
貼らなくてもツールの説明だけで動くが、関数の書き方や記録のしかたを外しやすい。

### モデル

ツールが 13 個あり、説明もプロンプトに入るので、小さいモデルだと会話の上限を食う・ツールの選び方を間違えやすい。
まずは大きめのモデルで、ツールの使い方が合っているかを見る。

## 3'. Claude Code・Claude Desktop に足す（aibow の代わりに）

### Claude Code

https://code.claude.com/docs/en/mcp（2026-11-26 に確かめた）。

**バインダーのフォルダで足す（おすすめ）**。そのバインダーのフォルダで Claude Code を起動したときだけ使える。aibow の作業フォルダ（`${workdir}`）と同じ使い方になる:

```powershell
cd D:\binders\試し用
```
```powershell
claude mcp add --transport stdio binder -- D:/Go/Projects/binder/_cmd/mcp/bin/binder-mcp.exe -binder D:/binders/試し用
```

- `--scope` を書かなければ `local`（そのフォルダだけ）。設定は Claude Code の自分用の設定に入り、バインダーの中には何もできない
- `--scope project` は使わない。バインダーに `.mcp.json` ができる（バインダーに AI 向けのファイルを置かない方針。[ai-editing.md](ai-editing.md) の「方針」）
- あとはそのフォルダで `claude` を起動し、「ツリーを見せて」のように頼む
- 別のバインダーでも使うなら、そのフォルダでも同じように足す（`-binder` をそのフォルダにする）

**どこからでも使う**。`--scope user` で足し、`-binder` を省く。モデルが `list_binders`（Binder で開いた履歴）から選ぶか、パスを聞いてくる:

```powershell
claude mcp add --transport stdio --scope user binder -- D:/Go/Projects/binder/_cmd/mcp/bin/binder-mcp.exe
```

- オプションは名前（`binder`）の前、`--` のあとに exe と引数
- 消すときは `claude mcp remove binder`（足したときの scope が複数あれば `--scope` も付ける）
- Claude Code はサーバの説明（instructions）を読む（4,096 文字まで。binder-mcp のものは 1,945 文字）。システムプロンプトに貼らなくてよい

**足さずに 1 回だけ試す**（`claude -p`。2026-11-29 に Claude Code 2.1.330 で確かめた）。設定を JSON のファイルに書いて渡す。中身は下の Claude Desktop と同じ形:

```powershell
claude -p "このバインダーのツリーを見せて" --mcp-config D:/tmp/binder-mcp.json --strict-mcp-config --allowedTools "mcp__binder" --output-format json
```

- `-p` は途中で許可を聞けないので、`--allowedTools "mcp__binder"` で binder-mcp のツールを許可しておく（書くツールも含む）
- 続けて頼むときは、出力の `session_id` を `--resume <session_id>` で渡す。毎回 binder-mcp が起動し、`claude` が終わると閉じてロックも外れる
- 自分の `~/.claude/CLAUDE.md` にコミットの決まり（頭の `docs:` や末尾の署名）があると、記録のメッセージに入ることがあった。
  サーバの説明と `record` の説明で「git のコミットのメッセージではない」と伝えるようにしてからは入らない（2026-11-29 の次の版から）

### Claude Desktop

https://modelcontextprotocol.io/docs/develop/connect-local-servers。`%APPDATA%\Claude\claude_desktop_config.json` に書き、Claude Desktop を起動し直す。
作業フォルダの考え方が無いので、バインダーは `-binder` で決めるか、省いて会話の中でパスを伝える。

**Claude Desktop**（https://modelcontextprotocol.io/docs/develop/connect-local-servers）: `%APPDATA%\Claude\claude_desktop_config.json` に書き、Claude Desktop を起動し直す。

```json
{
  "mcpServers": {
    "binder": {
      "command": "D:\\Go\\Projects\\binder\\_cmd\\mcp\\bin\\binder-mcp.exe",
      "args": ["-binder", "D:\\binders\\試し用"]
    }
  }
}
```

- JSON の中の `\` は `\\` と書く。ログは `%APPDATA%\Claude\logs`（`mcp*.log`）
- Claude Desktop がサーバの説明を使うかは、公式の文書では確かめられなかった。説明が効いていないようなら、会話の最初に `mcptool/instructions.go` の文を貼る

### Binder から頼む

Binder の左メニューの「AI アシスタント」で会話のウィンドウが開き、設定したエージェントの CLI を起動して頼める（[ai-editing.md](ai-editing.md) の「Binder から頼む」）。
会話の間、Binder は読み取り専用になり、「新しい会話」かウィンドウを閉じると開き直して記録を知らせる。ウィンドウを閉じても会話は残り、次に開くと続きから頼める。アプリ設定の「AI アシスタント」のタブに書く（欄ごとのバルーンと、右上のマニュアルのボタンがある）。Claude Code なら:

| 欄 | 書くこと |
|---|---|
| 起動するプログラム | `claude`（見つからなければ `C:\Users\<名前>\.local\bin\claude.exe` などのフルパス） |
| 引数 | `-p ${prompt} --mcp-config ${mcpConfig} --strict-mcp-config --allowedTools mcp__binder` |
| 続けるときの引数 | `${args} --continue`（`${args}` に上の引数が入る） |

AI アシスタントは binder-mcp.exe を使わない（2026-11-30 から。[ai-editing.md](ai-editing.md) の「アプリの中の MCP」）。頼んでいる間だけ Binder の中で同じツールの MCP が動き、CLI はそこへつなぐ。

- バインダーの外のフォルダ（ソースコードなど）を読ませるなら、会話のウィンドウの入力欄の上にあるフォルダのボタンで足し、引数と続けるときの引数に `--add-dir=${dir}` を足し、`--allowedTools` を `mcp__binder,Read,Grep,Glob` にする（読むだけ。書くツールは許可しない）
- `${mcpConfig}` は Binder が書き出す MCP の設定（サーバの名前は `binder`。`type: "http"` で、Binder の中の MCP の URL とその都度のトークン）。JSON を自分で書かなくてよい。
  CLI が HTTP の MCP に対応している必要がある（Claude Code は対応。2.1.330 で確かめた）
- 返事（CLI の出力）は終わったら会話のウィンドウに出る。`--output-format json` は付けない（JSON がそのまま出る）

### claude.ai（ブラウザ）

使えない。binder-mcp はこの PC で動く stdio のサーバで、claude.ai がつなげるのはインターネットから届くサーバだけ。

## 4. 頼んでみる

例:

- 「試し用のバインダーのツリーを見せて」
- 「『設計メモ』を読んで、見出しごとに子のノートに分けて」
- 「『処理の流れ』の本文から Mermaid の図を起こして、本文の最後に差し込んで」
- 「index の下にある『メモ』と『メモ2』を 1 つにまとめて。元のノートは消して」（消すのは頼んだときだけ）

見るところ:

- モデルが `get_tree` → `read` で中身を見てから書いているか
- 小さな直しに `replace_text` を使っているか（`write_text` で丸ごと書き直していないか）
- 終わりに `record` で、何をしたかが分かるメッセージを付けて記録しているか
- 差し込んだ `{{drawDiagram "ID"}}` の ID が、作った図の ID と同じか

## 5. 結果を Binder で確かめる

- 頼んでいる最中（と、最後に呼ばれてから 1 分の間）に Binder でそのバインダーを開こうとすると、
  「バインダー「…」は binder-mcp が編集しています」と出て、「読み取り専用で開く」で見られる
- 1 分たって閉じたら、Binder で開く。「前に閉じたあと、ほかで N 件記録されています。」が出る。
  ダブルクリックで記録の一覧、「履歴」で中身を確かめる。戻すときは、履歴で binder-mcp の記録の 1 つ前を選んで復元する
- モデルが `record` をし忘れたときは、binder-mcp が閉じるときに「binder-mcp: changes left unrecorded」として記録している

## 6. うまくいかないとき

| 出たこと | わけ・すること |
|---|---|
| exe が起動しない（「有効なアプリケーションではありません」） | `-ldflags="-w"` を付けずにビルドした。付けてビルドし直す |
| `... needs migration` | 古いバインダー。Binder で一度開いて移行してから |
| `... needs a newer binder-mcp` | バインダーの `minAppVersion` が binder-mcp の版より新しい（それを上げた版の Binder で開いた）。同じ版の binder-mcp にする |
| `the binder is open in Binder ...` | Binder（か別の binder-mcp）がそのバインダーを開いている。Binder で閉じる |
| `binder is required` | `-binder` を書いていない・モデルがパスを渡していない。`list_binders` を使うように頼むか、`-binder` を書く |
| `old_text was not found` / `matches N places` | モデルが本文を写し間違えた・短すぎた。モデルは読み直してやり直す（失敗しても何も書かれていない） |

ログは Binder と同じフォルダの `%TEMP%\binder\binder-mcp_<日付>.log` に `binder-mcp:` の行で出る（開いた・閉じた・閉じるときに記録した。0.19.0 までは Binder と同じ `binder_<日付>.log`）。
分けたいときは、aibow の設定の `env` に `"BINDER_LOG_DIR": "D:/tmp/binder-mcp-log"` を書く。`-debug` を `args` に足すと細かく出る。
