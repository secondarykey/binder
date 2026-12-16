package api

import (
	"binder"
	"binder/api/json"
	"binder/log"
	"binder/settings"

	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/xerrors"
)

// Binder から頼む（_docs/ai-editing.md の「Binder から頼む」）。
//
// 画面で頼まれたら、フロントが未記録の変更を記録し、バインダーを読み取り専用で開き直して（ロックを外して）から RunAgent を呼ぶ。
// RunAgent は設定のコマンド（外のエージェントの CLI）を起動し、終わるまで待つ。
// CLI は、その間だけアプリの中で立てる MCP（agent_mcp.go。binder-mcp と同じツール）でバインダーを書く。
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

// AgentWorkEnv は、起動する CLI に作業の ID（_docs/ai-editing.md の穴 4）を渡す環境変数。
// CLI（binder-organize スキル）が自分で git commit するとき、trailer の Binder-Work にこの値を使う。
// アプリの中の MCP の記録にも同じ ID が付くので、1 回の頼みの記録が履歴で 1 行にまとまる
const AgentWorkEnv = "BINDER_WORK"

// agentMcpServerName は、書き出す MCP の設定でのサーバの名前。
// Claude Code なら、ツールは mcp__binder__* になり、--allowedTools "mcp__binder" で許可できる
const agentMcpServerName = "binder"

var (
	// ErrAgentNotSet はエージェントのコマンドが設定されていないときのエラー
	ErrAgentNotSet = errors.New("agent program is not set")
	// ErrAgentRunning はエージェントがもう動いているときのエラー（同時に 1 つだけ）
	ErrAgentRunning = errors.New("agent is already running")
	// ErrAgentNotHandedOver はバインダーを読み取り専用にしていない（ロックを持ったまま）ときのエラー。
	// このまま起動すると、アプリの中の MCP は画面とロックの持ち主が違うので開けず、書く依頼を断る
	ErrAgentNotHandedOver = errors.New("binder is not handed over (open it read-only first)")
)

// agentRun は動いているエージェント
type agentRun struct {
	cmd     *exec.Cmd
	stopped bool
}

// agentState は App が持つ、動いているエージェントの状態。
// 会話を続けているエージェントは、やり取りの記録（settings.AgentConversation）に持つ（ウィンドウを閉じても、起動し直しても続けられるように）
type agentState struct {
	mu  sync.Mutex
	run *agentRun
}

// GetAgents はエージェントの一覧を返す（アプリの設定）。
func (a *App) GetAgents() []*settings.Agent {
	defer log.PrintTrace(log.Func("GetAgents()"))
	return settings.GetAgents()
}

// SaveAgents はエージェントの一覧を保存する。ID が空のもの（足したもの）には付ける。
func (a *App) SaveAgents(list []*settings.Agent) error {
	defer log.PrintTrace(log.Func("SaveAgents()"))
	if err := settings.SaveAgents(list); err != nil {
		log.PrintStackTrace(err)
		return userError(err)
	}
	return nil
}

// GetBinderAgentID は、開いているバインダーで使うと選んだエージェントの ID を返す。選んでいなければ空（既定を使う）。
func (a *App) GetBinderAgentID() (string, error) {
	defer log.PrintTrace(log.Func("GetBinderAgentID()"))
	key, err := a.agentBinderKey()
	if err != nil {
		return "", userError(err)
	}
	return settings.GetBinderAgentID(key), nil
}

// SaveBinderAgentID は、開いているバインダーで使うエージェントを保存する。空なら既定を使う。
// 読み取り専用で開いていても保存できる（アプリの設定に書く）。
func (a *App) SaveBinderAgentID(id string) error {
	defer log.PrintTrace(log.Func("SaveBinderAgentID()", id))
	key, err := a.agentBinderKey()
	if err != nil {
		return userError(err)
	}
	if err := settings.SaveBinderAgentID(key, id); err != nil {
		log.PrintStackTrace(err)
		return userError(err)
	}
	return nil
}

