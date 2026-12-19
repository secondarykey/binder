// 同梱している marked / mermaid（Binder と Binder Lite で共通）。
// 実体はこのディレクトリの 1 組だけ。差し替えるときはファイルと下のバージョンを一緒に更新する
// （手順は _docs/marked-migration.md と _docs/mermaid12-migration.md）。
//
// 数式（```tex）の Temml v0.14.1 もここに置くが、URL ではなく editor/engines/Tex.js が
// import する（数式のあるノートを描くときに読む）。temml.min.mjs は dist/temml.min.js の
// 末尾に `export default temml;` を足しただけのもの、Temml-Local.css は dist のまま。
// コードの色分けの highlight.js v11.13.0 も同じく editor/engines/CodeHighlight.js が import する。
// highlight.min.mjs は @highlightjs/cdn-assets の es/highlight.min.js（よく使う 36 言語入り）そのまま。
import markedVendorUrl from './marked.min.js?url'
import mermaidVendorUrl from './mermaid.min.js?url'

// 同梱した marked のバージョン
const MARKED_VENDOR_VERSION = '18.0.7'
// 同梱した mermaid のバージョン
const MERMAID_VENDOR_VERSION = '12.1.0'

export { markedVendorUrl, mermaidVendorUrl, MARKED_VENDOR_VERSION, MERMAID_VENDOR_VERSION }
