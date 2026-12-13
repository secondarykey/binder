package settings

import (
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/xerrors"
)

// Agent は、Binder から頼むときに起動する外のエージェントの CLI の設定
// （_docs/ai-editing.md の「Binder から頼む」）。幾つでも持て、バインダーごとにどれを使うかを選ぶ（BinderAgents）。
//
// PC ごとの exe のパスなので、バインダー（binder.json は記録されて送られる）ではなくアプリの設定に持つ。
// 特定のエージェントを前提にしないので、既定のコマンドは持たない（使うものの Program が空なら頼む入口を出さない）。
type Agent struct {
	// ID はバインダーから選ぶときの名前（UUID v7）。名前を変えても選んだものが外れないように別に持つ。
	// 空で保存すると SaveAgents が付ける
	ID string `json:"id"`
	// Name は画面に出す名前（例: Claude Code）。空なら Program を出す
	Name string `json:"name"`
	// Default は、使うものを選んでいないバインダーで使うか。1 つだけ（無ければ先頭を使う）
	Default bool `json:"default"`
	// Program は起動する CLI の実行ファイル（例: claude）
	Program string `json:"program"`
	// Args は引数。外部エディタと同じく、空白区切りでダブルクォートの中は 1 つの引数。
	// ${prompt} などの置き換えは api.agentArgs を参照。${dir} を含む引数は、読ませるフォルダ（AgentDirs）の数だけ繰り返す
	Args string `json:"args"`
	// ContinueArgs は、同じ会話の 2 通目から使う引数（例: Claude Code なら --continue を足したもの）。
	// 空なら毎回 Args で起動する（前のやり取りを覚えていない）
	ContinueArgs string `json:"continueArgs"`
	// binder-mcp のパス（mcpPath）は外した（2026-11-30）。${mcpConfig} はアプリの中の MCP（api/agent_mcp.go）につなぐ。
	// 前の setting.json に残っていても読まないだけ
}

// migrateAgent は、1 つだけ持っていたころの設定（setting.json の agent）を一覧（agents）へ移す。
// Get() が読んだときに呼ぶ。次に保存したときから新しい形で書く（agent は書かない）。
func (s *Setting) migrateAgent() {
	if s.Agent == nil {
		return
	}
	old := s.Agent
	s.Agent = nil
	if len(s.Agents) > 0 || strings.TrimSpace(old.Program) == "" {
		return
	}
	a := *old
	a.ID = newAgentID()
	a.Default = true
	s.Agents = []*Agent{&a}
}

func newAgentID() string {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.NewString()
	}
	return id.String()
}

// GetAgents はエージェントの一覧を返す（写しを返す）。無ければ空。
func GetAgents() []*Agent {
	obj := Get()
	rtn := make([]*Agent, 0, len(obj.Agents))
	for _, a := range obj.Agents {
		if a == nil {
			continue
		}
		v := *a
		rtn = append(rtn, &v)
	}
	return rtn
}

// SaveAgents はエージェントの一覧を保存する。
// ID が空のものには付ける。既定（Default）は 1 つだけにする（先に出てきたものを残す）。
// 同じ ID が 2 つあればエラー。一覧から外したエージェントを選んでいたバインダーの選択は消す（既定に戻る）。
func SaveAgents(list []*Agent) error {
	obj := Get()

	seen := map[string]bool{}
	agents := make([]*Agent, 0, len(list))
	hasDefault := false
	for _, a := range list {
		if a == nil {
			continue
		}
		v := *a
		v.ID = strings.TrimSpace(v.ID)
		if v.ID == "" {
			v.ID = newAgentID()
		}
		if seen[v.ID] {
			return xerrors.Errorf("agent id is duplicated: %s", v.ID)
		}
		seen[v.ID] = true
		v.Name = strings.TrimSpace(v.Name)
		v.Program = strings.TrimSpace(v.Program)
		if v.Default {
			if hasDefault {
				v.Default = false
			}
			hasDefault = true
		}
		agents = append(agents, &v)
	}

	if len(agents) == 0 {
		obj.Agents = nil
	} else {
		obj.Agents = agents
	}
	for dir, id := range obj.BinderAgents {
		if !seen[id] {
			delete(obj.BinderAgents, dir)
		}
	}
	return obj.save()
}

