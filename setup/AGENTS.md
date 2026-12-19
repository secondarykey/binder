# setup パッケージ

- **`setup`** — バインダーの作成・移行（アセットは `setup/_assets/`）。移行の追加方法と各バージョンの移行内容は `setup/convert/AGENTS.md`
- **`setup/defaults`** — テーマ・言語・Lite のプレビュー・同梱プラグインを `~/.binder` へ配置する（アセットは `setup/defaults/_assets/`）。
  Binder（`setup` 経由）と Lite が使う。`settings` と `log` だけに依存する
