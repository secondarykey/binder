package api

import (
	ejson "encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"binder/api/json"
	"binder/settings"
	"binder/test"
)

// Binder から頼む（agent.go）のテスト。
// 起動する CLI の代わりに、このテストの実行ファイル自身を TestAgentHelperProcess だけ動かす形で起動する。

const agentHelperEnv = "BINDER_AGENT_HELPER"

// TestAgentHelperProcess は、RunAgent が起動する CLI の代わり。普段のテストでは何もしない。
// 受け取った引数（-- のあと）を JSON で標準出力に出す。${mcpConfig} のファイルがあれば中身も出す。
func TestAgentHelperProcess(t *testing.T) {
	mode := os.Getenv(agentHelperEnv)
	if mode == "" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	wd, _ := os.Getwd()
	out := map[string]any{"args": args, "dir": wd}
	for _, a := range args {
		if strings.HasSuffix(a, ".json") {
			if data, err := os.ReadFile(a); err == nil {
				out["mcpConfig"] = string(data)
			}
		}
	}
	switch mode {
	case "sleep":
		time.Sleep(30 * time.Second)
	case "fail":
		fmt.Fprint(os.Stderr, "something failed")
		os.Exit(3)
	}
	data, _ := ejson.Marshal(out)
	os.Stdout.Write(data)
	os.Exit(0)
}

// agentHelper は、このテストの実行ファイルをエージェントとして設定する。
func agentHelper(t *testing.T, mode string, args string) {
	t.Helper()
	t.Setenv(agentHelperEnv, mode)
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error: %v", err)
	}
	if err := settings.SaveAgent(&settings.Agent{
		Program: exe,
		Args:    "-test.run=^TestAgentHelperProcess$ -- " + args,
		McpPath: "C:/tools/binder-mcp.exe",
	}); err != nil {
		t.Fatalf("SaveAgent() error: %v", err)
	}
	t.Cleanup(func() { settings.SaveAgent(nil) })
}

// openAgentBinder はテスト用のバインダーを作り、読み取り専用で開いた App を返す（頼む前の状態）。
func openAgentBinder(t *testing.T, name string, readOnly bool) (*App, string) {
	t.Helper()
	b := test.CreateBinder(t, name)
	if err := b.Close(); err != nil {
		t.Fatalf("Close() error: %v", err)
	}
	dir := filepath.Join(test.Dir, name)
	app := New(test.LatestVersion.String())
	load := app.LoadBinder
	if readOnly {
		load = app.LoadBinderReadOnly
	}
	if _, err := load(dir); err != nil {
		t.Fatalf("load error: %v", err)
	}
	t.Cleanup(func() { app.CloseBinder() })
	return app, dir
}

func TestSplitArgs(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"-p ${prompt}", []string{"-p", "${prompt}"}},
		{`--mcp-config ${mcpConfig}  --allowedTools "mcp__binder"`, []string{"--mcp-config", "${mcpConfig}", "--allowedTools", "mcp__binder"}},
		{`"a b" c`, []string{"a b", "c"}},
	}
	for _, c := range cases {
		if got := splitArgs(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("splitArgs(%q) = %#v, want %#v", c.in, got, c.want)
		}
	}
}

// 頼んだ文に空白や引用符があっても、分けたあとに置き換えるので 1 つの引数のまま渡る
func TestAgentArgs(t *testing.T) {
	tokens := splitArgs(`-p ${prompt} --cwd ${binder} --note=${note} ${mcpConfig}`)
	got := agentArgs(tokens, agentValues{
		prompt:    `say "hi" and  go`,
		binder:    `D:\binders\my binder`,
		note:      "0193",
		mcpConfig: "C:/tmp/a.json",
	})
	want := []string{"-p", `say "hi" and  go`, "--cwd", `D:\binders\my binder`, "--note=0193", "C:/tmp/a.json"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("agentArgs() = %#v, want %#v", got, want)
	}
}

func TestAgentPrompt(t *testing.T) {
	p := agentPrompt("分けて", "D:/b", "note", "0193", "line1\nline2", []string{"D:/src"})
	for _, s := range []string{"handed the binder over", "read these folders", "- D:/src", "Binder: D:/b", "Open note ID: 0193", "line1\nline2", "Request:\n分けて"} {
		if !strings.Contains(p, s) {
			t.Errorf("agentPrompt() に %q がない:\n%s", s, p)
		}
	}
	// 開いているものも選んでいる範囲も無ければ、その行は出さない
	p = agentPrompt("ツリーを見せて", "D:/b", "", "", "  ", nil)
	if strings.Contains(p, "Open ") || strings.Contains(p, "Selected") || strings.Contains(p, "folders") {
		t.Errorf("agentPrompt() に余計な行がある:\n%s", p)
	}
}

