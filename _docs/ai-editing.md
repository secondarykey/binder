# AI による編集

AI のエージェントにバインダーを編集させるときに、Binder の側で何を持ち、何を持たないか。

設計中（2026-11-26 に書き始めた）。これまでの相談は設計バインダーの「MCP構築」ノートにある
（2026-09-04 の相談 3 本と、2026-11-10 の「結論」。11-11 に見直した）。ここはその方針を引き継ぎ、続きの設計を書く場所。

## 方針（決めたこと）

- **Binder にチャット画面（ペイン・モーダル・別ウィンドウ）は持たない**
  - どの AI を使うか・API キー・課金を Binder が抱えることになり、特定のエージェントを前提にしない方針とぶつかる
  - 開いているバインダー 1 つしか扱えない（`Binder` は 1 つで、`LoadBinder` / `CloseBinder` で入れ替える）。
    外のエージェントなら、バインダー間の処理や大きな構造の変更（`structures.csv` の組み替え）も苦にならない
  - 画面から頼む入口（会話のウィンドウから外のエージェントの CLI を起動する）は、これとは別に考える（下の「Binder から頼む」）。
    見た目はチャットでも、AI・API キー・課金はその CLI が持ち、Binder は持たないので、上の理由には当たらない
- **AI に指示するのは外のエージェント**（`_docs/skills/binder-organize` スキル、AGENTS.md を読むエージェント）。
  **Binder が持つのは「結果を確かめて戻す」側**。Binder は変更をすべて記録していて「履歴」から戻せる
- **MCP サーバは急がない**（下の「MCP サーバにする場合」）。2026-11-26 に、スキル無しでプロンプトだけで編集できるようにするため、別の exe で作ると決めた
- **バインダーはユーザのディレクトリなので、AI 向けのファイルを勝手に置かない**。
  新しいバインダーの雛形・doctor・移行で足さない。置くのはユーザが選んだときだけ（バインダー設定のファイルタブの「雛形から追加」）

## 今あるもの

| もの | 場所 | 役目 |
|---|---|---|
| 「開いている」印 | `fs/openmark.go`（`fs/AGENTS.md`） | 開いている間 `.git/binder-open.lock` に OS のロックを掛け、`.git/binder-open.json` に誰が開いているかを書く。外のツールはロックで判定する |
| 修復の知らせ | `TakeDoctorReport` / `app/doctorReport.js` | 開いたときに Doctor が食い違いを直したら、件数をスナックバーで知らせ、「履歴」から確かめられる |
| AGENTS.md の雛形 | `setup/_assets/rootfiles/{ja,en}/AGENTS.md` | スキルを使わないエージェント向けに、印・書き込みの順番・CSV の決まりを書いたもの。選んだときだけ書き出す |
| binder-organize スキル | `_docs/skills/binder-organize/` | 整理の手順と、Preflight / Validate（`scripts/OpenMarker.ps1` で印を見る） |
| 読み取り専用で開く | `_docs/readonly-open.md` | 別の Binder がロックを持つバインダーを、書かずに開く。エージェント向けに作ったものではないが、下の「穴 1」で使える |

## 今の流れ

1. ユーザが Binder でバインダーを閉じる
2. エージェント（binder-organize）が Preflight で印を見る。開いていれば止まる
3. エージェントが **実体ファイル → 実体テーブル → `structures.csv`** の順に書く（逆にすると、途中で止まったときに Doctor が空のファイルを作り、本文が消える）
4. Validate で確かめて記録する
5. ユーザが Binder で開く。Doctor が直したら知らせる

UI と同じ経路を通らないので、書き込みの順番・UUID v7・CSV のエスケープ・記録はスキル（と Validate・Doctor）頼み。

## 残っている穴

### 穴 1: 印が片方向

エージェントはロックを持たない。Preflight を通ったあとの作業中でも、Binder でそのバインダーを開けてしまう。
開くと Doctor が書きかけの状態を「修復」して記録する（`structures` の行がまだ無いノートを index 直下へ登録する、など）。
Validate が記録の前にもう一度確かめるが、気づくのは後から。

塞ぐには、エージェントが書いている間だけ、アプリと同じロックを持つ。2026-11-26 に設計して作った（「決めたこと」「作るもの」。作ったあとのことは最後の「作ったこと」）。

#### ロックの掛け方

`fs/openmark.go` と同じ範囲をロックする。Windows は遠い位置（`OffsetHigh = 0x7FFFFFFF`）の 1 バイト、ほかは `flock`。

- PowerShell 5.1 では、`.git/binder-open.lock` を `FileShare` `ReadWrite, Delete` で開き、`FileStream.Lock(0x7FFFFFFF * 2^32, 1)` で掛ける
  （中は Win32 の `LockFile`。排他で、取れなければすぐ失敗する）。
  2026-11-26 に確かめた: このロックを持っている間、`fs.AcquireOpen` は `ErrOpenedElsewhere`、`fs.IsOpenedElsewhere` は `true`、
  今の `OpenMarker.ps1`（`FileShare.None` で開けるか）は `live` になる。外すとどれも元に戻る
- `FileShare.None` で開いて握るのは不可。Binder の `os.OpenFile` が共有違反で失敗し、「別の Binder で開かれています」ではなく汎用のエラーになる
- **Binder の側は直さなくても効く**。開こうとすると `ErrOpenedElsewhere` で断り、「読み取り専用で開く」を出す（`_docs/readonly-open.md`）。
  読み取り専用なら、エージェントが書いている途中を見られる（鍵のボタンで読み直す。途中の状態を読んで失敗することはあるが、読む側は書かないので壊れない）。
  エージェントが外したあとに鍵のボタンを押すと、「ロックが解除されています。開き直しますか？」が出る
- 2 つ目のエージェント（別のセッション）も、Preflight の判定で `live` になって止まる
- macOS / Linux: スキルは今 Windows PowerShell 5.1 だけで動かしている（`powershell -ExecutionPolicy Bypass`・`$env:USERPROFILE`）。
  .NET（Core）の `FileStream.Lock` は Unix では `flock` ではなく `fcntl` のロックなので、Binder の `flock` とぶつからないかもしれない（確かめていない）。
  スキルを macOS / Linux で動かすときに見直す

#### 持ち続ける仕組み

スクリプトは呼ぶたびに終わるので、ロックを持ち続ける**常駐のプロセス**を別に立てる。

- `Lock.ps1` が `Start-Process powershell -WindowStyle Hidden` で常駐側（`LockHolder.ps1`）を起動し、ロックが取れたかの返事を待つ
- 常駐側はロックを取ったら `.git/binder-open.json` に自分のこと（`pid` / `host` / `app: "binder-organize"` / `openedAt`）を書き、
  `.git/binder-organize.hold`（外す合図と期限）が消えるか期限が来るまで待つ。終わるときは `ReleaseOpen` と同じ順に片付ける（`binder-open.json` → ロックを外す → 閉じる → ロックファイルを消す）
- `Unlock.ps1` は `.git/binder-organize.hold` を消し、常駐側が終わるのを待つ
- 置き場所はどれも `.git/` の中（記録・複製・`git status` に出ない。AI 向けのファイルを見えるところに置かない方針とも合う）
- エージェントが途中で止まっても、常駐側は残る（親のプロセスとは切り離される）。外れるのは期限・`Unlock.ps1`・常駐側のプロセスを止めたとき・PC の再起動

#### スキルの流れ（変わるところ）

| ステップ | 今 | 変えたあと |
|---|---|---|
| 0. Preflight | 印を見る | 同じ。加えて HEAD を出す（`HEAD=`） |
| 1〜3. 読み込み・設問・計画の承認 | ロックなし | ロックなし（2.5 でユーザに Binder を開いてプラグインを入れてもらうことがあるため。待ち時間も長い） |
| 4. 実行の直前 | — | `Lock.ps1 -ExpectHead <Preflight の HEAD>`。ロックが取れたら、ワークツリーがクリーンで HEAD が変わっていないことを確かめる（計画は Preflight の時点の中身で立てたため）。変わっていれば外して、読み込みからやり直す |
| 5. Validate | 印が `live` ならエラー | 印が `live` でも、`binder-open.json` の `pid` が自分の常駐側（`.git/binder-organize.hold` に書いた pid）で、そのプロセスが生きていればよい |
| 6. 記録 | `git commit` | 同じ（ロックを持ったまま） |
| 6 のあと | — | `Unlock.ps1`。Validate でエラーになり `git checkout -- .` で戻した場合も、戻してから外す |

Validate の「作業中にアプリで開かれた」エラーは、ロックを持つようになると起きなくなる（他の PC の印・`unknown` は残る）。

#### 決めたこと（2026-11-26）

1. **ロックを持つ期間** — 計画の承認のあと（ステップ 4 の直前）〜記録まで。Preflight から持つと、2.5 でユーザに Binder を開いてもらえなくなり、待ち時間の分だけ止め忘れの影響も大きい
2. **止め忘れ** — 期限は 60 分。期限が来たら常駐側が自分で外す。作業が長引くときは `Lock.ps1` をもう一度呼ぶと延びる（`.git/binder-organize.hold` の期限を書き換える）
3. **Binder のメッセージ** — 出し分ける。誰が持っているかは `binder-open.json`（`fs.OpenInfo`。`OpenedElsewhereError.Info` で API 層まで届いている）で見る
   - 今の `app` は Binder 自身の実行ファイル名（`os.Executable` の名前。OS で違う）なので、それで見分けるのではなく、`OpenInfo` に任意の項目（たとえば `tool`）を足し、常駐側がそこに `binder-organize` を書く。Binder は書かない
   - `tool` が入っていれば、新しいキー（たとえば `go.error.openedByToolAt`：「バインダー「{{path}}」は {{tool}} が編集しています」）で出す。`Code` は今と同じ `openedElsewhere` のままにして、「読み取り専用で開く」のボタンを出す
   - 新しい `go.error.*` は、言語ファイルが古いとキーがそのまま出る。`openedElsewhereError` と同じく、キーが返ったら今の文に戻す
4. **スキルを使わないエージェント** — AGENTS.md の雛形にはロックの持ち方を書かない（Windows のロックの範囲など込み入っていて、雛形には重い）。
   雛形は binder-organize を案内するだけにし、スキルを使わないエージェントでは穴 1 が残ることを受け入れる

#### 作るもの

- スキル（`_docs/skills/binder-organize/` と開発時の実体の両方）: `scripts/Lock.ps1` / `scripts/LockHolder.ps1` / `scripts/Unlock.ps1`、
  Preflight の `HEAD=`、Validate の「自分の常駐側なら `live` でもよい」、SKILL.md の手順（ステップ 4 の直前と 6 のあと、Validate のエラーの扱い）。
  PowerShell 5.1 なので `.ps1` は UTF-8 の BOM 付きで書く
- Binder: `fs.OpenInfo` の `tool`、`openedElsewhereError` の出し分け、`go.error.openedByToolAt`（ja / en）
- 実機で確かめること: エージェント（Claude Code など）のシェルから `Start-Process` で立てた常駐側が、シェルの終了で止まらないこと・シェルを待たせないこと。
  ロックを持っている間に Binder で開くと出し分けたメッセージと「読み取り専用で開く」が出て、`Unlock.ps1` のあとに鍵のボタンで開き直せること。期限で外れること

#### 作ったこと（2026-11-26）

- Binder: `fs.OpenInfo.Tool`（JSON は `tool`）と、`api/error.go` の `openedElsewhereError` の出し分け（`go.error.openedByToolAt`）。テストは `api/error_test.go` の `TestUserErrorOpenedByTool`
- スキル: `scripts/Lock.ps1` / `LockHolder.ps1` / `Unlock.ps1`。共通の関数（ロックの範囲・`.git/binder-organize.hold` の読み書き・外す）は `OpenMarker.ps1` に置いた。
  Preflight は `HEAD=` を出し、前の作業のロックが残っていればそう言う。Validate は自分の常駐側のロックなら OK、ロックを取っていなければ WARN
- 期限の書き換えは一時ファイルから `File.Replace` で置き換える（常駐側が毎秒読むので、書きかけを読ませない）。
  PowerShell 5.1 は `$null` を空文字にして渡すので、バックアップなしは `[NullString]::Value`
- 試し用のバインダー（`fs/testing_work/remote` の写し）と、`fs.AcquireOpen` / `fs.IsOpenedElsewhere` を呼ぶ小さな Go のプログラムで確かめたこと（Windows）:
  - `Lock.ps1` は 1 秒ほどで返り、PowerShell からも Bash からも呼んだシェルを待たせない。返ったあとも常駐側はロックを持ち続ける
  - ロック中は `AcquireOpen` が `ErrOpenedElsewhere`（`Info.Tool` が `binder-organize`）。Preflight は前の作業のロックとして止まり、Validate は OK
  - もう一度 `Lock.ps1` で期限が延びる。`Unlock.ps1` で外れ、`.git/` に何も残らない。期限（1 分で試した）が来ても同じ
  - HEAD が変わっていれば・未記録の変更があれば、`BINDER_LOCK=changed` で外して止まる
  - Binder（と同じ掛け方の Go）がロックを持っていれば、`Lock.ps1` は `busy`、常駐側を直接起動すると終了コード 3、Validate はエラー
- まだ確かめていないこと: 画面のアプリで開いたときのスナックバー（出し分けた文と「読み取り専用で開く」）と、外したあとの鍵のボタン。
  エージェントのセッションを閉じたあとも常駐側が残ること（Claude Code のシェルが終わっても残ることは確かめた）

### 穴 2: 古い版で開き直すと「印が無い＝閉じている」が外れる

`OpenMarker.ps1` は `binder.json` の version を「最後に開いた Binder の版」とみなし、印を出す版（0.17.3 より新しい）なら「印が無い＝閉じている」を信じる。
実際の version は**開いたことのある最も新しい版**。新しい版で開くと上がる（版だけが違うときもフロントが黙って `Convert` を呼び、`convert.Run` が書き換える）が、古い版で開いても下がらない。
`minAppVersion`（`setup/convert/convert.go` の `MinRequiredAppVersion`）は 0.10.2 のままなので、
新しい版で一度開いたバインダーを 0.17.3 以前（印を出さない）で開いていても、Preflight は「開いていない」と判定する。
穴 1 のロックも、印を出さない版には効かない（ロックを見ずに開いて書く）。

#### 設計案（2026-11-26）

**`MinRequiredAppVersion` を 0.17.4 に上げ、スキルは version ではなく `minAppVersion` で信じるかを決める。**

- 「開いている」印（29bc2831）が入ったのは v0.17.4。ロックの範囲（`fs/openmark_windows.go`）はそれから変わっていない。
  0.17.4 以降の Binder は、印を出し、穴 1 のロックも見る（開くのを断る。読み取り専用で開けるのは新しい版だけ）
- `convert.Run` は開くたびに（版だけが違うときも）`binder.json` の `minAppVersion` に `MinRequiredAppVersion` を書く。
  上げた版で一度開いたバインダーは `minAppVersion` が 0.17.4 になり、0.10.2〜0.17.3 の Binder は `CompatTooOld`（アプリの更新を求めるダイアログ）で開けなくなる。
  0.10.2 より古い Binder は `minAppVersion` を知らないので塞げない（今は無視する）
- スキル（`OpenMarker.ps1` の `Test-BinderOpenMarkerTrusted`）は、`minAppVersion` が 0.17.4 以上なら「印が無い＝閉じている」を信じる。
  `minAppVersion` は古い版では書き換わらない（古い版は開けない）ので、version と違って当てにできる。
  それより小さければ今までどおり `ASK_USER=yes`（上げた版でまだ開いていないバインダー）
- 代わりに失うもの: 上げた版で一度開いたバインダーは、0.17.3 以前の Binder では開けない。
  リモートで共有していれば、相手の PC の Binder も 0.17.4 以上が要る。
  手元のバインダー（`Documents\binder`）は、今の `minAppVersion` がどれも 0.10.2（無いものもある）で、version は 0.7.3〜0.18.1

#### 決めたこと（2026-11-26）

1. **`MinRequiredAppVersion` を上げる**（スキルが毎回聞く・穴を残す、は採らない）
2. **上げる先は 0.17.4**（印とロックを見る最小の版。開けなくなる版を最小にする）。
   読み取り専用で開く（0.18.2）や穴 3（次の版）を揃えるために上げることはしない

#### 作るもの