// GetBinderAgent は、開いているバインダーで使うエージェントを返す（選んだもの → 既定 → 先頭）。
// 1 つも無ければ nil。バインダーを開いていなければ既定を返す。
func (a *App) GetBinderAgent() *settings.Agent {
	defer log.PrintTrace(log.Func("GetBinderAgent()"))
	key, err := a.agentBinderKey()
	if err != nil {
		key = ""
	}
	return settings.ResolveAgent(key)
}

// RunAgent は設定のコマンドを起動し、終わるまで待って出力を返す。
// prompt は頼んだこと、mode と id は開いているノート・図（無ければ空）、selection は選んでいる範囲の文。
// continued は同じ会話の 2 通目からか（続けるときの引数が設定されていれば、それで起動する）。
// 起動するのは、開いているバインダーで使うエージェント（settings.ResolveAgent）。
// やり取りの記録が無いか、記録のエージェントと違うものなら続けずに起動する（替えた先の CLI の「続ける」は、その CLI の別の会話に続いてしまう）。
// 頼んだ文と結果は、バインダーごとのやり取りの記録に足す（続けないときは新しい記録にする）。GetAgentConversation で読める。
// 開いているバインダーを読み取り専用にしてから呼ぶ（ErrAgentNotHandedOver）。
// StopAgent で止めたときも、エラーではなく Stopped を立てた結果を返す。
// 引数に ${mcpConfig} があれば、起動の前にアプリの中の MCP を立て、そこへつなぐ設定を渡す。CLI が終わったら止める。
// files はこの 1 通に添付したファイル（AttachAgentFiles・AttachAgentData で写したもののパス）。前置きに並べ、
// 写したフォルダを ${dir} に足す（前の 1 通に添付したものも続けて読めるように、フォルダに何かあれば毎回足す）。
func (a *App) RunAgent(prompt, mode, id, selection string, continued bool, files []string) (*json.AgentResult, error) {
	defer log.PrintTrace(log.Func("RunAgent()"))

	res, err := a.runAgent(prompt, mode, id, selection, continued, files)
	if err != nil {
		log.PrintStackTrace(err)
		return nil, agentError(err)
	}
	return res, nil
}

