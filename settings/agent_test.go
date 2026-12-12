package settings

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

// 1 つだけ持っていたころの agent は、読んだときに agents の既定へ移り、保存すると agent は書かれない
func TestMigrateAgent(t *testing.T) {
	setPVHome(t)
	old := `{"agent":{"program":"claude","args":"-p ${prompt}","continueArgs":"${args} --continue"}}`
	if err := os.WriteFile(getFilePath(), []byte(old), 0644); err != nil {
		t.Fatal(err)
	}
	pSet = nil

	agents := GetAgents()
	if len(agents) != 1 {
		t.Fatalf("GetAgents() = %d 件, want 1", len(agents))
	}
	a := agents[0]
	if a.ID == "" || !a.Default || a.Program != "claude" || a.Args != "-p ${prompt}" || a.ContinueArgs != "${args} --continue" {
		t.Errorf("移した設定 = %+v", a)
	}
	if Get().Agent != nil {
		t.Error("Agent が残っている")
	}

	// 保存すると新しい形だけになり、読み直しても ID が変わらない
	if err := SaveAgentDirs("/b", []AgentDir{{Path: "/x"}}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(getFilePath())
	if strings.Contains(string(data), `"agent":`) || !strings.Contains(string(data), `"agents":`) {
		t.Errorf("保存した setting.json = %s", data)
	}
	pSet = nil
	if got := GetAgents(); len(got) != 1 || got[0].ID != a.ID {
		t.Errorf("読み直した GetAgents() = %+v", got)
	}
}

// プログラムが空の古い設定は移さない
func TestMigrateAgentEmpty(t *testing.T) {
	setPVHome(t)
	if err := os.WriteFile(getFilePath(), []byte(`{"agent":{"program":" "}}`), 0644); err != nil {
		t.Fatal(err)
	}
	pSet = nil
	if got := GetAgents(); len(got) != 0 {
		t.Errorf("GetAgents() = %+v", got)
	}
}

func TestSaveAgents(t *testing.T) {
	setPVHome(t)

	if err := SaveAgents([]*Agent{
		{Name: " A ", Program: " a.exe ", Default: true},
		{Name: "B", Program: "b", Default: true},
		nil,
	}); err != nil {
		t.Fatalf("SaveAgents() error: %v", err)
	}
	agents := GetAgents()
	if len(agents) != 2 {
		t.Fatalf("GetAgents() = %d 件", len(agents))
	}
	if agents[0].ID == "" || agents[1].ID == "" || agents[0].ID == agents[1].ID {
		t.Errorf("ID = %q, %q", agents[0].ID, agents[1].ID)
	}
	if agents[0].Name != "A" || agents[0].Program != "a.exe" {
		t.Errorf("空白を落としていない: %+v", agents[0])
	}
	if !agents[0].Default || agents[1].Default {
		t.Errorf("既定が 1 つでない: %v, %v", agents[0].Default, agents[1].Default)
	}

	// 写しを返す
	agents[0].Name = "changed"
	if GetAgents()[0].Name != "A" {
		t.Error("GetAgents() が写しを返していない")
	}

	// 同じ ID は断る
	if err := SaveAgents([]*Agent{{ID: "x"}, {ID: "x"}}); err == nil {
		t.Error("同じ ID なのに保存できた")
	}

	// 全部消す
	if err := SaveAgents(nil); err != nil {
		t.Fatal(err)
	}
	if len(GetAgents()) != 0 || ResolveAgent("/b") != nil {
		t.Error("消えていない")
	}
}

// バインダーで選んだもの → 既定 → 先頭の順に使う。一覧から外すと選択も消える
func TestResolveAgent(t *testing.T) {
	setPVHome(t)
	if err := SaveAgents([]*Agent{{ID: "a", Program: "a"}, {ID: "b", Program: "b"}, {ID: "c", Program: "c"}}); err != nil {
		t.Fatal(err)
	}
	if got := ResolveAgent("/b1"); got.ID != "a" {
		t.Errorf("既定が無いとき = %q, want 先頭 a", got.ID)
	}

	if err := SaveAgents([]*Agent{{ID: "a", Program: "a"}, {ID: "b", Program: "b", Default: true}, {ID: "c", Program: "c"}}); err != nil {
		t.Fatal(err)
	}
	if got := ResolveAgent("/b1"); got.ID != "b" {
		t.Errorf("選んでいないとき = %q, want 既定 b", got.ID)
	}

	if err := SaveBinderAgentID("/b1", "c"); err != nil {
		t.Fatal(err)
	}
	if got := ResolveAgent("/b1"); got.ID != "c" {
		t.Errorf("選んだとき = %q, want c", got.ID)
	}
	if got := ResolveAgent("/b2"); got.ID != "b" {
		t.Errorf("ほかのバインダー = %q, want b", got.ID)
	}
	if GetBinderAgentID("/b1") != "c" {
		t.Errorf("GetBinderAgentID() = %q", GetBinderAgentID("/b1"))
	}

	// 読み直しても残る
	pSet = nil
	if got := ResolveAgent("/b1"); got.ID != "c" {
		t.Errorf("読み直したあと = %q, want c", got.ID)
	}

	// 一覧から外すと既定に戻り、選択も消える
	if err := SaveAgents([]*Agent{{ID: "a", Program: "a"}, {ID: "b", Program: "b", Default: true}}); err != nil {
		t.Fatal(err)
	}
	if got := ResolveAgent("/b1"); got.ID != "b" {
		t.Errorf("外したあと = %q, want b", got.ID)
	}
	if GetBinderAgentID("/b1") != "" {
		t.Errorf("外したエージェントの選択が残っている: %q", GetBinderAgentID("/b1"))
	}

	// 空で保存すると選択を消す
	SaveBinderAgentID("/b2", "a")
	if err := SaveBinderAgentID("/b2", ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := Get().BinderAgents["/b2"]; ok {
		t.Error("空で保存しても選択が残っている")
	}
}

// 読ませるフォルダは説明と一緒に保存する。パスの文字列だけの古い形も読み、保存すると新しい形になる
func TestAgentDirsDescription(t *testing.T) {
	setPVHome(t)
	old := `{"agentDirs":{"/b":["/x",{"path":"/y","description":"ソース"}]}}`
	if err := os.WriteFile(getFilePath(), []byte(old), 0644); err != nil {
		t.Fatal(err)
	}
	pSet = nil
	got := GetAgentDirs("/b")
	want := []AgentDir{{Path: "/x"}, {Path: "/y", Description: "ソース"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetAgentDirs() = %#v, want %#v", got, want)
	}

	got[0].Description = "資料\n2 行目"
	if err := SaveAgentDirs("/b", got); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(getFilePath())
	if !strings.Contains(string(data), `"path": "/x"`) && !strings.Contains(string(data), `"path":"/x"`) {
		t.Errorf("保存した setting.json = %s", data)
	}
	pSet = nil
	if again := GetAgentDirs("/b"); !reflect.DeepEqual(again, got) {
		t.Errorf("読み直した GetAgentDirs() = %#v, want %#v", again, got)
	}
}
