package api

import (
	"binder"
	"binder/api/json"
	"binder/log"
	"binder/settings"

	"bytes"
	ejson "encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/xerrors"
)

// Binder から頼む（_docs/ai-editing.md の「Binder から頼む」）。
//
// 画面で頼まれたら、フロントが未記録の変更を記録し、バインダーを読み取り専用で開き直して（ロックを外して）から RunAgent を呼ぶ。
// RunAgent は設定のコマンド（外のエージェントの CLI）を起動し、終わるまで待つ。CLI は binder-mcp でバインダーを書く。
// 終わったらフロントが書ける形で開き直し、外部の記録の知らせ（TakeDoctorReport）で結果を知らせる。

// 引数の中で置き換える印
const (
	agentPromptMark    = "${prompt}"
	agentBinderMark    = "${binder}"
	agentNoteMark      = "${note}"
	agentSelectionMark = "${selection}"
	agentMcpConfigMark = "${mcpConfig}"
	// agentDirMark を含む引数は、読ませるフォルダの数だけ繰り返す（無ければ消す）。例: --add-dir=${dir}
	agentDirMark = "${dir}"
	// agentArgsMark は続けるときの引数の中で、いつもの引数（Args）に置き換える。例: ${args} --continue
	agentArgsMark = "${args}"
)

// agentMcpServerName は、書き出す MCP の設定でのサーバの名前。
// Claude Code なら、ツールは mcp__binder__* になり、--allowedTools "mcp__binder" で許可できる
const agentMcpServerName = "binder"

var (
	// ErrAgentNotSet はエージェントのコマンドが設定されていないときのエラー
	ErrAgentNotSet = errors.New("agent program is not set")
	// ErrAgentMcpNotSet は引数に ${mcpConfig} があるのに binder-mcp のパスが設定されていないときのエラー
	ErrAgentMcpNotSet = errors.New("binder-mcp path is not set")
	// ErrAgentRunning はエージェントがもう動いているときのエラー（同時に 1 つだけ）
	ErrAgentRunning = errors.New("agent is already running")
	// ErrAgentNotHandedOver はバインダーを読み取り専用にしていない（ロックを持ったまま）ときのエラー。
	// このまま起動すると binder-mcp は読むだけになり、書く依頼を断る
	ErrAgentNotHandedOver = errors.New("binder is not handed over (open it read-only first)")
)

// agentRun は動いているエージェント
type agentRun struct {
	cmd     *exec.Cmd
	stopped bool
}

// agentState は App が持つ、動いているエージェントの状態
type agentState struct {
	mu  sync.Mutex
	run *agentRun
}

// GetAgent はエージェントの設定を返す。
func (a *App) GetAgent() *settings.Agent {
	defer log.PrintTrace(log.Func("GetAgent()"))
	return settings.GetAgent()
}

// SaveAgent はエージェントの設定を保存する。
func (a *App) SaveAgent(ag *settings.Agent) error {
	defer log.PrintTrace(log.Func("SaveAgent()"))
	if err := settings.SaveAgent(ag); err != nil {
		log.PrintStackTrace(err)
		return userError(err)
	}
	return nil
}

// RunAgent は設定のコマンドを起動し、終わるまで待って出力を返す。
// prompt は頼んだこと、mode と id は開いているノート・図（無ければ空）、selection は選んでいる範囲の文。
// continued は同じ会話の 2 通目からか（続けるときの引数が設定されていれば、それで起動する）。
// 開いているバインダーを読み取り専用にしてから呼ぶ（ErrAgentNotHandedOver）。
// StopAgent で止めたときも、エラーではなく Stopped を立てた結果を返す。
func (a *App) RunAgent(prompt, mode, id, selection string, continued bool) (*json.AgentResult, error) {
	defer log.PrintTrace(log.Func("RunAgent()"))

	res, err := a.runAgent(prompt, mode, id, selection, continued)
	if err != nil {
		log.PrintStackTrace(err)
		return nil, agentError(err)
	}
	return res, nil
}

