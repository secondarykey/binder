# モバイル版（GitHub のバインダーを端末で読み書きする）

バインダーを GitHub に送信しておき、スマホからそれを受信して読む・書く・送信できるようにする。
Binder は「メモ」を書いて共有するためのものなので、出先で読めて、思いついたことを書けるのが最終的に欲しい形。

2026-12-05 時点では**構想と設計の案だけ**で、何も実装していない。外枠（Wails v3 mobile / gomobile）の選択と第 1 段階の範囲は未決（「決めること」）。

## 目的と範囲

- GitHub（送信先）にあるバインダーを端末へ受信し、ツリー・ノート・図・アセットを見る・探す
- 端末でノートを書き、記録して送信する。デスクトップはそれを今の「取り込み」で受け取る
- Go のコード（`binder` / `db` / `fs` / `api`）を極力そのまま使い、新しく書くのはモバイル用の画面と同期の導線にとどめる
- 範囲外（少なくとも最初は）:
  - 公開データの生成・送信（`docs/`）、テンプレート設定、履歴の整理・復元、ブランチ操作
  - AI アシスタント（外部プロセスを起動する。iOS ではできない）
  - Binder Lite のモバイル版

## 今のコードで使い回せるもの

| もの | 場所 | モバイルでは |
|---|---|---|
| コア一式（Binder・DB・ファイル・記録） | ルートパッケージ・`db/`・`fs/`・`entity/` | そのまま。Wails を import していない。go-git・csvq はどちらも純 Go |
| 画面向けの API | `api/`（`api.App`） | そのまま使える。Wails を import していない（Wails に触れるのは `_cmd/` だけ）。ただしデスクトップ前提のものを外す（下の「モバイルで外すもの」） |
| 受信・送信 | `fs.Fetch` / `fs.Push`（`fs/git.go`） | そのまま。HTTPS + トークンは `authMethod` の `BasicAuth` で通る |
| 早送りだけの取り込み | `fs.MergeFFOnly`（`fs/git.go`） | スマホが main に追いつくのに使う |
| 取り込み（衝突の解決込み） | `Repository.Merge` / `ApplyMergeResolution`（`repository.go`） | **デスクトップ側で**スマホの記録を取り込むのに使う。スマホでは使わない |
| Markdown・mermaid の描画、プラグイン | フロント（`_cmd/shared/frontend` など） | WebView でそのまま動く |

## 全体の形

Go のコアを端末の上で動かし、画面は WebView に出す。モバイルは「もう 1 つの clone」として扱う。

```
React（モバイル用の画面。描画部分は使い回す）
    ↓ バインディング（Wails v3 mobile）または localhost の HTTP（gomobile）
api.App のうちモバイルで使うもの
    ↓
binder / db / fs（そのまま）
    ↓ go-git（端末のアプリ領域へ clone ⇄ GitHub）
```

データの形式・移行（`setup/convert`）・整合性の修復（Doctor）・外部の記録の知らせは、デスクトップと同じコードが動く。
端末とデスクトップで中身の扱いが食い違うことが無い。

## 外枠の選び方

コアが外枠に依存しないこと（今もう満たしている）を保てば、外枠は後から差し替えられる。

| | Wails v3 mobile | gomobile bind + WebView の外枠 |
|---|---|---|
| 使い回せる量 | いちばん多い。Service とバインディングの仕組みがデスクトップと同じ | Go 側は同じ。呼び出しは localhost の HTTP か、外枠のプラグイン経由になる |
| 成熟度 | **experimental**（2026-12 時点）。v3 beta の互換の約束の外 | Go チームのツールで実績が長い |
| 端末の機能 | 安全な保存・共有シートなどを Wails が持っている | 外枠（Kotlin / Swift / Capacitor 等）で書く |
| ビルド | Wails の CLI。Android は NDK と cgo が要る | `gomobile bind` で .aar / .xcframework を作り、外枠のプロジェクトに入れる |

案: **Wails v3 mobile で試作し、詰まったら gomobile に移る。**

gomobile にする場合の呼び出しは、`api.App` のメソッドを JSON で受けて返す localhost の HTTP を Go 側に立てるのが簡単。
Binder はすでにプレビュー用に HTTP サーバを持っている（`http.go`）。
`api/agent_mcp.go` もアプリの中に HTTP を立てている。どちらも作り方の参考になる。

