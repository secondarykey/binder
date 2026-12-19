# mermaid 13 移行計画

同梱 mermaid を 12 系から 13 系へ更新するための調査結果と計画をまとめる。

このファイルの位置づけ: **進めている計画**。段階 0（12.4.1）と、URL で 13 を使う人向けの対応の一部は 0.22.0 で出した。
13 の見た目のまま描く・HTML ラベル・公開した `.svg` の直しは 0.22.0 の次の版で出す（2026-12-20 に features へ入った）。
いまの残りは下の「段階」の表。実装が進んだら各段階に実装済み印を付け、完了後は履歴として残す（`_docs/mermaid12-migration.md` と同じ扱い）。

作成時点の状態（2026-12-19）: 同梱 mermaid **12.1.0**、アプリバージョン **0.21.0**。
同日、0.21.1 のあとに同梱版を **12.4.1** に上げた（下の「段階 0: 12.4.1 への更新」）。
mermaid 13.0.0 は 2026-12-16 にリリースされた。12 系の最新は 12.4.1（2026-12-01）。

## 結論

- 13 は作り直し（リリースノートの言葉で「ground-up rewrite」）で、描画の中身がほぼ全部入れ替わった。
  12 のときのように **`initialize` の値で前の見た目に戻すことはできない**。配色・フォント・折り返しは
  ほぼ戻せるが、**配置（レイアウトエンジン）と線の引き方は戻せない**。
- 同梱の `mermaid.min.js` だけでは、12 で使えた **HTML ラベル・数式・アイコン・手描き風・ELK・
  click コールバック** が使えなくなる。全部入りの `@mermaid-js/mermaid-max` には 1 ファイルの版が無く、
  今の「esbuild で IIFE にまとめ直して同梱する」やり方がそのままでは使えない。
- よって **同梱版は当面 12 系のまま**にする。13 は 13.0.x のパッチが出てから、下の「段階」で進める。
- 見た目が変わることは避けられないので、移行するならリリースノートで「図の見た目が変わる」と明記する。
  変えたくない人のために、12 の CDN URL を指定する逃げ道を案内する（12 のときと同じ形）。

### 方針（2026-12-20 に決めた）

- **前の版の URL を指定すれば、従来どおりに動く**こと。同梱を 13 にしても、12 の URL を指定すれば今の見た目で描く
  （12 用の `DefaultOpts` は残す）。
- **13 への載せ替えは必須ではない**（行うつもりはあるが、するかはまだ決めていない）。
- そのため、まず **13 を使いたい人が URL の指定で使えること**を優先する。同梱の形（案 A〜C）を決めるより、
  URL で 13 を使うときの穴（HTML ラベル・エラーの出し方・補完候補・警告。どれも済み）を先に埋める。
- **13 は 13 の見た目のまま描く**。12 に寄せない。13 にした人（URL の指定や、将来 Binder が 13 にしたとき）が
  13 の見た目にするために設定を変える必要が出るのはおかしく、新しく使う人が頼んでもいないのに 12 の見た目になる。
  12 の見た目が欲しい人は 12 の URL を指定するか、図の中で設定する。
- **同じ URL なら、Binder の版が違っても同じ見た目にする**。バインダーは共有されるので、13 に渡す設定を版ごとに変えると、
  それだけで人によって図がずれる（0.22.0 だけ 12 に寄せていたのがこれに当たる）。13 に渡す設定は一度出したら動かさない。
  見た目に関わる変更は、なるべく一つの版にまとめて出す。
- 同梱を差し替える版では、URL を指定していないバインダーの見た目が、その版の前と後で必ず分かれる。前の版のリリースノートで、
  共有しているバインダーには 12 の URL を指定しておくよう案内する。URL の指定は CDN から読むのでオフラインでは描けない。
  12 と 13 の両方を同梱してバインダー設定で選ばせる案（オフラインでも描け、約 5.6MB 増える）も、案 A〜C と一緒に比べる。

## 13.0.0 の破壊的変更（Binder に関係するもの）

資料: https://github.com/mermaid-js/mermaid/releases 、移行ガイド
（リポジトリの `packages/docs/config/migration.md` と、さらに詳しい `v13/docs/MIGRATION.md`）。
13.0.0 の変更履歴は GitHub のリリース本文の上限を超えたため `packages/mermaid/CHANGELOG.md` にだけある。

### 見た目

1. **テーマの名前が変わった**。13 の `default` / `dark` は新しいテーマで、12 までの `default` / `dark` は
   **`classic` / `classic-dark`** という名前になった。`theme: 'auto'`（`prefers-color-scheme` に従う）が増えた。
2. **`look` が廃止**。指定は無視され `LOOK_REMOVED` の警告が出る。neo / classic の形はテーマが決める。
   `look: handDrawn` は手描き風プラグインが要る。
3. **dagre が無くなり、新しいレイアウトエンジン `layered` になった**。`layout: 'dagre'` は黙って `layered` になる。
   既定のレイアウトも 12 の ELK ではなく `layered`（12.4.0 で beta として入ったエンジン）。
4. **`flowchart.curve` の既定が `basis` から `rounded`**（直線と角丸）になった。
5. **フォントの既定が `Arimo, Arial, "Liberation Sans", Helvetica, sans-serif`** になった
   （12 は `"trebuchet ms", verdana, arial, sans-serif`）。文字幅は canvas で測る。
6. **ラベルが SVG の `<text>` になった**（12 の flowchart は既定で HTML ラベル＝`<foreignObject>`）。
   `<b>` `<i>` `<u>` `<s>` `<sub>` `<sup>` `<br>` とリンクは SVG で描く。**それ以外のタグ（`<span>` `<div>` `<table>` など）は
   タグごと文字で出る**（`HTML_NOT_RENDERED`）。