- `setup/convert/convert.go` の `MinRequiredAppVersion` を `"0.17.4"` に。コメントに理由（「開いている」印とロックを見る最小の版。外部のツールとの同時編集を防ぐ）を書く
- `OpenMarker.ps1` の `Test-BinderOpenMarkerTrusted` を `minAppVersion` で判定する（0.17.4 以上なら信じる）。Preflight の WARN の文と SKILL.md の説明（今は version で判定と書いてある）も直す。開発時の実体へ写す
- `setup/convert/AGENTS.md` の「最小サポートバージョン」の節に、`MinRequiredAppVersion` を上げた理由と、上げたときに起きること（上げた版で開いたバインダーは古い版で開けない）を書く
- テスト: `CheckCompat` で `minAppVersion` 0.17.4 のバインダーを 0.17.3 で見ると `CompatTooOld`・0.17.4 で `CompatOK` になること（あれば既存のテストに足す）。
  スキルは試し用のバインダーで、`minAppVersion` が 0.10.2 なら `ASK_USER=yes`、0.17.4 なら `ASK_USER=no` になること
- リリースノート（次の版）: 「この版で開いたバインダーは 0.17.3 以前の Binder では開けなくなります」

#### 作ったこと（2026-11-26）

- `MinRequiredAppVersion` を `"0.17.4"` にし、理由をコメントと `setup/convert/AGENTS.md`（「バインダーを開くのに要るアプリの版」）に書いた。
  テストは `setup/compat_test.go` の `TestCheckCompatMinAppVersionOpenMarker`（作ったバインダーの `minAppVersion` が 0.17.4、0.17.3 と 0.10.2 は `CompatTooOld`、0.17.4 は `CompatOK`）
- スキル: `OpenMarker.ps1` の `Test-BinderOpenMarkerTrusted` は `minAppVersion` が 0.17.4 以上かで決める（`$BinderOpenMarkerMinApp`）。
  Preflight は `minAppVersion` も出し、WARN の文を直した。SKILL.md と `reference/render-functions.md`（`link` 関数が使えるかの判断も version に頼っていた）も直した
- 試し用のバインダーで確かめた: `minAppVersion` が無い・0.10.2・0.17.3 なら `ASK_USER=yes`、0.17.4・0.18.1 なら `ASK_USER=no`
- 残り: 次の版のリリースノートに書くこと。上げた版がリリースされるまで、手元のバインダーは `minAppVersion` が 0.10.2 のままなので、スキルは毎回確かめる（`ASK_USER=yes`）

### 穴 3: 外部の変更に気づかない

Binder が開いたときに知らせるのは、Doctor が食い違いを直した場合だけ。次の 2 つは開いても何も出ない。

- エージェントが正しく編集して記録した（履歴を見れば分かるが、知らされない）
- エージェントが `db/*.csv` を書いたまま記録しなかった（`fs` の `Status` は `db/` を見ないので、未記録一覧にも出ない）

印を見ないエージェントに対する最後の守りでもある。

#### 記録されていない `db/` が危ないわけ（2026-11-26 に確かめた）

Binder は操作ごとに、触ったテーブルの CSV を**ファイルごと**記録する（`note.go` の作成は `fs.NoteTableFile()` と `fs.StructureTableFile()` を `Commit` に渡す）。
エージェントが `db/notes.csv` を書いたまま記録しないと、その行は画面には出る（csvq は今のファイルを読む）が、
**次にユーザがノートを 1 つ作ったときの記録に、ユーザの操作として黙って混ざる**。あとから履歴で見ても、エージェントの変更とは分からない。

#### 設計案

開いたとき（`binder.Load()`）に 2 つを確かめ、Doctor の知らせと一緒に 1 つのスナックバーで知らせる。

1. **前に Binder が閉じたあとに記録が増えていないか**
   - Binder が「開いている」印を下ろすとき（`fs.ReleaseOpen` の最後の 1 つ）に、そのときのブランチと HEAD を `.git/binder-last.json` に書く。
     印を下ろすのは、閉じたとき・バインダーを開かずに書く操作（`*ByPath`・`Convert`）のあと・閉じて開き直す操作（`holdOpen`）のあと。
     どれも Binder 自身が HEAD を動かす操作なので、「Binder の知らない HEAD の動き」だけが残る
   - 開いたら、書いてあった HEAD から今の HEAD までの記録を並べる。前の HEAD が今の HEAD の祖先でなければ（ブランチの切り替え・巻き戻し）、件数ではなく「ほかでブランチの切り替えか巻き戻しがありました」とだけ出す
   - `.git/binder-last.json` が無ければ（初めて・古い版で閉じた）、書くだけで知らせない
   - 置き場所を `.git/` にするのは、記録・複製・`git status` に出ず、フォルダと一緒に動くため。アプリの設定（`setting.json`）だと、同じバインダーを別の場所に写したときにずれる
2. **記録されていない `db/*.csv` と `binder.json` が無いか**（未記録一覧に出ないもの）
   - あれば、Doctor より前に、システム署名で記録する（例: `DB External : unrecorded tables`）。Doctor の修復と同じく「そのまま実行して記録し、履歴から戻す」
   - 記録すれば、ユーザの次の操作に混ざらず、履歴で区別できる。中身がエージェントの書きかけ（行が欠けている等）なら、続く Doctor が直して、それも別の記録になる

知らせの形:

- 今の `TakeDoctorReport` を、開いたときの知らせ全体（ほかでの記録・記録されていなかったテーブル・Doctor の修復）に広げる。スナックバーは 1 つずつしか出せない（`Message.jsx` は後から出したもので置き換わる）ので、1 つのメッセージにまとめる
- 本文の例: 「前に閉じたあと、ほかで 3 件記録されています」。詳細（ダブルクリック）に記録の一覧（日時・記録した人・メッセージ）。ボタンは今と同じ「履歴」
- 読み取り専用で開いたときは、どちらもしない（書かない・知らせない）

#### 決めたこと（2026-11-26）

1. **前の HEAD の置き場所** — `.git/binder-last.json`。`fs.ReleaseOpen` の最後の 1 つで書く
2. **記録されていない `db/*.csv` と `binder.json`** — 開いたときに、Doctor より前にシステム署名で記録して知らせる。ユーザには選ばせない（開く処理の途中で待たない）
3. **Binder が落ちたあと** — 知らせる。「前回正しく閉じなかったので、Binder での記録も含みます」と添える。
   落ちたことは、開いたとき（`AcquireOpen` で印を書き換える前）に `binder-open.json` が残っていて `tool` が無いことで分かる。
   `tool` があれば外部のツール（binder-organize）が落ちたものなので、添え書きは要らない
4. **確かめるのは開いたときだけ** — 開いている間はロックで守る。ロックを見ないエージェントが開いている間に書くと壊れるが、それは知らせても防げない

#### 作るもの

- fs: `ReleaseOpen` の最後で `.git/binder-last.json`（ブランチ・HEAD・書いた時刻・アプリの版）を書く。書けなくても閉じるのは続ける。
  `AcquireOpen` は、印を書き換える前の `binder-open.json` が残っていたか（と `tool`）を覚えておき、`Load` が読めるようにする
- ルート（`binder.go` の `Load`）: 印を立てたあと、Doctor より前に
  1. `.git/binder-last.json` と今の HEAD を比べ、増えた記録を集める（祖先でなければ「切り替えか巻き戻し」）
  2. 記録されていない `db/*.csv` / `binder.json` を記録する
  
  `LoadReadOnly` ではどちらもしない
- 知らせ: `TakeDoctorReport` / `json.DoctorReport` / `app/doctorReport.js` を、開いたときの知らせ全体に広げる（名前を変えるかは作るときに決める）。言語ファイルにキーを足す
- テスト: 閉じたあとに外で記録 → 開くと件数と一覧が出る／外で巻き戻し → 件数でなく切り替えの知らせ／`db/` を書いたまま → 開くと記録されて知らせる・次のノート作成の記録に混ざらない／
  `binder-last.json` が無い → 知らせない／落ちたあと（`binder-open.json` が残っている）→ 添え書き／読み取り専用 → 何も書かない（`api/readonly_test.go` のハッシュ比較に `.git/binder-last.json` が入らないこと）

#### 作ったこと（2026-11-26）

- fs（`fs/lastclose.go`・`fs/openmark.go`）
  - `ReleaseOpen` の最後の 1 つで `.git/binder-last.json`（`branch` / `head` / `closedAt`）を書く。アプリの版は入れなかった（fs は版を知らない。比べるのに要らない）
  - `AcquireOpen` が印を立てるとき（最初の 1 つだけ）、書き換える前の `binder-open.json` と `binder-last.json` を `OpenStart` に控える。`TakeOpenStart` で一度だけ取り出す。
    印をすでに持っているとき（閉じて開き直す操作の間）は控えないので、そのあとの `Load` は何もしない
  - **`binder-last.json` を書くのは、`Load` が `OpenStart` を取り出したとき（＝外部の変更を確かめた）か、比べる相手がまだ無いときだけ**。
    設計では「印を下ろすたびに書く」だったが、それだとバインダーを開かずに書く操作（`LockRepository` の復元・ブランチ切替、`Convert`）が、まだ知らせていない外部の変更を上書きして消す。
    `Load` が途中で失敗したときも書かない（`SkipLastClose`）
  - `CommitsSince` は、前の HEAD から辿れる記録を除いて今の HEAD から辿る（取り込みで枝が合流しても数え過ぎない）。**システム署名（`Binder System`）の記録は数えない**。
    開かずに書く操作の復元・移行の記録はシステム署名なので、知らせに混ざらない。開かずにブランチを切り替えたときは、次に開いたときに「切り替えか巻き戻し」と出る（Binder 自身の操作だが、区別しない）
  - `UnrecordedTableFiles` / `CommitUnrecordedTables`: `db/*.csv` と `binder.json` の中身を HEAD の blob と比べ（Windows で Status が mtime で誤検知するため）、違えばシステム署名で `DB External : unrecorded tables` として記録する
- ルート（`external.go`）: `Load` が印を立てた直後に `TakeOpenStart`、`CheckDirectory` のあと・スキーマの修復と Doctor の前に `checkExternal`。結果は `Binder.TakeExternalReport`
- API: 名前は変えず、`TakeDoctorReport` の `json.DoctorReport` に `external`（`count` / `commits`〔記録した人付き。最大 20 件〕/ `rewound` / `unrecorded` / `crashed`）を足した。ブランチの名前が変わったのも `rewound` で見せる
- 画面（`app/doctorReport.js`）: 外部の記録 → 記録したテーブル → Doctor の修復の順に 1 つの本文にまとめる。全角の句点で終わる文のあとは空白を入れずにつなぐ。
  詳細に記録の一覧（日時・記録した人・1 行目）と記録したファイル。本文が失われた修復があれば warning、無ければ info。言語ファイルに `external.*`
- テスト: `external_test.go`（件数と順・システム署名を数えない・何も無い・巻き戻し・比べる相手が無い・記録されていない `binder.json`・落ちたあと〔Binder / 外部のツール〕・開き直しの間・`LockRepository` で上書きしない）、
  `api/external_test.go`、`src/__tests__/doctorReport.test.js`。`LockRepository` で上書きしない条件を外すとテストが落ちることを確かめた
- 手元の実際のバインダー（`Documents\binder` の 9 つ）は、どれも記録されていない `db/` が無かった（普段の操作で誤って知らせることは無さそう）
- まだ確かめていないこと: 画面のアプリで開いたときのスナックバーと詳細の見え方。
  エージェントが git の `core.autocrlf` で改行を変えて記録した CSV は、中身が HEAD と違って見え、開いたときに 1 度だけ「記録されていなかった」として記録し直されるかもしれない

### 穴 4: 記録が細切れで、どこへ戻すか分からない

2026-12-01 に話した案。2026-12-05 に印の持ち方と履歴の画面での見せ方を決めて作った（下の「決めたこと」「作ったこと」）。残りは画面のアプリでの確認。

エージェントの 1 回の作業が、いくつもの記録に分かれる。binder-mcp は `record` でまとめる方針（下の「MCP サーバにする場合」の「決めたこと」1）だが、
作成・移動・削除は Binder のメソッドがその場で記録するので、10 件消せば 10 の記録と最後の `record` が残る。
人が戻したいのは「エージェントが作業する前」の 1 点だけなのに、履歴にはその途中の点が並ぶ。

git の履歴としては細かいほうがよいが、人が作業を戻す履歴としては粗いほうがよい、というのが問題。

#### どこへ戻しても中身は食い違わないか

ほぼ食い違わない。

- 記録はその時点のバインダー全体。履歴の「復元」（`fs/diff.go` の `restoreToCommit`）は、今の状態とその記録の差を書き戻して全体をその記録の状態にする
- Binder の操作は、1 回ごとに DB（CSV）とその操作が触ったファイルをまとめて記録するので、どの記録でも structure・実体テーブル・実体ファイルは揃っている

例外:

- **記録に残りものが入っている** — ずれた状態がそのまま記録されることがある（2026-12-01 のアセットの行。`_docs/binder-transaction.md` の「きっかけ」）。そこへ戻すと残りものも戻る。開いたときに Doctor が直す
- **作業の途中の点** — 形は揃っていても意味としては途中。binder-mcp でノートを作った直後の記録へ戻すと、本文が `# ` だけのノートになる（作成はすぐ記録し、本文は `record` で記録するため）

壊れた状態には戻らないが、意味の無い途中の点へも戻れてしまう。

#### 考えた形

| 案 | 中身 | よいところ | 困るところ |
|---|---|---|---|
| A. 後でまとめる | 作業の始めの HEAD を控え、終わりに soft reset して 1 つの記録にする | 履歴が人の単位になる | 履歴を書き換える。途中で送信していると壊れる。git の細かい履歴が消える |
| B. 途中で記録しない | エージェントが使う間は作成・削除も未記録に残し、`record` で 1 回だけ記録する | 書き換えが要らない | 途中で落ちると構造の変更まで未記録で残る（開いたときに記録はされる）。Binder のメソッドに「記録しない」動き方が要る |
| C. 記録はそのまま、戻す点に印を付ける | 作業の始まりと終わりを控え、履歴の画面でまとめて見せる。「この作業の前に戻す」は始まりの点へ戻す | git の履歴は細かいまま。書き換えも無い | 印の持ち方と、画面でまとめて見せる処理が要る |

**C がよさそう**（git の記録と、人が戻す点〔チェックポイント〕を分ける）。

#### C の区切り

「1 回の作業」の区切りは Binder がすでに知っている。

- **AI アシスタント（アプリの中の MCP）** — `RunAgent` の始まりと終わりがそのまま 1 回の作業。いちばん簡単
- **binder-mcp** — 呼ばれたときに開き、しばらく呼ばれなければ閉じる（`mcptool/manager.go`）。開いてから閉じるまでの間はロックで Binder も書けないので、その間の記録はすべてエージェントのもの
- **開いたときの知らせ**（穴 3）— `binder-last.json`（前に閉じたときの HEAD）から「前に閉じたあとの外の記録」を数えているのも同じ区切り。外のツール（binder-organize スキル）の作業は、ここで 1 つにまとめて見せられる

印の持ち方の候補（2026-12-05 にメッセージに決めた）:

- 作業の始まりの記録を、ブランチの外の参照で指す（例: `refs/binder/work/<時刻>`。`_docs/binder-transaction.md` の `refs/binder/tx` と同じく `refs/heads/` の外に置き、作業が終わっても消さずに残す）
- 記録のメッセージに作業の ID を添える

画面の操作は 1 つのボタンが 1 つの記録なので、本人には何をした点か分かる。
困るのは主に「自分がしていない作業がまとめて入ってくる」とき（AI の作業と外のツールの作業）。この 2 つに C の区切りを付ければ大部分は片付く。

#### 決めたこと（2026-12-05）: 印は記録のメッセージの trailer

印は、記録のメッセージの末尾に git の trailer で添える。参照（`refs/binder/work/...`）にはしない。

```
DB Update : notes

Binder-Work: <UUID v7>
```

参照と比べたこと:

| | 参照 | メッセージの trailer |
|---|---|---|
| 送信 | 外に出ない（送信は `refs/heads/<name>` だけ。`fs/git.go` の `Push`） | 記録と一緒に出る。取り込んだ側でもまとまって見える |
| 不要データの削除（GC） | 参照が古い記録を指したまま残り、容量が減らない。片付けが要る | 関係しない |
| 履歴の整理（`SquashHistory`） | 作り直した記録はハッシュが変わり、参照が古い記録を指したまま残る。付け替えか削除が要る | `rewriteCommit` がメッセージを写すので、そのまま残る |
| 取り込み | 相手の参照は取ってこない（fetch も `refs/heads` だけ） | そのまま入ってくる |
| 始まりと終わり | 2 つ持つ（参照 2 本か別のファイル） | 同じ ID の記録の、いちばん古いものの親が「作業の前」 |

