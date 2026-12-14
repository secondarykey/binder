package api

import (
	"binder"
	"binder/fs"

	"context"
	ejson "encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// アプリの中の MCP（agent_mcp.go）のテスト。

// headerTransport は、すべての呼び出しにヘッダを足す（CLI が MCP の設定の headers を付けるのと同じ）
type headerTransport struct {
	header map[string]string
}

func (h *headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for k, v := range h.header {
		r.Header.Set(k, v)
	}
	return http.DefaultTransport.RoundTrip(r)
}

// connectAgentMCP は url に header を付けてつなぐ。
func connectAgentMCP(ctx context.Context, url string, header map[string]string) (*mcp.ClientSession, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "agent-test", Version: "test"}, nil)
	return client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             url,
		HTTPClient:           &http.Client{Transport: &headerTransport{header: header}},
		MaxRetries:           -1,
		DisableStandaloneSSE: true,
	}, nil)
}

// callText はツールを呼び、結果の文を返す。ツールのエラーもエラーにする。
func callText(ctx context.Context, cs *mcp.ClientSession, name string, args map[string]any) (string, error) {
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "", fmt.Errorf("CallTool(%s) error: %w", name, err)
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	if res.IsError {
		return "", fmt.Errorf("%s failed: %s", name, sb.String())
	}
	return sb.String(), nil
}