7. **Markdown はバッククォートで囲んだラベル（`` "`…`" ``）だけ読む**。それ以外は文字のまま（`MARKDOWN_NOT_READ`）。
   state / requirement / mindmap / ER / kanban / architecture は例外で今までどおり読む。class は読まなくなった。

### 機能（同梱の `mermaid.min.js` から外れたもの）

`mermaid.min.js`（1 ファイルの版）には図の種類は全部入っているが、次はプラグインに分かれて入っていない。
使っている図は描けるが、その部分は警告付きで飛ばされる。

| 12 の機能 | 13 で要るもの | 入っていないときの警告 |
|---|---|---|
| HTML ラベル（`htmlLabels`） | `@mermaid-js/plugin-html-labels` | `HTML_NOT_RENDERED` |
| 数式 `$$…$$`（12 は KaTeX、13 は MathJax） | `@mermaid-js/plugin-math` | `MATH_NOT_RENDERED` |
| `fa:fa-…` のアイコン | `@mermaid-js/plugin-icons` ＋ アイコンパックの登録（`registerIconPacks`） | `ICON_NOT_RENDERED` |
| 手描き風（`look: handDrawn`） | `@mermaid-js/plugin-hand-drawn` | `LOOK_REMOVED` |
| ELK（`layout: elk`） | `@mermaid-js/layout-elk` | `ELK_NOT_INSTALLED`（`layered` で描く） |
| `click A callback` | `@mermaid-js/plugin-interactions` ＋ `securityLevel: 'loose'` | `CALLBACK_IGNORED` |

`@mermaid-js/mermaid-max` はこれを全部登録済みにした版。ただし **配布物は ESM（`mermaid-max.esm.min.mjs`）と
遅延読み込みの `chunks/`（約 190 ファイル、.mjs だけで約 6MB。数式 1.8MB・ELK 1.5MB を含む）だけ**で、
`mermaid.min.js` のような 1 ファイルの版は無い。HTML ラベルは入っているが既定でオフ
（`initialize({ htmlLabels: true })` が要る。図の中からはオンにできない）。

### 図の中の設定

- frontmatter と `%%{init}%%` で設定できるキーが限られた。知らないキーは `CONFIG_UNKNOWN_KEY`、
  消えたキーは `CONFIG_REMOVED_KEY`、`initialize` でしか設定できないキー（`securityLevel` など）は
  `CONFIG_SECURE_KEY` の警告付きで捨てられる。
- **`themeCSS` は廃止**（`dompurifyConfig` も）。SVG の中の id・`<marker>`・`.label-container`・`<style>` を
  狙った CSS は、残ったクラス名と `--mermaid-*` の CSS 変数に移す必要がある。

### API

Binder が使っている `initialize` / `detectType` / `getRegisteredDiagramsMetadata` / `parse` / `render` は
すべて残っている（`_cmd/shared/frontend/editor/engines/Mermaid.jsx`）。

- `mermaid.mermaidAPI` は削除（Binder は未使用）。`getConfig` / `setConfig` / `reset` は代わりが無い（未使用）。
- **エラーは `MermaidError`** になった。`code`（`SYNTAX` / `UNSUPPORTED_DIAGRAM` / `LIMIT` など）・`line`・`column` を持つ。
  **`message` は複数行のコード枠**（`Error at line 2, column 9: …` ＋ 該当行 ＋ `^^^`）。一行の要約は `shortMessage`。
  12 の `UnknownDiagramError` も `MermaidError { code: 'UNSUPPORTED_DIAGRAM' }` になった。
- `render()` の結果に `warnings`（上の警告コード）と `bindFunctions` が増えた。
  **HTML ラベル・click コールバックを使うときは、SVG を DOM に入れたあとで `bindFunctions(el)` を呼ばないと出ない**（下の描画確認を参照）。
- `render()` はエラー画像をページに描かなくなった（例外を投げるだけ）。
- 動作環境は **ES2022 以上**（12 は ES2024）。12 で心配していた古い WebKit の問題は軽くなる。

## 描画確認の結果（2026-12-19、Windows の Edge ヘッドレス）

12.1.0（当時の同梱版）と 13.0.0 で同じ図（30 個）を描き、viewBox・ノードの塗り・フォント・警告・エラーと
スクリーンショットを比べた。13 は次の 4 通りで描いた。

- **13 / 今の設定**: 今の `DefaultOpts` のまま、`mermaid.min.js`
- **13 / 互換案**: `mermaid.min.js` に下の「互換案の設定」
- **max / 互換案**: `mermaid-max` に互換案の設定
- **max / 互換案 ＋ HTML ラベル**: 上に `htmlLabels: true` を足したもの

互換案の設定:

```js
{
  startOnLoad: false,
  theme: 'classic',
  layout: 'dagre',
  fontFamily: '"trebuchet ms", verdana, arial, sans-serif',
  themeVariables: { fontFamily: '"trebuchet ms", verdana, arial, sans-serif' },
  flowchart: { minNodeWidth: 0, wrappingWidth: 200, curve: 'basis' },
  state: { minNodeWidth: 0, wrappingWidth: 200 },
  swimlane: { layout: 'swimlane' },
}
```

### 見た目

