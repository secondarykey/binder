# 共有フロントエンドコンポーネント

Binder と Binder Lite のフロントエンドで共有するエディタコンポーネント群。

アプリの `frontend/` の外から読むファイル（このフォルダと、`licenses.js` が読むルートの `LICENSE`・`THIRD_PARTY_LICENSES`）は、
両アプリの `build/Taskfile.yml` の `build:frontend` の `sources` に書いてある。外から読む場所を増やしたら、そこにも足す
（足さないと、そこだけを変えたときにビルドが飛ばされ、古い画面のまま exe ができる）。

## 構成

```
_cmd/shared/frontend/editor/
  EditorArea.jsx       行番号ガター + textarea エディタ
  SearchBar.jsx        テキスト検索フローティングパネル
  HTMLFrame.jsx        ダブルバッファ iframe プレビュー
  FontDialog.jsx       フォント設定ダイアログ
  code-copy.js         プレビュー内コードブロックのコピーボタン付与
  inline-mermaid.js    ```mermaid コードブロックの図としての描画
  pan-zoom.js          SVG（図）の拡大・移動操作
  view-zoom.js         エディタ・プレビューの表示倍率（Ctrl+ホイール）の計算
  useViewZoom.js       表示倍率のフック（ペインに付けて Ctrl+ホイール・Ctrl+0 を拾う）
  ZoomIndicator.jsx    表示倍率を変えたときに出す枠（110% / − / ＋ / リセット）
  view-state.js        textarea のカーソル・選択範囲・スクロールの取り出しと復元（Lite のタブ切り替え）
  markdown-keys.js     Markdown 入力支援（リスト継続・引用継続等）。本文は replaceTextareaValue で変える
                       （execCommand で入れて Ctrl+Z で戻せるようにする。input イベントは止める）。
                       テストは Binder 側の src/__tests__/markdownKeysUndo.test.js
  undo-history.js      元に戻す・やり直すの記録（差分・まとめ・上限。DOM に依存しない）。テストは src/__tests__/undoHistory.test.js
  useUndoHistory.js    元に戻す・やり直すのフック（Ctrl+Z / Ctrl+Y / Ctrl+Shift+Z / メニュー）。テストは src/__tests__/useUndoHistory.test.jsx
  useAutocomplete.js   汎用オートコンプリートフック
  mermaid-candidates.js Mermaidオートコンプリートのデータ定義
  engines/
    Scripter.jsx       ESM/UMD 動的読み込みユーティリティ
    Marked.jsx         marked.js ラッパー
    Tex.js             ```tex の数式を MathML にする marked の拡張（Temml）。テストは Binder 側の src/__tests__/tex.test.jsx
    CodeHighlight.js   言語名の付いたコードブロックを色分けする marked の拡張（highlight.js）。テストは src/__tests__/codeHighlight.test.jsx
    Alerts.js          GitHub Alerts（> [!NOTE]）を囲みにする marked の拡張。テストは src/__tests__/alertsFootnotes.test.jsx
    Footnotes.js       脚注（[^id] と [^id]: 説明）の marked の拡張。テストは同上
    Mermaid.jsx        mermaid.js ラッパー
_cmd/shared/frontend/licenses.js
                       ライセンス文（ルートの LICENSE / THIRD_PARTY_LICENSES を ?raw で取り込む）
_cmd/shared/frontend/file-path.js
                       2 つのパスが同じファイルかを返す（samePath。Lite のタブの重なりの判定）。
                       テストは Binder 側の src/__tests__/filePath.test.js（view-state.js は viewState.test.js）
_cmd/shared/frontend/error-message.js
                       Wails から返ったエラーを画面に出す文字列にする（errorMessage）。
                       MarshalError の無い Lite 用。Binder は MessageError を扱う src/error.js の parseError を使う。
                       テストは Binder 側の src/__tests__/errorMessage.test.js
```

ライセンス文は Go から返さず、`licenses.js` がリポジトリルートの 2 ファイルをビルド時に取り込む。
実体をルートから動かさないのは GitHub のライセンス表示のため。Go で埋め込むにはルートパッケージの import が要り、
Lite が db / fs を抱え込むのでフロントで読む。

## プレビューのスクリプト（HTMLFrame の sandbox）

