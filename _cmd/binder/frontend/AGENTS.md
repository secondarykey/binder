# Binder フロントエンド

## 構成 (src/)

利用スコープに基づいてディレクトリを分割している。

- **main.jsx** — エントリポイント。URLパラメータ（`history` / `overallHistory` / `preview` / `syslog` / `search` / `agent`）で開くアプリを切り替え、未指定ならメインウィンドウの App。
  入口は `import()` で開くものだけを読み込む（テーマ・言語と並べて待ってから描く）。**入口を main.jsx で静的に import しない**（全部が 1 つのチャンクに戻り、どのウィンドウも全部を解析・評価する。`_docs/frontend-performance.md` の「入口の分割」）
- **Event.jsx** — コンポーネント間通信用のカスタムイベントバス
- **Message.jsx** — Snackbar通知。メッセージに `action: { label, onClick }` を持たせると右端にボタンを出す（例: Doctor の修復通知の「履歴」）

**app/** — アプリエントリ & アプリ固有コンポーネント:
- App.jsx — メインウィンドウ: 左側Menu + 右側Content。各モーダルの開閉状態もここが持つ
- BootSplash.jsx — 起動してから、自動オープンのバインダー（または履歴一覧）が出るまでの画面。`nav()` の反映は遅れて届くので、外すのは URL が変わってから（`_docs/frontend-performance.md` の「起動時の画面」）
- Content.jsx — ルートベースのコンテンツ切り替え（react-router）。`/`＝バインダー一覧、`/file/*`＝バインダー登録、`/editor/:mode/:id`＝エディタ
- Menu.jsx — 左サイドバー（アイコンバー + サブメニュー）
- HistoryApp / PreviewApp / SyslogApp / SearchApp / AgentApp — 別ウィンドウのエントリ。AgentApp は Binder から頼む会話のウィンドウで、メインウィンドウとは `src/agentBridge.js` のイベントで受け渡す（読み取り専用への切り替えはメインウィンドウがする）
- OverallHistoryApp.jsx — 全体履歴の別ウィンドウ（バインダー未オープンでも `binderPath` 指定で開ける）
- BranchHistoryModal.jsx — 全体履歴のアプリ内モーダル版（左メニューの「履歴」から開く）
- OverallHistoryMenu / OverallHistoryDetail / OverallHistoryRight — 全体履歴の左ペイン（コミット一覧）・コミット詳細・右ペイン。右ペインは上記2つのホストで共用する
- FileMenu / TemplateTree / HistoryMenu / HistoryPatch — 各ウィンドウ/メニュー固有のコンポーネント

**dialogs/** — ダイアログ & dialog内でのみ使用するコンポーネント:
- components/ — ConfirmDialog, MetaDialog, ModalWrapper, ActionButton, DialogError（ダイアログ共通コンポーネント）
- *MetaDialog.jsx — Note/Diagram/Asset/Layer/Templateのメタ編集ダイアログ
- rootAsset.js / errorPage.js — Asset/NoteMetaDialog の判定（サイトのルートに置くアセット・404 ページの alias と警告）。`_docs/site-root-files.md`
- BinderModal / CommitModal / PublishModal / SettingModal — フルスクリーンモーダル
- BranchModal.jsx — `BranchPanel` の名前付きエクスポートのみ（モーダル本体は無く、全体履歴の右ペインで使う）
- Binder.jsx / Setting.jsx / GenerateForm.jsx 等 — モーダル内でのみ使用するコンポーネント
- ImportPanel.jsx — 取り込み（他ブランチ / リモートから）。全体履歴の右ペインのタブ
- SendForm.jsx — 送信（全体 / docs のみ）。PublishModal の右ペインのタブ
- RemoteSetting.jsx — リモートの一覧・追加・編集・削除ダイアログ
- PluginSetting.jsx / RootFileSetting.jsx — バインダー設定のタブ（プラグイン / ルートファイル）
- UnreferencedSetting.jsx — バインダー設定の「使われていないデータ」。どこからも参照されていない図・アセット・レイヤーの一覧（`GetUnreferenced`）。押すとエディタで開き、消せる（レイヤーを持つアセットは消せない）
- AppPluginSetting.jsx — アプリ設定のプラグインタブ
- AgentSetting.jsx — アプリ設定のエージェントタブ（Binder から頼む。`_docs/ai-editing.md` の「Binder から頼む」）。幾つも持て、星で既定を選ぶ。
  バインダーで使うものは会話のウィンドウ（`app/AgentApp.jsx`）のタイトルの横で選ぶ（アプリの設定に保存。`_docs/ai-editing.md` の「AI アシスタントを幾つも持つ」）
- ModifiedMenu.jsx / UnpublishedMenu.jsx — 未記録一覧・未公開一覧
- PublishRefsDialog.jsx — ノートの公開時に、まだ公開していない参照先（図・アセット・レイヤー）を一緒に公開するかを選ぶダイアログ（`usePublishRefsDialog` で Promise として使う）。公開する 1 件の描画は `src/publish-items.js`（`_docs/publish-design.md`）

**components/** — 複数スコープで共有されるコンポーネント:
- Tree.jsx — 汎用ツリーコンポーネント（`@mui/x-tree-view`）
- BinderTree.jsx — ノート・ダイアグラム・アセットの階層ツリー（Menu + Editor で使用）
- Commit.jsx / CommitBar.jsx / Patch.jsx — 記録関連（CommitModal + エディタで使用）
- BinderHistory / BinderRegister / BinderRemote — バインダー管理画面（Content からルーティング）
- AssetViewer.jsx / LayerEditor.jsx — アセット表示・レイヤー編集
- AuthFields.jsx / AuthAccordion.jsx / RemoteSelect.jsx — リモート接続まわりの共通部品（ImportPanel / SendForm / Binder.jsx で共用）
- components/editor/ — エディタ画面（`/editor/:mode/:id`）
  - **Component.jsx** — エディタ本体。画面の組み立て、入力の処理（キー操作・貼り付け・挿入・検索と置換）、保存、設定の同期を持つ（約 1500 行）。
    打鍵以外で本文へ入れるとき（ツールバー・メニュー・置換・オートコンプリート・表の編集）は `insertIntoEditor` を通す（読み込み中は入れない・Ctrl+Z で戻せる）。
    元に戻す（Ctrl+Z / Ctrl+Y）は共有の `useUndoHistory` がノートごとに記録する（ノートを切り替えて戻ってきても戻せる）。
    記録は `text` の変化から取るので、本文を変えたら必ず `editText` / `setText` へ反映する（textarea だけ書き換えると、次の変更とまとめて記録される）。
    Ctrl+Z を本体のキー処理で扱わない（`useUndoHistory` が捕捉の段階で取る）。
    入力中として本文を差し替えるとき（打鍵・貼り付け・キー操作）は `editText`、すぐプレビューを作り直すときは `setText`
  - **useEditorDocument.js** — 開いているもの。本文・名前などの読み込み（種類ごとの `openNote` / `openDiagram` / `openTemplate` / `openWithoutEditor`）と、
    いつプレビューを作るか（開いた直後は即時・入力中は 500ms デバウンス・読み込み中は作らない）。
    **中の `useEffect` の並び順に意味がある**（`loadingRef` などの ref を複数の `useEffect` が順に見る）。入れ替えたり間に足したりするときは画面で確かめる。
    本体では `modeRef` / `idRef` を合わせる `useEffect` より後ろで呼ぶ
  - 画面の部品（状態はメニューの開閉だけ。何をするかは本体から受け取る）:
    `EditorToolbar.jsx`（編集側のツールバー）/ `ToolbarMenus.jsx`（アウトライン・スニペット・ID 挿入・囲み・その他メニュー。
    Ctrl+Shift+O と Ctrl+T もここ。幅に収まらず隠れた左のボタンは、隠れた場所に出す「»」のメニュー（`ToolbarOverflowButton`）に並べる。どれが隠れたかは `toolbar-overflow.js` が測る）/ `PreviewToolbar.jsx`（プレビュー側）/ `ParseStatusBar.jsx`（ステータスバーとエラー・警告のダイアログ）/ `IdStatusBar.jsx`
  - フック: `useEditorPreview.js`（プレビューの生成。`html` と `parseStatus` を持つ。呼ばれたら 1 回作るだけで、いつ作るかは `useEditorDocument` が決める）/
    `useEditorPublish.jsx`（公開・非公開・ブラウザで開くと、そのダイアログ）/ `useEditorDownloads.js`（ダウンロード）/
    `useTemplatePreviewTargets.js`（テンプレートのプレビューに使う相手の一覧と選択。前回の選択を覚える。上の 2 つは `useEditorDocument` の中で使う）/
    `useEditorCandidates.js`（オートコンプリートの候補）/ `useSplitterDrag.js`（スプリッターのドラッグ）/ `useStableHandlers.js`（memo にした部品へ渡すハンドラを、描画をまたいで同じ関数にする。本体は 1 文字ごとに描き直されるので、ツールバーやダイアログへはこれを通して渡す）
  - 状態を持たない関数: `tree-flatten.js` / `table-markdown.js` / `conflict-view.js` / `editor-history.js`（閲覧履歴。App.jsx も使う）/
    `preview-run.js` / `editor-save.js`（保存のデバウンス）/ `download.js` / `diagram-pan-zoom.js` / `id-insert.js` / `binder-link.js` / `external-editor.js`
  - `EditorArea.jsx` / `SearchBar.jsx` / `HTMLFrame.jsx` / `Autocomplete.jsx` / `engines/` — `@shared/editor/...` への re-export ラッパー（実体は `_cmd/shared/frontend/`）
  - 種類を見るときの `Mode` は `src/mode.js`、ID などのコピーは `src/clipboard.js`（`copyClipboard`）から import する。
    `copyClipboard` は Promise を返す。`navigator.clipboard` が無い・失敗したときは Go（`Window.CopyToClipboard`）でコピーし、それも失敗したら reject する。
    呼ぶ側は成功の表示を `then` の中で出し、`.catch` でエラーを出す（Linux の配布版は `navigator.clipboard` が無い可能性があり、Windows は Go のコピーも失敗しうる）
  - 公開したものを「ブラウザで開く」ときのパスは `src/public-url.js` の `publicPath(kind, alias, id)` で作る（自分で `/assets/${alias}` のように組み立てない）。
    alias を `encodeURIComponent` するため。Wails の `Browser.OpenURL` は空白・全角スペース・`<>`・`$` などを含む URL を拒否する。
    サイトのルートに置くアセット（`/robots.txt`）と 404 ページ（`/404`）もここで扱う。
    `Browser.OpenURL` は Promise を `then` の中で return して、失敗を `.catch` でエラー表示に回す
    **部品から `app/App.jsx` を import しない**（App → Content → エディタ → App と循環する。テストでも App 全体を読み込むことになる）
  - Enter / Tab / Ctrl+B・I・K は共有の `handleMarkdownKeyDown`（`@shared/editor/markdown-keys`。Lite も使う）に任せている
    画面の部品（ツールバーなど）は `isNote` などを props で受ける

**bindings/** — Wails v3が自動生成するJSバインディング（手動編集不可・コミット禁止）

## 主要な操作の導線

- **左メニュー**（`app/Menu.jsx`）— Binder表示 / 検索 / テンプレート設定 ｜ AI アシスタント（コマンドを設定したときだけ）｜ 未記録一覧 / 未公開一覧(Publish) ｜ 履歴 / バインダー設定
- **履歴** — 全体履歴・ブランチ操作・取り込みをまとめた画面。アプリ内モーダル（`BranchHistoryModal`）と別ウィンドウ（`OverallHistoryApp`）があり、右ペインは `OverallHistoryRight` で共用する。
  バインダー未オープン（`binderPath` 指定）では取り込みタブを出さない — `MergeFromLocal` / `MergeFromRemote` / `RemoteList` に `ByPath` 版が無いため
- **未公開一覧(Publish)** — 公開データの生成（`GenerateForm`）と送信（`SendForm`）をタブで並べる。生成後は閉じずに送信タブへ切り替わる。
  テンプレート一括公開・下層公開で開いた場合は生成のみが目的のため送信タブを出さない

## 読み取り専用で開いているとき

別の Binder が開いているバインダーは読み取り専用で開ける（`_docs/readonly-open.md`）。状態は `src/readOnly.js`:

- メインウィンドウの部品は `useReadOnly()`（`App.jsx` が `ReadOnlyContext` で配る）。別ウィンドウでも使う部品は `useBinderReadOnly(binderPath)`
  （App の配下でなければ `IsReadOnly()` を聞く）
- **バインダーに書くボタン・メニュー・キー操作を足したら、読み取り専用では出さない**（保存・作成・名前の変更・削除・移動・記録・公開・取り込み・復元・設定の保存）。
  出し忘れても Go が断る（「読み取り専用で開いています」）ので壊れはしないが、押せるのに失敗するボタンになる
- 見る・コピー・ダウンロード・ブラウザで開く・アプリの設定（`setting.json`）は読み取り専用でも使える
- エディタの本文は共有の `EditorArea` に `readOnly` を渡す。キーで本文を書き換える処理（`handleMarkdownKeyDown` など）は `execCommand` が効かないと `textarea.value` へ代入するので、`readOnly` 属性だけでは止まらない。呼ぶ側で止める

## テーマ・言語の利用

- テーマ: `var(--変数名)` をsx prop / inline style / CSS いずれでも使用可能。切り替えは `applyTheme(themeId)`（`src/theme.js`）。CSS変数の追加は `_docs/skills/binder-i18n-theme/SKILL.md` を参照
- 言語: `useTranslation` フックで `t("menu.setting")` のように参照。動的読み込みは `loadLanguage(code)`（`src/language.jsx`）。翻訳キー追加は `_docs/skills/binder-i18n-theme/SKILL.md` を参照
- エラー表示: `src/error.js` の `parseError(err)`。仕組みは `_docs/skills/binder-user-error/SKILL.md` を参照

## テスト構成

- テストフレームワーク: Vitest（`vitest.config.js`）
- テストファイル: `src/__tests__/*.test.jsx`
- セットアップ: `src/__tests__/setup.js`（`@wailsio/runtime` のグローバルモック、ResizeObserver ポリフィル、i18n 初期化）
- 全コンポーネントにビルドパスレベルのテストあり（2026-11時点: 105ファイル・523テスト）

```bash
# フロントエンドテスト実行
cd _cmd/binder/frontend && npx vitest run

# ビルド確認（Junction 済み前提）
cd _cmd/binder/frontend && ./node_modules/.bin/vite.cmd build
```