func (a *App) runAgent(prompt, mode, id, selection string, continued bool) (*json.AgentResult, error) {

	if a.current == nil || a.current.Dir() == "" {
		return nil, xerrors.Errorf("binder is not opened")
	}
	if !a.current.ReadOnly() {
		return nil, ErrAgentNotHandedOver
	}
	// 作業フォルダもバインダーにするので、相対パスのままだと -binder が作業フォルダから見てずれる
	dir, err := filepath.Abs(a.current.Dir())
	if err != nil {
		return nil, xerrors.Errorf("filepath.Abs() error: %w", err)
	}

	cfg := settings.GetAgent()
	if strings.TrimSpace(cfg.Program) == "" {
		return nil, ErrAgentNotSet
	}

	argsStr := cfg.Args
	tokens := splitArgs(cfg.Args)
	if continued && strings.TrimSpace(cfg.ContinueArgs) != "" {
		tokens = continueTokens(cfg.ContinueArgs, cfg.Args)
		argsStr = strings.Join(tokens, " ")
	}

	// MCP の設定の JSON は、引数で使うときだけ書き出す
	mcpConfig := ""
	if strings.Contains(argsStr, agentMcpConfigMark) {
		p, err := writeAgentMcpConfig(cfg.McpPath, dir)
		if err != nil {
			return nil, xerrors.Errorf("writeAgentMcpConfig() error: %w", err)
		}
		defer os.Remove(p)
		mcpConfig = p
	}

	dirs := existingDirs(settings.GetAgentDirs(dir))

	args := agentArgs(tokens, agentValues{
		prompt:    agentPrompt(prompt, dir, mode, id, selection, dirs),
		binder:    dir,
		note:      id,
		selection: selection,
		mcpConfig: mcpConfig,
		dirs:      dirs,
	})

	cmd := exec.Command(cfg.Program, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	setAgentProcAttr(cmd)

	run := &agentRun{cmd: cmd}
	a.agent.mu.Lock()
	if a.agent.run != nil {
		a.agent.mu.Unlock()
		return nil, ErrAgentRunning
	}
	if err := cmd.Start(); err != nil {
		a.agent.mu.Unlock()
		return nil, xerrors.Errorf("command start error: %w", err)
	}
	a.agent.run = run
	a.agent.mu.Unlock()

	log.Info("RunAgent: 起動しました", "program", cfg.Program, "pid", cmd.Process.Pid, "binder", dir)
	waitErr := cmd.Wait()

	a.agent.mu.Lock()
	a.agent.run = nil
	stopped := run.stopped
	a.agent.mu.Unlock()

	code := 0
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	log.Info("RunAgent: 終わりました", "exitCode", code, "stopped", stopped)

	var exitErr *exec.ExitError
	if waitErr != nil && !errors.As(waitErr, &exitErr) {
		// 終了コード以外の失敗（出力の読み取りなど）
		return nil, xerrors.Errorf("command wait error: %w", waitErr)
	}

	return &json.AgentResult{
		Output:      stdout.String(),
		ErrorOutput: stderr.String(),
		ExitCode:    code,
		Stopped:     stopped,
	}, nil
}

// StopAgent は動いているエージェントを止める（子の binder-mcp も一緒に止める）。動いていなければ何もしない。
func (a *App) StopAgent() error {
	defer log.PrintTrace(log.Func("StopAgent()"))

	a.agent.mu.Lock()
	run := a.agent.run
	if run != nil {
		run.stopped = true
	}
	a.agent.mu.Unlock()
	if run == nil || run.cmd.Process == nil {
		return nil
	}
	if err := killAgentTree(run.cmd.Process); err != nil {
		log.PrintStackTrace(err)
		return userError(err)
	}
	return nil
}

// agentValues は引数で置き換える値
type agentValues struct {
	prompt    string
	binder    string
	note      string
	selection string
	mcpConfig string
	// dirs は読ませるフォルダ（${dir}）
	dirs []string
}

// agentArgs は、分けた引数の中の印を置き換える。
// 分けてから置き換えるので、頼んだ文に空白や引用符があっても 1 つの引数のまま渡る（シェルも通さない）。
// ${dir} を含む引数は、読ませるフォルダの数だけ繰り返す（フォルダが無ければその引数を消す）。
func agentArgs(tokens []string, v agentValues) []string {
	r := strings.NewReplacer(
		agentPromptMark, v.prompt,
		agentBinderMark, v.binder,
		agentNoteMark, v.note,
		agentSelectionMark, v.selection,
		agentMcpConfigMark, v.mcpConfig,
	)
	args := make([]string, 0, len(tokens))
	for _, t := range tokens {
		if strings.Contains(t, agentDirMark) {
			for _, d := range v.dirs {
				args = append(args, r.Replace(strings.ReplaceAll(t, agentDirMark, d)))
			}
			continue
		}
		args = append(args, r.Replace(t))
	}
	return args
}

// continueTokens は、続けるときの引数を分け、${args} だけの語をいつもの引数の語に展開する
// （「${args} --continue」と書けば、いつもの引数を直したときに一緒に変わる）。
// ${args} がほかの文字とくっついていれば、いつもの引数をそのままの文字で入れる。
func continueTokens(continueArgs, args string) []string {
	var tokens []string
	for _, t := range splitArgs(continueArgs) {
		switch {
		case t == agentArgsMark:
			tokens = append(tokens, splitArgs(args)...)
		case strings.Contains(t, agentArgsMark):
			tokens = append(tokens, strings.ReplaceAll(t, agentArgsMark, args))
		default:
			tokens = append(tokens, t)
		}
	}
	return tokens
}

// existingDirs は、フォルダとして今あるものだけを返す（消したフォルダを渡して CLI が起動に失敗しないように）。
func existingDirs(dirs []string) []string {
	var rtn []string
	for _, d := range dirs {
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			rtn = append(rtn, d)
		} else {
			log.Warn("RunAgent: 読ませるフォルダがありません", "dir", d)
		}
	}
	return rtn
}

