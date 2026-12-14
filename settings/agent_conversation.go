package settings

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/xerrors"
)

// AI アシスタントとのやり取りの記録（_docs/ai-editing.md の「会話を閉じても続ける」）。
//
// 会話のウィンドウを閉じても、アプリを起動し直しても、同じバインダーでは前の会話の続きから頼めるように、
// 画面に並べたやり取りをバインダーごとに残す。中身（前の話の内容）は CLI が覚えていて、続け方は Agent.ContinueArgs に任せる。
// バインダーに置くと記録されて送られるので、アプリの側（~/.binder/conversations/）に置く。
// バインダーのパスはファイル名に使えないので、ハッシュをファイル名にし、中にパスを書いておく。

// AgentConversationsDirName は記録を置くフォルダ（~/.binder の下）
const AgentConversationsDirName = "conversations"

// AgentConversation はバインダー 1 つの会話の記録
type AgentConversation struct {
	// Binder はバインダーのディレクトリ（絶対パス）。ファイル名のハッシュの元
	Binder string `json:"binder"`
	// AgentID は会話を続けている AI アシスタント（Agent.ID）。使うものが替わったら続けない
	AgentID string `json:"agentId"`
	// Messages はやり取り（古い順）
	Messages []*AgentMessage `json:"messages"`
}

// AgentMessage はやり取りの 1 つ。Role が user なら頼んだ文、agent なら CLI の結果
type AgentMessage struct {
	Role string `json:"role"`
	// Text は頼んだ文か、CLI の標準出力
	Text string `json:"text"`
	// Files は user のときだけ。その 1 通に添付したファイル（AgentFilesDirPath の下に写したもののパス）
	Files []string `json:"files,omitempty"`
	// ErrorOutput・ExitCode・Stopped は agent のときだけ（画面は失敗・止めたときに標準エラーも出す）
	ErrorOutput string    `json:"errorOutput,omitempty"`
	ExitCode    int       `json:"exitCode,omitempty"`
	Stopped     bool      `json:"stopped,omitempty"`
	Time        time.Time `json:"time"`
}

const (
	AgentRoleUser  = "user"
	AgentRoleAgent = "agent"
)

// AgentConversationsDirPath は ~/.binder/conversations のパスを返す
func AgentConversationsDirPath() string {
	return filepath.Join(DirPath(), AgentConversationsDirName)
}

func agentConversationName(binderDir string) string {
	sum := sha256.Sum256([]byte(binderDir))
	return hex.EncodeToString(sum[:16])
}

func agentConversationPath(binderDir string) string {
	return filepath.Join(AgentConversationsDirPath(), agentConversationName(binderDir)+".json")
}

// AgentFilesDirPath は、binderDir のバインダーの会話で添付したファイルを写しておくフォルダ
// （~/.binder/conversations/<記録と同じハッシュ>.files）。
// 続ける会話の 2 通目からも前に添付したものを読めるように、会話の記録と同じだけ残し、「新しい会話」で消す。
func AgentFilesDirPath(binderDir string) string {
	return filepath.Join(AgentConversationsDirPath(), agentConversationName(binderDir)+".files")
}

// GetAgentConversation は binderDir のバインダーの会話の記録を返す。無ければ nil。
func GetAgentConversation(binderDir string) (*AgentConversation, error) {
	if binderDir == "" {
		return nil, nil
	}
	fn := agentConversationPath(binderDir)
	data, err := os.ReadFile(fn)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, xerrors.Errorf("os.ReadFile(%s) error: %w", fn, err)
	}
	var c AgentConversation
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, xerrors.Errorf("json.Unmarshal(%s) error: %w", fn, err)
	}
	// ハッシュがたまたま同じ別のバインダーの記録は見せない
	if c.Binder != binderDir {
		return nil, nil
	}
	return &c, nil
}

// SaveAgentConversation は binderDir のバインダーの会話の記録を保存する（丸ごと置き換える）。
func SaveAgentConversation(binderDir string, c *AgentConversation) error {
	if binderDir == "" || c == nil {
		return nil
	}
	c.Binder = binderDir
	data, err := json.Marshal(c)
	if err != nil {
		return xerrors.Errorf("json.Marshal() error: %w", err)
	}
	dir := AgentConversationsDirPath()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return xerrors.Errorf("os.MkdirAll(%s) error: %w", dir, err)
	}
	// 書いている途中で落ちても前の記録が壊れないように、別のファイルに書いてから置き換える
	tmp, err := os.CreateTemp(dir, "conversation-*.json.tmp")
	if err != nil {
		return xerrors.Errorf("os.CreateTemp() error: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return xerrors.Errorf("tmp.Write() error: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return xerrors.Errorf("tmp.Close() error: %w", err)
	}
	fn := agentConversationPath(binderDir)
	// Windows ではウイルス対策などが掴んでいて rename が失敗することがあるので、数回やり直す（setting.json と同じ）
	var renameErr error
	for range 5 {
		if renameErr = os.Rename(tmpName, fn); renameErr == nil {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	os.Remove(tmpName)
	return xerrors.Errorf("os.Rename() error: %w", renameErr)
}

// DeleteAgentConversation は binderDir のバインダーの会話の記録と、添付したファイルを消す（「新しい会話」のボタン）。無ければ何もしない。
func DeleteAgentConversation(binderDir string) error {
	if binderDir == "" {
		return nil
	}
	fn := agentConversationPath(binderDir)
	if err := os.Remove(fn); err != nil && !os.IsNotExist(err) {
		return xerrors.Errorf("os.Remove(%s) error: %w", fn, err)
	}
	files := AgentFilesDirPath(binderDir)
	if err := os.RemoveAll(files); err != nil {
		return xerrors.Errorf("os.RemoveAll(%s) error: %w", files, err)
	}
	return nil
}
