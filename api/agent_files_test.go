package api

import (
	"encoding/base64"
	ejson "encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"binder/settings"
)

// AI アシスタントへファイルを渡す（agent_files.go）のテスト

func TestAgentFileName(t *testing.T) {
	cases := map[string]string{
		"a.txt":          "a.txt",
		`C:\x\b.png`:     "b.png",
		"dir/c.md":       "c.md",
		`a<b>:c"|?*.txt`: "a_b__c____.txt",
		"tab\there.txt":  "tab_here.txt",
		"name. ":         "name",
		"":               "file",
		"..":             "file",
	}
	for in, want := range cases {
		if got := agentFileName(in); got != want {
			t.Errorf("agentFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInsideDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "files")
	cases := []struct {
		path string
		want bool
	}{
		{filepath.Join(dir, "a.txt"), true},
		{filepath.Join(dir, "sub", "a.txt"), true},
		{dir, false},
		{filepath.Join(dir, "..", "a.txt"), false},
		{filepath.Join(dir+"x", "a.txt"), false},
	}
	for _, c := range cases {
		if got := insideDir(dir, c.path); got != c.want {
			t.Errorf("insideDir(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

// 落とした・選んだファイルは添付のフォルダへ写す。同じ名前はずらし、フォルダは断る。貼り付けは中身から書く。外したものは消す
func TestAttachAgentFiles(t *testing.T) {
	app, dir := openAgentBinder(t, "agent_attach", true)
	abs, _ := filepath.Abs(dir)
	filesDir := settings.AgentFilesDirPath(filepath.Clean(abs))
	t.Cleanup(func() { app.EndAgentConversation() })

	src := filepath.Join(t.TempDir(), "memo.txt")
	if err := os.WriteFile(src, []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := app.AttachAgentFiles([]string{src, src})
	if err != nil || len(got) != 2 {
		t.Fatalf("AttachAgentFiles() = %+v, %v", got, err)
	}
	if got[0].Name != "memo.txt" || got[1].Name != "memo (2).txt" || got[0].Size != 5 {
		t.Errorf("写したもの = %+v %+v", got[0], got[1])
	}
	for _, f := range got {
		if filepath.Dir(f.Path) != filesDir {
			t.Errorf("写した先 = %s, want %s の下", f.Path, filesDir)
		}
		if b, err := os.ReadFile(f.Path); err != nil || string(b) != "hello" {
			t.Errorf("写した中身 = %q, %v", b, err)
		}
	}

	// フォルダは断る（読ませるフォルダで足す）
	if _, err := app.AttachAgentFiles([]string{t.TempDir()}); err == nil {
		t.Error("フォルダを添付できてしまった")
	} else if _, err := attachAgentFile(filesDir, t.TempDir()); !errors.Is(err, ErrAgentAttachDir) {
		t.Errorf("attachAgentFile(フォルダ) error = %v, want ErrAgentAttachDir", err)
	}

	// 貼り付けた画像（Base64）
	img, err := app.AttachAgentData("image.png", base64.StdEncoding.EncodeToString([]byte{0x89, 'P', 'N', 'G'}))
	if err != nil || img.Name != "image.png" || img.Size != 4 {
		t.Fatalf("AttachAgentData() = %+v, %v", img, err)
	}
	if _, err := app.AttachAgentData("x.png", "!!!"); err == nil {
		t.Error("Base64 でない中身を書けてしまった")
	}

	// 外す。添付のフォルダの外は消さない
	if err := app.RemoveAgentFile(got[1].Path); err != nil {
		t.Fatalf("RemoveAgentFile() error: %v", err)
	}
	if _, err := os.Stat(got[1].Path); !os.IsNotExist(err) {
		t.Errorf("外した添付が残っている: %v", err)
	}
	if err := app.RemoveAgentFile(src); err != nil {
		t.Fatalf("RemoveAgentFile(外) error: %v", err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Errorf("添付のフォルダの外のファイルを消してしまった: %v", err)
	}
}

// 送るときは、添付を前置きに並べ、添付のフォルダを ${dir} に足し、記録に残す。
// 続ける会話では前の添付も読めるまま。新しい会話では前の添付を消し、「新しい会話」でフォルダごと消す
func TestRunAgentFiles(t *testing.T) {
	app, dir := openAgentBinder(t, "agent_run_files", true)
	abs, _ := filepath.Abs(dir)
	filesDir := settings.AgentFilesDirPath(filepath.Clean(abs))
	t.Cleanup(func() { app.EndAgentConversation() })
	agentHelper(t, "ok", "${prompt} --add-dir=${dir}")

	run := func(prompt string, continued bool, files []string) []string {
		t.Helper()
		res, err := app.RunAgent(prompt, "", "", "", continued, files)
		if err != nil {
			t.Fatalf("RunAgent() error: %v", err)
		}
		var out struct {
			Args []string `json:"args"`
		}
		if err := ejson.Unmarshal([]byte(res.Output), &out); err != nil {
			t.Fatalf("出力が読めない: %v\n%s", err, res.Output)
		}
		return out.Args
	}

	// 添付が無ければ前置きにも ${dir} にも出ない
	if args := run("x", false, nil); len(args) != 1 || strings.Contains(args[0], "attached") {
		t.Fatalf("添付なしの引数 = %#v", args)
	}

	src := filepath.Join(t.TempDir(), "spec.md")
	os.WriteFile(src, []byte("# spec"), 0644)
	att, err := app.AttachAgentFiles([]string{src})
	if err != nil {
		t.Fatal(err)
	}
	first := att[0].Path
	// 添付のフォルダの外のパスは渡さない
	args := run("読んで", true, []string{first, src})
	if len(args) != 2 || args[1] != "--add-dir="+filesDir {
		t.Fatalf("引数 = %#v（添付のフォルダを ${dir} に足す）", args)
	}
	if !strings.Contains(args[0], "attached these files") || !strings.Contains(args[0], "- "+first+"\n") ||
		strings.Contains(args[0], "- "+src+"\n") {
		t.Errorf("前置き = %q", args[0])
	}
	conv, err := app.GetAgentConversation()
	if err != nil || conv == nil {
		t.Fatalf("GetAgentConversation() = %+v, %v", conv, err)
	}
	last := conv.Messages[len(conv.Messages)-2]
	if last.Role != settings.AgentRoleUser || !slices.Equal(last.Files, []string{first}) {
		t.Errorf("記録の添付 = %+v", last)
	}

	// 続ける会話では、この 1 通に添付が無くても前の添付を読めるようにフォルダを渡す（前置きには並べない）
	args = run("続き", true, nil)
	if len(args) != 2 || args[1] != "--add-dir="+filesDir || strings.Contains(args[0], "attached") {
		t.Errorf("続けたときの引数 = %#v", args)
	}

	// 新しい会話では前の会話の添付を消し、この 1 通の添付だけを残す
	att2, err := app.AttachAgentFiles([]string{src})
	if err != nil {
		t.Fatal(err)
	}
	run("新しく", false, []string{att2[0].Path})
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Errorf("前の会話の添付が残っている: %v", err)
	}
	if _, err := os.Stat(att2[0].Path); err != nil {
		t.Errorf("この 1 通の添付が消えた: %v", err)
	}

	// 「新しい会話」でフォルダごと消す
	if err := app.EndAgentConversation(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filesDir); !os.IsNotExist(err) {
		t.Errorf("新しい会話にしても添付のフォルダが残っている: %v", err)
	}
}