プレビューの iframe は `srcdoc` なので、アプリと同じオリジンで HTML を表示する。
スクリプトが動くと `parent` や `/wails/runtime` を通じてアプリの機能を呼べてしまうため、
既定では `sandbox="allow-same-origin"` を付けて止める。

- `allow-same-origin` は外せない。外側から `contentDocument` を描画・操作するため
  （Mermaid の描画、リンク・コピーボタン・拡大移動のリスナ付与など）。
  外側から付けたリスナは sandbox の中でも動く（Chromium で確認済み）
- `allowScripts` を渡したときだけ sandbox を外す。Binder は信頼したバインダー
  （`IsBinderTrusted()`、`setting.json` の `trustedBinders`）だけ渡す。Lite は渡さない
- `sandbox` の変更は次の読み込みから効くため、`view()` で `srcdoc` を入れる直前に毎回合わせる。
  `allowScripts` が変わったら HTML が同じでも読み込み直す
- 止めたことは `onScriptsBlocked(blocked)` で知らせる。表示を切り替えるたびに呼び、
  `<script>` か `on…` 属性があったときだけ true（`hasScripts`）。Binder はエディタのプレビュー上部と
  プレビューウィンドウにアイコンを出し、押すとバインダー設定を開く
  （プレビューウィンドウからは `binder:binderSetting:open` でメインウィンドウに頼む）
- 図の描画に失敗したら、図の場所に `ERROR: drawDiagram(ID): …` を出す（`renderDiagramError`）
- `resolveImage(src)` を渡すと、相対パスの `<img>` を Promise で返された data URI に差し替える
  （`decodeURI` した src を渡す。元の src は `data-binder-src` に残す）。Lite がファイルの隣の画像を出すのに使う。
  解決できなかったものは、そのあと `unresolvedLabel` の表示になる
- `onHeadingClick` / `onBlockDoubleClick` を渡すと、プレビューの見出しのクリック・ブロックのダブルクリックで
  元の行へ移るための情報を渡す（Binder のノートのエディタが使う）

## 参照方式

- **Binder**: 既存の `components/editor/` に re-export ラッパーを配置（`export { default } from "@shared/editor/..."` の1行）。既存コードの import パスを維持
- **Lite**: `@shared/editor/...` を直接 import（旧 `components/editor/` は削除済み）

## Vite 設定

両プロジェクトの `vite.config.js` で以下を設定:
- `resolve.alias`: `@shared` → `_cmd/shared/frontend/` ディレクトリ
- `resolveSharedDeps` プラグイン: shared/ 内の bare import（react, @mui 等）を各プロジェクトの `node_modules` で解決
- `server.fs.allow`: dev server とテストが shared ディレクトリと、リポジトリルート（`licenses.js` が読む `LICENSE` / `THIRD_PARTY_LICENSES` のため。`?raw` はファイル単位で許可できない）にアクセスすることを許可

## コードブロックのコピーボタン（code-copy.js）

プレビュー（`HTMLFrame`）内の `<pre><code>`（``` で囲んだ部分）にコピーボタンを付与する。
`HTMLFrame` に `onCopyCode` を渡したアプリでのみ有効（現状は Lite のみ。Binder は未使用）。

- `attachCodeCopy(doc, { onCopy, copyLabel, copiedLabel })` — `postProcess` から呼ばれ、
  `<pre>` を `.binderCodeBlock` で包んで `.binderCopyButton` を重ねる。
  `<pre>` 自体に入れると `overflow-x: auto` で横スクロールに追従するためラッパーが要る
- `data-copy-text` 属性を持つ要素にもボタンを付ける（`.binderCopyHost` を付与）。
  Mermaid の図のようにコードが画面から消えるものは、描画側が元ソースをこの属性に
  持たせることでコピー対象にできる（`inline-mermaid.js` / Lite の Mermaid モード）
- コピー処理は onCopy に委譲する（iframe 内で `navigator.clipboard` が使える保証がないため）。
  Lite は Go 側の `CopyToClipboard` を渡す
- ボタンの色は iframe にテーマCSSが無いため、親ドキュメントのCSS変数を実値で注入する
  （`applyCodeCopyStyle`。テーマ変更時は `HTMLFrame` の MutationObserver から再注入）
- ラベルは `copyLabels={{ copy, copied }}` で渡す。参照が変わると
  `refreshCodeCopyLabels` で付与済みボタンに反映される（言語切り替え用）

## ```mermaid の描画（inline-mermaid.js）

