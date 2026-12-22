# Binder Lite

Binder Lite は軽量版の Markdown/Mermaid エディタ。git管理・DB・ツリー階層・公開機能を持たず、OSの任意ファイルを直接開いて編集する。

## ビルド・開発コマンド

```bash
# 開発モードで起動（_cmd/lite/ から実行）
cd _cmd/lite && task dev

# プロダクションビルド
cd _cmd/lite && task build
```

## 起動引数

```bash
# 複数ファイルを指定して起動（存在しないパスは無視）
binder-lite file1.md file2.mmd file3.md
```

## アーキテクチャ

```
React フロントエンド (MUI, Vite)
    ↓ Wails v3 バインディング (frontend/bindings/binder/api/lite/app.js)
api/lite/api.go — 薄い Service（ファイルI/O + テーマ/言語）
    ↓
os.ReadFile / os.WriteFile（標準ライブラリ）
setup/defaults/, settings/（Binder と共有）
```

**Lite に入れてよい binder パッケージは `log` / `settings` / `api/lite` / `api/shared` / `setup/defaults` だけ**。
ルートの `binder`・`db`・`fs`・`setup` を import すると（間接でも）go-git と csvq がバイナリに入る
（外したときに Lite のバイナリが約 8MB 減った）。import を足したら `cd _cmd/lite && go list -deps . | grep ^binder` で確かめる。
ライセンス文も Go では持たず、フロントが `@shared/licenses` で読む（`_cmd/shared/frontend/AGENTS.md`）。

## Go バックエンド

- **`lite.App`** (api/lite/api.go) — Wails v3 Service。`ReadFile`, `SaveFile`（アトミック書き込み）、テーマ・言語は `settings` パッケージに委譲。起動引数ファイルの管理（`SetInitialFiles` / `InitialFiles`）、ワーク管理（`ListWorks` / `CreateWork` / `SaveWork` / `DeleteWork`）、画像（`SaveImage` / `ReadImage` / `RelocateImages`。下記「画像の貼り付け」）
- **`Window`** (_cmd/lite/window.go) — 第2 Service。ファイルダイアログ（Open/Save）、新規ファイル作成、ウィンドウ操作
- **`ipc`** (_cmd/lite/ipc/) — 起動中の Lite へ開くファイルを渡す（Windows のみ。名前付きパイプ `\\.\pipe\binder-lite`）。
  ファイルを指定して起動すると、パイプを持っている Lite に送って終わる（`--new-window` のときは送らない）。
  2 つ目以降の Lite はパイプを作れない（go-winio が `FILE_CREATE` で作るので `Access is denied`）ため、
  2 秒ごとに作り直しを試し、持ち主の Lite が終わったら引き継ぐ。待つこと・引き継いだことは INFO でログに出す。
  受け取った Lite はウィンドウを前面に出す（`Focus()`。`Restore()` は最大化を解除するので呼ばない）。
  Windows は裏のプロセスが自分で前面に出ることを許さないため、送る側が送る前に
  パイプの持ち主へ `AllowSetForegroundWindow` で前面に出る権利を渡している（`allowForeground`）
- Binder の `fs/`, `db/`, `api/` には一切依存しない
- Lite は `binder/api` を import できないため `MarshalError` を登録していない（`MessageError` を生成しないので実害なし。共有が必要になったら lite が import できるパッケージへ切り出す）

## フロントエンド構成 (frontend/src/)

- **main.jsx** — エントリポイント。テーマ・言語の初期化、shared エンジンの vendor URL 設定
- **vite.config.js**（`frontend/` 直下）— 土台（React・MUI）を本体と別のチャンクに分けている（`codeSplitting.groups`）。
  入口は 1 つで読む量は変わらないが、ファイルが分かれると WebView2 が並べてコンパイルでき、描き終わりまでが約 14ms 縮んだ。
  500kB を超えるチャンクの警告も出なくなる（`_docs/frontend-performance.md` の「入口の分割」）
- **App.jsx** — メインコンポーネント。タブ管理、スプリッター、プレビュー折りたたみ、テーマモード、確認ダイアログ
- **TitleBar.jsx** — フレームレスウィンドウ用カスタムタイトルバー。アプリ名と版（`Version()`）+ ファイル操作ボタン（New/Open/Save）+ テーマ切り替え + ウィンドウ操作（最小化/最大化/閉じる）
- **TabBar.jsx** — ファイルタブバー。オーバーフロー時の左右スクロールボタン付き
- **EditorPane.jsx** — エディタラッパー。共有 EditorArea + SearchBar + Markdown入力支援 + 行番号トグル（左上）+ 折り返しトグル（右下）。カーソル行を `onCursorLineChange` で親へ通知する。
  textarea は全タブで使い回すので、カーソル・選択範囲・スクロールを `viewKey`（タブID）ごとに覚え、タブを切り替えたら戻す（`@shared/editor/view-state`）