参考:
- [Wails v3 Mobile Overview](https://docs-preview.wails.io/guides/mobile/)
- [Wails v3 iOS](https://v3.wails.io/guides/mobile/ios)
- [Wails v3 Android build](https://v3.wails.io/guides/build/android)
- [Wails v3 beta announcement](https://docs-preview.wails.io/blog/wails-v3-beta/)

## 同期のやり方

いちばん大事なところ。スマホの小さい画面で衝突を解かせるのはつらいので、**スマホは衝突を起こさない**ように作る。

- スマホは自分用のブランチ（例 `mobile/<端末名>`）にだけ記録し、それを送信する
- main（またはデスクトップが使っているブランチ）に対しては、受信と早送り（`MergeFFOnly`）だけをする
- デスクトップは、今の「取り込み」（`Repository.Merge` / `ApplyMergeResolution`）でスマホのブランチを取り込む。衝突はデスクトップの画面で解く
- 取り込んだあと、スマホは main へ早送りし、自分のブランチをその上に作り直す（取り込み済みの記録だけなら早送りで済む）

流れ:

```
スマホ:  受信 → main へ早送り → mobile/<端末> で書く・記録 → 送信
デスク:  受信 → mobile/<端末> を取り込み（衝突はここで解く）→ 送信
スマホ:  受信 → main へ早送り → mobile/<端末> を main に合わせる
```

まだ決めていないこと:
- スマホのブランチがまだ取り込まれていないうちに main が進んだときの扱い（スマホで main を取り込むか、取り込まれるまで待つか）
- 端末が複数あるときのブランチ名（端末ごとか、利用者ごとか）
- CSV（`db/*.csv`）の行が両方で変わったときの衝突の出方は、デスクトップ同士のときと同じ。新しい問題は無い

## 認証

- SSH の鍵は端末では現実的でないので、HTTPS + トークンだけにする。今の `authMethod`（`fs/git.go`）の `BasicAuth` がそのまま使える
- トークンの取り方は、GitHub OAuth の Device Flow（クライアントシークレットが要らない）か、fine-grained PAT を貼ってもらう
- トークンは端末の安全な保存先（Keychain / Keystore）に置く。`user_data.enc` の仕組みをそのまま持ち込むかは要検討
- 記録の署名（名前・メール）は、デスクトップのバインダー設定（個人情報設定）と同じものを端末でも入れる

## リポジトリの大きさ

- 公開データ（`docs/`）と画像（アセット）の履歴が重い。端末の容量と受信の時間に響く
- go-git の shallow clone（`CloneOptions.Depth`）で履歴を絞れる。ただし shallow から送信・早送りができるかは**試作で確かめる**
- だめなら、全部を clone し、`docs/` だけ checkout しない（go-git の sparse checkout は限られているので、これも要確認）
- 受信を差分だけにできているか（毎回 pack を丸ごと受け取っていないか）も測る

## モバイルで外すもの・変えるもの

| もの | 場所 | 対応 |
|---|---|---|
| AI アシスタントの起動（`os/exec`） | `api/agent*.go` | iOS では外部プロセスを起動できない。build tag で外す |
| 設定の置き場所（`~/.binder`・`setting.json`） | `settings.Home()`（`settings/settings.go`） | `HOME` / `USERPROFILE` の環境変数に頼っている。Android では `HOME` が当てにならない。外から置き場所を渡せるようにする |
| ログの置き場所 | `log.DefaultDir()`（`os.TempDir()`） | 端末のアプリ領域に変える（`BINDER_LOG_DIR` か、Options で渡す） |
| フォント一覧 | `settings.FontNames` / `shared.GetFontNames` | 端末のフォントは読めない。使わない |
| ファイルダイアログ・複数ウィンドウ・ウィンドウ操作 | `_cmd/binder`（`Window` Service など） | モバイルでは持ち込まない |
| テーマ・言語・プラグインの配置 | `setup/defaults` | 置き場所を変えればそのまま使える |

API は、モバイルで使う小さい集まり（開く・ツリー・ノートを読む・探す・ノートを書く・記録・受信・送信）に切り出す。
`api.App` を丸ごと見せると、デスクトップ前提のメソッドまでモバイルの画面から呼べてしまう。

## ロックと外部の記録

- `.git/binder-open.lock` と `binder-last.json` は端末の clone の中に閉じる。デスクトップのものとは別のリポジトリなので、そのままで困らない
- デスクトップから見ると、スマホの記録は取り込みで入ってくる記録で、今の流れと変わらない
- アプリがバックグラウンドへ回ったり終了させられたりしたときに、記録の途中で止まることがある。index の自動復旧（`fs/index_recovery.go`）と Doctor がそのまま効くかを試作で見る

## 選ばなかった案

- **Go をサーバに置き、画面を PWA にする**: サーバとトークンの預かり先が要る。「ローカルの git にファイルで持つ」作りから外れる
- **GitHub API（go-github）で clone せずに直接読み書きする**: 軽いが `fs` / `db` を使い回せない。CSV の書き換えを作り直すことになる
- **ブラウザ版（WASM の go-git）**: GitHub の git の通信は CORS で通らないので、中継が要る

## 試作で確かめること

1. Wails v3 mobile で、`binder.Load` → ツリー → ノートの表示まで動くか（Android / iOS）
2. go-git の clone・受信・早送り・送信が端末で動くか。shallow clone からの送信も
3. 中くらいのバインダー（画像あり・`docs/` あり）を受信したときの時間・容量・メモリ
4. csvq の読み取りロック（`.rlock`）が端末のファイルシステムで問題を起こさないか
5. 記録の途中でアプリを止めたときの戻り（index の自動復旧・Doctor）

## 決めること

- **第 1 段階の範囲**: 読むだけの共有なら今の公開（GitHub Pages）でほぼ足りるので、モバイルの第 1 段階は「受信して読む・探す」で十分。出先で書くのを最初から入れるなら、同期のやり方と認証が第 1 段階に入る
- **外枠**: Wails v3 mobile か gomobile か（試作の結果で決める）
- **スマホのブランチの名前と、main が進んだときの扱い**（「同期のやり方」）
- **トークンの取り方**: Device Flow（OAuth App の登録が要る）か PAT を貼るか