| 図 | 13 / 今の設定 | 13 / 互換案 |
|---|---|---|
| flowchart（基本・subgraph・長いラベル） | 新しいテーマ（青紫の太線・影）。配置も変わる | 配色・フォント・折り返しは 12 とほぼ同じ。**配置と線の引き回しは違う**（分岐の左右、ラベルの位置、ラベルに枠が付く） |
| sequence / class / state / ER | 新しいテーマ（class・ER はピンクと水色） | 配色は 12 と同じ。大きさが少し違う（ER は 146x374 → 181x441） |
| gantt / pie / gitGraph / timeline | ほぼ同じ | ほぼ同じ |
| mindmap | 新しいテーマ（白地に色枠） | 12 と同じ配色。配置が詰まる |
| swimlane（`swimlane-beta`） | 描ける | 描ける |
| `%%{init}%%` の `theme: forest` | 配色は 12 と同じ | 同じ |
| スタイルテンプレートの `theme: dark` | **13 の新しい dark**（紺色）になる | 同じ（図側の指定が `initialize` より優先されるため、互換案では戻らない） |
| スタイルテンプレートの `theme: classic-dark` | — | 12 の dark と同じ配色 |
| スタイルテンプレートの `themeVariables` | 効く | 効く |
| スタイルテンプレートの `themeCSS` | **効かない**（`CONFIG_REMOVED_KEY`） | 同じ |
| `theme: redux-color` など 12 の新テーマ | 効く（`look: neo` は無視） | 同じ |

viewBox は互換案でもどの図も一致しなかった（例: flowchart 基本 199x587 → 239x533、ER 146x374 → 181x441）。

### 機能

| 図 | 12.1.0 | 13 `mermaid.min.js` | 13 `mermaid-max` |
|---|---|---|---|
| `<br>` `<b>` `<i>` | 描ける | 描ける | 描ける |
| `<span style=…>` `<div>` | 描ける | **タグごと文字で出る** | `htmlLabels: true` ＋ `bindFunctions` で描ける（12 と同じ見た目） |
| バッククォート無しの `**太字**`（flowchart） | 文字のまま | 文字のまま | 文字のまま |
| state の `**太字**` | 太字 | 太字 | 太字 |
| 数式 `$$\frac{1}{2}$$` | 描ける | **文字で出る** | 描ける |
| `fa:fa-car` | 描ける（ページに Font Awesome の CSS があれば） | 文字で出る | アイコンパックを登録しないと文字で出る |
| `look: handDrawn` | 手描き風 | 普通の線 | 手描き風 |
| `layout: elk` | ELK | `layered` で描く | ELK |
| `click A "URL"` | リンク | リンク | リンク |
| `click A callback` | 既定の `securityLevel`（strict）なので動かない | 無視 | `securityLevel: 'loose'` でだけ動く |

**`mermaid-max` で `htmlLabels: true` にすると、`render()` が返す SVG の文字列にはラベルが入っていない**。
SVG を DOM に入れて `bindFunctions(el)` を呼んだときに初めて `<foreignObject>` が入る。
Binder は `elm.innerHTML = data.svg` で入れるだけなので（`useEditorPreview.js`・`inline-mermaid.js`・`HTMLFrame.jsx`）、
そのままでは **ラベルの無い図** になる。公開やダウンロードで SVG の文字列を保存している箇所も同じ。
→ 2026-12-20 に `MermaidScript.parse` の中（`completeSvg`）で `bindFunctions` を呼ぶようにして解決した（下の 4.）。

### 図の種類

12.1.0・12.4.1・13.0.0 の `mermaid.min.js` で、キーワードを `detectType` に通し、いくつかは実際に描いた。

**`-beta` が外れた**（13）。次の図は `-beta` 無しのキーワードで書けるようになった。`-beta` 付きも別名として
そのまま使え、描画結果は同じ。13 の資料からは「beta（構文が後方互換無しに変わりうる）」の注意書きが消えた
（12.4.1 の資料にはまだある）。

| 図 | 12 で書けたキーワード | 13 で増えたキーワード |
|---|---|---|
| tree view | `treeView-beta` | `treeView` |
| venn | `venn-beta` | `venn` |
| radar | `radar-beta` | `radar` |
| wardley | `wardley-beta` | `wardley` |
| cynefin | `cynefin-beta` | `cynefin` |
| use case | `usecase-beta` | `usecase` |
| swimlane | `swimlane-beta` | `swimlane` |
| railroad | `railroad-beta`・`railroad-ebnf-beta`・`railroad-abnf-beta`・`railroad-peg-beta` | `-beta` 無しの 4 つ |
| agentflow | `agentflow-beta` | （`agentflow` は 12.4.0 から） |

architecture・ishikawa・treemap・xychart・sankey・block・packet は、12.1.0 ですでに `-beta` 無しで通っていた。

**13 で増えた図**（12.4.1 では描けない）:
- **JSON / YAML**（`json` / `yaml`、別名 `json-beta` / `yaml-beta`）: JSON や YAML の中身を木の形で描く。
  これは 13 の資料でもまだ beta と書かれている。
- **ZenUML**（`zenuml`）: 12 までは外部プラグイン（`@mermaid-js/mermaid-zenuml`）だったものが組み込みになった。
- **`c4-beta`**: 12 の C4（`C4Context` など）とは別の、新しい C4 の書き方。

**12.2〜12.4.1 では図の種類は増えていない**。キーワードの変化は 12.4.0 の `agentflow` だけ。
ほかは swimlane の改善、BPMN の形（flowchart のノードの形）、`layered` レイアウト（12.4.0 で beta として追加。
13 の既定のエンジンの元）など。

**Binder の補完候補で漏れていたもの**（12.1.0 の同梱版の時点。この調査のあとで直した）:
- 候補の一覧（`mermaid-candidates.js`）の `'venn'` は 12.1.0 では `detectType` を通らない。
  `getDiagramTypes()` が通らない候補を外すので、venn が補完に出ていなかった → `'venn-beta'` に直した。
- swimlane（`swimlane-beta`）と railroad（`railroad-*-beta`）は一覧に無かった。`getRegisteredDiagramsMetadata()` の id
  （`swimlane`・`railroad`）は `-beta` が無いので 12 では通らず、補完に出ていなかった → `-beta` 付きを一覧に足した。
