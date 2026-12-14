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
	out := map[string]any{"args": args, "dir": wd, "work": os.Getenv(AgentWorkEnv)}
	for _, a := range args {
		if strings.HasSuffix(a, ".json") {
			if data, err := os.ReadFile(a); err == nil {
				out["mcpConfig"] = string(data)
			}
		}
	}
	switch mode {
	case "mcp":
		// アプリの中の MCP に、設定の JSON の URL とトークンでつなぎ、ノートを作って記録する
		res, err := agentHelperMCP(args)
		if err != nil {
			fmt.Fprint(os.Stderr, err.Error())
			os.Exit(4)
		}
		out["mcp"] = res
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
	if err := settings.SaveAgents([]*settings.Agent{{
		ID:      "helper",
		Default: true,
		Program: exe,
		Args:    "-test.run=^TestAgentHelperProcess$ -- " + args,
	}}); err != nil {
		t.Fatalf("SaveAgents() error: %v", err)
	}
	t.Cleanup(func() { settings.SaveAgents(nil) })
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
	p := agentPrompt("分けて", "D:/b", "note", "0193", "line1\nline2", []settings.AgentDir{{Path: "D:/src"}})
	for _, s := range []string{"handed the binder over", "read these folders", "unless the user explicitly asks", "- D:/src\n", "only for reference", "Binder: D:/b", "Open note ID: 0193", "line1\nline2", "Request:\n分けて"} {
		if !strings.Contains(p, s) {
			t.Errorf("agentPrompt() に %q がない:\n%s", s, p)
		}
	}
	// 開いているものも選んでいる範囲も無ければ、その行は出さない
	p = agentPrompt("ツリーを見せて", "D:/b", "", "", "  ", nil)
	if strings.Contains(p, "Open ") || strings.Contains(p, "Selected") || strings.Contains(p, "folders") || strings.Contains(p, "only for reference") {
		t.Errorf("agentPrompt() に余計な行がある:\n%s", p)
	}
	// 説明が無ければ、説明についての行は出さない
	p = agentPrompt("x", "D:/b", "", "", "", []settings.AgentDir{{Path: "D:/src", Description: "  "}})
	if strings.Contains(p, "description") || !strings.Contains(p, "- D:/src\n") {
		t.Errorf("説明が空のときの agentPrompt():\n%s", p)
	}
}

// 読ませるフォルダの説明は、パスの後ろに続ける。複数行は字下げして同じ項目に収める
func TestAgentPromptDirDescription(t *testing.T) {
	p := agentPrompt("x", "D:/b", "", "", "", []settings.AgentDir{
		{Path: "D:/src", Description: " このバインダーで書いているアプリのソース\nGo と React "},
		{Path: "E:/docs"},
	})
	for _, s := range []string{
		"- D:/src: このバインダーで書いているアプリのソース\n  Go と React\n- E:/docs\n",
		"user's description",
	} {
		if !strings.Contains(p, s) {
			t.Errorf("agentPrompt() に %q がない:\n%s", s, p)
		}
	}
}

// 書ける形で開いたまま（ロックを持ったまま）では起動しない
func TestRunAgentNeedsHandOver(t *testing.T) {
	app, _ := openAgentBinder(t, "agent_handover", false)
	agentHelper(t, "ok", "${prompt}")
	if _, err := app.runAgent("x", "", "", "", false, nil); !errors.Is(err, ErrAgentNotHandedOver) {
		t.Fatalf("runAgent() error = %v, want ErrAgentNotHandedOver", err)
	}
}

func TestRunAgentNotSet(t *testing.T) {
	app, _ := openAgentBinder(t, "agent_notset", true)
	settings.SaveAgents(nil)
	if _, err := app.runAgent("x", "", "", "", false, nil); !errors.Is(err, ErrAgentNotSet) {
		t.Fatalf("runAgent() error = %v, want ErrAgentNotSet", err)
	}
}

