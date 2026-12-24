# ドキュメントの索引

リポジトリの詳しい資料の一覧と、それぞれに何が書いてあるか。
ルートの `AGENTS.md` の「詳細ドキュメントの場所」は参照先だけの短い表で、中身の範囲はここで引く。
資料を足したり、書いてある範囲が変わったりしたら、ここと `AGENTS.md` の表の両方を直す。

| トピック | 参照先 |
|---|---|
| DB・ドメインエンティティ・マイグレーション・DAO生成 | `db/AGENTS.md` |
| fsパッケージ（パス規約・コミット/署名・Status・マージ） | `fs/AGENTS.md` |
| apiパッケージ（メソッド規約・ファイル別責務） | `api/AGENTS.md` |
| バインダーレベルマイグレーションの追加方法・各バージョンの移行内容 | `setup/convert/AGENTS.md` |
| setup パッケージ（setup と setup/defaults の分け方） | `setup/AGENTS.md` |
| mcptool パッケージ（MCP のツールの層・開いている印） | `mcptool/AGENTS.md` |
| log パッケージ（書き方・ログの置き場所・片付け・crash ログ） | `log/AGENTS.md` |
| `_cmd` 配下の Go（別モジュール・`package main` のテスト・ファイルダイアログの `dialog.Path`・OS ごとのビルド依存） | `_cmd/AGENTS.md` |
| `_cmd/` の中身の一覧（各ディレクトリ・スクリプトが何か） | `_cmd/README.md` |
| Binderフロントエンド構成・テスト構成・主要な操作の導線 | `_cmd/binder/frontend/AGENTS.md` |
| Binder Lite（アーキテクチャ・機能・タブ構造） | `_cmd/lite/AGENTS.md` |
| 共有エディタコンポーネント（構成・プレビューの sandbox・コピーボタン・図の拡大と移動・表示倍率・元に戻す）・オートコンプリート | `_cmd/shared/frontend/AGENTS.md` |
| marked・mermaid のエンジン（同梱版の渡し方・読み込み・版ごとの設定・SVG の書き出し）・数式・コードの色分け・GitHub Alerts と脚注 | `_cmd/shared/frontend/editor/engines/AGENTS.md` |
| 主要な型の詳しい説明（`Binder` の Load で行うこと・`Repository`・`api.App` ほか） | `_docs/architecture.md` |
| ローカルデプロイ（`_cmd/build.go install`・`_cmd/local.env`・以前の `Taskfile.local.yml` からの移し方） | `_docs/local-deploy.md` |
| ユーザ向けエラー（MessageError / userError / parseError） | `_docs/skills/binder-user-error/SKILL.md` |
| テーマ・言語・i18n（CSS変数・翻訳キー・settings.T） | `_docs/skills/binder-i18n-theme/SKILL.md` |
| バージョン変更手順 | `_docs/skills/binder-version-up/SKILL.md` |
| プラグイン（marked拡張）・ルートファイル（README等） | `_docs/skills/binder-plugin-rootfile/SKILL.md` |
| marked バージョン移行計画（0.14.0互換基盤→0.15.0/0.16.0でバンドル更新）・プラグイン互換設計 | `_docs/marked-migration.md` |
| mermaid 12 移行計画（0.17.0 で同梱版を更新・12 の破壊的変更・theme/look/layout の優先順位・残作業） | `_docs/mermaid12-migration.md` |
| mermaid 13 移行計画（同梱は 12.4.1。13 は URL の指定で 13 の見た目のまま使う方針・残りの段階・13 の破壊的変更・12.1.0 との描画比較・同梱の形の案・HTML ラベル・公開した .svg を XML にする直し・リリースノートの下書き） | `_docs/mermaid13-migration.md` |
| 読み取り専用で開く（別の Binder が開いているバインダー。開くときに書いているもの・書き込みを止める 2 段・画面で出さないもの・決めたこと・実装で変えたこと） | `_docs/readonly-open.md` |
| AI による編集（チャット画面は持たず外のエージェントに任せる方針・「開いている」印の穴と対策・外部の変更の知らせ・記録が細切れで戻す点が分からない問題（作業の印 Binder-Work と履歴で畳む見せ方・人の取り込みもまとめる）・MCP サーバ binder-mcp の設計と作ったこと・画面から CLI のエージェントを起動して頼む案とアプリの中の MCP を後にする理由・AI アシスタントを幾つも持ってバインダーで選ぶ・会話のウィンドウを閉じても続ける（やり取りの記録）・ファイルを渡す（写して渡す・${dir}）と発言・コードブロックのコピー・テンプレートを MCP で読み書きし関数の説明を `functions` で引く・ほかの CLI（Codex・Copilot・Gemini）に対応する案） | `_docs/ai-editing.md` |
| binder-mcp を試す（ビルド・aibow / Claude Code / Claude Desktop への足し方・頼み方・結果の確かめ方・うまくいかないとき） | `_docs/binder-mcp.md` |
| 構造の改善の残り（エディタ本体の分割など。済んだもの・実機で確かめること・進め方の案） | `_docs/structure-improvements.md` |
| 操作の途中で失敗したときに戻す案（CSV・実体ファイル・git のずれ・DB のトランザクション・ブランチに載せない仮コミットで戻す「ブランチトランザクション」。考え方だけで未実装） | `_docs/binder-transaction.md` |
| モバイル版の案（端末で完結するメモ帳で GitHub をつなげば共有できる・入口 2 つ・データは Binder で手触りは Lite・記録を自動にする・取り込めるなら自動で衝突したときだけ自分のブランチへ逃がす同期・Go のコアを端末で動かし画面は WebView・Wails v3 mobile と gomobile・認証・モバイルで外すもの（cgo の要る WebP 変換など）・動作確認の段階と端末向けクロスコンパイルの結果。構想だけで未実装） | `_docs/mobile.md` |
| フロントエンドの高速化（点滅対策・打鍵時の再描画・バインダーを開くときの mermaid と git status・起動時のフォント名の一覧と要らない呼び出し・ウィンドウの入口の分割（vite の 500kB の警告）・起動時に履歴一覧を挟まない画面・履歴一覧から開くとき（外部の記録の確かめ・押した行の印・二重に開かない）・1 件ごとの履歴・まとめて公開と公開データの送信で済んだもの・決めたこと・残りの候補・起動の JS より前の内訳（Go の現地時刻・WebView2・Wails の取り消しの準備）・DevTools の `runtime` の見方と起動の内訳を含む測り方） | `_docs/frontend-performance.md` |
| macOS の署名・notarization（Gatekeeper対策・必要なSecrets・検証手順） | `_docs/macos-signing.md` |
| 公開HTMLのデザイン構造（layout/content テンプレート・テンプレートに渡るデータ・CSSアセット・プレビューと公開の差） | `_docs/publish-design.md` |
| 公開サイトの国際化（ja/en の設計案比較・未決定の検討メモ） | `_docs/site-i18n.md` |
| 公開サイトのルートに置くファイル（robots.txt / .nojekyll / CNAME = alias 先頭 `/` のアセット）と 404 ページ（alias `/404` のノート・URL の基準・プレビューサーバ） | `_docs/site-root-files.md` |
| 配布するユーザ向けスキル（バインダー＝データディレクトリを編集する。アプリ本体の開発には使わない） | `_docs/skills/binder-organize/SKILL.md` |
| Wails v3 一般（セットアップ・移行・ログ・Bindings） | Skill: `wails3` |