func TestWriteAgentMcpConfig(t *testing.T) {
	if _, err := writeAgentMcpConfig("", "D:/b"); !errors.Is(err, ErrAgentMcpNotSet) {
		t.Fatalf("binder-mcp のパスが無いのに %v", err)
	}
	p, err := writeAgentMcpConfig("C:/tools/binder-mcp.exe", "D:/b")
	if err != nil {
		t.Fatalf("writeAgentMcpConfig() error: %v", err)
	}
	defer os.Remove(p)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	var conf struct {
		McpServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := ejson.Unmarshal(data, &conf); err != nil {
		t.Fatalf("Unmarshal() error: %v\n%s", err, data)
	}
	s, ok := conf.McpServers["binder"]
	if !ok || s.Command != "C:/tools/binder-mcp.exe" || !reflect.DeepEqual(s.Args, []string{"-binder", "D:/b"}) {
		t.Errorf("MCP の設定 = %s", data)
	}
}

// 書ける形で開いたまま（ロックを持ったまま）では起動しない
func TestRunAgentNeedsHandOver(t *testing.T) {
	app, _ := openAgentBinder(t, "agent_handover", false)
	agentHelper(t, "ok", "${prompt}")
	if _, err := app.runAgent("x", "", "", "", false); !errors.Is(err, ErrAgentNotHandedOver) {
		t.Fatalf("runAgent() error = %v, want ErrAgentNotHandedOver", err)
	}
}

func TestRunAgentNotSet(t *testing.T) {
	app, _ := openAgentBinder(t, "agent_notset", true)
	settings.SaveAgent(nil)
	if _, err := app.runAgent("x", "", "", "", false); !errors.Is(err, ErrAgentNotSet) {
		t.Fatalf("runAgent() error = %v, want ErrAgentNotSet", err)
	}
}

// 置き換えた引数・作業フォルダ（バインダー）・MCP の設定が CLI に渡り、出力が返る。設定の JSON は終わったら消す
func TestRunAgent(t *testing.T) {
	app, dir := openAgentBinder(t, "agent_run", true)
	agentHelper(t, "ok", "-p ${prompt} --mcp-config ${mcpConfig} --note ${note}")

	res, err := app.RunAgent(`見出しを "直して"`, "note", "0193", "", false)
	if err != nil {
		t.Fatalf("RunAgent() error: %v", err)
	}
	if res.ExitCode != 0 || res.Stopped {
		t.Fatalf("RunAgent() = %+v", res)
	}
	var out struct {
		Args      []string `json:"args"`
		Dir       string   `json:"dir"`
		McpConfig string   `json:"mcpConfig"`
	}
	if err := ejson.Unmarshal([]byte(res.Output), &out); err != nil {
		t.Fatalf("出力が読めない: %v\n%s", err, res.Output)
	}
	if len(out.Args) != 6 || out.Args[0] != "-p" || out.Args[2] != "--mcp-config" || out.Args[5] != "0193" {
		t.Fatalf("引数 = %#v", out.Args)
	}
	if !strings.Contains(out.Args[1], "Request:\n見出しを \"直して\"") || !strings.Contains(out.Args[1], "Open note ID: 0193") {
		t.Errorf("頼んだ文 = %q", out.Args[1])
	}
	abs, _ := filepath.Abs(dir)
	if !sameDir(out.Dir, abs) {
		t.Errorf("作業フォルダ = %s, want %s", out.Dir, dir)
	}
	absJSON, _ := ejson.Marshal(abs)
	if !strings.Contains(out.McpConfig, `"-binder"`) || !strings.Contains(out.McpConfig, string(absJSON)) || !strings.Contains(out.McpConfig, "binder-mcp.exe") {
		t.Errorf("MCP の設定 = %s", out.McpConfig)
	}
	if _, err := os.Stat(out.Args[3]); !os.IsNotExist(err) {
		t.Errorf("MCP の設定のファイルが残っている: %s", out.Args[3])
	}
}

// 失敗した CLI の終了コードと標準エラーが返る（エラーにはしない）
func TestRunAgentFail(t *testing.T) {
	app, _ := openAgentBinder(t, "agent_fail", true)
	agentHelper(t, "fail", "${prompt}")
	res, err := app.RunAgent("x", "", "", "", false)
	if err != nil {
		t.Fatalf("RunAgent() error: %v", err)
	}
	if res.ExitCode != 3 || res.ErrorOutput != "something failed" {
		t.Errorf("RunAgent() = %+v", res)
	}
}

// StopAgent で止まり、Stopped が立つ。動いている間はもう 1 つ起動できない
func TestStopAgent(t *testing.T) {
	app, _ := openAgentBinder(t, "agent_stop", true)
	agentHelper(t, "sleep", "${prompt}")

	type result struct {
		res *json.AgentResult
		err error
	}
	done := make(chan result, 1)
	go func() {
		r, err := app.runAgent("x", "", "", "", false)
		done <- result{r, err}
	}()

	// 起動するまで待つ
	deadline := time.Now().Add(10 * time.Second)
	for {
		app.agent.mu.Lock()
		running := app.agent.run != nil
		app.agent.mu.Unlock()
		if running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("起動しない")
		}
		time.Sleep(20 * time.Millisecond)
	}

	if _, err := app.runAgent("y", "", "", "", false); !errors.Is(err, ErrAgentRunning) {
		t.Errorf("2 つ目の runAgent() error = %v, want ErrAgentRunning", err)
	}

	start := time.Now()
	if err := app.StopAgent(); err != nil {
		t.Fatalf("StopAgent() error: %v", err)
	}
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("runAgent() error: %v", r.err)
		}
		if !r.res.Stopped {
			t.Errorf("Stopped = false: %+v", r.res)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("止まらない")
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("止まるまでに %v かかった", time.Since(start))
	}
	// 止めたあとは何もしない
	if err := app.StopAgent(); err != nil {
		t.Errorf("動いていないときの StopAgent() error: %v", err)
	}
}