- 13 では `-beta` 付きも通るので、今の一覧はそのまま使える。ただし `getRegisteredDiagramsMetadata()` の id
  （`venn`・`swimlane`・`treeView` など）も通るようになり、同じ図が `-beta` 付きと無しの 2 つ出る。
  どちらを出すかは、読み込んだ版に合わせて決める必要がある（ラベルは両方に付けてある）。

### エラー

- 構文エラーの文言が変わる（12: `Parse error on line 2: … Expecting 'AMP', …` → 13: `Error at line 2, column 9: Expected a node id, got \`-->\`; …`）。
  13 の方が分かりやすい。`message` は 4 行のコード枠なので、一行で出すところは `shortMessage` を使う。

### 速さと大きさ

| | 12.1.0 | 13 `mermaid.min.js` | 13 `mermaid-max` |
|---|---|---|---|
| 本体 | 5.3MB（ELK を含む） | **2.6MB** | 入口 39KB ＋ 遅延読み込みの chunks |
| 27 個の図を描いた合計時間 | 926ms | **約 110ms** | 約 270〜450ms（初回にプラグインを読むため） |
| 27 個の SVG の合計 | 455KB | **約 80KB** | 約 100〜140KB |

## 移行するときに Binder でやること

### 1. 同梱の形を決める

| 案 | 内容 | 長所 | 短所 |
|---|---|---|---|
| A | `mermaid.min.js`（1 ファイル）をそのまま同梱 | 今の作りのまま。小さい | HTML ラベル・数式・アイコン・手描き風・ELK が使えなくなる |
| B | `mermaid-max` の ESM と `chunks/` を同梱 | 12 の機能がほぼ全部残る | 約 190 ファイルを vendor に置く形に変える。Vite で `chunks/` をどう配るか（`public/` か、npm の依存にして Vite に分けさせるか）を決める |
| C | `mermaid-base` ＋ 使う図とプラグインだけを esbuild でまとめる | 必要な分だけ。1 ファイルにもできる | 組み合わせを自分で管理する。プラグインの中の遅延読み込みが 1 ファイルにまとまるかは未確認 |

