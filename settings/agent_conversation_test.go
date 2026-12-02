package settings

import (
	"os"
	"testing"
)

// 会話の記録はバインダーごとに保存・読み出し・削除できる
func TestAgentConversation(t *testing.T) {
	setPVHome(t)

	if c, err := GetAgentConversation(`D:\b`); err != nil || c != nil {
		t.Fatalf("無いときの GetAgentConversation() = %+v, %v", c, err)
	}

	c := &AgentConversation{AgentID: "a", Messages: []*AgentMessage{
		{Role: AgentRoleUser, Text: "x"},
		{Role: AgentRoleAgent, Text: "y", ExitCode: 1, ErrorOutput: "e"},
	}}
	if err := SaveAgentConversation(`D:\b`, c); err != nil {
		t.Fatalf("SaveAgentConversation() error: %v", err)
	}
	got, err := GetAgentConversation(`D:\b`)
	if err != nil || got == nil {
		t.Fatalf("GetAgentConversation() = %+v, %v", got, err)
	}
	if got.Binder != `D:\b` || got.AgentID != "a" || len(got.Messages) != 2 ||
		got.Messages[1].ExitCode != 1 || got.Messages[1].ErrorOutput != "e" {
		t.Errorf("読んだ記録 = %+v", got)
	}

	// ほかのバインダーには出ない
	if o, err := GetAgentConversation(`D:\other`); err != nil || o != nil {
		t.Errorf("ほかのバインダーの GetAgentConversation() = %+v, %v", o, err)
	}

	// 書いたあとに一時ファイルを残さない
	entries, _ := os.ReadDir(AgentConversationsDirPath())
	if len(entries) != 1 {
		t.Errorf("記録のフォルダ = %d 件, want 1", len(entries))
	}

	if err := DeleteAgentConversation(`D:\b`); err != nil {
		t.Fatalf("DeleteAgentConversation() error: %v", err)
	}
	if c, err := GetAgentConversation(`D:\b`); err != nil || c != nil {
		t.Errorf("消したあとの GetAgentConversation() = %+v, %v", c, err)
	}
	// 無いものを消しても失敗しない
	if err := DeleteAgentConversation(`D:\b`); err != nil {
		t.Errorf("2 回目の DeleteAgentConversation() error: %v", err)
	}
}

// ハッシュが同じでも、中のパスが違う記録は見せない
func TestAgentConversationOtherBinder(t *testing.T) {
	setPVHome(t)
	if err := SaveAgentConversation(`D:\b`, &AgentConversation{AgentID: "a"}); err != nil {
		t.Fatal(err)
	}
	// 中のパスを書き換えて、別のバインダーの記録にする
	data, _ := os.ReadFile(agentConversationPath(`D:\b`))
	data = []byte(string(data[:len(data)-1]) + `,"binder":"D:\\x"}`)
	if err := os.WriteFile(agentConversationPath(`D:\b`), data, 0644); err != nil {
		t.Fatal(err)
	}
	if c, err := GetAgentConversation(`D:\b`); err != nil || c != nil {
		t.Errorf("中のパスが違う記録の GetAgentConversation() = %+v, %v", c, err)
	}
}