Markdown 中の ```mermaid コードブロックを図に置き換える。`HTMLFrame` に `inlineMermaid`
を渡したアプリでのみ有効（現状は Lite のみ。Binder のノートは Go 側が `div.binderSVG` を
出力するためこの経路を通らない）。

- `renderInlineMermaid(doc)` — `pre > code.language-mermaid` を `Mermaid.parse()` に通し、
  成功したものだけ `div.binderMermaid` に差し替える。`mermaid.render` はIDで一時要素を扱うため
  逐次実行する
- 構文エラー（編集途中を含む）はコードブロックのまま残す。図が消えるより書きかけの
  テキストが見える方が状態が分かりやすい
- `data-src-line` は差し替え後の要素へ引き継ぐ（プレビューのスクロール同期）
- 元ソースを `data-copy-text` に持たせ、図になってもコピーできるようにする
- クラスは全画面表示用の `.binderSVG`（`height: 100vh` 指定）と分ける。
  文章中の図が1画面分の高さを占めないようにするため
- 配置スタイルは JS から注入する（プレビューCSSはユーザー編集ファイルが優先されるため、
  そちらに書くと既存ユーザーに反映されない）

`HTMLFrame.postProcess` の実行順は「Mermaid 描画 → コピーボタン付与」。
図に変わらなかったコードブロックにだけコピーボタンが付く。

## 図の拡大・移動（pan-zoom.js）

`attachPanZoom(container, { wheelModifier, hint, controls, labels })` — container 内の SVG に
ホイール拡大縮小・ドラッグ移動・ダブルクリックで初期状態に戻す操作を付ける。

- 拡大はカーソル位置基準（`transform-origin: 0 0` + オフセット補正）。
  倍率は 0.1〜8 倍に収める
- `wheelModifier: true` はホイール拡大に Ctrl/⌘ を要求する。文章中の図で使う
  （そのままだと図の上でページをスクロールできなくなる）
- `controls: true`（Lite は `panZoomLabels` を渡すと有効）で左上に
  「− / ↺（元に戻す） / ＋」を横1列に置き、ホバーで表示する。
  移動はドラッグで足りるので方向ボタンは持たない。
  ボタンの拡大は表示領域の中心基準（ホイールはカーソル位置基準）
- ボタン（コピーボタン・操作ボタン）上での操作はドラッグ・リセットの対象外にする
- 適用先: `div.binderSVG`（Lite の Mermaid モード。修飾キー無し）と
  `div.binderMermaid`（```mermaid 由来。Ctrl 併用）。
  Binder のノート内ダイアグラム（`data-mermaid` からパースするもの）は従来どおり対象外

## 表示倍率（view-zoom.js / useViewZoom.js / ZoomIndicator.jsx）

エディタ・プレビューの上で Ctrl+ホイール（macOS は ⌘・ピンチ）を回すと、そのペインだけ表示倍率が変わる。
Ctrl+0 で 100% に戻す。設定には残さない（起動し直すと 100%）。テストは Binder 側の `src/__tests__/ViewZoom.test.jsx`。

- WebView のページ全体のズーム（Wails の `ZoomControlEnabled`）は使わない。ツリーやツールバーまで大きくなるため。
  両アプリとも指定していないので無効のまま
- 刻みは Chrome と同じ並びの 50%〜300%（`ZOOM_STEPS`）。トラックパッドの小さいホイールは溜めてから 1 段動かす
- `useViewZoom({ enabled })` が返す `ref` をペインの要素に付ける。`enabled` が false の間は拾わない
  （Binder のダイアグラムの表示はホイールを図の拡大に使うので除いている）
- 中の部品が先に処理したホイール（`defaultPrevented`）は使わない。文章中の図（pan-zoom.js の `wheelModifier`）は
  Ctrl+ホイールで図だけを拡大するので、図の上では図が先、それ以外ではプレビューの倍率になる
- エディタはフォントサイズに倍率を掛けて渡すだけ（`zoomFontSize`）。フォントの設定は変えない。
  行番号ガターも同じ style を使うので一緒に変わる
