# マークダウン・図のエンジン（engines/）

`engines/` の marked・mermaid のラッパーと、本体が足す marked の拡張。Binder と Binder Lite で共有する。
共有コンポーネント全体の構成・プレビュー（`HTMLFrame`）・オートコンプリートは `_cmd/shared/frontend/AGENTS.md`。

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
