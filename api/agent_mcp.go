package api

import (
	"binder/log"
	"binder/mcptool"

	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	ejson "encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/xerrors"
)

// アプリの中の MCP（_docs/ai-editing.md の「アプリの中の MCP」）。
//
// AI アシスタントが binder-mcp（exe）に頼らないよう、RunAgent の間だけ、アプリの中で MCP のサーバを立てる。
// ツールの中身は binder-mcp と同じ mcptool。つなぎ方だけが違い、こちらは Streamable HTTP（127.0.0.1・その都度のポート・トークン）。
// 会話の間は画面が読み取り専用で開いていて、書くのはここだけ（形 B の「開いたまま書かせる」にはしない）。

// AgentToolName は、アプリの中の MCP がバインダーを開くときの「開いている」印の持ち主の名前（binder-open.json の tool）。
// 画面（持ち主は空）と別の名前にして、同じプロセスの中でも、会話の間に画面が書ける形で開かないようにする（fs.AcquireOpenAs）。
// 画面では「AI アシスタント」と出す（openedElsewhereError）
const AgentToolName = "binder-ai-assistant"

// agentMcpPath は待ち受けるパス
const agentMcpPath = "/mcp"

// agentMCP は RunAgent の間だけ動く MCP のサーバ
type agentMCP struct {
	m     *mcptool.Manager
	srv   *http.Server
	url   string
	token string
	done  chan struct{}
}

// startAgentMCP は、dir を既定のバインダーにして MCP のサーバを立てる。close で止める。
// version はこのアプリの版（移行が要るバインダー・新しすぎるバインダーを断る）。空なら確かめない。
// work は記録に添える作業の ID（RunAgent ごとに 1 つ。CLI に渡す AgentWorkEnv と同じ）。空なら開くたびに作る。
func startAgentMCP(version, dir, work string) (*agentMCP, error) {

	token, err := newAgentToken()
	if err != nil {
		return nil, xerrors.Errorf("newAgentToken() error: %w", err)
	}

	// 1 回の RunAgent を 1 つの作業にする（_docs/ai-editing.md の穴 4）。途中でバインダーを開き直しても同じ ID
	m, err := mcptool.NewManager(mcptool.Options{AppVersion: version, DefaultBinder: dir, Tool: AgentToolName, Work: work})
	if err != nil {
		return nil, xerrors.Errorf("mcptool.NewManager() error: %w", err)
	}

	server := mcp.NewServer(&mcp.Implementation{Name: agentMcpServerName, Version: version}, &mcp.ServerOptions{
		Instructions: mcptool.Instructions,
	})
	mcptool.Register(server, m)

	// DNS rebinding（127.0.0.1 に来た localhost 以外の Host）は SDK が既定で断る
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	mux := http.NewServeMux()
	mux.Handle(agentMcpPath, agentAuth(token, http.NewCrossOriginProtection().Handler(h)))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		m.Close()
		return nil, xerrors.Errorf("net.Listen() error: %w", err)
	}

	s := &agentMCP{
		m:     m,
		srv:   &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second},
		url:   "http://" + ln.Addr().String() + agentMcpPath,
		token: token,
		done:  make(chan struct{}),
	}
	go func() {
		defer close(s.done)
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Warnf("AI アシスタントの MCP が止まりました:\n%+v", err)
		}
	}()
	log.Info("AI アシスタントの MCP を始めました", "url", s.url, "binder", dir)
	return s, nil
}

// close は待ち受けをやめ、開いているバインダーを閉じる（記録されていない変更を記録し、ロックを外す。binder-mcp が終わるときと同じ）。
func (s *agentMCP) close() {
	// つながったまま（ストリームを開いたまま）の CLI がいても待たずに切る。CLI はもう終わっている
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.srv.Shutdown(ctx); err != nil {
		s.srv.Close()
	}
	<-s.done
	s.m.Close()
	log.Info("AI アシスタントの MCP を終えました", "url", s.url)
}

// agentAuth は、Authorization: Bearer <token> が無い呼び出しを断る。
// 待ち受けは 127.0.0.1 だけだが、同じ PC のほかのプログラムからつながれないようにする。
func agentAuth(token string, next http.Handler) http.Handler {
	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("Authorization"))
		if subtle.ConstantTimeCompare(got, want) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// newAgentToken は推測できないトークンを作る。
func newAgentToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", xerrors.Errorf("rand.Read() error: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// writeAgentMcpConfig は、アプリの中の MCP につなぐ設定の JSON を一時フォルダに書き出し、そのパスを返す。
// 形は Claude Code の --mcp-config と同じ（mcpServers → 名前 → type / url / headers）。
// トークンが入るので、呼んだ側が終わったら消す。
func writeAgentMcpConfig(url, token string) (string, error) {
	conf := map[string]any{
		"mcpServers": map[string]any{
			agentMcpServerName: map[string]any{
				"type": "http",
				"url":  url,
				"headers": map[string]string{
					"Authorization": "Bearer " + token,
				},
			},
		},
	}
	data, err := ejson.MarshalIndent(conf, "", "  ")
	if err != nil {
		return "", xerrors.Errorf("json.MarshalIndent() error: %w", err)
	}

	tmpDir := filepath.Join(os.TempDir(), "binder")
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		return "", xerrors.Errorf("os.MkdirAll() error: %w", err)
	}
	f, err := os.CreateTemp(tmpDir, "agent-mcp-*.json")
	if err != nil {
		return "", xerrors.Errorf("os.CreateTemp() error: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", xerrors.Errorf("Write() error: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", xerrors.Errorf("Close() error: %w", err)
	}
	return f.Name(), nil
}