func (a *App) runAgent(prompt, mode, id, selection string, continued bool, files []string) (*json.AgentResult, error) {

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

	key := filepath.Clean(dir)
	cfg := settings.ResolveAgent(key)
	if cfg == nil || strings.TrimSpace(cfg.Program) == "" {
		return nil, ErrAgentNotSet
	}

	conv, err := settings.GetAgentConversation(key)
	if err != nil {
		// 読めない記録は捨てて、新しい会話にする（頼むことは止めない）
		log.PrintStackTrace(err)
		conv = nil
	}
	if continued && (conv == nil || conv.AgentID != cfg.ID) {
		log.Info("RunAgent: 続けている会話の記録が無いか、使うエージェントが替わったので、新しい会話で起動します", "agent", cfg.ID)
		continued = false
	}
	filesDir := settings.AgentFilesDirPath(key)
	files = agentFiles(filesDir, files)
	if !continued {
		conv = &settings.AgentConversation{AgentID: cfg.ID}
		// 前の会話の添付は、新しい会話の CLI には読ませない（この 1 通の添付だけを残す）
		pruneAgentFiles(filesDir, files)
	}

	argsStr := cfg.Args
	tokens := splitArgs(cfg.Args)
	if continued && strings.TrimSpace(cfg.ContinueArgs) != "" {
		tokens = continueTokens(cfg.ContinueArgs, cfg.Args)
		argsStr = strings.Join(tokens, " ")
	}

	// 同時に 1 つだけ。MCP を立てる前に見る（動いている MCP とロックを取り合わないように）
	a.agent.mu.Lock()
	running := a.agent.run != nil
	a.agent.mu.Unlock()
	if running {
		return nil, ErrAgentRunning
	}

	// 1 回の頼みを 1 つの作業にする（_docs/ai-editing.md の穴 4）。アプリの中の MCP の記録と、
	// CLI が自分で git commit する記録（binder-organize スキル）に同じ ID を添えて、履歴で 1 行にまとめる
	work := binder.NewWorkID()

	// MCP は、引数で使うときだけ立てる。設定の JSON にはその URL とトークンを書く
	mcpConfig := ""
	if strings.Contains(argsStr, agentMcpConfigMark) {
		version := ""
		if a.version != nil {
			version = a.version.String()
		}
		srv, err := startAgentMCP(version, dir, work)
		if err != nil {
			return nil, xerrors.Errorf("startAgentMCP() error: %w", err)
		}
		defer srv.close()
		p, err := writeAgentMcpConfig(srv.url, srv.token)
		if err != nil {
			return nil, xerrors.Errorf("writeAgentMcpConfig() error: %w", err)
		}
		defer os.Remove(p)
		mcpConfig = p
	}

	dirs := existingDirs(settings.GetAgentDirs(dir))
	dirPaths := agentDirPaths(dirs)
	if hasEntries(filesDir) {
		dirPaths = append(dirPaths, filesDir)
	}

	args := agentArgs(tokens, agentValues{
		prompt:    agentPrompt(prompt, dir, mode, id, selection, dirs, files...),
		binder:    dir,
		note:      id,
		selection: selection,
		mcpConfig: mcpConfig,
		dirs:      dirPaths,
	})

	cmd := exec.Command(cfg.Program, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), AgentWorkEnv+"="+work)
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

	log.Info("RunAgent: 起動しました", "agent", cfg.Name, "program", cfg.Program, "pid", cmd.Process.Pid, "binder", dir)
	sent := time.Now()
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

	res := &json.AgentResult{
		Output:      stdout.String(),
		ErrorOutput: stderr.String(),
		ExitCode:    code,
		Stopped:     stopped,
	}

	// CLI は頼んだ文を受け取ったので、止めた・失敗したときも記録に足す（CLI の会話にも残っている）。
	// 記録できなくても、CLI がしたことは返す
	conv.Messages = append(conv.Messages,
		&settings.AgentMessage{Role: settings.AgentRoleUser, Text: prompt, Files: files, Time: sent},
		&settings.AgentMessage{Role: settings.AgentRoleAgent, Text: res.Output, ErrorOutput: res.ErrorOutput,
			ExitCode: res.ExitCode, Stopped: res.Stopped, Time: time.Now()},
	)
	if err := settings.SaveAgentConversation(key, conv); err != nil {
		log.PrintStackTrace(err)
	}
	return res, nil
}

// GetAgentConversation は、開いているバインダーで続けている会話の記録を返す。無ければ nil（次は新しい会話）。
// 会話のウィンドウを開いたときに、前のやり取りを並べるのに使う。
func (a *App) GetAgentConversation() (*settings.AgentConversation, error) {
	defer log.PrintTrace(log.Func("GetAgentConversation()"))
	key, err := a.agentBinderKey()
	if err != nil {
		return nil, userError(err)
	}
	conv, err := settings.GetAgentConversation(key)
	if err != nil {
		// 読めない記録は無いものとして扱う（次に頼んだときに新しい記録で置き換わる）
		log.PrintStackTrace(err)
		return nil, nil
	}
	return conv, nil
}

// EndAgentConversation は、開いているバインダーの会話の記録を消す（「新しい会話」のボタン）。
// 読み取り専用で開いていても消せる（アプリの側の記録）。
func (a *App) EndAgentConversation() error {
	defer log.PrintTrace(log.Func("EndAgentConversation()"))
	key, err := a.agentBinderKey()
	if err != nil {
		return userError(err)
	}
	if err := settings.DeleteAgentConversation(key); err != nil {
		log.PrintStackTrace(err)
		return userError(err)
	}
	return nil
}

// StopAgent は動いているエージェントを止める（子のプロセスも一緒に止める）。動いていなければ何もしない。
// アプリの中の MCP は、CLI が終わったあとに RunAgent が止める。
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
func existingDirs(dirs []settings.AgentDir) []settings.AgentDir {
	var rtn []settings.AgentDir
	for _, d := range dirs {
		if fi, err := os.Stat(d.Path); err == nil && fi.IsDir() {
			rtn = append(rtn, d)
		} else {
			log.Warn("RunAgent: 読ませるフォルダがありません", "dir", d.Path)
		}
	}
	return rtn
}

