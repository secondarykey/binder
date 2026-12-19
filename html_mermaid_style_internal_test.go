package binder

import "testing"

// スタイルテンプレートは frontmatter の後ろに、改行を入れずに 1 行で付ける（Mermaid.jsx の withStyleTemplate と同じ）
func TestMermaidWithStyle(t *testing.T) {
	tests := []struct {
		name, code, style, want string
	}{
		{"テンプレート無し", "flowchart TD\n A-->B", "", "flowchart TD\n A-->B"},
		{"先頭に付ける", "flowchart TD\n A-->B", `{"theme":"dark"}`, `%%{init:{"theme":"dark"}}%%flowchart TD` + "\n A-->B"},
		{"複数行のテンプレートは 1 行にする", "pie\n \"a\": 1", "{\r\n  \"theme\": \"dark\"\n}", `%%{init:{   "theme": "dark" }}%%pie` + "\n \"a\": 1"},
		{"frontmatter の後ろに付ける", "---\ntitle: T\n---\nflowchart TD\n A-->B", `{"theme":"dark"}`, "---\ntitle: T\n---\n" + `%%{init:{"theme":"dark"}}%%flowchart TD` + "\n A-->B"},
		{"CRLF の frontmatter", "---\r\ntitle: T\r\n---\r\nflowchart TD", `{}`, "---\r\ntitle: T\r\n---\r\n%%{init:{}}%%flowchart TD"},
		{"途中の --- は frontmatter ではない", "flowchart TD\n---\nA\n---\n", `{}`, "%%{init:{}}%%flowchart TD\n---\nA\n---\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mermaidWithStyle(tt.code, tt.style); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
