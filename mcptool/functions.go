package mcptool

import (
	"context"
	_ "embed"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Functions は、ノートの本文とテンプレートの {{...}} で使える関数・データとテンプレートの決まりの説明（functions ツールが返す）。
// テンプレートを直すようエージェントに頼んだとき、関数の一覧をユーザに聞き返さないで済むようにする。
// 関数（binder.TemplateFuncNames）を足したら、ここにも書く（漏れはテストで落ちる）。
//
//go:embed functions.md
var Functions string

type functionsIn struct{}

func (m *Manager) functions(_ context.Context, _ *mcp.CallToolRequest, _ functionsIn) (*mcp.CallToolResult, any, error) {
	return textResult(Functions), nil, nil
}
