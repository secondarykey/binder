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

// AgentFile は、AI アシスタントに渡すために会話の添付のフォルダへ写したファイル（api.AttachAgentFiles）。
type AgentFile struct {
	// Path は写したファイルのパス（RunAgent の files に渡す）
	Path string `json:"path"`
	// Name はファイル名（重なってずらしたときは、ずらした名前）
	Name string `json:"name"`
	// Size はバイト数
	Size int64 `json:"size"`
}