// GetAgentDirs は、開いているバインダーでエージェントへ読ませるフォルダを返す（アプリの設定にバインダーごとに持つ）。
func (a *App) GetAgentDirs() ([]string, error) {
	defer log.PrintTrace(log.Func("GetAgentDirs()"))
	key, err := a.agentBinderKey()
	if err != nil {
		return nil, userError(err)
	}
	return settings.GetAgentDirs(key), nil
}

// SaveAgentDirs は、開いているバインダーでエージェントへ読ませるフォルダを保存する。同じフォルダは 1 つにまとめる。
// 読み取り専用で開いていても保存できる（アプリの設定に書く。会話の途中で足せるように）。
func (a *App) SaveAgentDirs(dirs []string) error {
	defer log.PrintTrace(log.Func("SaveAgentDirs()"))
	key, err := a.agentBinderKey()
	if err != nil {
		return userError(err)
	}
	var list []string
	seen := map[string]bool{}
	for _, d := range dirs {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		d = filepath.Clean(d)
		if seen[strings.ToLower(d)] {
			continue
		}
		seen[strings.ToLower(d)] = true
		list = append(list, d)
	}
	if err := settings.SaveAgentDirs(key, list); err != nil {
		log.PrintStackTrace(err)
		return userError(err)
	}
	return nil
}

// agentBinderKey は、読ませるフォルダをアプリの設定に持つときのキー（開いているバインダーの絶対パス）。
func (a *App) agentBinderKey() (string, error) {
	if a.current == nil || a.current.Dir() == "" {
		return "", xerrors.Errorf("binder is not opened: %w", binder.EmptyError)
	}
	dir, err := filepath.Abs(a.current.Dir())
	if err != nil {
		return "", xerrors.Errorf("filepath.Abs() error: %w", err)
	}
	return filepath.Clean(dir), nil
}