// 2 通目からは続けるときの引数で起動する。続けるときの引数が空なら、いつもの引数で起動する
func TestRunAgentContinue(t *testing.T) {
	app, _ := openAgentBinder(t, "agent_continue", true)
	agentHelper(t, "ok", "first ${prompt}")
	exe, _ := os.Executable()
	first := settings.GetAgent()

	run := func(continued bool) string {
		t.Helper()
		res, err := app.RunAgent("x", "", "", "", continued)
		if err != nil {
			t.Fatalf("RunAgent() error: %v", err)
		}
		var out struct {
			Args []string `json:"args"`
		}
		if err := ejson.Unmarshal([]byte(res.Output), &out); err != nil || len(out.Args) == 0 {
			t.Fatalf("出力が読めない: %v\n%s", err, res.Output)
		}
		return out.Args[0]
	}

	if got := run(true); got != "first" {
		t.Errorf("続けるときの引数が空なのに %q で起動した", got)
	}
	settings.SaveAgent(&settings.Agent{Program: exe, Args: first.Args, ContinueArgs: "-test.run=^TestAgentHelperProcess$ -- second ${prompt}"})
	if got := run(false); got != "first" {
		t.Errorf("1 通目が %q で起動した", got)
	}
	if got := run(true); got != "second" {
		t.Errorf("2 通目が %q で起動した", got)
	}
}

// ${dir} を含む引数はフォルダの数だけ繰り返し、フォルダが無ければ消す
func TestAgentArgsDirs(t *testing.T) {
	tokens := splitArgs(`-p ${prompt} --add-dir=${dir} --x`)
	got := agentArgs(tokens, agentValues{prompt: "p", dirs: []string{`D:\a b`, "E:/c"}})
	want := []string{"-p", "p", `--add-dir=D:\a b`, "--add-dir=E:/c", "--x"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("agentArgs() = %#v, want %#v", got, want)
	}
	got = agentArgs(tokens, agentValues{prompt: "p"})
	want = []string{"-p", "p", "--x"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("フォルダが無いとき agentArgs() = %#v, want %#v", got, want)
	}
}