// agentHelperMCP は、CLI の代わりのプロセスで、--mcp-config の設定を読んでアプリの中の MCP につなぎ、ノートを作って記録する。
func agentHelperMCP(args []string) (string, error) {
	var path string
	for i, a := range args {
		if a == "--mcp-config" && i+1 < len(args) {
			path = args[i+1]
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("ReadFile(%s) error: %w", path, err)
	}
	var conf struct {
		McpServers map[string]struct {
			Type    string            `json:"type"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := ejson.Unmarshal(data, &conf); err != nil {
		return "", fmt.Errorf("Unmarshal() error: %w", err)
	}
	s := conf.McpServers[agentMcpServerName]

	ctx := context.Background()
	cs, err := connectAgentMCP(ctx, s.URL, s.Headers)
	if err != nil {
		return "", fmt.Errorf("connect error: %w", err)
	}
	defer cs.Close()

	if _, err := callText(ctx, cs, "create_note", map[string]any{"name": "From the assistant", "text": "written by the assistant"}); err != nil {
		return "", err
	}
	// 本文は記録まで未記録なので、record で記録する
	return callText(ctx, cs, "record", map[string]any{"message": "AI アシスタントでノートを作りました"})
}

// RunAgent の間だけアプリの中の MCP が立ち、CLI はそこへつないで書ける。
// 終わったら待ち受けが閉じてロックが外れ、書ける形で開き直すと「ほかで記録されています」と知らされる
func TestRunAgentMCP(t *testing.T) {
	app, dir := openAgentBinder(t, "agent_mcp_run", true)
	agentHelper(t, "mcp", "-p ${prompt} --mcp-config ${mcpConfig}")

	res, err := app.RunAgent("ノートを作って", "", "", "", false, nil)
	if err != nil {
		t.Fatalf("RunAgent() error: %v", err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("CLI が失敗した: code=%d stderr=%s", res.ExitCode, res.ErrorOutput)
	}
	var out struct {
		Mcp  string `json:"mcp"`
		Work string `json:"work"`
	}
	if err := ejson.Unmarshal([]byte(res.Output), &out); err != nil {
		t.Fatalf("出力が読めない: %v\n%s", err, res.Output)
	}
	if out.Mcp == "" {
		t.Fatalf("record の結果が無い: %s", res.Output)
	}

	if opened, err := fs.IsOpenedElsewhere(dir); err != nil || opened {
		t.Fatalf("終わったあともロックが残っている: %v %v", opened, err)
	}

	if _, err := app.LoadBinder(dir); err != nil {
		t.Fatalf("書ける形で開き直せない: %v", err)
	}
	report, err := app.TakeDoctorReport()
	if err != nil {
		t.Fatalf("TakeDoctorReport() error: %v", err)
	}
	if report == nil || report.External == nil || report.External.Count < 1 {
		t.Fatalf("AI アシスタントの記録が知らされない: %+v", report)
	}
	found := false
	for _, c := range report.External.Commits {
		if strings.Contains(c.Message, "AI アシスタントでノートを作りました") {
			found = true
		}
	}
	if !found {
		t.Errorf("record の記録が知らせに無い: %+v", report.External.Commits)
	}

	// MCP の記録には、CLI に環境変数で渡したのと同じ作業の ID が付く（CLI が自分で記録しても同じ行にまとまる）
	history, err := app.GetOverallHistory(1, 0)
	if err != nil || len(history.Entries) == 0 {
		t.Fatalf("GetOverallHistory() = %+v, %v", history, err)
	}
	if out.Work == "" || history.Entries[0].Work != out.Work {
		t.Errorf("作業の ID = %q, CLI に渡した ID = %q", history.Entries[0].Work, out.Work)
	}
}

// トークンが無い・違う呼び出しと、ブラウザからのクロスオリジンの呼び出しは断る
func TestAgentMCPAuth(t *testing.T) {
	app, dir := openAgentBinder(t, "agent_mcp_auth", true)
	_ = app
	srv, err := startAgentMCP("", dir, "")
	if err != nil {
		t.Fatalf("startAgentMCP() error: %v", err)
	}
	defer srv.close()

	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`
	post := func(header map[string]string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.url, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		for k, v := range header {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	if code := post(nil); code != http.StatusUnauthorized {
		t.Errorf("トークンなし = %d, want 401", code)
	}
	if code := post(map[string]string{"Authorization": "Bearer wrong"}); code != http.StatusUnauthorized {
		t.Errorf("違うトークン = %d, want 401", code)
	}
	good := map[string]string{"Authorization": "Bearer " + srv.token}
	if code := post(good); code != http.StatusOK {
		t.Errorf("正しいトークン = %d, want 200", code)
	}
	cross := map[string]string{"Authorization": "Bearer " + srv.token, "Origin": "http://example.com", "Sec-Fetch-Site": "cross-site"}
	if code := post(cross); code != http.StatusForbidden {
		t.Errorf("クロスオリジン = %d, want 403", code)
	}
}

// AI アシスタントが書いている間は、同じプロセスの中でも画面が書ける形で開けない（ロックの持ち主が違う）。
// 鍵のボタンが見る IsOpenedElsewhere も「ほかで開いている」と答える。止めたら外れる
func TestAgentMCPLocksScreen(t *testing.T) {
	app, dir := openAgentBinder(t, "agent_mcp_lock", true)
	srv, err := startAgentMCP("", dir, "")
	if err != nil {
		t.Fatalf("startAgentMCP() error: %v", err)
	}
	closed := false
	defer func() {
		if !closed {
			srv.close()
		}
	}()

	ctx := context.Background()
	cs, err := connectAgentMCP(ctx, srv.url, map[string]string{"Authorization": "Bearer " + srv.token})
	if err != nil {
		t.Fatalf("connect error: %v", err)
	}
	if _, err := callText(ctx, cs, "create_note", map[string]any{"name": "locked", "text": "x"}); err != nil {
		t.Fatal(err)
	}
	cs.Close()

	if opened, err := fs.IsOpenedElsewhere(dir); err != nil || !opened {
		t.Errorf("書いている間に IsOpenedElsewhere = %v %v, want true", opened, err)
	}
	_, err = binder.Load(dir)
	var oe *fs.OpenedElsewhereError
	if !errors.As(err, &oe) || oe.Info == nil || oe.Info.Tool != AgentToolName {
		t.Fatalf("書いている間に binder.Load = %v, want ErrOpenedElsewhere (tool %s)", err, AgentToolName)
	}
	if _, err := app.LoadBinder(dir); err == nil {
		t.Fatalf("書いている間に LoadBinder が開けた")
	}

	srv.close()
	closed = true
	if opened, err := fs.IsOpenedElsewhere(dir); err != nil || opened {
		t.Errorf("止めたあとに IsOpenedElsewhere = %v %v, want false", opened, err)
	}
	b, err := binder.Load(dir)
	if err != nil {
		t.Fatalf("止めたあとに開けない: %v", err)
	}
	b.Close()
}

// 画面が書ける形で開いている（渡していない）バインダーは、アプリの中の MCP が開けず、書く依頼を断る
func TestAgentMCPRefusesScreenBinder(t *testing.T) {
	_, dir := openAgentBinder(t, "agent_mcp_screen", false)
	srv, err := startAgentMCP("", dir, "")
	if err != nil {
		t.Fatalf("startAgentMCP() error: %v", err)
	}
	defer srv.close()

	ctx := context.Background()
	cs, err := connectAgentMCP(ctx, srv.url, map[string]string{"Authorization": "Bearer " + srv.token})
	if err != nil {
		t.Fatalf("connect error: %v", err)
	}
	defer cs.Close()
	if _, err := callText(ctx, cs, "create_note", map[string]any{"name": "x", "text": "x"}); err == nil || !strings.Contains(err.Error(), "open in Binder") {
		t.Fatalf("画面が開いているのに書けた: %v", err)
	}
}