- **PreviewPane.jsx** — プレビュー。共有 HTMLFrame + Marked/Mermaid エンジン。Markdown/Mermaid 切り替えボタン（右上）。`MutationObserver` でテーマ変更を検知し再描画。コードブロックのコピーボタン（`onCopyCode` に `CopyToClipboard` を渡す）と ```mermaid の図描画（`inlineMermaid`。Markdown モード時のみ）
- **ConfirmDialog.jsx** — カスタム確認ダイアログ（Promise ベース）
- **ErrorSnackbar.jsx** — 操作の失敗を画面下に出す（閉じるまで残す）。`App.jsx` の `showError(titleKey, err)` で出す。
  見出しは `lite.error.*`（何が失敗したか）、本文は Go から返ったエラーの文（`@shared/error-message` の `errorMessage`）。
  ファイルを開く・保存・ダイアログ・ワーク・画像の貼り付け・プレビューファイル・タブのメニューの失敗はすべてこれを通す（`console.error` だけで済ませない）。
  `EditorPane` / `SettingDialog` には `onError` として渡す
- **theme.js** — テーマ管理。system/light/dark の3モード対応。system モードは `prefers-color-scheme` を監視
- **language.jsx** — i18next 初期化
- **useHasScrollbar.js** — スクロールバー検出フック（`useScrollbarOffset`, `useHScrollbarOffset`, `useIframeScrollbarOffset`）。ボタン位置調整用

共有エディタコンポーネントは `@shared/editor/...` を直接 import する（旧 `components/editor/` は削除済み）。詳細は `_cmd/shared/frontend/AGENTS.md` を参照。

## 主な機能

- タブ式マルチファイル編集（`.md`, `.mmd`, `.mermaid` 等）
- 左右分割レイアウト（エディタ + プレビュー）、スプリッターでサイズ調整
- プレビューの折りたたみ・展開（アニメーション付き）
- Markdown/Mermaid プレビュー切り替え（タブごとに保持）
- Markdown プレビュー内の ```mermaid コードブロックを図として描画（実体は `@shared/editor/inline-mermaid.js`。構文エラー時はコードブロックのまま）
- 図の拡大・移動（実体は `@shared/editor/pan-zoom.js`）。Mermaid モードはホイール、文章中の図は Ctrl+ホイールで拡大。ドラッグで移動、ダブルクリックで元に戻す。図の左上に操作ボタン（− / 元に戻す / ＋）
- エディタ・プレビューの表示倍率（Ctrl+ホイール。Ctrl+0 で 100%。保存しない。実体は `@shared/editor/useViewZoom.js`。`_cmd/shared/frontend/AGENTS.md`）
- プレビューのコードブロック（``` で囲んだ部分）をコピーするボタン（ホバーで表示。実体は `@shared/editor/code-copy.js`）。図に置き換わった Mermaid・Mermaid モードの図も元ソースをコピーできる
- Markdown 入力支援（リスト・チェックリスト・引用・番号リストの自動継続）
- 元に戻す（Ctrl+Z）・やり直す（Ctrl+Y / Ctrl+Shift+Z）はタブごとの記録で行い、タブを切り替えて戻ってきても戻せる（`@shared/editor/useUndoHistory.js`。`_cmd/shared/frontend/AGENTS.md`）
- エディタのカーソル行にプレビューのスクロール位置を追従（`Marked.parseWithSourceLines` の `data-src-line` を使う。追従の粒度はトップレベルブロック単位。Mermaid モードは対象外）
- Ctrl+S 明示的保存（アトミック書き込み）、未保存マーク表示。開く・保存・名前を付けて保存は一度に 1 つだけ動かす（`App.jsx` の `exclusive`。ダイアログが開いていてもキーは届くため）
- 別のタブで開いているファイルへは保存しない（`lite.openInOtherTab` を出して止める）。同じファイルかは `@shared/file-path` の `samePath`（Windows は大文字・小文字と `\` `/` を無視）
- テーマ切り替え（system/light/dark）
- ファイルドロップ対応（`EnableFileDrop` + `data-file-drop-target`）
- 画像の貼り付け（下記「画像の貼り付け」）
- フレームレスウィンドウ（`--wails-draggable` でドラッグ領域制御）

## タブデータ構造

```js
{
  id,            // タブID
  path,          // ファイルパス（ワークタブは null）
  filename,      // 表示名
  work,          // ワーク名（Untitled / Untitled-2 ...）。ファイルタブは null
  content,       // 現在のエディタ内容
  savedContent,  // 最後にファイルへ保存した内容（ワークへの書き出しでは更新しない）
  mermaidMode,   // Mermaid プレビューモード
}
```

## ワーク（保存前の Untitled タブ）

`+` ボタンや Ctrl+N で作る Untitled タブは、`~/.binder/lite/works/<名前>.md` に
実ファイルとして保存される。アプリを閉じても内容は残る。

**ワークはあくまで裏側のバックアップ**であり「保存」ではない。ワークへ書き出しても
`savedContent` は更新せず、タブの未保存マーク（`*Untitled`）や終了確認の挙動は
ワーク導入前と変わらない。復元したワークも `savedContent: ''` で未保存扱いのまま開く。

- **名前の割り当て**: `CreateWork()`（Go側）が `Untitled`, `Untitled-2`, ... のうち
  未使用の名前を選び、空ファイルを `O_EXCL` で作って予約する。既存のワークを上書きしない
- **書き出し間隔**: `WORK_SAVE_INTERVAL`（60秒）に1回。タイマー稼働中は保留内容を
  差し替えるだけで再スケジュールしないため、連続入力中でも最大1分に1回に収まる。
  終了時（TitleBar の閉じるボタン）は `flushWorkSaves()` で保留分を書き出してから終了する
- **消えるタイミング**: ファイルとして保存した時（`applySavedPath`）と、タブを閉じた時。
  それ以外では残る
- **起動時の挙動**:
  - 引数なし（単独起動）→ 残っているワークを全て復元する。無ければ新規ワークを1つ作る
  - ファイル指定で起動 → ワークは開かない。`+` を押すと未使用の名前（例: `Untitled-2`）が使われ、
    既存のワークは残ったままになる

Go 側の実体は `settings/lite_work.go`（`ListLiteWorks` / `CreateLiteWork` /
`SaveLiteWork` / `DeleteLiteWork`）。名前は `^Untitled(-[1-9][0-9]*)?$` で検証し、
パストラバーサルを防いでいる。

## 画像の貼り付け

エディタに画像を貼り付けると、Markdown ファイルの隣の `<ファイル名>.assets/<日時>.png` に保存し、
カーソル位置に `![](<ファイル名>.assets/<日時>.png)` を入れる（空白や括弧を含むパスは `<>` で囲む）。
VS Code や GitHub でもそのまま見られる形にするため、本文に埋め込まず相対パスで参照する。

- **受け付けるもの**: クリップボードの画像（スクリーンショットなど）。文字も一緒に入っているとき
  （表計算ソフトのセルなど）は文字の貼り付けを優先する（`@shared/editor/image-paste.js` の `clipboardImage`）
- **ワーク（保存前）**: `~/.binder/lite/works/<ワーク名>.assets/` に置く。ファイルとして保存するとき
  （`relocateImages` → `RelocateImages`）に、本文が参照する画像だけを保存先の `<ファイル名>.assets/` へ写し、
  パスを書き換える。名前を付けて保存したときも同じ。写し先に同じ名前の別の画像があれば名前を変える（上書きしない）。
  ワークを消すと（保存・タブを閉じる）画像フォルダも消える。同じ名前のワークを作り直すと、残っていた画像フォルダを片付ける
- **プレビュー**: srcdoc では相対パスを読めないため、`HTMLFrame` の `resolveImage` で相対パスの `<img>` を
  Go（`ReadImage`）で読んだ data URI に差し替える。読むのは画像の拡張子のものだけで、URL・絶対パスは読まない。
  読めなかった画像は「画像を読み込めません」と表示する。読めた画像は `PreviewPane` が覚えておき、入力のたびに読み直さない
- **消した画像は片付けない**: 本文から参照を消しても、`.assets/` の画像は残る
- Go 側の実体は `settings/lite_image.go`（`SaveLiteImage` / `ReadLiteImage` / `RelocateLiteAssets`）