// agentPrompt は、頼んだ文の前に、どのバインダーのどこを見ているかを足す。
// 外のチャット欄と違い、画面で開いているノートや選んでいる範囲を「このノート」「ここ」で指せるようにする。
// モデルが読むので英語で書く（返事はモデルがユーザの言葉でする）。
func agentPrompt(prompt, dir, mode, id, selection string, dirs []string) string {
	var b strings.Builder
	// Binder は頼む前に読み取り専用で開き直してロックを外している。書いてよいことを伝えないと、
	// サーバの説明（Binder で開いていたら閉じてもらう）から、ツールを呼ぶ前に閉じてくれと頼んでしまう
	b.WriteString("The user is asking from the Binder app.\n")
	b.WriteString("For this request, Binder has handed the binder over to you (it is open read-only in the app), so you can read and change it with the binder tools. Do not ask the user to close it.\n")
	fmt.Fprintf(&b, "Binder: %s\n", dir)
	if id != "" {
		kind := mode
		if kind == "" {
			kind = "note"
		}
		fmt.Fprintf(&b, "Open %s ID: %s\n", kind, id)
	}
	if strings.TrimSpace(selection) != "" {
		fmt.Fprintf(&b, "Selected text in it:\n\"\"\"\n%s\n\"\"\"\n", selection)
	}
	// 読ませるフォルダ。バインダーの外なので、ファイルを読むツールで読む（書くのは許していない）
	if len(dirs) > 0 {
		b.WriteString("You may also read these folders outside the binder for reference (read only; do not change files there):\n")
		for _, d := range dirs {
			fmt.Fprintf(&b, "- %s\n", d)
		}
	}
	b.WriteString("\nRequest:\n")
	b.WriteString(prompt)
	return b.String()
}

// writeAgentMcpConfig は、binder-mcp を開いているバインダーで起動する MCP の設定の JSON を一時フォルダに書き出し、そのパスを返す。
// 形は Claude Desktop / Claude Code の --mcp-config と同じ（mcpServers → 名前 → command / args）。
func writeAgentMcpConfig(mcpPath, dir string) (string, error) {
	if strings.TrimSpace(mcpPath) == "" {
		return "", ErrAgentMcpNotSet
	}
	conf := map[string]any{
		"mcpServers": map[string]any{
			agentMcpServerName: map[string]any{
				"command": mcpPath,
				"args":    []string{"-binder", dir},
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

// splitArgs は、空白区切りでダブルクォートの中を 1 つの引数にして分ける（外部エディタの引数と同じ書き方）。
// 空のクォート（""）は空の引数にする。
func splitArgs(v string) []string {
	parts := strings.Split(v, "\"")
	var result []string
	for i, part := range parts {
		if i%2 == 0 {
			result = append(result, strings.Fields(part)...)
		} else {
			result = append(result, part)
		}
	}
	return result
}

// agentError はエージェントのエラーをユーザ向けにする。
func agentError(err error) error {
	switch {
	case errors.Is(err, ErrAgentNotSet):
		return Wrap(err, tOr("go.error.agentNotSet", "No program is set for the AI Assistant. Set it in the app settings"))
	case errors.Is(err, ErrAgentMcpNotSet):
		return Wrap(err, tOr("go.error.agentMcpNotSet", "The arguments use ${mcpConfig}, but the binder-mcp path is not set."))
	case errors.Is(err, ErrAgentRunning):
		return Warning(err, tOr("go.error.agentRunning", "The AI Assistant is already running"))
	case errors.Is(err, ErrAgentNotHandedOver):
		return Wrap(err, tOr("go.error.agentNotHandedOver", "The binder is still open for editing, so it cannot be handed to the AI Assistant"))
	}
	var execErr *exec.Error
	if errors.As(err, &execErr) || errors.Is(err, os.ErrNotExist) {
		return Wrap(err, tOr("go.error.agentStart", "The AI Assistant program could not be started. Check the app settings"))
	}
	return userError(err)
}