数式は Binder 本体でも Temml で描いている（```` ```tex ````）。mermaid の中の数式（MathJax、1.8MB）まで要るかは別に決める。

### 2. `DefaultOpts` を 13 向けに書き換える（済み、2026-12-19）

`Mermaid.jsx` の `defaultOptsFor(mermaid)` が、読み込んだ版を見て `initialize` に渡す設定を選ぶ。
13 は `mermaid.version` を持たないので、13 で削除された `mermaidAPI` が無いことで 13 以降と見分ける（`isMermaid13`）。
ベンダー版・CDN（ESM / UMD）のどちらで読んでも同じ。

- 12: 今までの `DefaultOpts`（変更なし）。
- 13: `DefaultOpts13` = `{ startOnLoad: false, htmlLabels: true }`。見た目の設定は渡さず、13 の見た目のまま描く（上の「方針」）。
  `htmlLabels` は 2026-12-20 に足した（下の「HTML ラベルを有効にしたときの描き比べ」）。
  12 用の設定を渡すと、`look` は廃止のため毎回 `LOOK_REMOVED` の警告になり、`theme: 'default'` は 13 の新しいテーマになる。
  `minNodeWidth`・`wrappingWidth` は 11 の見た目に戻すための値、`swimlane.layout` はトップレベルの `layout` を
  渡すときの回避なので、どちらも 13 には要らない。

0.22.0 では、13 にも上の互換案と同じ中身（`theme: 'classic'`・`flowchart.curve: 'basis'`・12 のフォント）を
渡して 12 の見た目に寄せていた。2026-12-20 に方針を決めて外した（0.22.0 の次の版から）。

0.22.0 の設定で確かめたこと（Edge ヘッドレスで、`Mermaid.jsx` をそのまま使って 30 個の図を描いた）:
- 同梱の 12.4.1 では、変更前と同じ図になる（ずれは描くたびに揺れるものだけ）。
- 13.0.0 の `mermaid.min.js` をベンダー版として読むと、上の「13 / 互換案」と同じ図になる。
  `initialize` からの `LOOK_REMOVED` の警告は出なくなった（図の中で `look` を書いた図だけに出る）。
- `mermaid-max` の ESM を CDN の URL として読むと（`loadAndValidate`）、13 と見分けて同じ設定で描く。
- 読めない URL を指定すると、今までどおり同梱の 12.4.1 で描く。

分かったこと:
- 13 でフォントを 12 のものにするには、トップレベルの `fontFamily` と `themeVariables.fontFamily` の
  **両方** が要る（片方だけでは Arimo のまま）。そのため 0.22.0 では、図の中で `theme: redux-color` などを指定しても
  フォントは 12 の既定になっていた（12 では redux-color 自身のフォント `"Recursive Variable"`）。寄せるのをやめたので、これは起きない。
  図の中で `fontFamily` を指定すれば、12・13 とも効く。
- 12 の見た目が欲しい人が図の中で書くなら、`theme: classic`（dark は `classic-dark`）と `flowchart: { curve: basis }`、
  フォントは `fontFamily` と `themeVariables.fontFamily` の両方。ただし `classic` は 12 が知らない名前なので、
  12 の URL に戻すと 12 の既定のテーマで描く。

### 3. スタイルテンプレートのテーマ名

ユーザのスタイルテンプレートの `"theme": "dark"` / `"default"` は、13 では新しいテーマになる。
スタイルテンプレートは Binder が図に付けているので（`withStyleTemplate`）、ここで `default` → `classic`、`dark` → `classic-dark` に
読み替えることはできる（ノート本文に書いた `%%{init}%%` や frontmatter は読み替えない）。
**読み替えない**（2026-12-20。13 は 13 の見た目のまま描く方針のため）。`dark` と書けば 13 の dark になる。
`themeCSS` を使っているテンプレートは効かなくなるので、リリースノートで知らせる。

### 4. SVG の入れ方と HTML ラベル（済み、2026-12-20）

13 の HTML ラベルは、SVG を DOM に入れて `bindFunctions` を呼ぶまで入らない。公開・ダウンロードで保存する SVG も、
`bindFunctions` のあとのものが要る。`MermaidScript.parse` の中で済ませた（下の「実装」）。同梱を 13 にしても（案 B・C）このまま使える。

#### HTML ラベルを有効にしたときの描き比べ（2026-12-20）

13 の見た目のまま描く方針（`{ startOnLoad: false }`）で、`mermaid-max` 13.0.0 に `htmlLabels: true` を足した場合と
足さない場合を、39 個の図で描き比べた（Windows の Edge ヘッドレス。`bindFunctions` を呼んでから測った）。

- **HTML ラベルは flowchart だけでなく、ほぼすべての図に効く**。sequence・class・state・ER・pie・mindmap・
  timeline・kanban・swimlane も、文字が `<text>` から `<foreignObject>` になる。変わらないのは gitGraph・
  fa アイコン（未登録で文字のまま）・数式（もとから別の描き方）だけ。gantt は一部だけ。
- **配色・フォント（Arimo）・文字の大きさ・配置・線の引き回しは同じ**。ノードの幅もほぼ同じ（数 px）。
- **高さが少し伸びる**。行の高さが違うため、箱が少し高くなり、図全体で 5〜45px（1〜11%）高くなる
  （例: flowchart 基本 261x620 → 261x648、class 注記つき 158x400 → 158x445、sequence 450x345 → 450x370）。
  幅は flowchart HTML タグ（タグが文字で出なくなって 790 → 774）のほかは同じ。
- `<span style=…>` `<div>` はタグとして描かれる（無いとタグごと文字で出る）。
- `render()` が返す SVG の文字列は約 1.5 倍になる（例: 5.1KB → 8.0KB）。
- **プラグインの入っていない 13（`mermaid.min.js`・`mermaid.esm.min.mjs`）に `htmlLabels: true` を渡すと、
  すべての図に `CONFIG_REMOVED_KEY` の警告が付く**（描画は変わらない）。`mermaid-max` と素の 13 は書き出している関数の名前が
  同じなので、見分けるなら別の方法が要る（例: 一度描いて警告を見る）。実装では見分けずにいつも渡すことにした（下の「実装」）。
  この警告は `source: 'initialize'` 付きなので、mermaid の警告を出すときはそれで外せる（下の 6.）。
- `mermaid-max` で `htmlLabels` を渡さないときは、`<span>` などはタグごと文字で出るが `HTML_NOT_RENDERED` の警告は付かない。
- **利用者は図の中から HTML ラベルを有効にできない**。`%%{init}%%` と frontmatter で `htmlLabels: true`・`html: { labels: true }`・
  `flowchart: { htmlLabels: true }` を試したが、どれも `CONFIG_SECURE_KEY`（`html` は組み込む側しか設定できない）で捨てられ、
  タグは文字のままだった。スタイルテンプレートも図の前に付ける文字なので同じ。有効にできるのは Binder の `initialize` だけ。
  逆に言えば、Binder が `bindFunctions` を呼んでいなくても、利用者の指定でラベルの無い図になることは無い。

見た目の差は小さいが、版によって図の高さが変わるので、HTML ラベルを有効にするなら `DefaultOpts13` を外した版
（6419400e の版）と一緒に出す。

#### 実装（2026-12-20。13 ではいつも有効）

- `DefaultOpts13` に `htmlLabels: true` を入れた。`mermaid-max` かどうかは見分けない（素の 13 では描画は変わらず、
  警告が付くだけ）。この警告は `source: 'initialize'` が付くので、mermaid の警告を出すようにしたとき（下の 6.）は、それで外した。
- `bindFunctions` は、SVG を入れる 9 か所ではなく、すべてが通る `MermaidScript.parse` で呼ぶ（`completeSvg`）。
  画面の外の要素に入れて `bindFunctions` を呼び、`XMLSerializer` で文字列に戻したものを返し、キャッシュする。
  これでプレビュー・インラインの図・HTML のプレビュー・履歴・公開・ダウンロード・Lite がそのまま文字列を使える。
  12 では `bindFunctions` を呼ばない。下の 12 の不具合を直したので、12・13 とも、どの図も XML として書き出し直す。
- 確かめたこと（`Mermaid.jsx` を写して Edge ヘッドレスで 36 個の図）:
  - `mermaid-max`: 146 個の `foreignObject` すべてにラベルが入り、大きさは直接 `bindFunctions` を呼んだときと同じ。
    すべて XML として読める。`.svg` を `<img>` で開いても `<span>` の色付きのラベルまで出る。
  - 素の 13: 大きさ・ラベルとも `htmlLabels` を渡さないときと同じ。
  - 12.4.1（同梱）: `bindFunctions` は呼ばない。XML として書き出し直すのは 12 も同じ（下の「12 の公開した `.svg`」）。

#### 12 の公開した `.svg` が壊れていた不具合（2026-12-20 に直した）

mermaid の `render()` が返す SVG は HTML の書き方の文字列で、XML として正しくないことがある。Binder は公開でこの文字列を
そのまま `images/<alias>.svg` に書き、公開したノートは `<img src="../images/<alias>.svg">` で読む。`<img>` の SVG は XML として
読まれるので、**読めない図は公開したサイトで画像ごと出なかった**（`.svg` を直接開くと XML のエラー）。
アプリのプレビューは文字列を HTML として入れるので描けてしまい、気づけない。12.1.0・12.4.1 とも同じ（11 以前は確かめていない）。

| ラベルの書き方 | 原因 |
|---|---|
| `<br>`・`<br/>`（flowchart のノード・線のラベル・subgraph、state） | mermaid が `<br>` にして出す（閉じていない） |
| `&nbsp;` | XML に無い文字参照 |
| `click B "https://…"` のリンク | `xlink:href` の `xlink` が宣言されていない |
| ラベルの `<img>` | 閉じていない |

`<b>` `<i>`・`&`・バッククォートの Markdown・sequence の `<br>`（`<text>` で描く）・class・mindmap・ER は読めた。

直し方: `completeSvg` で、12 も 13 も画面の外の要素に HTML として入れて `XMLSerializer` で書き出し直す（すべてが通る
`MermaidScript.parse` の中なので、プレビュー・公開・zip・Lite に効く）。図の「ダウンロード」は画面の HTML（`innerHTML`）を
保存していたので、画面の SVG を `XMLSerializer` で書き出すようにした（13 の HTML ラベルの図も同じ理由で壊れていた）。

確かめたこと（Edge ヘッドレス）: 上の書き方 16 通りが 12.1.0・12.4.1 とも XML として読め、`<img>` で表示された。
同梱の 12.4.1 で 36 個の図を描き、大きさ・配色・フォント・ラベルは直す前と同じ（違いは描くたびに変わる id と手描き風の揺れだけ）。
`mermaid-max`・素の 13 も直す前と同じ。ラベルの外部の画像（`<img src="https://…">`）は、`<img>` で開いた SVG からは
ブラウザが読まないので出ない（直しても変わらない）。

**すでに公開して壊れている図は、公開し直すまで直らない**。リリースノートで知らせる。

### 5. エラー表示（済み、2026-12-20）

複数行のまま出す（`shortMessage` は使わない）。行番号と `^` が出るのは 13 の良いところで、エラーは詳細のダイアログ
（ParseStatusBar の `ParseDialogs`）でしか文面を出していない（ステータスバーは「変換エラー」だけ）。
ダイアログは文面を `pre-wrap` で出していたが等幅ではなく、12 の `-----^` も 13 の `2 | …` と `  |   ^` も位置がずれていた。
`^` で位置を指す行があるエラー（`hasCodeFrame`）は等幅で出し、ダイアログを広げるようにした。Lite は `<pre>` で出していて等幅。

エラーの行の印は 0.22.0 から 13 でも付く。12 は frontmatter のある図で、行を frontmatter の後ろから数える（mermaid 12 の
数え方。13 は図の頭から数える）ので、印が frontmatter の行数だけ上にずれる。前からのことで、直していない。

### 6. その他（済み、2026-12-20）

**スタイルテンプレートの付け方**（`getStylePrefix` の `%%%%`）:
`getStylePrefix()` は `%%%%{init:…}%%%%\n` を図の前に付けていた（Go の `fmt.Sprintf` の書き方を写したもので、`%` が 4 つになっていた。
Go 側の `html_func.go` は正しく `%%` を出していた）。描き比べると、次の不具合があった。
- **frontmatter のある図にスタイルテンプレートを付けると、12 では構文エラーで描けなかった**（12 は frontmatter が先頭に無いと読めない）。
  フロント・Go とも。
- 13 では `%` 4 つだと frontmatter の設定がテンプレートに勝ち、Go 側（`%` 2 つ）とフロントで図が変わっていた。
- 改行を付けるので、13 のエラーの行が 1 行（複数行のテンプレートならその行数）ずれていた。13 で複数行のテンプレートと
  frontmatter を合わせると構文エラーになった。

→ `withStyleTemplate`（`Mermaid.jsx`）と `mermaidWithStyle`（`html_func.go`）で、frontmatter の後ろに、改行を入れずに
1 行で付けるようにした（テンプレートの改行は空白にする。JSON の改行は文字列の外にしか無い）。12.4.1・13・`mermaid-max` で、
frontmatter のある図が描け、エラーの行がずれないことを確かめた。強さは 12・13 とも
「frontmatter の config ＜ テンプレート ＜ 図に書いた `%%{init}%%`」（frontmatter の `themeVariables` などテンプレートに無いキーは残る）。

**補完候補**（`selectDiagramTypes`）:
`getRegisteredDiagramsMetadata()` の id をそのまま足していたので、12.4.1 でも `error`・`---`・`info`・`flowchart-v2`（図の書き出しではない名前）と、
`architecture` と `architecture-beta`・`requirement` と `requirementDiagram` などの重複が候補に出ていた（54 個）。
- Binder が知っているキーワードで出している図は、登録の id から足さない。図ではない名前は出さない。
- 13 では `xxx-beta` を、`xxx` が同じ図になれば `xxx` で出す（12 は資料が -beta 付きなのでそのまま）。
- 13 で増えた `json`・`yaml`・`c4-beta` を候補に足した（12 では `detectType` を通らず出ない）。`flowchart-elk` にもラベルを付けた。
- 構文の候補は `xychart`（-beta 無し）と `flowchart-elk` でも出る。
12.4.1 は 41 個、13.0.0・`mermaid-max` は 45 個になり、どれもラベルが付き、1 行目に書くと図の種類として通ることを確かめた。

**mermaid の警告**（`mermaidWarnings`）:
13 の `render()` の `warnings` を、図のプレビューの警告（ParseStatusBar の Warning）に `mermaid <code>: <message>` で出す
（ダイアグラムとダイアグラムのテンプレートのプレビュー。ノートの中の図は出さない）。
`source: 'initialize'` の警告は Binder が渡した設定から出たもの（プラグインの無い 13 での `htmlLabels`）なので出さない。
これで `mermaid-max` かどうかを見分けなくてよくなった。13 で `<span>` が文字で出たとき（`HTML_NOT_RENDERED`）や、
図の中で `securityLevel` を書いたとき（`CONFIG_SECURE_KEY`）、`themeCSS`（`CONFIG_REMOVED_KEY`）などが分かる。文面は mermaid の英語のまま。

**残り**: `THIRD_PARTY_LICENSES` の KaTeX・elkjs・DOMPurify などの項を、同梱する形（案 A〜C）に合わせて直す（差し替えるとき）。
`mermaid-max` は `THIRD_PARTY_NOTICES` を同梱している。

## 段階

| 段階 | 内容 | 状態 |
|---|---|---|
| 0 | 13.0.x のパッチが出るまで待つ。その間に同梱版を 12.4.1 に上げる（12.4.0 で入った `layout: layered` を試すと、13 の配置を前もって見られる） | **12.4.1 に更新済み**（0.22.0）。13.0.x は待っている（2026-12-20 の時点で npm は 13.0.0 だけ） |
| 2 | `DefaultOpts` を 12 / 13 の両方で動くように書き換え、スタイルテンプレートのテーマ名の扱いを決める | **済み**（13 には見た目の設定を渡さない。テーマ名は読み替えない。次の版） |
| URL | URL で 13 を使う人の穴を埋める: HTML ラベル（4.） | **済み**（次の版） |
| URL | 同: エラーの出し方（5.）・補完候補（6.）・スタイルテンプレートの付け方（6.）・mermaid の警告（6.） | **済み**（次の版） |
| 1 | 同梱の形（案 A〜C、12 と 13 の両方を同梱する案）を決める | 未着手（13.0.x を待つ） |
| 3 | 同梱版を差し替え、上の描画確認をやり直す。`task dev` で目視、macOS / Linux で確認。前の版で 12 の URL の指定を案内しておく | 未着手 |
| 4 | リリースノートを書く（差し替えの版） | 未着手。次の版の分は下の「次の版のリリースノートの下書き」 |

アプリの画面（`task dev`・リリース版）での確認は、0.22.0 の分（URL で 13 を指定したとき）も次の版の分もまだ。

## 段階 0: 12.4.1 への更新（2026-12-19、0.21.1 の次の版）

13 を待つ間に、同梱版を 12 系の最後の版（12.4.1）にした。手順は `_docs/mermaid12-migration.md` の
「バンドル生成手順」と同じ（esbuild 0.28.2 で IIFE にまとめ直す）。

- `_cmd/shared/frontend/vendor/mermaid.min.js` を差し替え、`vendor/index.js` の `MERMAID_VENDOR_VERSION` と
  バインダー設定の入力例（`Binder.jsx` の placeholder）を 12.4.1 にした。
- 大きさは 5.25MB → 5.60MB。まとめ直した中のライブラリの顔ぶれ（法的な注記）は 12.1.0 と同じ。
- 同梱の elkjs が 0.9.3 → 0.12.2 になり、ライセンスが `EPL-2.0 OR GPL-3.0-or-later` の二択になった。
  `THIRD_PARTY_LICENSES` の elkjs の項を直した（Binder は EPL-2.0 で使う）。

描画確認（Windows の Edge ヘッドレス）:
- 上の 30 個の図を今の `DefaultOpts` で 12.1.0 と描き比べ、viewBox・配色・フォント・線の形がすべて一致した。
  ずれたのは、描くたびに揺れるもの（手描き風の線、gitGraph の乱数のコミット ID の幅）だけ
  （12.1.0 同士でも同じだけ揺れる）。ELK を指定した図も一致した。
- 補完候補のキーワード（`venn-beta`・`swimlane-beta`・`railroad-*-beta` を含む）はすべて `detectType` を通る。
  `agentflow` は `-beta` 無しでも通るようになった。
- 12.4.1 で直った「止まる」不具合の形（subgraph・state を同じ名前で自分の中に入れ子にする、
  class と namespace が同じ名前）は、12.4.1 では止まらずに描けた。12.1.0 で本当に止まるかは確かめていない。

まだのこと: `task dev` でのアプリ上の目視、macOS / Linux（12.1.0 のときからの残り）、リリースノート。

リリースノートの下書き:
- 同梱の mermaid を 12.1.0 から 12.4.1 に更新しました。既存の図の見た目は変わりません。
- 図の書き方によって描画が止まる不具合（入れ子の名前が同じ subgraph・state など）が直りました。
- `agentflow` を `-beta` 無しで書けるようになりました。`layout: layered`（beta）を指定できます。

## 13 を URL で指定する人へ（0.22.0 と次の版）

同梱は 12.4.1 のまま。バインダー設定の Mermaid URL に 13 を指定した人に伝えること。
次のことは、実際の CDN（jsDelivr）から `Mermaid.jsx` で読んで Edge ヘッドレスで確かめた。アプリの画面ではまだ見ていない。

- **URL**: `https://cdn.jsdelivr.net/npm/mermaid@13.0.0/dist/mermaid.esm.min.mjs`（`mermaid.min.js` でもよい）。
  数式・ELK・手描き風も使うなら `https://cdn.jsdelivr.net/npm/@mermaid-js/mermaid-max@13.0.0/dist/mermaid-max.esm.min.mjs`。
  0.21.1 までは `mermaid.min.js`（UMD）を指定すると、設定画面では成功と出るのに同梱の 12 で描いていた（0.22.0 で直した）。