- プレビューは `HTMLFrame` に `zoom` / `onZoomWheel` / `onZoomReset` を渡す。iframe の文書の根元に CSS の `zoom` を掛け、
  スクロールは変える前と同じ割合の位置に保つ。iframe の中のホイール・キーは親に届かないので、中で拾ってコールバックで返す。
  図の拡大・移動（pan-zoom.js）はマウスの移動量を `cssZoomOf` で割って、倍率を掛けた後でもカーソル位置からずれないようにする
- `ZoomIndicator` は操作のたびに出し、最後の操作から 3 秒で消す（カーソルを乗せている間は消さない）。
  ボタンを押してもエディタのフォーカスを奪わない。文言は `viewZoom.*`（Binder・Lite 共通）

## Marked/Mermaid エンジンの初期化

同梱の `marked.min.js` / `mermaid.min.js` は `_cmd/shared/frontend/vendor/` に 1 組だけ置く（Binder と Lite で共通）。
バージョンの定数も同じディレクトリの `index.js` にある。各プロジェクトの main.jsx が `setVendorUrl()` / `setVendorVersion()` で渡す:
```js
import Marked from '@shared/editor/engines/Marked'
import { markedVendorUrl, MARKED_VENDOR_VERSION } from '@shared/vendor'
Marked.setVendorUrl(markedVendorUrl)
Marked.setVendorVersion(MARKED_VENDOR_VERSION)
```
Binder は追加で CDN 対応の `init()` を main.jsx で上書きする。

読み込みは `ensureInit()`（Marked・Mermaid とも）を通す。読み込み中の呼び出しは同じ読み込みを待つ（本体を二重に読まない）。
Mermaid は `reset()` のたびに番号（`getEpoch()`）を進め、読み込み中に `reset()` されたらその結果を使わない。
読んだときの URL は `getRequestedUrl()`（Binder が同じバインダーを開き直したときに、読み直すかを決める）。

Mermaid の版と SVG（詳しくは `_docs/mermaid13-migration.md`）:
- `initialize` に渡す設定は読んだ版で変える（`defaultOptsFor`）。12 は 11 の見た目に固定する `DefaultOpts`、
  13（`mermaidAPI` が無い、`isMermaid13`）は見た目の設定を渡さず HTML ラベルだけ有効にする `DefaultOpts13`。
  共有バインダーで版によって図がずれるので、一度出した設定は動かさない。
- CDN の URL は ESM・UMD のどちらでも読める（`tryLoadUrl`）。UMD を `import()` すると中身の無い結果が返るので、
  `globalThis.mermaid` を見て、無ければ `<script>` で読み直す。Marked の `tryLoadUrl` も同じ。
- 図は必ず `MermaidScript.parse()` で描く（`mermaid.render` を直接呼ばない）。`parse()` は `completeSvg` で、
  13 の `bindFunctions`（HTML ラベルを入れる）を呼び、XML として書き出し直した SVG の文字列を返す。
  公開した `.svg` はノートから `<img>` で読まれ、XML として正しくないと画像ごと出ないため。
  SVG を保存するときに画面の `innerHTML` を使わない（HTML の書き方になる）。画面の SVG なら `XMLSerializer` で書き出す。
- スタイルテンプレートは `withStyleTemplate`（`parse()` の第 2 引数の id なら `applyStyleTemplate`）で付ける。frontmatter の後ろに、
  改行を入れずに 1 行で付ける（前に付けると 12 は frontmatter を読めず、改行を入れると 13 のエラーの行がずれる）。
  Go 側の `html_func.go` の `mermaidWithStyle` も同じ付け方にしてある。自分で `%%{init:…}%%\n` を前に付けない。
- 13 の `render()` の警告は `mermaidWarnings(data)` で文字列にする（Binder が渡した設定から出たものは外す）。

## 数式（engines/Tex.js）

