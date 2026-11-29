package json

// AgentResult は、Binder から頼んだ外のエージェントの CLI が終わったときの結果（api.RunAgent）。
type AgentResult struct {
	// Output は CLI の標準出力（エージェントの返事）
	Output string `json:"output"`
	// ErrorOutput は CLI の標準エラー
	ErrorOutput string `json:"errorOutput"`
	// ExitCode は終了コード
	ExitCode int `json:"exitCode"`
	// Stopped は StopAgent で止めたか
	Stopped bool `json:"stopped"`
}