- **見た目**: 0.22.0 では配色・フォント・線の形を 12 に寄せて描く。次の版からは 13 の見た目のまま描く（上の「方針」）。
  どちらでも配置は 13 のもの（`layered`）になり、図の大きさも変わる。
- **使えないもの**:
  - ラベルの `<b>` `<i>` `<u>` `<s>` `<sub>` `<sup>` `<br>` 以外の HTML タグ（`<span>` など）は、タグごと文字で出る。
    0.22.0 では `mermaid-max` でも同じ（Binder が HTML ラベルを有効にしていない）。次の版からは `mermaid-max` なら描ける。
  - Markdown はバッククォートで囲んだラベル（`` "`…`" ``）だけ。class 図では読まなくなった。
  - `fa:fa-…` のアイコンは文字で出る。
  - 数式・`layout: elk`・`look: handDrawn` は `mermaid.esm.min.mjs` では使えない（`mermaid-max` なら使える）。
- **図の中の設定**:
  - `theme: dark` は 13 の新しい dark になる。12 の dark は `classic-dark`。ただし `classic-dark` は 12 が知らないので、
    URL を外して 12 に戻すと明るいテーマで描く。
  - `themeCSS` は効かない。`securityLevel` など一部のキーは図の中から設定できない。
- **図の名前**: 13 では `treeView` `venn` などを `-beta` 無しで書ける。12 では描けないので、
  12 に戻す可能性があるなら `-beta` 付きで書く。
