# mcptool パッケージ

バインダーを MCP のツールとしてエージェントに見せる層（`_docs/ai-editing.md` の「MCP サーバにする場合」）。

- つなぎ方を知らず、`Register` で `*mcp.Server` に載せる。中身は `binder.Binder` のメソッド
- exe は `_cmd/mcp`（`binder-mcp`。stdio。外のチャットツール向け）。開いている間の印に `tool = binder-mcp` を入れ（`fs.SetOpenTool`。exe が起動したときに呼ぶ）、閉じるときに `binder-last.json` を書かない
- Binder の AI アシスタントは exe を使わず、同じツールをアプリの中で HTTP で立てる（`api/agent_mcp.go`。印の持ち主は `binder-ai-assistant`）
- 試し方は `_docs/binder-mcp.md`。テストはルートで `go test ./mcptool/`