// 読ませるフォルダはバインダーごとに保存し、今あるものだけを CLI に渡す。前置きにも書く
func TestAgentDirs(t *testing.T) {
	app, dir := openAgentBinder(t, "agent_dirs", true)
	other, _ := openAgentBinder(t, "agent_dirs_other", true)
	agentHelper(t, "ok", "${prompt} --add-dir=${dir}")

	src := t.TempDir()
	gone := filepath.Join(t.TempDir(), "gone")
	if err := app.SaveAgentDirs([]string{src, " " + src + " ", "", gone}); err != nil {
		t.Fatalf("SaveAgentDirs() error: %v", err)
	}
	t.Cleanup(func() { app.SaveAgentDirs(nil) })
	got, err := app.GetAgentDirs()
	if err != nil || !reflect.DeepEqual(got, []string{filepath.Clean(src), filepath.Clean(gone)}) {
		t.Fatalf("GetAgentDirs() = %#v, %v", got, err)
	}
	// ほかのバインダーには出ない
	if o, _ := other.GetAgentDirs(); len(o) != 0 {
		t.Errorf("ほかのバインダーの GetAgentDirs() = %#v", o)
	}
	// キーは絶対パス
	abs, _ := filepath.Abs(dir)
	if d := settings.GetAgentDirs(filepath.Clean(abs)); len(d) != 2 {
		t.Errorf("設定のキーが絶対パスでない: %#v", settings.Get().AgentDirs)
	}

	res, err := app.RunAgent("x", "", "", "", false)
	if err != nil {
		t.Fatalf("RunAgent() error: %v", err)
	}
	var out struct {
		Args []string `json:"args"`
	}
	if err := ejson.Unmarshal([]byte(res.Output), &out); err != nil {
		t.Fatalf("出力が読めない: %v\n%s", err, res.Output)
	}
	if len(out.Args) != 2 || out.Args[1] != "--add-dir="+filepath.Clean(src) {
		t.Fatalf("引数 = %#v（今あるフォルダだけを渡す）", out.Args)
	}
	if !strings.Contains(out.Args[0], "- "+filepath.Clean(src)) || strings.Contains(out.Args[0], "gone") {
		t.Errorf("前置き = %q", out.Args[0])
	}

	if err := app.SaveAgentDirs(nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := app.GetAgentDirs(); len(got) != 0 {
		t.Errorf("消したあとの GetAgentDirs() = %#v", got)
	}
}

// 続けるときの引数の ${args} は、いつもの引数の語に展開する
func TestContinueTokens(t *testing.T) {
	args := `-p ${prompt} --mcp-config ${mcpConfig} --add-dir=${dir}`
	got := continueTokens(`${args} --continue`, args)
	want := []string{"-p", "${prompt}", "--mcp-config", "${mcpConfig}", "--add-dir=${dir}", "--continue"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("continueTokens() = %#v, want %#v", got, want)
	}
	// ${args} が無ければそのまま
	if got := continueTokens(`-c ${prompt}`, args); !reflect.DeepEqual(got, []string{"-c", "${prompt}"}) {
		t.Errorf("continueTokens() = %#v", got)
	}
	// ほかの文字とくっついていれば文字のまま
	if got := continueTokens(`--x=${args}`, "a b"); !reflect.DeepEqual(got, []string{"--x=a b"}) {
		t.Errorf("continueTokens() = %#v", got)
	}
}

// 2 通目に ${args} --continue で起動すると、いつもの引数の印（${prompt}・${mcpConfig}）も置き換わる
func TestRunAgentContinueArgs(t *testing.T) {
	app, _ := openAgentBinder(t, "agent_continue_args", true)
	agentHelper(t, "ok", "${prompt} --mcp-config ${mcpConfig}")
	cfg := settings.GetAgent()
	cfg.ContinueArgs = "${args} --continue"
	if err := settings.SaveAgent(cfg); err != nil {
		t.Fatal(err)
	}
	res, err := app.RunAgent("x", "", "", "", true)
	if err != nil {
		t.Fatalf("RunAgent() error: %v", err)
	}
	var out struct {
		Args      []string `json:"args"`
		McpConfig string   `json:"mcpConfig"`
	}
	if err := ejson.Unmarshal([]byte(res.Output), &out); err != nil {
		t.Fatalf("出力が読めない: %v\n%s", err, res.Output)
	}
	if len(out.Args) != 4 || !strings.Contains(out.Args[0], "Request:\nx") || out.Args[1] != "--mcp-config" || out.Args[3] != "--continue" {
		t.Fatalf("引数 = %#v", out.Args)
	}
	if !strings.Contains(out.McpConfig, `"-binder"`) {
		t.Errorf("MCP の設定が書き出されていない: %q", out.McpConfig)
	}
}
func sameDir(a, b string) bool {
	ea, err1 := filepath.EvalSymlinks(a)
	eb, err2 := filepath.EvalSymlinks(b)
	if err1 != nil || err2 != nil {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return strings.EqualFold(ea, eb)
}
