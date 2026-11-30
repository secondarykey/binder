package settings

// Agent は、Binder から頼むときに起動する外のエージェントの CLI の設定
// （_docs/ai-editing.md の「Binder から頼む」）。
//
// PC ごとの exe のパスなので、バインダー（binder.json は記録されて送られる）ではなくアプリの設定に持つ。
// 特定のエージェントを前提にしないので、既定のコマンドは持たない（Program が空なら頼む入口を出さない）。
type Agent struct {
	// Program は起動する CLI の実行ファイル（例: claude）
	Program string `json:"program"`
	// Args は引数。外部エディタと同じく、空白区切りでダブルクォートの中は 1 つの引数。
	// ${prompt} などの置き換えは api.agentArgs を参照。${dir} を含む引数は、読ませるフォルダ（AgentDirs）の数だけ繰り返す
	Args string `json:"args"`
	// ContinueArgs は、同じ会話の 2 通目から使う引数（例: Claude Code なら --continue を足したもの）。
	// 空なら毎回 Args で起動する（前のやり取りを覚えていない）
	ContinueArgs string `json:"continueArgs"`
	// binder-mcp のパス（mcpPath）は外した（2026-11-30）。${mcpConfig} はアプリの中の MCP（api/agent_mcp.go）につなぐ。
	// 前の setting.json に残っていても読まないだけ
}

// GetAgent はエージェントの設定を返す。未設定なら空の設定（nil にはしない）。
func GetAgent() *Agent {
	obj := Get()
	if obj.Agent == nil {
		return &Agent{}
	}
	a := *obj.Agent
	return &a
}

// SaveAgent はエージェントの設定を保存する。
func SaveAgent(a *Agent) error {
	obj := Get()
	if a == nil {
		obj.Agent = nil
	} else {
		v := *a
		obj.Agent = &v
	}
	return obj.save()
}

// GetAgentDirs は binderDir のバインダーで、エージェントへ読ませるフォルダを返す。無ければ空。
func GetAgentDirs(binderDir string) []string {
	dirs := Get().AgentDirs[binderDir]
	return append([]string{}, dirs...)
}

// SaveAgentDirs は binderDir のバインダーで、エージェントへ読ませるフォルダを保存する。空なら消す。
func SaveAgentDirs(binderDir string, dirs []string) error {
	if binderDir == "" {
		return nil
	}
	obj := Get()
	if len(dirs) == 0 {
		if _, ok := obj.AgentDirs[binderDir]; !ok {
			return nil
		}
		delete(obj.AgentDirs, binderDir)
	} else {
		if obj.AgentDirs == nil {
			obj.AgentDirs = map[string][]string{}
		}
		obj.AgentDirs[binderDir] = append([]string{}, dirs...)
	}
	return obj.save()
}