// 置き換えた引数・作業フォルダ（バインダー）・MCP の設定が CLI に渡り、出力が返る。設定の JSON は終わったら消す
func TestRunAgent(t *testing.T) {
	app, dir := openAgentBinder(t, "agent_run", true)
	agentHelper(t, "ok", "-p ${prompt} --mcp-config ${mcpConfig} --note ${note}")

	res, err := app.RunAgent(`見出しを "直して"`, "note", "0193", "", false, nil)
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
		Work      string   `json:"work"`
	}
	if err := ejson.Unmarshal([]byte(res.Output), &out); err != nil {
		t.Fatalf("出力が読めない: %v\n%s", err, res.Output)
	}
	// 作業の ID を環境変数で渡す（CLI が自分で記録するときの trailer に使う）
	if out.Work == "" {
		t.Errorf("%s が渡っていない", AgentWorkEnv)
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
	// MCP の設定はアプリの中の MCP（HTTP）へつなぐもの。binder-mcp は使わない
	if !strings.Contains(out.McpConfig, `"type": "http"`) || !strings.Contains(out.McpConfig, `"url": "http://127.0.0.1:`) ||
		!strings.Contains(out.McpConfig, `"Authorization": "Bearer `) || strings.Contains(out.McpConfig, "binder-mcp") {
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
	res, err := app.RunAgent("x", "", "", "", false, nil)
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
		r, err := app.runAgent("x", "", "", "", false, nil)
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

	if _, err := app.runAgent("y", "", "", "", false, nil); !errors.Is(err, ErrAgentRunning) {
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
	first := settings.GetAgents()[0]

	run := func(continued bool) string {
		t.Helper()
		res, err := app.RunAgent("x", "", "", "", continued, nil)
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
	settings.SaveAgents([]*settings.Agent{{ID: first.ID, Program: exe, Args: first.Args, ContinueArgs: "-test.run=^TestAgentHelperProcess$ -- second ${prompt}"}})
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
	if err := app.SaveAgentDirs([]settings.AgentDir{
		{Path: src, Description: " ソース\r\n2 行目 "}, {Path: " " + src + " ", Description: "後の方は捨てる"}, {Path: ""}, {Path: gone},
	}); err != nil {
		t.Fatalf("SaveAgentDirs() error: %v", err)
	}
	t.Cleanup(func() { app.SaveAgentDirs(nil) })
	got, err := app.GetAgentDirs()
	want := []settings.AgentDir{{Path: filepath.Clean(src), Description: "ソース\n2 行目"}, {Path: filepath.Clean(gone)}}
	if err != nil || !reflect.DeepEqual(got, want) {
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

	res, err := app.RunAgent("x", "", "", "", false, nil)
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
	if !strings.Contains(out.Args[0], "- "+filepath.Clean(src)+": ソース\n  2 行目") || strings.Contains(out.Args[0], "gone") {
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
	cfg := settings.GetAgents()[0]
	cfg.ContinueArgs = "${args} --continue"
	if err := settings.SaveAgents([]*settings.Agent{cfg}); err != nil {
		t.Fatal(err)
	}
	// 1 通目（続けるのは、同じエージェントとのやり取りの記録があるときだけ）
	if _, err := app.RunAgent("x", "", "", "", false, nil); err != nil {
		t.Fatalf("RunAgent() error: %v", err)
	}
	res, err := app.RunAgent("x", "", "", "", true, nil)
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
	if !strings.Contains(out.McpConfig, `"type": "http"`) {
		t.Errorf("MCP の設定が書き出されていない: %q", out.McpConfig)
	}
}

// やり取りはバインダーごとに記録し、アプリを起動し直しても（別の App でも）続けられる。「新しい会話」で消え、次は続けない
func TestAgentConversation(t *testing.T) {
	app, dir := openAgentBinder(t, "agent_conversation", true)
	other, _ := openAgentBinder(t, "agent_conversation_other", true)
	agentHelper(t, "ok", "first ${prompt}")
	cfg := settings.GetAgents()[0]
	cfg.ContinueArgs = "-test.run=^TestAgentHelperProcess$ -- second ${prompt}"
	if err := settings.SaveAgents([]*settings.Agent{cfg}); err != nil {
		t.Fatal(err)
	}

	run := func(app *App, prompt string, continued bool) string {
		t.Helper()
		res, err := app.RunAgent(prompt, "", "", "", continued, nil)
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

	if conv, err := app.GetAgentConversation(); err != nil || conv != nil {
		t.Fatalf("頼む前の GetAgentConversation() = %+v, %v", conv, err)
	}
	if got := run(app, "one", false); got != "first" {
		t.Fatalf("1 通目が %q で起動した", got)
	}
	conv, err := app.GetAgentConversation()
	if err != nil || conv == nil {
		t.Fatalf("GetAgentConversation() = %+v, %v", conv, err)
	}
	if conv.AgentID != cfg.ID || len(conv.Messages) != 2 ||
		conv.Messages[0].Role != settings.AgentRoleUser || conv.Messages[0].Text != "one" ||
		conv.Messages[1].Role != settings.AgentRoleAgent || !strings.Contains(conv.Messages[1].Text, `"args"`) {
		t.Fatalf("記録 = %+v", conv)
	}
	// 記録は頼んだ文だけ（前置きは足さない）
	if strings.Contains(conv.Messages[0].Text, "Request:") {
		t.Errorf("頼んだ文に前置きが入っている: %q", conv.Messages[0].Text)
	}

	// ほかのバインダーには出ない
	if o, err := other.GetAgentConversation(); err != nil || o != nil {
		t.Errorf("ほかのバインダーの GetAgentConversation() = %+v, %v", o, err)
	}

	// 起動し直した（別の App）あとも、記録があれば続ける
	again := New(test.LatestVersion.String())
	if _, err := again.LoadBinderReadOnly(dir); err != nil {
		t.Fatalf("LoadBinderReadOnly() error: %v", err)
	}
	t.Cleanup(func() { again.CloseBinder() })
	if got := run(again, "two", true); got != "second" {
		t.Errorf("起動し直したあとの 2 通目が %q で起動した", got)
	}
	if conv, _ := again.GetAgentConversation(); conv == nil || len(conv.Messages) != 4 || conv.Messages[2].Text != "two" {
		t.Errorf("続けたあとの記録 = %+v", conv)
	}

	// 失敗したときも記録する
	t.Setenv(agentHelperEnv, "fail")
	if _, err := again.RunAgent("three", "", "", "", true, nil); err != nil {
		t.Fatalf("RunAgent() error: %v", err)
	}
	t.Setenv(agentHelperEnv, "ok")
	conv, _ = again.GetAgentConversation()
	if conv == nil || len(conv.Messages) != 6 {
		t.Fatalf("失敗したあとの記録 = %+v", conv)
	}
	if last := conv.Messages[5]; last.ExitCode != 3 || last.ErrorOutput != "something failed" {
		t.Errorf("失敗の記録 = %+v", last)
	}

	// 「新しい会話」で消え、次は続けない（続けるつもりで呼んでも）
	if err := again.EndAgentConversation(); err != nil {
		t.Fatalf("EndAgentConversation() error: %v", err)
	}
	if conv, err := again.GetAgentConversation(); err != nil || conv != nil {
		t.Fatalf("終えたあとの GetAgentConversation() = %+v, %v", conv, err)
	}
	if got := run(again, "four", true); got != "first" {
		t.Errorf("終えたあとに %q で起動した", got)
	}
	// 無いときに終えても失敗しない
	if err := other.EndAgentConversation(); err != nil {
		t.Errorf("記録が無いときの EndAgentConversation() error: %v", err)
	}

	// 続けないで頼むと、前の記録は新しい会話で置き換わる
	if got := run(again, "five", false); got != "first" {
		t.Errorf("新しい会話が %q で起動した", got)
	}
	if conv, _ := again.GetAgentConversation(); conv == nil || len(conv.Messages) != 2 || conv.Messages[0].Text != "five" {
		t.Errorf("新しい会話の記録 = %+v", conv)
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

// バインダーごとに選んだエージェントで起動する。選んでいなければ既定。途中で替えたら続けずに起動する
func TestRunAgentBinderAgent(t *testing.T) {
	app, dir := openAgentBinder(t, "agent_select", true)
	other, _ := openAgentBinder(t, "agent_select_other", true)
	t.Setenv(agentHelperEnv, "ok")
	exe, _ := os.Executable()
	helper := func(word string) string { return "-test.run=^TestAgentHelperProcess$ -- " + word + " ${prompt}" }
	if err := settings.SaveAgents([]*settings.Agent{
		{ID: "a", Name: "A", Program: exe, Args: helper("a"), ContinueArgs: helper("a-continue")},
		{ID: "b", Name: "B", Default: true, Program: exe, Args: helper("b"), ContinueArgs: helper("b-continue")},
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { settings.SaveAgents(nil) })

	run := func(app *App, continued bool) string {
		t.Helper()
		res, err := app.RunAgent("x", "", "", "", continued, nil)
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

	// 選んでいなければ既定
	if id, err := app.GetBinderAgentID(); err != nil || id != "" {
		t.Fatalf("GetBinderAgentID() = %q, %v", id, err)
	}
	if got := app.GetBinderAgent(); got == nil || got.ID != "b" {
		t.Fatalf("GetBinderAgent() = %+v, want b", got)
	}
	if got := run(app, false); got != "b" {
		t.Errorf("既定で %q が起動した", got)
	}
	if got := run(app, true); got != "b-continue" {
		t.Errorf("続けて %q が起動した", got)
	}

	// 会話の途中で替えると、続けずに替えた先で起動する。その次からは続ける
	if err := app.SaveBinderAgentID("a"); err != nil {
		t.Fatalf("SaveBinderAgentID() error: %v", err)
	}
	if got := run(app, true); got != "a" {
		t.Errorf("替えたあとに %q が起動した（続けない）", got)
	}
	if got := run(app, true); got != "a-continue" {
		t.Errorf("替えたあとの 2 通目で %q が起動した", got)
	}

	// 選んだのはこのバインダーだけ。キーは絶対パス
	if got := other.GetBinderAgent(); got == nil || got.ID != "b" {
		t.Errorf("ほかのバインダーの GetBinderAgent() = %+v", got)
	}
	abs, _ := filepath.Abs(dir)
	if id := settings.GetBinderAgentID(filepath.Clean(abs)); id != "a" {
		t.Errorf("設定のキーが絶対パスでない: %#v", settings.Get().BinderAgents)
	}

	// 選択を消すと既定に戻る
	if err := app.SaveBinderAgentID(""); err != nil {
		t.Fatal(err)
	}
	if got := app.GetBinderAgent(); got == nil || got.ID != "b" {
		t.Errorf("消したあとの GetBinderAgent() = %+v", got)
	}
}