` ```tex ` / ` ```latex ` / ` ```math ` のコードブロックを、同梱の Temml（`vendor/temml.min.mjs`）で MathML にする。Binder・Lite 共通。
`$...$` は「$100 と $200」のような普通の文章を巻き込むので扱わない。

- 本体の拡張として `Marked.applyCore()` が今のエンジンに一度だけ `use()` する（`init()` の後と `applyPlugins()` の先頭。
  エンジンを差し替えたら `_markEngineSwapped()` で付け直す）。プラグインより先に通すので、同じコードブロックを扱うプラグインがあればそちらが勝つ
- Temml（167KB）は別のチャンク。`parse()` / `parseWithSourceLines()` が本文に数式の囲みを見つけたときだけ読み込みを待つ。
  読めなかったら数式はコードブロックのまま出る
- 出力は `div.binder-tex > math`。書きかけは例外にせず Temml の赤字のエラー（`span.temml-error`）を出す。
  `\href` などは Temml の `trust` が無いのでリンクにならない
- Chromium の MathML は列の揃え（`columnalign`）などの属性を見ないので、Temml の CSS（`vendor/Temml-Local.css` から
  `@font-face` とコメントを除いたもの）を、数式があるときだけ本文の先頭に `<style id="binder-tex-style">` で 1 つ付ける。
  プレビューにも公開した HTML にも効く。フォント（Temml.woff2）は同梱しないので `\mathscr` とプライムは OS のフォントになる
- ノートは Go のテンプレートとして展開してから marked に通すので、TeX に `{{` を書くとテンプレートのエラーになる。`{ {` と空ける
- vitest は CSS を空として読むので、`vitest.config.js` の `test.css.include` で Temml の CSS だけ中身を読ませている
- Temml は marked・mermaid と違い、外部（CDN）から読み込めない。2026-12-17 に「今は付けない」と決めた。
  marked・mermaid の外部読み込みは、版で出力が黙って変わるのを、アプリを下げずにバインダーごとに前の版へ戻すため
  （mermaid 12 では 11.16.0 へ戻す手順を案内した）と、同梱前の新しい版を試すためにある。
  数式の出力は mermaid のレイアウトほど変わらず、固定したい場面が少ない。Temml を上げて出力が変わって困る場面が出たら足す
  （後から足しても今のバインダー・設定は壊れない）。足すときに要るもの:
  `binder.json` の URL の項目とバインダー設定のスクリプトのタブの欄、許可 CDN の確認と読めなかったときの警告（marked・mermaid と同じ）、
  版に合った CSS も取ってくること（同梱の CSS のままだと版とずれる）。Lite はバインダー設定が無いので同梱版だけになる

## コードの色分け（engines/CodeHighlight.js）

` ```go ` のように言語名の付いたコードブロックを、同梱の highlight.js（`vendor/highlight.min.mjs`。よく使う 36 言語入りの
ES モジュール版そのまま）で色分けする。Binder・Lite 共通。作りは数式（上）と同じ。

- `applyCore()` が数式と一緒に `use()` する。プラグインが同じブロックを `renderer.code` で扱えばそちらが勝つ
- highlight.js（137KB、gzip 46KB）は別のチャンク。本文に言語名の付いた囲み（mermaid・数式・`text` を除く）があるときだけ読み込みを待つ。
  読めなかったら、知らない言語なら、いつものコードブロックのまま出る
- 言語名の無いブロックは色分けしない。highlight.js の言語の推測は 8KB の Go で 290ms かかり、Python と外した（2026-12-19 に測った）
- 出力は marked と同じ `<pre><code class="language-xxx">` に `hljs` クラスと `data-highlighted="yes"` を足したもの。
  テンプレートで `hljs.highlightAll()` を動かしている人がいても二度塗りしない。中の文字（`textContent`）は変わらないのでコピーもそのまま
- 色は、色分けしたときだけ本文の先頭に `<style id="binder-code-style">` で 1 つ付ける。コードブロックの背景はバインダーごとの
  テンプレートで決まり、こちらは知らないので、中くらいの明るさの色を文字色（`currentColor`）と `color-mix` で 4:1 に混ぜる。
  明るい背景では暗く、暗い背景では明るく寄り、白・#f6f8fa・#1e1e1e・#0d1117・#2d2d2d でコントラスト比 3.7〜6.9 になる。
  セレクタは `:where()` で詳細度 0 なので、テンプレートの CSS（highlight.js のテーマを含む）が必ず勝つ。
  色だけ変えるなら `--binder-code-keyword` / `-string` / `-number` / `-comment` / `-title` / `-type` / `-attr` / `-meta` /
  `-addition` / `-deletion` を置く
- 色分けをやめる設定は無い（2026-12-19 時点）。要るとなったら `binder.json` の項目と設定画面の欄を足す

## GitHub Alerts と脚注（engines/Alerts.js / engines/Footnotes.js）

もとは同梱のプラグイン（`github-alerts.js` / `footnotes.js`）だけだったものを、2026-12-19 に本体にも入れた。Binder・Lite 共通
（Lite はプラグインの仕組みが無いので、Lite ではこれで初めて使える）。

- `applyCore()` が数式・色分けと一緒に `use()` する。出力の HTML（`div.binder-alert.alert-note`・`p.binder-alert-title`・
  `sup#fnref-id`・`hr` + `ol.footnotes`）はプラグインと同じにしてある。プラグイン用に書いたテンプレートの CSS が、
  プラグインを外してもそのまま効くようにするため。HTML の形を変えるときはプラグインと揃える
- バインダーにプラグインがあれば、プラグインが勝つ（本体と重ねた出力が、プラグインだけのときと一字一句同じになることをテストで見ている）。
  Alerts のプラグインは `blockquote` を丸ごと描き `false` を返さないので、本体は呼ばれない。
  脚注のプラグインの読み取りは後から `use()` されたぶん先に効き、本体は何も読み取らないので一覧も足さない
  （本体の状態は自分の読み取り・描画でだけ増やすこと。`postprocess` は両方とも必ず走る）
- 同梱のプラグインは消さずに「上書き用」として残した（見出しを訳す・形を変えるときにバインダーへ置く）。
  バインダーに入っているプラグインは、ユーザの git に入ったデータなので触らない
- Alerts の見出しは GitHub と同じく英語に固定。アプリの言語に合わせると、公開した文書の言葉が公開した人のアプリの言語で変わるため
- Alerts の初期の見た目（左の線と見出しの色）は、本体が囲みを描いた parse でだけ `<style id="binder-alert-style">` を付ける。
  プラグインが描いたときは付けない（今までの見た目のまま）。`:where()` で詳細度 0、色は `--binder-alert-note` などで変えられる。
  見出しの色はコードの色分けと同じく文字色と混ぜる。脚注には見た目を付けない
- 脚注のプラグインとの違い: 説明の Markdown を描く。説明の無い `[^id]` は書いたまま（GitHub と同じ）。
  同じ脚注を何度参照しても本文の `id` を重ねない。説明は 1 行だけ（プラグインと同じ。GitHub の複数行の説明は読まない）
- エディタの「囲み」メニューは、以前はプラグインが効いているときだけ出していたが、いつも出すようにした

## 元に戻す（undo-history.js / useUndoHistory.js）

Ctrl+Z（元に戻す）と Ctrl+Y / Ctrl+Shift+Z（やり直す）は、ブラウザの textarea の記録を使わず、本文ごとにアプリ側で記録する。
ブラウザの記録は、本文をプログラムから差し替える（ノート・タブを切り替える）と捨てられるため。
Binder はノートごと（`undoKey` = `種類:ID`）、Lite はタブごと（`viewKey`）に持つ。

- 使う側は `useUndoHistory({ docKey, text, readOnly, onApply })` を呼ぶだけ。キーは `document` の捕捉の段階で取る
  （React のキー処理・`replaceTextareaValue` が止める input より先）。メニューからの元に戻す（`beforeinput` の `historyUndo` / `historyRedo`）も同じ記録で戻す
- 記録は `text` が変わるたびに、前の本文との差分（`{ start, removed, inserted }`）で残す（`useLayoutEffect`）。
  打鍵・貼り付け・挿入・キー操作・外部エディタからの反映のどれでも、使う側が `text` を変えれば残る。textarea だけを書き換えて `text` を変えないと、
  次に `text` が変わったときにまとめて 1 回分になる
- IME の変換中は残さず、`compositionend` で 1 回分として残す。変換中の Ctrl+Z は IME に任せる
- 続けて打った 1 文字ずつの入力・Backspace・Delete は 1 回分にまとめる。空白・改行の手前、1 秒（`MERGE_INTERVAL_MS`）手が止まったところ、
  離れた位置への入力で区切る。2 文字以上の挿入（ツールバー・貼り付け・Enter のリストの続き）はまとめない
- `docKey` が変わったら、その本文の記録に切り替える。記録したときの本文と今の本文が違えば（外で変わっていた）記録を捨てる。
  古い差分を当てると本文が壊れるため。`docKey` が null の間（Binder の読み込み中）は何も残さない
- 戻したら textarea の本文と選択範囲を差し替え、`onApply(text)` を呼ぶ。使う側は打鍵と同じに反映する（Binder は `handleChangeText`、Lite は `handleChange`）
- 上限: 1 つの本文につき 500 回分・差分の合計 50 万文字（超えたら古い回から捨てる。いちばん新しい回は残す）。
  記録を持つ本文は最近の 20 個まで（LRU）。記録はウィンドウで 1 つ（`editorUndoStore`）で、メモリの中だけ（アプリを閉じれば消える）

## オートコンプリート

エディタの入力補助機能。Goテンプレート編集とMermaidダイアグラム編集で異なる候補を提供する。

**設定（5つの個別トグル）**:
- `AutoCompleteConfig` (`settings/settings.go`) — `template`, `idAssist`, `autoClose`, `funcHint`, `mermaid` の5フラグ
- 旧形式（`autoComplete: true/false`）との後方互換: Go側は `Editor.UnmarshalJSON` でbool→オブジェクトに変換、フロントエンド側は `typeof e.autoComplete === 'object'` で判定
- 設定UI: `dialogs/EditorSetting.jsx` の5つの小型Switch

**共有フック・データファイル** (`_cmd/shared/frontend/editor/`):
- `useAutocomplete.js` — 汎用オートコンプリートフック。2種類のトリガーをサポート:
  - **文字列トリガー**: `{ trigger: '{{', candidates }` — 特定文字列の入力で発火（Goテンプレート用）
  - **行頭トリガー**: `{ trigger: '', lineStart: true, candidates }` — 行頭からの入力全体でフィルタ（Mermaid用）
  - 開いた候補は、入力以外でカーソルが動いたら（クリック・矢印キー・範囲選択）閉じる。使う側はカーソル移動（`onClick` / `onKeyUp`）で `handleCursorMove()` を呼ぶ。
    入力で開いた直後の keyup では位置が同じなので閉じない
- `mermaid-candidates.js` — Mermaidオートコンプリートのデータ定義。`buildMermaidCandidates(types, t)`, `buildMermaidSyntaxMap(t)`, `buildMermaidDirections(t)` をエクスポート
- 候補関数が `{ items, filterKey }` を返すと、`filterKey` でサブトークン置換を行う（例: `flowchart L` → `LR` のみ置換）

**Goテンプレート補完** (`Component.jsx`):
- `{{` トリガー: キーワード・制御構文・アクション・比較・カスタム関数の候補
- `.` トリガー: ドット記法のプロパティ候補
- `"` トリガー: ID補助。開き引用符の中だけで出す（`isInsideQuote`。`"aaaa"` の閉じ引用符の直後では出さない）。`goTemplateCandidates` の `args[argIndex].idType` で厳密に位置判定し、該当引数のみでID一覧を表示。`needsEnd` 付きブロックキーワード（`range` 等）の内側関数も検出
- `autoClose`: `if`/`range`/`with`/`block` 選択時に `{{end}}` を自動挿入
- `funcHint`: カーソル位置の関数に応じて引数ヒントを表示

**Mermaid補完** (`Component.jsx` の `getMermaidCandidates`):
- 1行目: ダイアグラムタイプ候補。`Mermaid.getDiagramTypes(mermaidKnownKeywords)` が、`mermaidKnownKeywords` と `getRegisteredDiagramsMetadata()` の id を
  `detectType()` に通して選ぶ（`selectDiagramTypes`）。登録の id は、知っているキーワードで出している図と図ではない名前（`error`・`info` など）を外し、
  Binder が知らない図だけ足す。13 では `-beta` を外した名前で出す。候補のラベルは `mermaid-candidates.js` の対応表に足す
- 1行目の2語目以降: `flowchart`/`graph` 等の方向指定キーワード候補（TD, LR 等）
- 2行目以降: ダイアグラムタイプ別の構文キーワード候補（`participant`, `subgraph`, `section` 等）
- i18nキー: `autocomplete.mermaid.*`（ダイアグラムタイプ）, `autocomplete.mermaid.dir.*`（方向）, `autocomplete.mermaid.syn.*`（構文）