参照は送信・GC・履歴の整理の 3 か所に後始末が要る。trailer はどこにも手を入れずに済む。
送信した先の履歴でもまとまって見えるが、「AI がまとめて作業した」と分かるのはむしろ役に立つと考えた。

付け方:

- `fs.FileSystem` が「今の作業の ID」を持つ（`BeginWork` / `EndWork` のような形。名前は作るときに決める）。
  その間は `Commit` / `AutoCommit` などがメッセージに trailer を足す。呼ぶ側は変えない
- 区切りは「C の区切り」のとおり。AI アシスタントは `RunAgent` の始まりと終わり、binder-mcp は開いてから閉じるまで。
  どちらも画面とは別の Binder（FileSystem）で開き、持ち主の違う印で画面の書き込みを止めているので、画面の記録は混ざらない
- ID は UUID v7（コードの決まりと同じ。時刻の順に並ぶ）
- 外のツール（binder-organize スキル）は、手順の `git commit` に `--trailer "Binder-Work: <ID>"` を足す。ID を付けないツールの記録は今と同じく 1 件ずつ並ぶ
- 履歴の一覧は 1 行目しか出さないが、ツールチップはメッセージを全部出している。trailer はサーバの側で外す（下の「履歴の画面での見せ方」）

#### 決めたこと（2026-12-05）: 履歴の画面での見せ方

区切りの線を引くだけにはしない（戻せる点が並ぶのは変わらないため）。
同じ `Binder-Work` の記録が続くところを 1 行（作業の行）にまとめ、最初は畳んでおく。広げると今と同じ行を字下げして並べる。

```
▶ 🤖 第 1 章の最後に、まとめの節を追記しました        12 件
     2026-12-05 14:02 – 14:09
  ノートを更新                                    2026-12-05 13:40
```

| | 作業の行 | 広げた中の記録 |
|---|---|---|
| 1 行目 | いちばん新しい記録の 1 行目（AI が `record` で書いた文がここに来る） | 今と同じ |
| 日時 | 始まりから終わりまでと件数 | 今と同じ |
| 選んだとき（右側） | 作業全体で変わったファイル（作業の前から最後の記録までの差） | 今と同じ（その記録だけ） |
| 右クリック | 「この作業の前に戻す」（いちばん古い記録の親へ戻す） | 今と同じ「この記録に戻す」 |

- **作業の途中の点へも戻せるようにする**。広げた中の記録は今と同じく右クリックで戻せる。手間が増えないので残す
- **記録が 1 件だけの作業も作業の行にする**。AI の印と「この作業の前に戻す」が件数によらず同じ形で出るように
- **まとめるのは、同じ ID が続いているところだけ**。取り込みで間に別の記録が挟まれば、そこで別の行に分ける
- **だれの作業か（AI アシスタント・binder-mcp・binder-organize）は分けない**。アイコンは 1 つ。分けたくなったら trailer に `Binder-Tool` を足す
- 作業の行のアイコンは AI の作業と分かるもの（例: MUI の `SmartToy`）。画面に説明の文は書かない

サーバの側でまとめる（画面でまとめると、10 件ずつ読むのに 30 件の作業があれば「もっと読む」で 1 行しか増えないように見えるため）:

- `GetOverallHistory`（と `ByPath` 版）は、作業の行を 1 件と数えて返す。作業の行は中の記録を一緒に持つ
- `fs.CommitInfo` に `Work`（作業の ID）を足し、`Message` から trailer を外す。ノートごとの履歴（`GetFileHistory`）でも外す
- 作業全体で変わったファイルを返すメソッドを足す（範囲を受ける。例: `GetWorkFiles(from, to)` と `ByPath` 版）
- 「この作業の前に戻す」は今の `RestoreToCommit` に作業の前の記録を渡せばよい。いちばん古い記録に親が無い（バインダーの最初の記録）ときは出さない
- 読み取り専用では、今と同じく右クリックのメニューを出さない

#### 作ったこと（2026-12-05）

- fs（`fs/work.go`）
  - `SetWork(id)` / `Work()`。`commit` と `CommitSnapshot` が、作業の ID があればメッセージの末尾に `Binder-Work: <id>` を添える（`withWork`）。取り込みの記録・公開の送信用の一時の記録には付けない
  - `ParseWork` は最後の段落の `Binder-Work` の行だけを外す（同じ段落のほかの trailer は残す）。外したときは本文の末尾の改行も外す。
    `CommitInfo` に `Work` を足し、全体の履歴・ノートごとの履歴・開いたときの知らせ（`CommitsSince`）のメッセージから trailer を外した
  - `GetOverallHistoryRows(limit, offset)` は、同じ ID が続くところを 1 行（`HistoryRow`）にまとめ、行で数えて返す。`Base` はいちばん古い記録の最初の親。
    `GetOverallHistory`（1 件ずつ）は binder-mcp の `history` ツールなどのために残した
  - `GetWorkFiles(from, to)` は 2 つの記録のツリーの差（`getCommitFiles` と同じ分け方。`treeFiles` にまとめた）。`from` が空なら空のツリーから
- 作業の区切り（`mcptool/manager.go`）: 書けるように開いたときに `SetWork`、閉じるとき（残りの記録のあと）に外す。開いたときの Doctor の修復は入らない。
  `Options.Work` が空なら開くたびに新しい ID（binder-mcp）。AI アシスタントは `startAgentMCP` が `RunAgent` ごとに 1 つ渡す（途中で使っていないバインダーを閉じて開き直しても同じ作業）。
  ID は `binder.NewWorkID()`（UUID v7）
- API: `GetOverallHistory` / `GetOverallHistoryByPath` は作業を 1 件にまとめる（`json.HistoryEntry` に `work` / `base` / `commits`）。`GetWorkFiles` / `GetWorkFilesByPath` を足した
- 画面（`OverallHistoryMenu.jsx` / `OverallHistoryDetail.jsx` / `app/historyWork.js`）
  - 作業の行は畳んで出し、左の矢印で広げる。アイコンは左メニューの AI アシスタントと同じ `AutoAwesome`。右に件数
  - 作業の行を選んだ値は `base..hash`（`OverallHistoryApp` の `/overall/detail/:hash` とモーダルの `selectedHash` をそのまま使うため）。右側はそれを見て `GetWorkFiles` を呼ぶ
  - 右クリックは「この作業の前に戻す」（`RestoreToCommit(base)`）。未記録の変更があるときの確かめるダイアログも作業用の文にした。言語ファイルに `overallHistory.restoreWork*` / `workCount`
- binder-organize スキル: 手順の `git commit` に `--trailer "Binder-Work: <作業の ID>"` を足した。ID は 1 回の依頼ごとに 1 つ（PowerShell 5.1 で UUID v7 を作りにくいので GUID でよい。まとめるのは同じ文字かどうかだけ）
- テスト: `fs/work_test.go`（trailer の読み書き・行のまとめ方・ページ・Base・作業全体の差）、`mcptool`（`TestWork`: 作成・`record`・閉じるときの残りの記録が 1 つの作業で、Base が開く前の HEAD）、
  `api/work_test.go`（まとめた件・作業全体の差・ノートごとの履歴・ByPath・作業の前に戻す）、`OverallHistoryMenu.test.jsx` / `historyWork.test.js`