// agentDirPaths は、読ませるフォルダのパスだけを並べる（${dir} に入れる）。
func agentDirPaths(dirs []settings.AgentDir) []string {
	rtn := make([]string, 0, len(dirs))
	for _, d := range dirs {
		rtn = append(rtn, d.Path)
	}
	return rtn
}

// GetAgentDirs は、開いているバインダーでエージェントへ読ませるフォルダを返す（アプリの設定にバインダーごとに持つ）。
// フォルダごとに、ユーザが書いた説明（何のデータか）を持つ。
func (a *App) GetAgentDirs() ([]settings.AgentDir, error) {
	defer log.PrintTrace(log.Func("GetAgentDirs()"))
	key, err := a.agentBinderKey()
	if err != nil {
		return nil, userError(err)
	}
	return settings.GetAgentDirs(key), nil
}

// SaveAgentDirs は、開いているバインダーでエージェントへ読ませるフォルダを保存する。同じフォルダは 1 つにまとめる（先にある方を残す）。
// 説明は前後の空白を落とし、改行は LF にそろえる。
// 読み取り専用で開いていても保存できる（アプリの設定に書く。会話の途中で足せるように）。
func (a *App) SaveAgentDirs(dirs []settings.AgentDir) error {
	defer log.PrintTrace(log.Func("SaveAgentDirs()"))
	key, err := a.agentBinderKey()
	if err != nil {
		return userError(err)
	}
	var list []settings.AgentDir
	seen := map[string]bool{}
	for _, d := range dirs {
		p := strings.TrimSpace(d.Path)
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if seen[strings.ToLower(p)] {
			continue
		}
		seen[strings.ToLower(p)] = true
		desc := strings.TrimSpace(strings.ReplaceAll(d.Description, "\r\n", "\n"))
		list = append(list, settings.AgentDir{Path: p, Description: desc})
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
// files はこの 1 通に添付したファイル（写したもののパス）。
func agentPrompt(prompt, dir, mode, id, selection string, dirs []settings.AgentDir, files ...string) string {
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
	// 読ませるフォルダ。バインダーの外なので、ファイルを読むツールで読む。
	// ふだんは読むだけにし、ユーザがはっきり頼んだときだけ変えてよいとする。書けるかどうかは引数で許したツールで決まる
	// （読むツールだけなら頼まれても書けない。書くツールを許す使い方もあるので、前置きで「書けない」とは言い切らない）。
	// あくまで参考で、話の中心はバインダーの中身だと書く（「これは何？」でフォルダの方を説明しないように）
	// ユーザが書いた説明（何のデータか）があれば、パスの後ろに続ける。複数行は字下げして同じ項目に収める
	if len(dirs) > 0 {
		b.WriteString("You may also read these folders outside the binder for reference. Only read them; do not change files there unless the user explicitly asks you to (whether you can also depends on the tools you are allowed to use):\n")
		for _, d := range dirs {
			desc := strings.TrimSpace(d.Description)
			if desc == "" {
				fmt.Fprintf(&b, "- %s\n", d.Path)
				continue
			}
			fmt.Fprintf(&b, "- %s: %s\n", d.Path, strings.ReplaceAll(desc, "\n", "\n  "))
		}
		if hasAgentDirDescription(dirs) {
			b.WriteString("The text after a folder is the user's description of what it contains.\n")
		}
		b.WriteString("They are only for reference: unless the user says otherwise, questions are about the binder's content (its notes, diagrams and assets).\n")
	}
	// 添付したファイル。Binder が写したもので、読むツールで読む（画像・PDF も、読めるかは CLI による）
	if len(files) > 0 {
		b.WriteString("The user attached these files to this message (copies made by Binder; read them with your file tools):\n")
		for _, f := range files {
			fmt.Fprintf(&b, "- %s\n", f)
		}
	}
	b.WriteString("\nRequest:\n")
	b.WriteString(prompt)
	return b.String()
}

// hasAgentDirDescription は、説明を書いたフォルダがあるか。
func hasAgentDirDescription(dirs []settings.AgentDir) bool {
	for _, d := range dirs {
		if strings.TrimSpace(d.Description) != "" {
			return true
		}
	}
	return false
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