- **エラー**: 13 のエラーは行番号と `^^^` 付きの複数行になる。エラーの行の印は 0.22.0 から付く。次の版から、エラーのダイアログで等幅で出す。
- **警告**: 次の版から、13 の警告（描けなかった HTML・数式・アイコン、図の中で効かない設定など）を図のプレビューの Warning に出す。
- **戻し方**: Mermaid URL を空にすれば同梱の 12.4.1 に戻る。

### 分かった不具合（2026-12-19。どちらも 0.22.0 で直した）

- **UMD の URL が使われない**（13 に限らず 12 でも）。`MermaidScript.tryLoadUrl` は先に ESM として `import()` する。
  UMD のファイルも `import()` 自体は成功するが `default` が無いので `undefined` を返す。`loadAndValidate` は
  `undefined !== null` で成功と判定し、`!mermaid` で同梱版を読む。init() も同じで、黙って同梱版になる。
  → `default` が無ければ、`import()` で実行されたときに入った `globalThis.mermaid` を使い、それも無ければ
  `<script>` で読み直す（同じ URL の `import()` は 2 回目から実行されないため）。mermaid らしくないもの
  （`initialize` と `render` が無い）は失敗にする。12.4.1・13.0.0 の UMD・ESM、`mermaid-max` を jsDelivr から読んで確かめた。