- まだ確かめていないこと: 画面のアプリでの見え方（畳んだ行・広げた行の字下げ・右側の作業全体の差）。
  binder-organize の手元の実体（`Documents\skills\`）は `_docs/skills/` と手で揃える

#### 人の操作でまとめるもの（2026-12-05）

MCP のほかに、人の 1 回の操作で記録がいくつもできるものを調べた。
ほとんどの画面の操作は 1 回で記録 1 つ（作成・変更・削除〔子を持つノートも 1 つ〕・移動・子の非公開化・全部の公開取り消し・未記録一覧からの記録・復元・一括公開〔`GenerateAll`。テンプレートの一括公開・下層公開も〕）。
いくつもできるのは次の 2 つで、どちらも直した。

- **取り込み** — 取り込みの記録（2 親）・開き直したときの直し（スキーマの修復・Doctor）・行の救済（Reconcile Merge）・取り込みの記録のノート（Merge Log）。
  いちばん戻したくなる操作なのに、取り込む前の点が分かりにくい。種類付きの作業にした
  - trailer に `Binder-Work-Kind: merge` を足す（無ければ AI の作業）。「だれの作業かは分けない」の例外は、AI か人の取り込みかの 2 つだけ（AI の中は分けない）
  - api の `merge` / `ApplyMergeResolution` が印を作り、`runClosed` の中の `Repository`（取り込みの記録。`fs/merge.go` も `withWork` を通す）と、開き直したバインダーへ渡す。
    開き直すと FileSystem が新しくなるので、`fs.SetPendingWork(dir, 印)` で置き、`binder.LoadAs` が `fs.Load` の直後に `TakePendingWork` で取り出す
    （`OpenRepository` も `fs.Load` を通るので、`fs.Load` の中では取り出さない）。開くときの直しの記録も作業に入れないと、間に挟まって 1 行にまとまらない。`FinishMerge` のあとで外す
  - 作業の前（Base）は取り込みの記録の最初の親（こちらの HEAD）なので、新しい trailer は要らない
  - 早送りで取り込んだときは自分の記録ができないので印は付かない（相手の記録がそのまま並ぶ）。衝突を返したときも記録しないので付かない（選んで取り込む `ApplyMergeResolution` が改めて付ける）
  - 画面: アイコンを取り込み（`MergeType`）にし、右クリックと確かめるダイアログを「取り込む前に戻す」（`overallHistory.restoreMerge*`）にした
- **OS から幾つものファイルを落とす**（`ImportLocalFiles`） — 1 ファイルごとに記録していた。作業にはせず、記録を 1 つにした（`binder.DropAssets`。`editAsset` を書く `stageAsset` と記録に分けた）。
  途中で断られたら、それまでのものを記録して返す（未記録を残さない）
- まとめなくてよいもの: バインダーの移行（移行前の記録はわざと戻る点に残している）、開いたときの直しだけの記録（その前へ戻しても次に開いたときにまた直す）
- テスト: `api/work_test.go`（`TestMergeWork`: 衝突なしの取り込みが 1 行・取り込む前に戻すと取り込んだ中身と記録のノートが消える、`TestMergeWorkResolvedAndFastForward`: 衝突を選んだ取り込み・早送りでは付かない）、
  `drop_assets_test.go`（3 つ落として記録 1 つ・途中で断られたらそれまでを記録）、`fs/work_test.go` の種類、画面のテスト
- AI アシスタントを `${mcpConfig}` なしで使うと、CLI が自分で `git commit` するので印が付かなかった。2026-12-05 に環境変数で渡すようにした（下）

#### CLI に作業の ID を環境変数で渡す（2026-12-05）

- `RunAgent` は 1 回の頼みごとに作業の ID を 1 つ作り、起動する CLI に環境変数 `BINDER_WORK`（`api.AgentWorkEnv`）で渡す。
  アプリの中の MCP（`startAgentMCP` の `work`）にも同じ ID を使うので、MCP の記録と CLI が自分でした記録が同じ作業になる
- binder-organize スキルは、`BINDER_WORK` があればその値を trailer に使い、無ければ自分で作る（手順の「6. コミット」）
- 頼む文（`agentPrompt`）には書いていない。スキルを使わずに CLI が `git commit` すると印は付かない（その記録は今までどおり 1 件ずつ並ぶ）。
  CLI が環境変数をシェルのツールへ引き継がない場合も同じ
- テスト: `TestRunAgent`（環境変数が CLI に渡る）、`TestRunAgentMCP`（MCP の記録の作業の ID が CLI に渡した ID と同じ）

## MCP サーバにする場合（binder-mcp。最初の版を作った）

MCP で得られるのは 2 つで、どちらも今は別の手段で代わりにしている。

- 同時に書いて壊れるのを防ぐ → 印で防いでいる。ただし印は排他で、「アプリを開いたまま書ける」にはならない
- UI と同じ経路を通る（書き込みの順番・UUID・CSV のエスケープ・記録が自動で守られる） → 印では埋まらない。Validate と Doctor が後から確かめている

MCP サーバにしても binder-organize は置き換えられない（開いているバインダー 1 つしか扱えないので、バインダー間の処理と大きな構造変更は外のエージェントのまま）。
MCP 経由の編集では穴 1 は起きない（アプリ自身が UI と同じ経路で書く）。穴 3 は残る。

### 進める理由と、決めたこと（2026-11-26）

**目指すもの**: aibow の画面やほかのエージェント（MCP に対応していればどれでも）から、スキルを読ませずに、文章をどうしたいかをプロンプトで頼むだけで編集できること。
Binder の決まり（書き込みの順番・UUID・CSV・記録）はツールの後ろで Binder が守り、ノートの構成などはツールの説明とサーバの instructions で伝える。
上の 2 つの効果のうち「UI と同じ経路を通る」がこれにあたり、印（ロック）では得られない。
aibow は MCP のクライアントを持っている（stdio で子プロセスを起動する形と Streamable HTTP の両方）ので、aibow 専用のものは要らない。

- **別の exe（stdio）で作る**（仮の名前 `binder-mcp`）。エージェントの設定に exe のパスを書けば、エージェントが起動する。
  `binder.Load` で開くので「開いている」印を取り、Binder で開いている間は断られる（Binder を閉じて任せる使い方）。
  引数でバインダーを指定するので、複数のバインダーも扱える
- **アプリの中でも動かせる形にしておく**。ツールの定義と中身（バインダーへの読み書き）を、つなぎ方（stdio / Streamable HTTP）から分けたパッケージに置く。
  exe は stdio + 自分で開いたバインダー、アプリの中なら Streamable HTTP + 今開いているバインダー、と外側だけを差し替える。
  アプリの中で動かすときに足すもの: 決まったポート（今のプレビュー用の HTTP サーバはポートが毎回変わる）、画面の操作との排他、書き換えたあとに画面を更新する知らせ

### 設計案（2026-11-26）

#### 置き場所と使うもの

- **SDK は `github.com/modelcontextprotocol/go-sdk` を直接使う**（v1.8.0。aibow と同じもの。`go 1.25.0` なので Binder の 1.26 のままでよい。stdio と Streamable HTTP のサーバを持つ）。
  aibow の部品（下の節）は import しない。import すると Binder が Go 1.27 に上がるため。`tool.Replace` と同じ考え（1 か所に決まらなければエラー）は自分で書く
- **ツールの層**: ルートのパッケージ（仮に `binder/mcptool`。SDK のパッケージ名 `mcp` と重ねない）。ルートの `binder.Binder` のメソッドを呼ぶ（`api.App` は使わない。`LoadBinder` が開いた履歴を `setting.json` に書くなど、画面のための動きを持つため）。
  つなぎ方を知らない（`*mcp.Server` にツールを登録する関数と、バインダーを渡す口だけを持つ）
- **exe**: `_cmd/mcp/`（`_cmd/binder`・`_cmd/lite` と同じく `module main` + `replace binder`）。stdio でつなぐ。仮の名前 `binder-mcp`
- **標準出力はプロトコル専用**。ログは `binder/log` からファイル（と標準エラー）へ。`fmt.Print` や標準出力に出すライブラリを混ぜると、つながりが壊れる
- 呼び出しは 1 つずつ通す（ツールの層で排他）。SDK は並行して呼ぶことがある

#### Binder との関係

- 開くのは `binder.Load`（UI と同じ）。「開いている」印に**ツールの名前（`binder-mcp`）を入れる**（`fs.OpenInfo.Tool`。穴 1 で足したもの）。
  Binder で開こうとすると「binder-mcp が編集しています」になり、読み取り専用で開ける。今の `AcquireOpen` は `tool` を書かないので、プロセスごとに名前を持たせる口（例: `fs.SetOpenTool`）を足す
- 印を下ろすときは `binder-last.json` を書かない（`SkipLastClose`）。書くと、次に Binder で開いたときに MCP での記録が「外部の記録」として知らされない（穴 3）。
  記録の署名はバインダーのユーザ（Binder で記録したときと同じ）なので、知らせに出る
- Binder がそのバインダーを開いているときは、読むだけなら `LoadReadOnly` で応じ、書くツールは「Binder で開いているので書けません。Binder で閉じてから頼んでください」で断る
- 公開・送信・取り込み・ブランチ・テンプレート・プラグインは扱わない（画面でする）。テンプレートは 2026-12-15 に読み書きできるようにした（下の「テンプレートと関数の説明」）

#### ツール（最初の版）

本文は Markdown（ノート）と Mermaid（図）。ID は UUID v7 で、ツールはすべて ID で指す（名前は人に見せる用）。結果はモデルが読みやすい文（行番号付きの本文・アウトライン）で返す。

| ツール | 中身（Binder のメソッド） | 読む/書く |
|---|---|---|
| `list_binders` — Binder で開いた履歴のバインダー（パス・名前） | `settings` の `histories`・`binder.json` | 読む |
| `get_tree` — ツリーをアウトラインで返す（ID・種類・名前・非公開・行数）。根と深さを指定できる | `GetBinderTree` | 読む |
| `read` — ノート・図・テキストのアセットの本文（行番号付き。行の範囲を指定できる）と名前・説明・親。アセットは alias と MIME も | `GetNote` / `ReadNote`・`GetDiagram` / `ReadDiagram`・`ReadAssetBytes`（アセットは 2026-12-16 に足した。バイナリは断る） | 読む |
| `search` — 本文を行単位で探す | `Search` | 読む |
| `history` — 最近の記録（日時・記録した人・メッセージ） | `GetOverallHistory` | 読む |
| `create_note` — 親・名前・本文・説明・兄弟の中の位置を指定して作る | `EditNote`（作成。ここで記録される）→ `SaveNote` → `MoveNode`（位置） | 書く |
| `create_diagram` — 同じく図を作る。ノートに差し込むときは本文に `{{drawDiagram "ID"}}` を書く | `EditDiagram` → `SaveDiagram` | 書く |
| `replace_text` — ノート・図・テキストのアセットの本文の一部を置き換える（1 か所に決まらなければエラー） | `ReadNote` → `SaveNote`（図も同じ。アセットは `ReadAssetBytes` → `SaveAssetContent`） | 書く |
| `write_text` — 本文を丸ごと置き換える | `SaveNote` / `SaveDiagram` / `SaveAssetContent` | 書く |
| `update_info` — 名前・説明・非公開を変える。アセットは alias（ファイル名・公開先のパス）も変えられる | `EditNote` / `EditDiagram` / `EditAsset`（アセットは 2026-12-16 に足した。alias が重なれば何も書かずに断る） | 書く |
| `move` — 親と兄弟の中の位置を変える | `MoveNode`（並びは今の兄弟から作る） | 書く |
| `record` — ここまでの変更を記録する（メッセージを付ける） | `CommitFiles`（`GetModifiedIds` の分） | 書く |
| `delete` — 消す（頼まれたときだけ。決めること 3） | `RemoveNote` / `RemoveDiagram` / `RemoveAsset`（アセットは 2026-11-29 に足した） | 書く |

書くツールには MCP の注釈（`readOnlyHint` / `destructiveHint`）を付ける。確認するかはクライアントに任せ、Binder は記録して履歴から戻せる形にする（「結果を確かめて戻す」）。

#### サーバの説明（instructions）に書くこと

スキルの手順書の代わり。モデルが最初に受け取る。長くしない（詳しいことはツールの説明に書く）。

- バインダーは、ノート（Markdown）と図（Mermaid）とアセットのツリー。`index` が根。ツールは ID で指す
- 本文の中で使える関数: `{{drawDiagram "ID"}}`（図を描く）、`{{assetsImage "ID"}}`、`{{link "ID"}}` / `{{url "ID"}}`（ほかのノートへのリンク）、`{{embed "ID"}}`。
  ID は `get_tree` で調べる。存在しない ID を書くと描画が失敗する（binder-organize の `reference/render-functions.md` から要るものだけ）
- 自分で用意できない箇所（スクリーンショットなど）は `TODO:` を含む書式で残す
- ツールで届かない材料（ほかのフォルダの履歴・Web のページなど）が要るときは、ツールや権限を増やすよう頼まず、何が要るかとそのわけを言って、ユーザに持ってきてもらう。
  権限の話はメモを取る人には分かりにくく、材料なら頼まれたとおりに渡せるため（2026-12-01。マニュアルを直していたエージェントが、アプリのリポジトリの `git log` の許可を求めてきたことから）
- 消すのは頼まれたときだけ。公開・送信はしない
- 終わったら `record` で、何をしたかが分かるメッセージを付けて記録する。ユーザは Binder の「履歴」から確かめ、戻せる

#### 決めたこと（2026-11-26）

1. **記録は `record` でまとめて** — 書くツールは未記録で残し（Binder の画面で保存したのと同じ）、エージェントが終わりに `record` でメッセージを付けて記録する。
   履歴では 1 回の依頼が 1 つの記録になり、「1 つ前」を復元すれば戻る。
   記録し忘れたときは、バインダーを閉じるとき（下の 3。サーバが終わるときも）に残りを記録する（メッセージは「binder-mcp での変更（記録し忘れ）」のようなもの）。
   ノートと図の作成は、今の `EditNote` / `EditDiagram` が作るときに記録まで行うので、そこだけは別の記録になる
2. **バインダーはツールの引数で指定する** — 全部のツールに `binder`（パス）を持たせ、`list_binders`（Binder で開いた履歴 `setting.json` の `histories` と、各バインダーの名前）を足す。
   exe の起動引数で既定のバインダーを指定でき、そのときは `binder` を省ける。バインダー間の処理（「メモから技術メモへ移して」）は、読んで・作って・消す、の組み合わせでできる
3. **開くのは使う間だけ** — 呼ばれたときに開き、しばらく（例: 1 分）呼ばれなければ閉じる。閉じるときに未記録が残っていれば記録する。
   aibow などがサーバを起動したままにしても、頼んでいないときは Binder で開ける。頼んでいる最中に Binder で開くと「binder-mcp が編集しています」で、読み取り専用でだけ開ける
4. **`delete` を入れる** — `destructiveHint` を付け、説明で「頼まれたときだけ」と伝える。子を持つノートは消さない（`withChildren` は false で呼ぶ）。記録されるので履歴から戻せる。
   2026-11-29 にアセットも足した（Binder から頼んで「消して」と言ったら断られたため）。レイヤーを持つアセットは画面と同じく消さない。
   図・アセットを消す前に、ID を `search` して使っているノート（`{{drawDiagram}}`・`{{assetsImage}}`・`{{embed}}`）をユーザに伝えるよう説明に書いた（消すと、そのノートの表示が失敗する）

#### 作ったこと（2026-11-26）

名前は仮のまま（`mcptool`・`_cmd/mcp`・`binder-mcp`）で作った。

- **`mcptool/`**: `manager.go`（開いて閉じる・呼び出しを 1 つずつ通す・使わなければ閉じる・閉じるときに残りを記録する）、
  `tools.go`（13 のツール）、`instructions.go`（サーバの説明）。ツールの説明・結果・エラーは英語で書いた（どの言語のモデルでも読みやすい。ユーザへの返事はモデルがユーザの言葉でする）
- **`_cmd/mcp/`**: `main.go` と `version`。`_cmd/build.go versionup` が `_cmd/mcp/version` も書き換える
- **Binder 側に足したもの**:
  - `fs.SetOpenTool`（このプロセスの印に `tool` を入れる。exe が起動したときに呼ぶ。`NewManager` では呼ばない。アプリの中で動かすときは `Options.Tool` の持ち主で開く。下の「アプリの中の MCP」）
  - `Binder.CommitModified`（自動保存の記録を、メッセージを渡せる形に分けた。`record` と閉じるときの記録が使う）
  - MCP の Go SDK（`github.com/modelcontextprotocol/go-sdk` v1.8.0）
- **作りで決めたこと**:
  - 開く前に `setup.CheckCompat` を見て、移行が要る・新しすぎるバインダーは断る（移行は Binder の画面で）。そのために exe も版を持つ
  - Binder が開いている（`ErrOpenedElsewhere`）なら、読むツールは `LoadReadOnly` で答え（`get_tree` は「read-only」と書き添える）、書くツールは断る。
    読み取り専用で開いたあとに書く呼び出しが来たら、開き直してみる（Binder が閉じていれば書ける）
  - 開いたときに `binder.Load` が集める外部の変更・修復の知らせ（穴 3）は捨てる（Binder の画面で知らせるもの。`binder-last.json` を書かないので、次に Binder で開いたときにも出る）
  - `create_note` / `create_diagram` / `move` / `update_info` / `delete` は、今の Binder のメソッドが記録まで行う。未記録で残るのは本文（`create_*` の本文・`replace_text`・`write_text`）
  - `replace_text` は、本文が CRLF で `old_text` が LF だけなら、改行を揃えてから探す
- **ビルドの注意**: ルートのパッケージが cgo（`chai2010/webp`）を使うので、`-ldflags="-w"` を付けないと Windows で起動しない exe になる（`_cmd/README.md`）
- **確かめたこと**:
  - `mcptool/mcptool_test.go`（MCP のクライアントからメモリ上でつないで呼ぶ）: 作る・読む・置き換え（1 か所に決まらない・見つからない・全部）・探す・記録と履歴、図、位置の指定・並べ替え・ほかの親へ・自分の下へは断る、
    名前・説明・非公開、消す（子があれば断る・index は断る）、閉じるときに残りを記録して `binder-last.json` は変わらず Binder で開くと MCP での記録が知らされる、使わなければ閉じる、binder の指定、移行が要るバインダーは断る
  - ビルドした exe を、別の Go のプログラムから stdio で起動して確かめた: ツール 13 個と説明（1604 文字）が届く（標準出力が汚れていない）、開いている間は別のプロセスから見てロックされていて `tool` が `binder-mcp`、
    サーバが終わるとロックが外れる、別のプロセス（Binder の代わり）がロックを持つと読むのは読み取り専用・書くのは断る、外れたら書ける、記録し忘れはサーバが終わるときに記録される
- **まだのこと**:
  - aibow・Claude Desktop・Claude Code から実際に使う（モデルがツールと説明で迷わずに編集できるか）。設定の書き方と試す手順は [binder-mcp.md](binder-mcp.md)。
    Claude Code（`claude -p`）は 2026-11-29 に確かめた（下の「Binder から頼む」の「確かめたこと」）。aibow・Claude Desktop はまだ。
    aibow は 0.10.0 の次の版からサーバの説明（instructions）をモデルに渡す（2026-11-26 に aibow の `features` へ入った）。0.10.0 まではシステムプロンプトに貼る
  - 配り方: ローカルは `_cmd/build.go install` で Binder・Lite と同じ場所へ入れる（[local-deploy.md](local-deploy.md)）。
    GitHub のリリースでは、本体の zip に入れず、使う人だけが落とす別の zip（`binder-mcp-<版>_<OS>_<arch>.zip`）を同じリリースに並べる（2026-11-29。release.yml）。
    版を Binder と揃えるため、別のリリースには分けない。
    毎回出す必要はない（古い binder-mcp も、`minAppVersion` が上がるまでは新しい Binder のバインダーを開ける）が、
    ルートのどの変更が binder-mcp に効くか（fs・db・Doctor の直しも入る）を毎回見分けるのは間違えやすいので、いったん毎回同時に出す（2026-11-29）。macOS も Developer ID で署名して notarize する（`_cmd/mcp/Taskfile.yml` の `sign:notarize`。[macos-signing.md](macos-signing.md)）。
    残り: 次のリリースで、macOS で落として起動できるか（Gatekeeper に止められないか）を確かめる
  - 設定の書き方をどこに書くか（README か、マニュアルか）
  - 先の案: Binder の中で MCP を動かす（上の「アプリの中でも動かせる形にしておく」）。そのときも binder-mcp は残し、Binder が動いていれば中継・いなければ自分で開く橋渡しにする案。
    2026-11-29 の時点では作らず、先に binder-mcp の上で画面から頼む入口を作る（下の「Binder から頼む」）
  - 画面の「binder-mcp が編集しています」の表示（穴 1 の画面の確認と一緒に）

### テンプレートと関数の説明（2026-12-15）

AI アシスタントにテンプレートの編集を頼むと、エージェントが「テンプレート関数の一覧か、Binder 本体のソースのうち関数を定義しているところを教えて」と聞き返してきた。
頼む人は関数の仕様を知らないし、知っている必要もない。

- 関数の説明は `_docs/publish-design.md`（開発者向け）と binder-organize の `reference/render-functions.md`（配布するスキル）にしか無く、サーバの説明には本文でよく使う 4 つしか無かった
- MCP はテンプレートを読めも書けもしなかった（上の「Binder との関係」で外していた）。エージェントはファイルを直接見るしかなく、関数の説明も無いので聞き返した。
  サーバの説明の「ツールで届かないものはユーザに頼む」のとおりに動いた結果

#### 決めたこと

- **A. 関数の説明を MCP から引ける形にする**。読むだけのツール `functions` を足し、関数と引数・返すノートのフィールド・テンプレートに渡るデータ・テンプレートの決まりを返す。
  サーバの説明は長くせず、「ほかの関数・引数・データ・テンプレートの決まりは functions で。Binder のソースは要らない」と案内するだけにする
- **B. テンプレートを MCP で読み書きできるようにする**。頼む人にとって「見た目を直して」は自然な頼みで、ファイルを直接書かせると CSV・記録の決まりから外れる
  - 見つける: `get_tree` の後ろに種類ごとに並べる（テンプレートは structures に載らないので、ツリーの中には出せない）。根を指定したときは出さない
  - 読む・書く: `read`・`search`・`replace_text`・`write_text`。本文と同じく `record` まで未記録
  - 名前・説明: `update_info`（画面と同じく `EditTemplate` がその場で記録する）
  - **作る・消す・並べ替え・ノートに割り当てるは、まだ画面でする**（消すのは断る）。頼まれ方を見てから足す
  - ノートを `read` すると使っているテンプレート（`layout_template` / `content_template`）、図なら `style_template` を出す。「このページの見た目」がどのテンプレートか分かるように
  - **書く前に構文を確かめる**。壊れたテンプレートは、それを使うページがすべて描けなくなる。描くときと同じく html/template で読み、閉じていない `{{`・知らない関数・`{{ end }}` の食い違いなら保存せずにエラーを返す（ID の実在や実行時のエラーは見ない）。diagram は Mermaid の init の設定なので見ない
  - テンプレートは全部のページに効くので、サーバの説明に「頼まれたときだけ変える」と書く
  - テンプレートの ID は `template:` を付けて指す（下の「作ったこと」。ノートと ID が重なることがあるため）
- CSS（テキストアセット）はまだ書けない。説明には「`<style>` をレイアウトに書くか、ユーザに伝える」と書いた（2026-12-16 に書けるようにした。下の「テキストのアセットを読み書きする」）

#### 作ったこと

- `mcptool/functions.md`（英語。`go:embed` で `mcptool.Functions`）と `functions` ツール（`mcptool/functions.go`）。ツールは 14 になった
- `binder.TemplateFuncNames()`（`defineFuncMap` の名前）。`TestFunctions` が、すべての関数が `functions.md` に `{{名前` の形で書かれているかを確かめる。**関数を足して説明を書き忘れるとテストが落ちる**
- `binder.CheckTemplate(typ, text)`（`template_check.go`）。`writeText` がテンプレートのときに呼ぶ
- `typeOf` は structures に無い ID をテンプレートとして探す。`get_tree` の `writeTemplates`、`read` の `writeHeader`（テンプレートの種類・使っているテンプレート）
- テスト: `TestTemplate`（一覧・ノートの使っているテンプレート・読む・構文の誤りは書き換わらない・置き換え・名前と説明・消すのは断る・記録されてきれいになる）、`TestCheckTemplate`、`TestTemplateFuncNames`
- 画面のアプリの AI アシスタントで試すと、blog のプリセットのトップページのテンプレートが開けなかった（2026-12-15）。
  テンプレートの ID はノートと同じことがある（プリセットはノートもテンプレートも `index`）。ツールはツリーを先に探すので、`index` を渡すとノートが開いた。
  エージェントはファイルを直接書こうとしたが、手元のフックに止められて書けなかった
  - **テンプレートの ID は頭に `template:` を付けて渡す**。`get_tree`・`read`（使っているテンプレート）・`search` はテンプレートの ID を印付きで出す。
    印が無い ID は今までどおりツリーを先に探し、無ければテンプレートを探す（ID が重ならないテンプレートは印が無くても指せる）
  - テスト: `TestTemplateSameIdAsNote`（blog のプリセットで、`index` はノート・`template:index` はテンプレートを読み書きする）
- まだのこと: 直したあとで、画面のアプリの AI アシスタントにテンプレートの編集を頼み、聞き返されずに直せるかを確かめる

#### テキストのアセットを読み書きする（2026-12-16）

- きっかけ: AI アシスタントにアセットの編集を頼むとできなかった。`read` / `replace_text` / `write_text` がノート・図・テンプレートだけで、CSS などは「`<style>` をレイアウトに書くか、ユーザに伝える」と案内していた
- **テンプレートと同じく、3 つのツールでテキストのアセットも読み書きする**。画面のテキストアセットの編集と同じく `SaveAssetContent` で書き、本文と同じく `record` まで未記録
  - `read` はアセットのとき alias（公開先のパス）と MIME を出す（CSS か JS かが分かるように）
  - **バイナリのアセット（画像など）は断る**。`Binary` の印か、中身が UTF-8 でなければ読みも書きもしない（文字列として置き換えて書き戻すと壊れる）
  - サーバの説明: テンプレートと同じく、ページが読み込む CSS・JS を変えるとそれを使うページがすべて変わるので、頼まれたときだけ変える。`functions.md` の「CSS は書けない」は消した
  - 作る・中身の差し替え（画像の入れ替え・アップロード）はまだ画面でする
- テスト: `TestTextAsset`（CSS を読む・置き換える・丸ごと書く・record までは未記録・バイナリは読み書きを断り中身が変わらない）。
  テストの `headMessage` が `assets/` の未記録を見ていなかったので足した

### aibow の部品を使う案

aibow（別リポジトリ）の `tool` と `mcp/server` を import して簡単にする案がある（aibow 側の仕様は `_docs/features/0045-as-parts.md`）。
**aibow の側には、使い手が Binder だと教えない**（汎用の部品として作ってほしいため。Binder 固有の検討はこちらに書く）。

- 使えるもの
  - `tool.Replace`（ノート本文の一部を書き換える。1 か所に決まらなければエラー）。全文を上書きさせるより安全で、一番役に立つ
  - `mcp/server`（引数の確かめ・時間の上限・失敗を isError で返す）。SDK を直接使っても書ける量
  - `tool.UnifiedDiff` はあれば使う程度（`fs/diff.go` がある）
- aibow 側で先に要るもの（まだ無い）: `Options.Custom`（組み込みのツールの代わりに自分のツールだけを出す）、`tool.Hinted`（確認は要らないが読むだけでもない、の印）
- 確認は Binder の側で受け持つ。「そのまま実行して記録し、履歴から戻す」。クライアントに確認させる形は、対応していないクライアントでは書き換えが全部断られる

### 入れる前に決めること

- **Go の版**: aibow は 1.27。Binder は今 1.26（ルート・`_cmd` の各モジュール。CI は `.github/variables` の `GO_VERSION`）。import すると 1.27 に上がる
- **つなぎ方**: 画面のアプリは標準入出力を持たないので Streamable HTTP。プレビューの HTTP サーバは `127.0.0.1:0` でポートが毎回変わる。
  クライアントの設定には決まった URL が要るので、ポートを決めるか、橋渡しの小さな exe を作る
- **時間の上限**: `mcp/server` の既定は 10 秒。記録を伴うツールは大きなバインダーで超えるかもしれない
- **画面との同居**: MCP の呼び出しは画面の操作と並行して届く。排他と、書き換えたあとに画面を更新する知らせが要る
- **依存**: `tool` を import すると `x/net`・`pkg/diff` などが付いてくる。ログは `slog.Default()` に出る（Binder は `log/` から出す決まり）。aibow を CI から取得できるか

## Binder から頼む（案。2026-11-29）

Binder の画面からエージェントに頼めるようにする。binder-mcp があれば外のチャット欄から頼めるが、
頼むたびに Binder を閉じ、外のエージェントへ切り替え、終わったら開き直すことになる。

### 考えた形

| 形 | 中身 | 判断 |
|---|---|---|
| A. チャット欄から API を直接呼ぶ | Binder がチャット欄を持ち、AI の API を呼ぶ | 採らない。API キー・課金・モデルの選択を Binder が抱え、特定の AI を前提にする（上の「方針」） |
| B. アプリの中で MCP を動かす | Binder が Streamable HTTP の MCP の口を持ち、開いたままのバインダーを外のエージェントが書く。プロンプトは外のチャット欄に書く | **今は作らない**（下の「アプリの中の MCP を後にする理由」）。C のつなぎ方だけをアプリの中の MCP にしたのは別（下の「アプリの中の MCP」） |
| C. 画面から CLI を起動する | Binder の入力欄から、外のエージェントの CLI（`claude -p` など）を起動する。CLI は binder-mcp でバインダーを書く | **binder-mcp の上で作る** |

### アプリの中の MCP を後にする理由

- これで新しくできるのは、実質「開いたまま書かせる」だけ。そして難しいのは HTTP の口・ポート・トークンではなく、**開いているエディタとの同居**
  - 打っている途中（未保存）のノートを外から書き換えたとき、どちらを残すか
  - 画面にある本文と Ctrl+Z の履歴（ノート・タブを切り替えても戻せる）を、外からの書き換えのあとにどう扱うか
  - ツリー・タブ・本文を読み直させる知らせと、画面の操作との排他
- binder-mcp は「閉じてから頼む」ことで、これをまるごと避けている
- binder-mcp を実際のエージェントから使う確認がまだ（上の「まだのこと」）。どこが不便かが分かってから作る

作るきっかけ: C を使って、頼んでいる間は書けない（読み取り専用になる）のがつらい、という不満が繰り返し出たとき。
「いま開いているノート・選んでいる範囲」を渡したい、は C でも足りる（下の「渡すもの」）。
作るときのつなぎ方は、binder-mcp を橋渡しにする（エージェントの設定は binder-mcp を起動するままにし、Binder が動いていれば Binder の口へ中継する。
Binder は起動したときにポートとトークンを `~/.binder/` の下に書き、`127.0.0.1` だけで待ち受ける）。Claude Desktop は設定に stdio しか書けないので、橋渡しがあれば同じ設定で済む

### 流れ（C）

いまある部品（読み取り専用で開く・ロックが外れたら開き直す・外部の記録の知らせ・binder-mcp）を組み合わせる。

1. 入力欄に頼むことを書く
2. Binder が自分を**読み取り専用に切り替える**（ロックを外す。`ReleaseOpen` が `binder-last.json` に今の HEAD を書く）
3. 設定のコマンドを起動する（作業フォルダはバインダーのフォルダ）。CLI が binder-mcp を起動し、binder-mcp がロックを取って書く
4. コマンドが終わるのを待つ。CLI が終わると、子の binder-mcp も終わり、ロックを外して記録し忘れを記録する
5. Binder が開き直す。外部の記録の知らせ（穴 3）で「前に閉じたあと、ほかで N 件記録されています。」が出て、「履歴」で確かめて戻せる

### コマンドの設定

- **コマンドは設定に書く**（exe と引数の並び。MCP の設定と同じ形）。`claude -p` に決め打ちしないので、ほかのエージェントの CLI も使える。
  AI・API キー・課金は CLI の側が持ち、Binder は持たない
- 引数の中の置き換え（例）: `${prompt}`（頼んだこと）、`${binder}`（バインダーのパス）、`${note}`（開いているノートの ID）、`${selection}`（選んでいる範囲）。
  シェルを通さず、引数を 1 つずつそのまま渡す（頼んだ文に引用符や記号があっても壊れない・ほかのコマンドにならない）
- 例（Claude Code）: `claude -p ${prompt} --mcp-config <binder-mcp の設定> --allowedTools <binder のツール>`。
  `-p` は途中で許可を聞けないので、binder-mcp のツールを許可しておかないと書けずに終わる（確かめること）

### 渡すもの

- 頼んだ文に、Binder が前置きを足す: バインダーのパス、開いているノートの ID と名前、選んでいる範囲（行の範囲と中身）。
  「このノートを分けて」「ここを直して」が、外のチャット欄より通じる
- 置き換え（`${note}` など）でも渡せるので、前置きを足すかは設定で選べるようにするか、作るときに決める

### 相談する

`claude -p` は 1 回きりで終わるので、上の流れだけでは「どう分けるのがいい？」→「じゃあそうして」のようなやり取りができない。

**相談（読んで話すだけ）は、Binder を開いたままでも今できる**。binder-mcp は、Binder が開いているバインダーでも読むツールには `LoadReadOnly` で答え、断るのは書くツールだけ（上の「作ったこと」）。
外の端末で `claude` を起動すれば、Binder を開いたまま相談でき、書く段階でだけ Binder を退かせればよい。

相談を Binder に持ち込む形:

| 形 | 中身 | 良いところ | 気になるところ |
|---|---|---|---|
| ① 外の端末を開く | Binder のボタンで、バインダーのフォルダを作業フォルダにした端末を開き、設定のコマンド（`claude` など）を起動する | 一番安い。相談・許可の確認など CLI の機能がそのまま使える | 画面は Binder の外 |
| ② Binder の中に端末を埋め込む | Binder の中に端末を置き、対話型の CLI をそのまま動かす | Binder の中で相談できる。どのエージェントの CLI でも動く（方針に合う） | 端末の部品（xterm.js・Windows の ConPTY など）を入れるので重い |
| ③ 会話を続ける呼び出し | Binder に会話の欄を作り、送るたびに前の会話の続きとして CLI を呼ぶ（Claude Code なら `--resume` / `--continue`。確かめていない） | 見た目は Binder のチャット | 続け方が CLI ごとに違い、事実上 Claude 専用になる |

**書くときの切り替え**はどの形でも要る: 相談中は Binder を開いたままにし、エージェントが書こうとして断られたら（`the binder is open in Binder ...`）、
Binder の「任せる」ボタンで読み取り専用に切り替え、ロックを外す。終わったら開き直し、外部の記録の知らせで確かめる。
ボタンを押すまでは書かれないので、相談の間に勝手に書き換わることはない。

進め方の案: まず①で相談の使い方と書くときの切り替えを試す（ボタン 1 つでほぼ作れる）。Binder の中に置きたくなったら、方針に合う②へ。③は Claude 専用になるので②より後。

### 決めたこと（2026-11-29）

1. **入力欄の置き場所** — 左メニューに「頼む」ボタンを足し、モーダルを開く（エディタのツールバーには置かない。書式のボタンの場所で、図やツリー全体の依頼に合わない）
   - 今の作り（`app/Menu.jsx` のボタン → `Event.jsx` の新しいイベント → `App.jsx` のモーダルの状態。`ModalWrapper`）に乗せる
   - 書く操作なので、テンプレート・未記録一覧・未公開一覧と同じく、読み取り専用のときは出さない
   - モーダルに、入力欄・実行中の表示・返事をまとめる
2. **未保存・未記録の変更** — 頼む前に Binder が自動で記録してから渡す（断らない・聞かない）
   - 入力の保存は 1 秒の debounce（`editor-save.js`）で、今は待っている保存を済ませる口が無い。足す
   - 記録は自動保存と同じ `Binder.CommitModified`（`autosave.go`）。ユーザの変更とエージェントの変更が別の記録になり、`record` に混ざらない
3. **設定の置き場所** — アプリの設定（`setting.json`）。`binder.json` は記録されてリモートにも送られるので、PC ごとの exe のパスに向かない
   - 外部エディタ（`Look.Editor` の Program / Args。`window.go` の `RunEditor` が `exec.Command` で起動する）と同じ形で、コマンドと引数を書く
   - **binder-mcp のパスも設定に持ち、Binder が MCP の設定の JSON を一時フォルダに書き出して `${mcpConfig}` で渡す**。中身は `mcpServers` → `binder`（名前は固定。`--allowedTools "mcp__binder"` と合わせる）→ binder-mcp と `-binder <開いているバインダー>`。ユーザは JSON を手で書かない（**2026-11-30 に変えた**: binder-mcp は使わず、アプリの中の MCP の URL とトークンを書く。下の「アプリの中の MCP」）
   - 置き換えは `${prompt}`・`${binder}`・`${note}`・`${selection}`・`${mcpConfig}`
   - 既定のコマンドは持たない（特定のエージェントを前提にしない）。コマンドが空なら「頼む」ボタンを出さない。ひな形（Claude Code 用など）を選べるようにするかは作るときに決める
4. **待っている間** — モーダルに実行中と経過時間を出し、「止める」ボタンだけを置く。時間の上限は持たない
   - 動いている間、モーダルは「止める」以外で閉じない
   - 止めるときは、子の binder-mcp まで止める（Windows はプロセスツリーごと。ジョブオブジェクトなど）。binder-mcp を止めると閉じるときの記録は動かないが、ロックは OS が外し、残った `binder-open.json` は次の `AcquireOpen` が古い印として扱う。
     書きかけの本文は未記録一覧に、記録されていない `db/` は開いたときの外部の変更の知らせ（穴 3）に出る
   - 終わったら（止めても）書ける形で開き直す。ロックがまだ外れていなければ（binder-mcp が残っているなど）、読み取り専用で開き、鍵のボタンで開き直す（今の作り）
5. **返事** — 終わったら、CLI の標準出力をモーダルに Markdown として出す。失敗（終了コードが 0 でない）のときは標準エラーも出す
6. **会話を続けるか** — 入力欄からは 1 回きり。相談は上の「相談する」の①〜③で別に作る（**2026-11-29 に変えた**。下の「会話にする」）
7. **「任せる」の切り替え** — C では頼んだ時点で Binder が自分で読み取り専用に切り替えるので要らない。相談の①を作るときに決める

5〜7 はおすすめのまま決めた（ユーザに聞いたのは 1〜4）。
頼んだ文に Binder が前置き（バインダー・開いているノート・選んでいる範囲）を足すかは、上の「渡すもの」のとおり作るときに決める。

### 作るもの（案）

- Go（api）: 設定の項目（コマンド・引数・binder-mcp のパス）、起動（MCP の設定の JSON を書き出す → 置き換え → `exec.Command` → 標準出力・標準エラーを集める → 終わりを知らせる）、止める（プロセスツリーごと）
- フロント: 左メニューのボタン、モーダル、待っている保存を済ませる口、頼む前の記録 → `LoadBinderReadOnly` で開き直す → 終わったら `LoadBinder` で開き直す（開き直したときの `TakeDoctorReport` で外部の記録が知らされる）
- 設定画面: アプリの設定にコマンドの欄（「エディタ」の外部エディタの並びか、新しいタブか）
- 言語ファイル: ボタン・モーダル・設定の文言（ja / en）

### 作ったこと（2026-11-29）

- 設定: `settings.Agent`（`program` / `args` / `mcpPath`。`setting.json` の `agent`）。`settings/agent.go`
- API（`api/agent.go`）: `GetAgent` / `SaveAgent` / `RunAgent(prompt, mode, id, selection)` / `StopAgent`
  - `RunAgent` は、開いているバインダーが読み取り専用でなければ断る（`ErrAgentNotHandedOver`）。同時に 1 つだけ（`ErrAgentRunning`）
  - バインダーのパスは絶対パスにしてから使う（作業フォルダもバインダーにするので、相対パスのままだと `-binder` がずれる）
  - 引数は外部エディタと同じ書き方で分け（`splitArgs`）、分けたあとに印を置き換える。シェルは通さない
  - `${mcpConfig}` があるときだけ、`%TEMP%\binder\agent-mcp-*.json` に MCP の設定を書き、終わったら消す。サーバの名前は `binder`
  - 頼んだ文の前に、バインダー・開いているノート／図の ID・選んでいる範囲を英語で足す（`agentPrompt`。「渡すもの」で決めていなかったところ）
  - Windows はコンソールの窓を出さずに起動し（`CREATE_NO_WINDOW`）、止めるときは `taskkill /T /F` でツリーごと止める。ほかの OS はプロセスグループに SIGTERM
  - 終了コードが 0 でなくてもエラーにせず、`json.AgentResult`（出力・標準エラー・終了コード・止めたか）で返す
- フロント
  - 左メニューの「頼む」（`Menu.jsx`。コマンドが空なら出さない。読み取り専用でも出さない。設定を保存すると `binder:agent:changed` で出し直す）
  - `dialogs/AgentModal.jsx`: `flushSave`（`editor-save.js` に足した、待っている保存をすぐ済ませる口）→ `AutoSave` → 読み取り専用で開き直す → `RunAgent` → 書ける形で開き直す。
    動いている間は閉じるボタンを出さない（`ModalWrapper` の `closable`）。Ctrl+Enter でも頼める
  - 開いたときに、見ているノート・図（URL）と、エディタ（`#editor`）で選んでいる範囲を控える（`App.jsx`）
  - `App.jsx` の `loadBinder` は、開けたかを Promise で返すようにした（開き直しを待つため）
  - アプリ設定に「エージェント」のタブ（`dialogs/AgentSetting.jsx`）。置き換える印はバルーンで見せる
- 返事は、決めたこと 5 の「Markdown として出す」ではなく、今は普通の文として出す（改行はそのまま）。Markdown にするかは画面で見てから決める
- テスト: `api/agent_test.go`（テストの実行ファイル自身を CLI の代わりに起動する。引数・作業フォルダ・MCP の設定・失敗・止める・同時に 2 つ）、
  `AgentModal.test.jsx`（呼ぶ順番・切り替えられないとき・失敗しても開き直す・止める）、`AgentSetting.test.jsx`、`editor-save.test.js`
- 画面のアプリで使ってみて、返事は返った（2026-11-29）。続けて頼めないので、下の「会話にする」に変えた

### 会話にする（2026-11-29）

1 回きりの頼み（モーダル）では、返事に対して「じゃあ 2 番で」と続けられない。チャットの形にして、別ウィンドウで会話する。

#### 決めたこと

1. **置き場所は別ウィンドウ**（検索・履歴と同じ形。`?agent=1`）。モーダルはエディタを覆い、変更を見ながら話せない。メインウィンドウの横のペインより、場所を取らない
2. **読み取り専用にするのは会話の間ずっと**。1 通目でメインウィンドウが読み取り専用で開き直し（ロックを外す）、返事のたびに読み取り専用のまま読み直す（エージェントの変更が見える）。
   「会話を終える」かウィンドウを閉じると、書ける形で開き直し、外部の記録の知らせが出る。毎回切り替えると、そのたびに画面が読み直されてちらつくため
3. **続け方は設定に書く**（「続けるときの引数」）。2 通目からはそれで起動する。空なら毎回いつもの引数（前のやり取りを覚えていない）。
   続けるときの引数の `${args}` は、いつもの引数の語に展開する（`${args} --continue` と書けば、いつもの引数を直したときに一緒に変わる。2026-11-29 に足した。`continueTokens`）。
   Claude Code は `--continue`（そのフォルダの直前の会話を続ける）。`claude -p --continue` が binder-mcp と一緒に動き、前の返事が通じることを確かめた
4. **やり取りは画面に並べるだけ**。中身は CLI が覚えている。ウィンドウを閉じたら消える。「会話を終える」で消し、次は新しい会話（いつもの引数）から。
   → 2026-12-02 に、ウィンドウを閉じても消えないように変えた（下の「会話を閉じても続ける」）
5. 途中経過（Claude Code の `stream-json` など）は出さない。CLI ごとに違うため。返事が来るまでは経過時間だけ

#### 作ったこと

- Go
  - `settings.Agent.ContinueArgs`（`continueArgs`）。`RunAgent` に `continued` を足し、`true` で続けるときの引数が空でなければそれで起動する
  - `Window.OpenAgentWindow` / `CloseAgentWindow`（`_cmd/binder/window.go`）。**会話のウィンドウは `CloseBinderWindows` で閉じない**（バインダーを開き直すたびに呼ばれ、読み取り専用への切り替えで閉じてしまうため）。
    閉じたら `StopAgent` を呼び、`binder:agent:closed` を送る
  - アプリを閉じるとき（`Terminate` と、メインウィンドウの `WindowClosing`）にも `StopAgent` を呼ぶ（CLI と binder-mcp を残さない）
- フロント
  - `app/AgentApp.jsx`: やり取り（頼んだことは右、返事は左）・入力欄（Ctrl+Enter でも送る）・止める・会話を終える・前面に固定
  - `agentBridge.js`: 会話のウィンドウからメインウィンドウへの頼み（`request` / `answer`。`<名前>:done` で答える。60 秒で諦める）。
    `binder:agent:handover`（読み取り専用にして見ているものを返す。済んでいれば開き直さない）・`reload`・`end`、Go からの `closed`
  - `App.jsx`: 上の頼みに答える（`agentHandlers`。描画ごとに作り直して最新の `location` を使う）。会話のために読み取り専用にしたバインダーを `agentBinderDir` に控え、終えたらそれだけを書ける形で開き直す。
    別のバインダーへ移る・一覧へ戻るときは `CloseAgentWindow`
  - 開き直したあとは今見ているページへ戻るが、同じ URL ではエディタが本文を読み直さず、エージェントが変えた本文が開き直すまで出なかった（ツリーは出る）。
    2026-12-05 に、`loadBinder` が移るときに毎回 `restoredAt` を付けるようにした（`binder:restored` と同じ。返事のあと・会話を終えたとき・読み取り専用の読み直しのどれにも効く）。テストは `AppReload.test.jsx`
    見ていたノート・図をエージェントが消したとき（親ごと消したなど）は、開き直したあとに読めずにエラーが出ていた。戻る前に `ExistData(mode, id)` で確かめ、無ければ index へ移る（2026-12-05。テストは同じ `AppReload.test.jsx` と `TestExistData`）
  - 左メニューの「頼む」はウィンドウを開く。モーダル（`AgentModal.jsx`）と `ModalWrapper` の `closable` は消した
  - アプリ設定に「続けるときの引数」
- テスト: `api/agent_test.go` の `TestRunAgentContinue`、`AgentApp.test.jsx`（1 通目は続けない・2 通目から続ける・会話を終えると新しい会話・切り替えられない・止める・エラー）、`agentBridge.test.js`
- まだのこと
  - 画面のアプリで確かめる（会話の間の読み取り専用・返事のたびの読み直し・終えたときの「ほかで N 件記録されています」・ウィンドウを閉じたとき・別のバインダーへ移ったとき）。
    上の「確かめること」の `binder-last.json` の件もここで見る
  - ~~会話の間にメインウィンドウの鍵のボタンで書ける形に開き直すと、エージェントの書き込みは binder-mcp に断られる（次に送ったときに読み取り専用へ戻す）~~
    — 会話の間（AI アシスタントに渡している間）は、鍵のボタンを読み直すだけにした（`readOnlyClickAction` の `lentToAgent`。ツールチップは `readOnly.agentTooltip`）。
    返事を待っていない間はロックが空いていて「ロックが解除されています。開き直しますか？」が出て、開き直すと会話の画面を残したまま書ける形になっていた（2026-12-05）
  - `--continue` は「そのフォルダの直前の会話」なので、同じフォルダで別に `claude` を使うと、そちらの会話に続くことがある
- 画面で使ってみて分かったこと（2026-11-29）
  - Claude が作業の前に「Binder で開いたままだと読むことしかできないので、いったん閉じて」と断りを入れた（そのあと聞かずに編集した）。
    ログでは binder-mcp は書ける形で開けていた。前置きが「Binder の画面から頼んでいる」とだけ言い、サーバの説明が「Binder で開いていたら閉じてもらう」と無条件に書いていたため、ツールを呼ぶ前に頼んでしまった
  - 直した: 前置きに「この依頼のあいだ Binder はバインダーを読み取り専用にして渡してある。閉じるよう頼まない」を足し、サーバの説明を「ツールが『Binder で開いている』と断ったときだけ頼む」にした（説明は 1,945 文字）。
    同じ前置きで `claude -p` から削除を 2 回頼み、断りが出ないことを確かめた
  - アセットを消す依頼では、消す前にテンプレートで使われていることを見つけて止まり、聞き返した（`delete` の説明に足したとおり）
  - 画面の直し（同じ日）:
    - **ウィンドウが動かせなかった**。枠なしのウィンドウは、タイトルバーに `--wails-draggable: drag` が要る（ほかの別ウィンドウは `#syslogTitle` などの id に付けている）。`#agentTitle`（`assets/AgentApp.css`）に付けた
    - **返事が Markdown のまま平文で出ていた**。同梱の marked（`@shared/vendor`。ES モジュール）を会話のウィンドウで `import()` し、プラグインを通さない別のインスタンスで描く（`agentMarkdown.js`）。
      生の HTML は文字として出し、画像は読み込まずに代わりの文字を出す（返事はバインダーの中身を読んで書かれるので、紛れ込んだスクリプトや外への読み込みを動かさない）。リンクはウィンドウの中で開かず、http(s) だけをブラウザで開く
    - **最初から前面に固定**（`AlwaysOnTop`。固定のボタンで外せる）。メインウィンドウで変更を見ながら話すので
    - **Enter で送る**（Shift+Enter は改行。IME の変換を確定する Enter では送らない）
    - **IME が効かなくなる**。メインウィンドウのエディタと同じ対策を入れた: ウィンドウが前面に戻ったら Go が `binder:agent:focus` を送り（メインの `binder:window:focus` とは別の名前。メインのエディタが反応しないように）、
      隠した入力欄を経由してから入力欄へ戻す。返事が来たら入力欄へフォーカスを戻す
    - **操作のあとに打っても入らないことがあった**（2026-12-29）。IME ではなく、フォーカスが入力欄に無かった。「新しい会話」は押したボタンが無効になってフォーカスがどこにも無くなり、
      フォルダの説明は閉じると MUI が開いた札へ戻していた。どちらも入力欄へ移すようにした。ウィンドウに戻ったときも、ボタンや札にあれば入力欄へ移す
      （別の欄に書いている途中・ポップオーバーやメニューを開いている間は動かさない）。
      説明を閉じるアニメーションの間（0.1〜0.2 秒）は MUI の透明な幕が残り、すぐに入力欄をクリックすると幕が受けてフォーカスが外れていたので、閉じ始めたら幕に受けさせない

### 呼び方と設定の案内（2026-11-29）

- 左メニューでは、テンプレートと未記録一覧の間に区切りで挟んだ段を設けて出す（コマンドが未設定・読み取り専用なら段ごと出さない。2026-11-29）
- 画面での呼び方は **「AI アシスタント」** に揃えた（左メニューのバルーン・会話のウィンドウの名前・アプリ設定のタブ）。送るボタンは「送る」。英語は AI Assistant / Send。
  「頼む」だけでは何に頼むのか分からず、設定のタブ（エージェント）とも呼び方がずれていたため。コードの名前（`agent`・`AgentApp` など）は変えていない
- 会話のウィンドウは、まだやり取りが無いときだけ真ん中に「ノートの整理、書き直し、図の作成。なんでも話しかけてください。」を薄く出す（ユーザが頼んで足した。送ると消える）
- アプリ設定の「AI アシスタント」のタブは、画面に説明の文を書かず（ユーザの決まり）、欄の名前の横のバルーンで何を書く欄かを見せる。右上のボタンでマニュアルを開く
- マニュアルの案内先は「付録I AI に編集を頼む（MCP サーバ）」（`src/manual.js` の `MANUAL_AI_URL`。alias がノートの ID なので `pages/<ID>.html`）。
  2026-11-29 に、付録I に「Binder の AI アシスタントから頼む」の節（設定する・話しかける・バインダーの外のフォルダを読ませる）を書き足し、削除できるものにアセットを足し、うまくいかないときの表を足した。
  本文のファイルだけを書き換え、記録・公開はしていない（ユーザが Binder の未記録一覧から記録し、公開する）。alias を変えたら `manual.js` も直す
### バインダーの外のフォルダを読ませる（2026-11-29）

ソースコードや別の資料を読ませながら書いてもらう。Claude Code は、作業フォルダ（バインダー）の外を読むのに `--add-dir` が要り、`-p` では読むツール（Read・Grep・Glob）を許可しておく必要がある。
`claude -p` で確かめたこと: 足さなければ読めない、`--add-dir` と `--allowedTools mcp__binder,Read,Grep,Glob` で読める、そのフォルダへは書けない（書くツールを許可していないので止まる）、`--add-dir=パス` を繰り返しても読める。

#### 決めたこと

- **読ませるフォルダはバインダーごと**。アプリの設定（`setting.json` の `agentDirs`）に、バインダーの絶対パスをキーにして持つ（`TrustedBinders` と同じ考え。PC ごとのパスなので `binder.json` には置かない）
- **引数の `${dir}`**: これを含む引数は、フォルダの数だけ繰り返し、フォルダが無ければ消す。Claude Code なら `--add-dir=${dir}`（`--add-dir` は値を幾つも取るので、`--add-dir ${dir}` と分けて書くと、フォルダが無いときに値の無い `--add-dir` が残る）
- **足す・外すのは会話のウィンドウ**。入力欄の上に、フォルダの名前だけの小さな札で並べ、カーソルを当てるとフルパスが出る。札の × で外し、横のフォルダのボタンで足す（はじめはタイトルバーのボタンで一覧を開く形だったが、隠れていて残っていないように見えたので、2026-11-29 に常に出す形に変えた）。
  次に送るときから効く。読み取り専用で開いていても保存できる（アプリの設定に書くため）
- 前置きに「読むだけでよいフォルダ（変えない）」として並べる。読むツールの許可は引数に書く（Binder は足さない。特定のエージェントを前提にしない）。
  2026-12-12 に「ユーザがはっきり頼まない限り変えない（変えられるかは許されたツールにもよる）」に変えた。
  読むツールだけの設定でも「頼まれたら直します」と申し出ることがあった。一方で、引数で書くツールを許して使う人もいる。
  「書けない」と言い切ると後者の使い方を止めてしまうので、ふだんは読むだけ・頼まれたときだけ、の線にした（申し出はある程度残る）
- あわせて「参考に読むだけで、言われなければ質問はバインダーの中身について」と書く。
  マニュアルのバインダーにアプリのソースを読ませたとき、「これはなんのデータ？」にアプリの説明を返したため（手元の小さなモデルで確認）
- 今あるフォルダだけを渡す（消したフォルダを渡して CLI が起動に失敗しないように。無いものはログに出す）

#### 作ったこと

- `settings.GetAgentDirs` / `SaveAgentDirs`、API の `GetAgentDirs` / `SaveAgentDirs`（開いているバインダーの絶対パスがキー。空白と同じフォルダはまとめる）、`agentArgs` の `${dir}`、`agentPrompt` の読ませるフォルダ
- `Window.SelectFolder`（フォルダを選ぶダイアログ。`go.dialog.selectFolder`）
- `AgentApp.jsx` のフォルダの札（足す・外す。名前は `dirLabel`）
- テスト: `TestAgentArgsDirs`・`TestAgentDirs`（バインダーごと・キーが絶対パス・今あるものだけを渡す・前置き）、`AgentApp.test.jsx`（足す・外す・取り消し）

#### フォルダに説明を付ける（2026-12-12）

頼むたびに「ここはこういうデータで」と書いて渡していたので、フォルダごとに説明を持たせ、頼むときにパスと一緒に渡す。

- **持ち方**: `agentDirs` の 1 件を `{ "path", "description" }`（`settings.AgentDir`）にした。パスの文字列だけの前の形も読み（`AgentDir.UnmarshalJSON`）、次に保存したときから新しい形で書く。
  API の `GetAgentDirs` / `SaveAgentDirs` も `[]settings.AgentDir` を受け渡す。説明は前後の空白を落とし、改行を LF にそろえる。同じフォルダが重なったら先の方（説明も）を残す
- **画面**: 札をクリックすると、札の上に説明を書く欄が開く（保存・キャンセル。Ctrl+Enter で保存。外のクリックと Esc は保存しない）。
  説明のある札は絵をファイルの入ったフォルダ（`SnippetFolderOutlined`）に変え、バルーンにパスと説明を出す。画面に使い方の文は書かない
- **前置き**: `- <パス>: <説明>` の形で並べ、複数行は 2 字下げて同じ項目に続ける。説明が 1 つでもあれば「フォルダの後ろの文はユーザの説明」と 1 行足す。
  「参考に読むだけ」の行はそのまま（説明があっても質問の中心はバインダーの中身）
- テスト: `TestAgentDirsDescription`（settings。古い形を読む・保存して読み直す）、`TestAgentPromptDirDescription`・`TestAgentDirs`（前置き・空白と改行の整え）、`AgentApp.test.jsx`（説明を書く・取り消す・変えていなければ保存しない）

### アプリの中の MCP（2026-11-30）

AI アシスタントが binder-mcp（exe）に頼らないようにする。binder-mcp は、外のチャットツール（Claude Desktop・aibow など）から使う人のために、今のまま残して配る。
上の「アプリの中の MCP を後にする理由」は形 B（書ける形で開いたまま外から書かせる）の話で、ここでは形 B にはしない。**会話の間は今と同じく画面を読み取り専用にし、書くのはアプリの中の MCP だけ**にする。

#### 見直したこと

- 1 往復の時間（2026-11-29 のログ）は約 100 秒で、そのうち binder-mcp の起動・`Load`・閉じるのは 1 秒に届かない。残りは CLI とモデル。埋め込みで速くはならない
- 埋め込むと Binder の exe は約 1.9 MB 増える（Windows・production のビルドで 29.79 MB → 31.69 MB。MCP の SDK・`mcptool`・Streamable HTTP の受け口まで入れて測った）。
  git・DB・Doctor はもともと Binder が持っているので、足されるのは SDK とその依存だけ（binder-mcp.exe は 15.9 MB）
- 得られるもの: binder-mcp のパスの設定が要らない・版のずれが無い・止めたときに子の binder-mcp が残ってロックが外れない、が起きない

#### 決めたこと

1. **つなぎ方は Streamable HTTP**。`RunAgent` の間だけ、`127.0.0.1` のその都度のポートで待ち受け、CLI が終わったら閉じる（今の binder-mcp の寿命と同じ）。
   会話の間ずっと待ち受けることはしない（速さは変わらず、閉じるときの記録・ロックの外れ方が今と変わってしまう）
2. **守り**: 起動するたびにトークンを作り、`Authorization: Bearer <トークン>` が無い呼び出しは断る。ブラウザからの呼び出し（クロスオリジン）も断る（`http.CrossOriginProtection`）。
   DNS rebinding は SDK が既定で断る（`127.0.0.1` に来た `localhost` 以外の Host）
3. **MCP の設定**は今と同じく `${mcpConfig}` の一時ファイルに書く。中身は `mcpServers` → `binder` → `type: "http"`・`url`・`headers`（トークン）。トークンが入るので、終わったら消す（今と同じ）。
   CLI が HTTP の MCP に対応している必要がある（Claude Code は対応）。stdio しか使えない CLI はそのときに考え直す
4. **アプリの設定から binder-mcp のパスを外す**（`settings.Agent.McpPath`・設定画面の欄・`go.error.agentMcpNotSet`）。前の `setting.json` に残った `mcpPath` は読まれないだけ
5. **ツールの中身は binder-mcp と共有する**（`mcptool.Manager` と `Register` をそのまま使う）。開くのは今と同じく `RunAgent` が渡したバインダー（既定のバインダー）
6. **同じプロセスの中でのロック**: 「開いている」印は同じプロセスの中では参照の数で数えるので（`fs/openmark.go`）、そのままだと会話の間に画面で書ける形に開き直す（鍵のボタン）と、ロックに当たらず両方が書ける。
   印に持ち主（ツールの名前）を持たせ、持ち主の違う `AcquireOpen` は同じプロセスの中でも `ErrOpenedElsewhere` にする（`fs.AcquireOpenAs` / `binder.LoadAs`）。
   `fs.IsOpenedElsewhere` も、持ち主の違う印を「ほかで開いている」と答える（鍵のボタンが「解除されています」と言わないように）。
   アプリの中の MCP の持ち主の名前は `binder-ai-assistant`。画面では「AI アシスタントが編集しています」と出す
7. **記録・知らせは今と同じ**。閉じるときに記録し忘れを記録し、`binder-last.json` は書かない。開き直したときに「ほかで N 件記録されています」が出る

#### 作るもの

- fs: `AcquireOpenAs(dir, tool)`（`AcquireOpen` は `AcquireOpenAs(dir, "")`）。印に持ち主を持たせ、違えば断る。`binder-open.json` の `tool` は持ち主（空なら `SetOpenTool` の名前）。`IsOpenedElsewhere` は持ち主の違う印を数える
- ルート: `binder.LoadAs(dir, tool)`
- mcptool: `Options.Tool`（空なら `binder-mcp`）。開くのは `LoadAs`、記録し忘れのメッセージの頭もこの名前
- api（`agent_mcp.go`）: 待ち受け・トークン・クロスオリジン・MCP の設定の JSON。`RunAgent` の前に立て、終わったら閉じる
- 設定・画面・言語ファイル: binder-mcp のパスを外す。`${mcpConfig}` の説明を直す。`openedElsewhereError` で持ち主が `binder-ai-assistant` なら「AI アシスタント」と出す
- テスト: fs（同じプロセスで持ち主が違えば断る・同じなら数える・`IsOpenedElsewhere`）、api（CLI の代わりのテストの実行ファイルが、MCP の設定の URL とトークンでつないでツールを呼び、書けること・トークンが無いと断られること・終わったら待ち受けが閉じてロックが外れること・会話の間に書ける形で開こうとすると断られること）

#### 作ったこと（2026-11-30）

- fs: `AcquireOpenAs`・`openEntry.tool`・`holdsOpenBy`。`binder-open.json` の `tool` は持ち主。持ち主の違う印では、インデックスの自動復旧（`holdsOpen`）も動かさない（その持ち主が書いている最中かもしれない）
- ルート: `binder.LoadAs`。mcptool: `Options.Tool`（空なら `binder-mcp`。記録し忘れのメッセージの頭もこれ）。binder-mcp（exe）は変えていない
- api: `agent_mcp.go`（`startAgentMCP` / `close` / `agentAuth` / `writeAgentMcpConfig`）。`RunAgent` は `${mcpConfig}` があるときだけ立て、CLI が終わったら閉じる（待ち受けを止めてから `Manager.Close`）。
  `ErrAgentMcpNotSet` と `settings.Agent.McpPath` を消した。`openedElsewhereError` は持ち主が `binder-ai-assistant` なら `agent.title`（「AI アシスタント」）で出す
- 画面: アプリ設定の「AI アシスタント」から binder-mcp の欄を外した。言語ファイルの `setting.agentMcpPath` / `agentMcpPathHint` / `go.error.agentMcpNotSet` を消し、`${mcpConfig}` の説明を直した
- `_cmd/binder/go.mod` に MCP の SDK が入った（`go mod tidy`）。Binder の exe は 31.70 MB（前は 29.79 MB）
- テスト: `fs/openmark_test.go` の `TestOpenMarkOwner`、`api/agent_mcp_test.go`（`TestRunAgentMCP`・`TestAgentMCPAuth`・`TestAgentMCPLocksScreen`・`TestAgentMCPRefusesScreenBinder`）、`api/error_test.go`、`AgentSetting.test.jsx`
- 確かめたこと: Claude Code 2.1.330 の `claude -p --model haiku --mcp-config <書き出した設定> --strict-mcp-config --allowedTools "mcp__binder"` を `RunAgent` から起動し（試し用のバインダー）、
  HTTP の MCP につないでノートを作り、`record` で 1 つの記録になった。終わったあとロックと `binder-open.json` が残らない
- まだのこと: 画面のアプリで会話してみる（会話の間の鍵のボタンで「AI アシスタントが編集しています」が出ること・「会話を終える」で「ほかで N 件記録されています」が出ること）。
  マニュアル（付録I）の AI アシスタントの設定から binder-mcp の欄を消す。macOS / Linux での確認

### AI アシスタントを幾つも持つ（2026-12-02）

Claude Code と別の CLI（あるいは同じ CLI の別の引数）を、バインダーによって使い分ける。

#### 決めたこと

- **アプリ設定に一覧で持つ**（`setting.json` の `agents`）。1 つずつ `id`（UUID v7）・`name`・`default` と、今までの `program` / `args` / `continueArgs` を持つ。
  ID を別に持つのは、名前を直しても、バインダーで選んだものが外れないようにするため
- **バインダーで選ぶ**。選んだものはアプリの設定（`setting.json` の `binderAgents`。バインダーの絶対パス → ID）に持つ。`agentDirs` と同じ考え（エージェントは PC ごとの設定なので `binder.json` に置かない。
  バインダーに残すと、記録・送信で別の PC に渡ってしまう）。読み取り専用で開いていても保存できる
- **選ぶのは会話のウィンドウ**（タイトルの横）。はじめはバインダー設定にタブを作ったが、使う場所と選ぶ場所が離れていて、
  どれで動くかが会話のウィンドウを開くまで分からなかった。2 か所に持つと、片方で替えたときにもう片方を出し直すのも要るので、ウィンドウだけにした
- **使うものの決め方**（`settings.ResolveAgent`）: バインダーで選んだもの → 既定（`default`。アプリ設定の一覧の星）→ 一覧の先頭。選んだものを一覧から消したら、そのバインダーの選択も消す（既定に戻る）
- **前の設定（`agent` 1 つ）は、読んだときに一覧の既定へ移す**（`migrateAgent`。プログラムが空なら移さない）。次に保存したときから `agent` は書かない
- **会話の途中で使うものを替えたら、続けずに起動する**（はじめは `agentState.lastID`。今はやり取りの記録の `agentId`）。替えた先の CLI の「続ける」（`--continue` など）は、その CLI の別の会話に続いてしまうため。
  同じ理由で、アプリを起動して最初の `RunAgent` は、`continued` でも続けなかった（2026-12-02 に、記録が同じものなら続けるように変えた。下の「会話を閉じても続ける」）
- 画面
  - アプリ設定の「AI アシスタント」: 左に一覧（星で既定にする・× で消す・追加）、右に選んだものの欄（名前・プログラム・引数・続けるときの引数）。保存は一覧ごと。名前が空ならプログラムのファイル名で出す（`agentName.js` の `agentLabel`）
  - 会話のウィンドウのタイトルの横で選ぶ（`AgentApp.jsx`）。「既定（名前）」と、一覧のものから選ぶ。
    アプリ設定に 1 つしか無くても出す（何で動くかが見えるように）
    選ぶとすぐ保存し（`SaveBinderAgentID`）、次に送るときから効く。
    **会話が始まったら替えられない**（「会話を終える」で区切ってから）。替えた先は前のやり取りを知らないのに、画面には残って続きに見えるため。
    押せない間も名前は同じ色で出したまま（矢印だけ消す）。Go の「替わったら続けない」は、会話中にアプリ設定の既定を替えたときのために残す
  - 左メニューの AI アシスタントは、そのバインダーで使うもののプログラムが空なら出さない（`GetBinderAgent`）。別のバインダーを開いたとき（`Event.ChangeAddress`）と、設定を保存・選択したとき（`binder:agent:changed`）に聞き直す

#### 作ったこと

- settings: `Agent.ID` / `Name` / `Default`、`Setting.Agents` / `BinderAgents`、`GetAgents` / `SaveAgents` / `GetBinderAgentID` / `SaveBinderAgentID` / `ResolveAgent` / `migrateAgent`。`GetAgent` / `SaveAgent` は消した
- api: `GetAgents` / `SaveAgents` / `GetBinderAgentID` / `SaveBinderAgentID` / `GetBinderAgent`。`RunAgent` は `ResolveAgent` で使うものを決める
- テスト: `settings/agent_test.go`（移す・保存・決め方）、`api/agent_test.go` の `TestRunAgentBinderAgent`（バインダーごと・途中で替えたら続けない）、
  `AgentSetting.test.jsx`・`Menu.test.jsx`・`AgentApp.test.jsx`
- まだのこと: 画面のアプリで確かめる（前の設定が移って見えること・バインダーを替えたときの左メニュー・会話の途中で替えたとき）。マニュアル（付録I）の設定の節を一覧の形に直す

### 会話を閉じても続ける（2026-12-02）

会話のウィンドウを閉じると、やり取りが消え、次は新しい会話になっていた。アプリを起動し直したときも同じ。
CLI のほうは閉じても会話を覚えている（`--continue` なら、そのフォルダの直前の会話に続く）ので、切っていたのは Binder の側だった。

#### 考えたこと

- Claude Code の `--resume <session_id>`（`--session-id <uuid>` で ID をこちらから決めることもできる）で、続ける会話を ID で決める案も考えた。
  `--continue` の「同じフォルダで別に `claude` を使うと、そちらに続く」穴は塞げるが、ID の渡し方が CLI ごとに違い、Claude Code 専用になる。
  目的は「閉じても続ける」ほうなので、こちらは入れなかった。要るなら、`${session}` のような印を、使える CLI だけが使う任意のものとして後から足せる
- 前のやり取りを頼む文に入れて渡す（続けるときの引数が空の CLI でも続く）案もあるが、長くなるのでやらない。続けるときの引数が空なら、画面に前のやり取りが出ても CLI は覚えていない（今までと同じ）

#### 決めたこと

- **やり取りは Go がバインダーごとに記録する**（`settings.AgentConversation`。`~/.binder/conversations/<バインダーの絶対パスの SHA-256 の頭 16 バイト>.json`）。
  中に `binder`（パス。ハッシュが同じ別のバインダーの記録は見せない）・`agentId`（会話を続けているもの）・`messages`（頼んだ文と CLI の結果。結果は出力・標準エラー・終了コード・止めたか）を持つ。
  `setting.json` に入れないのは、返事が長く、設定のファイルを大きくするため。バインダーに置かないのは、記録・送信で渡ってしまうため（`binderAgents` と同じ考え）
- **書くのは `RunAgent`**。CLI が終わったら、頼んだ文（前置きを足す前のもの）と結果を足す。止めた・失敗したときも足す（CLI は頼んだ文を受け取っている）。
  記録できなくても結果は返す。起動できなかったとき（設定が無い・もう動いている）は足さない
- **続けるかは記録で決める**。`continued` でも、記録が無いか記録の `agentId` が今使うものと違えば続けない。続けないときは新しい記録で置き換える。
  `agentState.lastID` は消した（アプリを起動し直しても、記録が同じものなら続ける）
- **ウィンドウを閉じても記録は消さない**。閉じたときにメインウィンドウを書ける形で開き直すのは今までどおり（次に送るときに、また読み取り専用にする）。
  **「新しい会話」で消す**（`EndAgentConversation`）。新しい会話・閉じるの意味を分けた
- **会話のウィンドウを開いたら記録を並べる**（`GetAgentConversation`）。記録があれば 2 通目からとして送る。読み終える前に送ったときは、読み終えるのを待ってから送り、前のやり取りの後ろに並べる。
  読めない記録は無いものとして、新しい会話から
- 記録があれば会話の途中なので、使うものは替えられない（今までと同じく、替えるのは「新しい会話」のあと）
- **「会話を終える」のボタンは「新しい会話」にした**（2026-12-03。翻訳キーは `agent.newConversation`。アイコンはログアウトの形から吹き出しに＋）。
  「会話を終える」は「区切ってしまっておく」と読め、閉じると消えた前の作りを覚えていると、残したいときに押したくなった。
  「新しい会話」は次を始めるものと読めるので、残したいときに押す人はいない（前の会話が消えるのは、その結果として受け取れる）。押したときの動きは変えていない
- **× のバルーンで「閉じる（会話は残ります）」と言う**（`agent.close`）。画面の中には書かない

#### 作ったこと

- settings: `AgentConversation` / `AgentMessage`、`GetAgentConversation` / `SaveAgentConversation`（別のファイルに書いてから置き換える）/ `DeleteAgentConversation`
- api: `RunAgent` が記録を読んで続けるかを決め、終わったら足す。`GetAgentConversation` / `EndAgentConversation`（`readonly_test.go` ではアプリの設定に分類）
- フロント: `AgentApp.jsx` が開いたときに記録を並べる（`conversationMessages`）。結果の出し方は `agentMessage` にまとめた。「新しい会話」で `EndAgentConversation`
- テスト: `settings/agent_conversation_test.go`、`api/agent_test.go` の `TestAgentConversation`（記録・ほかのバインダー・別の App で続ける・失敗も記録・終えると続けない・続けないと置き換わる）、
  `AgentApp.test.jsx`（記録を並べて続ける・読む前に送る・読めない・`agentMessage`・閉じるのバルーンと閉じても消さない）
- まだのこと
  - 画面のアプリで確かめる（閉じて開き直したとき・アプリを起動し直したとき・新しい会話にしたとき・別のバインダーへ移ったとき）
  - 開き直したときに、前のやり取りの上へ「前回の続き・日時」の区切りを出す案もある（記録に日時を持っている）。使ってみて、閉じても残ると分かりにくければ足す
  - 新しい翻訳キー（`agent.newConversation` / `agent.close`）は、開発モードか移行でしか `~/.binder` に配られない。リリース版で見え方を確かめる
  - `--continue` の「同じフォルダの直前の会話」の穴は、時間が空くほど起きやすくなる（閉じてから日をまたぐ間に、同じフォルダで別に `claude` を使う）
  - 記録は消さない限り残る。バインダーを消したり動かしたりしたときの記録は残ったまま（小さいので今は片付けない）

### ファイルを渡す・発言をコピーする（2026-12-14）

会話のウィンドウから、資料（仕様書・画像・PDF など）を 1 通ごとに渡せるようにし、発言と返事の中のコードブロックをコピーできるようにした。

#### 決めたこと

- **足し方は 3 つ**: ウィンドウへのドラッグ＆ドロップ（ウィンドウ全体が `data-file-drop-target`。`EnableFileDrop` で Go がフルパスを受け取る）、ファイルを選ぶボタン（フォルダを足すボタンの横。複数選べる）、入力欄への貼り付け（クリップボードの画像など。文字も一緒なら、いつもの文字の貼り付けにする）
- **元のファイルは渡さず、写して渡す**。写す先は会話の記録の横の `~/.binder/conversations/<記録と同じハッシュ>.files/`（`settings.AgentFilesDirPath`）
  - 元のファイルを読ませるには、Claude Code なら親のフォルダごと `--add-dir` で渡すことになる。写せば、渡したファイルだけが読める
  - 貼り付けた画像はファイルになっていない（画面から Base64 で渡して Go が書く。名前は `pasted-<日時>.png`）
  - 名前が重なれば `名前 (2).拡張子` にずらす（前の 1 通の添付を書き換えない）。使えない文字は `_` にする。フォルダは断る（「フォルダを足す」で読ませる。`go.error.agentAttachDir`）
- **CLI への渡し方**: 前置きに「この 1 通に添付したファイル」としてパスを並べ（`agentPrompt`）、写したフォルダを `${dir}` に足す（`${dir}` は今までどおり、引数に書いた人だけに効く）。
  続ける会話では、前の 1 通の添付も読めるように、フォルダに何かあれば毎回足す（前置きには、その 1 通の添付だけを並べる）
- **残す長さは会話の記録と同じ**: 「新しい会話」で記録と一緒にフォルダごと消す。続けずに起動するとき（使うものを替えたなど）は、その 1 通の添付だけを残して前の添付を消す（`pruneAgentFiles`）
- **画面**: 次に送る添付は入力欄の上の段に札で並べ（× で外すと写したものも消す）、送ったら自分の言葉の下へ移す。記録の `messages[].files` に残すので、開き直しても出る。
  切り替えられない・起動できないで CLI に渡らなかったときは、次に送る分へ戻す。返事を待っている間は添付を受けない（入力欄と同じ。新しい会話の起動で消す前の添付と取り違えないように）
- **コピー**
  - 発言ごとのコピーのボタン（自分の言葉も返事も、下の時刻の横。カーソルを当てたときだけ見せる）。返事は描いた見た目ではなく、元の Markdown のまま写す
  - 返事の時刻・かかった時間も、名前の横から返事の下へ移した（2026-12-15。自分の言葉が吹き出しの下に時刻を出すのに合わせた。名前は頭のまま）。
    自分の言葉と同じく右に寄せ、コピー・時刻の順に並べる。自分の言葉の下の段は、吹き出しに付きすぎないよう 4px あける
  - 返事の中のコードブロックの右上にもボタンを置き、中身だけ（```` ``` ```` の内側そのまま）を写す。「ノートにこう書けます」と出た Markdown をそのまま貼れる。
    marked の出力の `<pre>` を囲んでボタンを足す（生の HTML は文字にしているので、`<pre>` はコードブロックから作ったものだけ。`addCodeCopyButtons`）
  - コピーは `src/clipboard.js` の `copyClipboard`（`navigator.clipboard` → 駄目なら Go の `CopyToClipboard`）

#### 作ったこと

- settings: `AgentFilesDirPath`、`AgentMessage.Files`、`DeleteAgentConversation` が添付のフォルダも消す
- api（`agent_files.go`）: `AttachAgentFiles(paths)` / `AttachAgentData(name, base64)` / `RemoveAgentFile(path)`（添付のフォルダの外は消さない）。`RunAgent` に `files` を足した（添付のフォルダの外・無いものは渡さない）
- Window: `SelectFiles`（複数選ぶダイアログ）。会話のウィンドウに `EnableFileDrop` を付け、落としたパスを `binder:agent:files` で画面へ送る
- フロント: `AgentApp.jsx`（添付の段・札・貼り付け・コピーのボタン）、`agentMarkdown.js`（`addCodeCopyButtons` / `agentCodeText`）、`AgentApp.css`
- テスト: `api/agent_files_test.go`（名前・写す・ずらす・フォルダを断る・貼り付け・外す・前置きと `${dir}`・記録・続ける・新しい会話で消す）、`AgentApp.test.jsx`、`agentMarkdown.test.js`
- まだのこと: 画面のアプリで確かめる（ドロップの枠・エクスプローラーからのドロップ・画像の貼り付け・Claude Code が画像と PDF を読めること・コピーのボタンの見え方）。マニュアル（付録I）に書き足す。macOS / Linux での確認

### ほかの CLI に対応する（2026-12-02 のメモ。未着手）

AI アシスタントはコマンドを設定に書く形で、特定のエージェントを前提にしていない。ただ、確かめたのは Claude Code だけ。
Codex（OpenAI）・Copilot（GitHub）・Gemini（Google）の CLI でも動くようにするかのメモ。調べて作るのはまだ。

#### 対応する理由

- **無料枠ではない**。2026-12 の時点で、どれも普段使いできる無料枠はほぼない（料金はよく変わるので、マニュアルには「無料」と書かない）。
  Claude Code は無料のプランでは使えない。Gemini CLI は個人の Google アカウントの無料枠が 2026-06 に終わったという情報が多い（残るのは無料の API キーで Flash だけ）。
  Codex CLI は ChatGPT の無料プランで使えるかが資料によって違う。Copilot CLI は無料のプランにも入っているが、量は少ない
- 理由は **Claude を契約していない人がすでに持っているもの**で使えること。ChatGPT Plus を持っている人は Codex、GitHub Copilot を持っている人は Copilot CLI
- **Copilot は 2 つある**。Microsoft Copilot / Microsoft 365 Copilot（チャット・Office の中）は CLI のエージェントが無く、Binder からは使えない。
  使えるのは GitHub Copilot（開発者向け。Copilot CLI がある）。「会社で使ってよいのが Copilot だけ」は Microsoft 365 Copilot のことが多く、その人には効かない。
  効くのは、会社で GitHub Copilot を持っている開発者が技術文書を書く場合
- Gemini は個人の無料枠が無くなったので、3 つの中では後でよい

#### 今の作りで足りないもの

- **`${mcpConfig}` の JSON が Claude Code の形**（`mcpServers` → `binder` → `type: "http"`・`url`・`headers`。上の「アプリの中の MCP」の決めたこと 3）。CLI ごとに MCP の渡し方が違う
- 案: `${mcpUrl}`・`${mcpToken}` の印を足すか、トークンを環境変数で渡し、それぞれの CLI の書き方で渡せるようにする。CLI ごとのひな形をアプリ設定で選べるようにする（上の「決めたこと」の 3。作るときに決めるとしていたもの）
- 続けるときの引数（`continueArgs`）・読ませるフォルダ（`${dir}`）・読むツールの許可も、CLI ごとに書き方が違う

#### 各 CLI の引数（覚えている範囲。確かめていない）

| CLI | 1 回きりで動かす | MCP の渡し方 | 続ける |
|---|---|---|---|
| Copilot CLI | `copilot -p` | `--additional-mcp-config`（Claude に近い JSON） | `--continue` |
| Codex CLI | `codex exec` | TOML の設定（`~/.codex/config.toml`）か `-c` で上書き。トークンは環境変数から読む形 | `codex exec resume --last` |
| Gemini CLI | `gemini -p` | プロジェクトの `.gemini/settings.json`（`httpUrl`）。引数で渡せないかもしれない | `--resume` |

- 確かめるなら Copilot CLI から（無料のプランでも CLI が使えるので、いちばん安く試せる）。次に Codex
- 確かめること: HTTP の MCP にトークン付きでつなげるか・`-p` 相当で途中の許可を聞かずに binder のツールを使えるか・続けるときに前の会話が通じるか・止めたときにプロセスが残らないか

#### ほかの候補（2026-12-03。記事からの又聞きで、引数は確かめていない）

| エージェント | 会社 | 持っている人 | 1 回きりで動かす | メモ |
|---|---|---|---|---|
| OpenCode | オープンソース | だれでも（各社の API キー・手元の LLM） | `opencode run` | 1 つ対応すれば多くのモデルにつながる。手元の LLM ならお金をかけずに使える |
| Goose | Block（Linux Foundation の団体が運営という情報もある） | 同上 | `goose run` | MCP が中心の作り。OpenCode と立ち位置が近い |
| Cursor CLI | Cursor | Cursor を契約している開発者 | `-p` | 2026-01 に出た。MCP の設定はプロジェクトのフォルダの中（`.cursor/mcp.json`）らしい |
| Kiro CLI | AWS（Amazon Q Developer CLI の後継） | AWS を使っている会社 | `kiro-cli chat --no-interactive` | 会社の決まりで使えるものが限られる人に効く |
| Qwen Code | Alibaba | Alibaba Cloud の利用者 | `qwen -p` | Gemini CLI からの派生。無料の枠は 2026-04 に終わったという情報が多い。後でよい |
| Muse Code | Meta | 少ない（2026-08 にベータで出たばかり） | 分からない | モデルは Llama ではなく Muse Spark。トークンの従量制で、コードを学習に使ってよいとするとかなり安いらしい。headless で動くか・MCP のつなぎ方は分からない。後でよい |

ほかに Mistral Vibe・Amp・Factory Droid・Cline CLI などがあるが、使う人は限られる。

順番の案: Copilot CLI・Codex CLI → OpenCode（Claude を持っていない人へのいちばん広い答え。手元の LLM でも試せる）→ Cursor CLI・Kiro CLI → Gemini CLI・Qwen Code・Muse Code

#### バインダーの中に設定を書く CLI に気をつける

Gemini CLI（`.gemini/settings.json`）・Cursor CLI（`.cursor/mcp.json`）・Qwen Code は、MCP の設定をプロジェクトのフォルダに置く形らしい。作業フォルダはバインダーなので、Binder が書くと

- バインダーに AI 向けのファイルを勝手に置くことになる（AI 向けのファイルはオプトインだけにしている）
- 未記録一覧に出て、記録・送信で別の PC にも渡る。中にトークンが入る

対応するなら、引数か環境変数で MCP を渡せる CLI を先にする。どうしても要るなら、終わったら消す（止めた・落ちたときも残さない）・すでにあるファイルは上書きしない、を決めてから

### 確かめること（作る前）

- ~~binder-mcp を Claude Code から実際に使う~~ — 2026-11-29 に `claude -p` で確かめた（下の「確かめたこと」）
- ~~`claude -p` で binder-mcp が起動し、終わったときにロックを外すこと。許可の渡し方~~ — 確かめた。記録し忘れを閉じるときに記録するのは、モデルが毎回 `record` したので試せていない
- 読み取り専用に切り替えたときの `binder-last.json` が、開き直したときに CLI の記録を数える基準になること（画面のアプリが要る。まだ）
- ~~Binder を開いたまま相談でき、閉じたあとに続けて頼めば書けること~~ — 確かめた（Binder の代わりに、同じロックを持つ小さな Go のプログラムで）

### 確かめたこと（2026-11-29）

Claude Code 2.1.330 の `claude -p` から、ビルドした binder-mcp（0.18.3）を使った。バインダーは `setup.Install`（document）で新しく作ったもの。

```powershell
claude -p "<頼むこと>" --mcp-config <設定の JSON> --strict-mcp-config --allowedTools "mcp__binder" --output-format json
```

- 設定の JSON は Claude Desktop と同じ形（`mcpServers` → `binder` → `command` / `args` / `env`）。`--strict-mcp-config` でほかの MCP サーバを混ぜない
- **許可は `--allowedTools "mcp__binder"`（サーバの名前）で足りる**。`permission_denials` は空。`-p` は途中で許可を聞けないが、これで止まらない
- **読む**: 「ツリーを見せて。各ノートが何かも一言ずつ」→ `get_tree` と `read` で、ツリーとノートの中身を正しく説明した
- **書く**: 同じ会話の続き（`--resume <session_id>`）で「Chapter 1 の図の流れを Chapter 2 に文章で書き足し、フローチャートを作って差し込んで」→
  図を Chapter 2 の下に作り（`DB Create Diagram` の記録）、本文に見出しと説明と `{{drawDiagram "ID"}}`（作った図の ID と同じ）を足し、`record` で 1 つの記録にした。記録した人はバインダーのユーザ
- **CLI が終わるとき**: binder-mcp も閉じ（ログに `FileSystem Close()`・`DB Close()`。標準入力が閉じて `m.Close` まで通った）、ロックが外れ、`binder-open.json` も消えた
- **相談（Binder が開いている間）**: Binder の代わりに `fs.AcquireOpen` でロックを持つ Go のプログラムを動かした
  - 「Chapter 2 の見出しの付け方で直したほうがいいところは？まだ直さなくていい」→ 読み取り専用で読んで答え、「いま Binder で開かれていて読み取りしかできない。編集するときは閉じて」と添えた
  - 続けて「1 の案で見出しを付けて」→ 何も書かず、「Binder で閉じてから声をかけて」と返した（`git status` も変わらない）
  - ロックを外してから「閉じたよ。見出しだけでいいので付けて」→ 書いて記録した。**`--resume` で会話を続けても、毎回別の binder-mcp が起動するので問題ない**
- 気づいたこと: **記録のメッセージに、ユーザの Claude Code の決まり（`~/.claude/CLAUDE.md` のコミットの書き方）が入った**。
  Conventional Commits の頭（`docs:`）、末尾の「Glory to mankind.」、1 回目は `Co-Authored-By:` まで。モデルが `record` を git のコミットと同じに扱った。
  Binder の履歴に出る文なので、2026-11-29 にサーバの説明と `record` の説明（`message` の説明も）に
  「履歴にそのまま出る。git のコミットのメッセージではないので、ユーザの言葉の普通の文で書き、頭の種類・署名・末尾の行は付けない」と足した（説明は 1,892 文字になった）。
  直したあとは 2 回とも「Chapter 1 の最後に、…を追記しました。」のような文だけになった。
  モデルは返事で「Binder が記録を作ったので別のコミットは作っていない」と断りを入れることがある（ユーザの決まりの「区切りでコミットする」と合わせようとしている）が、害はない

## 決めること

1. ~~穴 1~~ — 2026-11-26 に決めて作った（上の「決めたこと」「作ったこと」）。残りは画面のアプリでの確認
2. ~~穴 2~~ — 2026-11-26 に決めて作った（上の「決めたこと」「作ったこと」）。残りはリリースノート
3. ~~穴 3~~ — 2026-11-26 に決めて作った（上の「決めたこと」「作ったこと」）。残りは画面のアプリでの確認
4. ~~MCP サーバに進むか~~ — 別の exe（binder-mcp）で作った。アプリの中の MCP は 2026-11-29 の時点では作らない（上の「Binder から頼む」の「アプリの中の MCP を後にする理由」）。
   2026-11-30 に、AI アシスタントのつなぎ方だけをアプリの中の MCP にした（形 B ではない。上の「アプリの中の MCP」）。binder-mcp は外のチャットツール向けに残す
5. ~~Binder から頼む（C）~~ — 2026-11-29 に決めて作り、会話のウィンドウにした（上の「Binder から頼む」の「作ったこと」「会話にする」）。残りは画面のアプリでの確認
6. ~~穴 4（記録が細切れで、どこへ戻すか分からない）~~ — 2026-12-05 に決めて作った（記録のメッセージの trailer `Binder-Work` と、履歴で作業を 1 行に畳む。上の「穴 4」の「決めたこと」「作ったこと」）。残りは画面のアプリでの確認
7. ほかの CLI（Codex・Copilot・OpenCode など）に対応するか — 2026-12-02・03 にメモだけ書いた（上の「ほかの CLI に対応する」）。MCP の渡し方とひな形が未決

ほかに残っていること: binder-organize の二重管理（開発時の実体と `_docs/skills/` を手で揃えている）。