// GetBinderAgentID は binderDir のバインダーで使うと選んだエージェントの ID を返す。選んでいなければ空。
// 一覧から消えたものを選んでいても、そのまま返す（使うものは ResolveAgent が決める）。
func GetBinderAgentID(binderDir string) string {
	return Get().BinderAgents[binderDir]
}

// SaveBinderAgentID は binderDir のバインダーで使うエージェントを保存する。空なら選択を消す（既定を使う）。
func SaveBinderAgentID(binderDir, id string) error {
	if binderDir == "" {
		return nil
	}
	obj := Get()
	id = strings.TrimSpace(id)
	if id == "" {
		if _, ok := obj.BinderAgents[binderDir]; !ok {
			return nil
		}
		delete(obj.BinderAgents, binderDir)
	} else {
		if obj.BinderAgents == nil {
			obj.BinderAgents = map[string]string{}
		}
		obj.BinderAgents[binderDir] = id
	}
	return obj.save()
}

// ResolveAgent は binderDir のバインダーで使うエージェントを返す（写し）。
// バインダーで選んだもの → 既定（Default）→ 先頭の順。1 つも無ければ nil。
// 選んだものが一覧から消えていれば、既定を使う。
func ResolveAgent(binderDir string) *Agent {
	agents := GetAgents()
	if len(agents) == 0 {
		return nil
	}
	if id := GetBinderAgentID(binderDir); id != "" {
		for _, a := range agents {
			if a.ID == id {
				return a
			}
		}
	}
	for _, a := range agents {
		if a.Default {
			return a
		}
	}
	return agents[0]
}

// AgentDir は、Binder から頼むときにエージェントへ読ませるフォルダ 1 つ。
// Description は、そのフォルダが何かの説明（例: このバインダーで書いているアプリのソース）。頼むときに前置きでパスと一緒に渡す
type AgentDir struct {
	Path        string `json:"path"`
	Description string `json:"description,omitempty"`
}

// UnmarshalJSON は、パスの文字列だけで持っていたころ（2026-12-12 まで）の setting.json も読む。
// 次に保存したときから新しい形で書く。
func (d *AgentDir) UnmarshalJSON(data []byte) error {
	var p string
	if err := json.Unmarshal(data, &p); err == nil {
		*d = AgentDir{Path: p}
		return nil
	}
	type plain AgentDir
	var v plain
	if err := json.Unmarshal(data, &v); err != nil {
		return xerrors.Errorf("json.Unmarshal() error: %w", err)
	}
	*d = AgentDir(v)
	return nil
}

// GetAgentDirs は binderDir のバインダーで、エージェントへ読ませるフォルダを返す。無ければ空。
func GetAgentDirs(binderDir string) []AgentDir {
	dirs := Get().AgentDirs[binderDir]
	return append([]AgentDir{}, dirs...)
}

// SaveAgentDirs は binderDir のバインダーで、エージェントへ読ませるフォルダを保存する。空なら消す。
func SaveAgentDirs(binderDir string, dirs []AgentDir) error {
	if binderDir == "" {
		return nil
	}
	obj := Get()
	if len(dirs) == 0 {
		if _, ok := obj.AgentDirs[binderDir]; !ok {
			return nil
		}
		delete(obj.AgentDirs, binderDir)
	} else {
		if obj.AgentDirs == nil {
			obj.AgentDirs = map[string][]AgentDir{}
		}
		obj.AgentDirs[binderDir] = append([]AgentDir{}, dirs...)
	}
	return obj.save()
}