- **13 のエラーで行が分からない**。`preview-run.js` の `extractMermaidErrorLine` は `on line N`（12 の文面）しか読まない。
  13 は `Error at line 2, column 9: …` で、`err.line` も持っている。
  → `err.line` があればそれを使い、無ければ `on line N` / `at line N` を読む。

## 次の版のリリースノートの下書き（0.22.0 の次）

- mermaid の URL に 13 を指定したとき、12 の見た目に寄せるのをやめ、13 の見た目のまま描くようにしました。
  12 の見た目にしたいときは 12 の URL を指定してください（0.22.0 だけ配色・フォント・線を 12 に寄せていました）。
- URL に `mermaid-max` を指定したとき、ラベルの `<span>` `<div>` などの HTML を描くようにしました（HTML ラベル）。
  図の高さが少し伸びます。
- ラベルに `<br>`・`&nbsp;`・`<img>` や click のリンクを書いた図が、公開したサイトで表示されない（.svg を開くとエラーになる）のを
  直しました。該当する図は公開し直してください。図のダウンロードで保存した .svg も同じ理由で開けないことがあったのを直しました。
- frontmatter（`---` で囲んだ設定）のある図にスタイルテンプレートを付けると、構文エラーで描けなかったのを直しました。
- 図のエラーの詳細を等幅の文字で出すようにしました（エラーの位置を指す `^` が揃います）。
- 図の種類の補完に、図ではない名前（`error`・`info` など）や、同じ図が 2 つ出ていたのを直しました。
  mermaid 13 では `-beta` の無い名前（`treeView`・`venn` など）と、13 で増えた `json`・`yaml`・`c4-beta` が出ます。
- mermaid 13 で、描けなかった部分や図の中で効かない設定の警告を、プレビューの Warning に出すようにしました（英語）。

## リリースノートの下書き（同梱を 13 にするとき）

- 同梱の mermaid を 12 から 13 に更新しました。**図の見た目（配置・線・テーマ・フォント）が変わります。**
  13 の見た目のまま描きます（12 に寄せません）。
- ラベルの中の `<span>` `<div>` などの HTML はそのまま文字で表示されます（`<br>` `<b>` `<i>` などは使えます）。（案 A の場合）
- 数式・Font Awesome のアイコン・手描き風・ELK レイアウトは使えなくなります。（案 A の場合）
- スタイルテンプレートの `themeCSS` は効かなくなります。
- 描画が速くなり、エラーの表示に行と列が出るようになります。
- 今までの見た目で描きたい場合は、バインダー設定の Mermaid URL に次を設定してください。
  ```
  https://cdn.jsdelivr.net/npm/mermaid@12.4.1/dist/mermaid.esm.min.mjs
  ```
  - 版まで指定してください。`@latest` や版の無い URL は 13 が読み込まれます（2026-12-16 から）。
  - この設定はバインダー（`binder.json`）に保存されるため、同じバインダーを使う全員に効きます。
  - CDN から読み込むため、オフラインでは使えません。読み込めない場合は同梱版で描かれます。
