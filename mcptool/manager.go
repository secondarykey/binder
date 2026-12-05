// Package mcptool は、バインダーを MCP（Model Context Protocol）のツールとしてエージェントに見せる層
// （_docs/ai-editing.md の「MCP サーバにする場合」）。
//
// エージェント（aibow・Claude Desktop・Claude Code など、MCP のクライアントならどれでも）は、
// スキルを読まずに、ここのツールを呼んでバインダーを読み書きする。中身はルートの binder.Binder のメソッドなので、
// 書き込みの順番・ID・CSV・記録は Binder の画面と同じ処理が守る。
//
// つなぎ方（stdio / Streamable HTTP）は知らない。Register でツールを *mcp.Server に載せるだけで、
// 外側（_cmd/mcp の exe は stdio、アプリの中の AI アシスタントは api/agent_mcp.go の HTTP）がつなぎ方を決める。
package mcptool

import (
	"binder"
	"binder/fs"
	"binder/internal"
	"binder/log"
	"binder/setup"

	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/xerrors"
)

// ToolName は「開いている」印（binder-open.json の tool）に入れる名前。
// これが開いている間に Binder で開こうとすると「binder-mcp が編集しています」と出る。
const ToolName = "binder-mcp"

// DefaultIdle は、呼ばれなくなってからバインダーを閉じるまでの時間。
// 開いている間は Binder で編集できないので、使っていないときは閉じる。
const DefaultIdle = time.Minute

// leftoverSuffix は、エージェントが record をせずに残した変更を、閉じるときに記録するときのメッセージ（頭に Options.Tool を付ける）。
const leftoverSuffix = ": changes left unrecorded"

// Options は Manager の設定。
type Options struct {
	// AppVersion はこのプログラムの版（例 "0.18.1"）。開く前に setup.CheckCompat で、移行が要るバインダー・新しすぎるバインダーを断る。
	// 空なら確かめない（テスト用）
	AppVersion string
	// DefaultBinder はツールで binder を省いたときに使うバインダー（起動引数）。空なら省けない
	DefaultBinder string
	// Idle は呼ばれなくなってから閉じるまでの時間。0 なら DefaultIdle
	Idle time.Duration
	// Tool は「開いている」印の持ち主の名前（binder.LoadAs）。空なら ToolName（binder-mcp）。
	// アプリの中で動かすときは、画面（持ち主は空）と別の名前にする。同じプロセスの中でも、画面と同時に書ける形で開かないため
	Tool string
	// Work は記録に添える作業の ID（_docs/ai-editing.md の穴 4。fs.SetWork）。
	// 空なら、書けるように開くたびに新しく作る（binder-mcp: 開いてから閉じるまでが 1 回の作業）。
	// AI アシスタントは RunAgent ごとに 1 つ渡す。途中で使っていないバインダーを閉じて開き直しても、同じ作業にするため
	Work string
}

// Manager は、ツールが使うバインダーを開いて閉じる。
// ツールの呼び出しは 1 つずつ通す（Binder は 1 つの操作の中で fs と db を順に書くので、並べて呼ぶと壊れる）。
type Manager struct {
	opts    Options
	version *internal.Version

	mu   sync.Mutex
	open map[string]*entry

	stop chan struct{}
	done chan struct{}
}

type entry struct {
	dir      string
	b        *binder.Binder
	readOnly bool
	last     time.Time
}

// ErrOpenedInBinder は、Binder（か別のツール）がそのバインダーを開いていて書けないときのエラー。
var ErrOpenedInBinder = errors.New("the binder is open in Binder (or another tool), so it cannot be changed now. Ask the user to close it in Binder, then try again")

// NewManager は Manager を作り、使っていないバインダーを閉じる見張りを始める。Close で止める。
func NewManager(opts Options) (*Manager, error) {
	if opts.Idle <= 0 {
		opts.Idle = DefaultIdle
	}
	if opts.Tool == "" {
		opts.Tool = ToolName
	}
	var v *internal.Version
	if opts.AppVersion != "" {
		var err error
		if v, err = internal.NewVersion(opts.AppVersion); err != nil {
			return nil, xerrors.Errorf("version %q error: %w", opts.AppVersion, err)
		}
	}
	opts.DefaultBinder = cleanPath(opts.DefaultBinder)
	m := &Manager{
		opts:    opts,
		version: v,
		open: map[string]*entry{},
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}
	go m.watch()
	return m, nil
}

// watch は、Idle より長く呼ばれていないバインダーを閉じる。
func (m *Manager) watch() {
	defer close(m.done)
	tick := m.opts.Idle / 4
	if tick < time.Second {
		tick = time.Second
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case now := <-t.C:
			m.mu.Lock()
			for key, e := range m.open {
				if now.Sub(e.last) >= m.opts.Idle {
					m.closeEntry(e)
					delete(m.open, key)
				}
			}
			m.mu.Unlock()
		}
	}
}

// Close は開いているバインダーをすべて閉じる（記録されていない変更は記録する）。サーバが終わるときに呼ぶ。
func (m *Manager) Close() {
	select {
	case <-m.stop:
	default:
		close(m.stop)
	}
	<-m.done
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, e := range m.open {
		m.closeEntry(e)
		delete(m.open, key)
	}
}

// with は path のバインダーを開いて（開いていればそれを使って）fn を呼ぶ。write なら書けるように開く。
// 呼び出しは 1 つずつ通す。
func (m *Manager) with(path string, write bool, fn func(e *entry) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	e, err := m.use(path, write)
	if err != nil {
		return err
	}
	e.last = time.Now()
	err = fn(e)
	e.last = time.Now()
	return err
}

// use は path のバインダーを返す。開いていなければ開く。
// 読むだけで書けないとき（Binder が開いている）は読み取り専用で開き、あとで書く呼び出しが来たら開き直す。
func (m *Manager) use(path string, write bool) (*entry, error) {

	dir, err := m.resolve(path)
	if err != nil {
		return nil, err
	}
	key := pathKey(dir)

	if e, ok := m.open[key]; ok {
		if !write || !e.readOnly {
			return e, nil
		}
		// 読み取り専用で開いていたものに書く: 開き直す（Binder が閉じていれば書ける）
		m.closeEntry(e)
		delete(m.open, key)
	}

	if err := m.checkCompat(dir); err != nil {
		return nil, err
	}

	e := &entry{dir: dir}
	b, err := binder.LoadAs(dir, m.opts.Tool)
	if err != nil {
		if !errors.Is(err, fs.ErrOpenedElsewhere) {
			return nil, xerrors.Errorf("binder.Load(%s) error: %w", dir, err)
		}
		if write {
			return nil, xerrors.Errorf("%s: %w", dir, ErrOpenedInBinder)
		}
		b, err = binder.LoadReadOnly(dir)
		if err != nil {
			return nil, xerrors.Errorf("binder.LoadReadOnly(%s) error: %w", dir, err)
		}
		e.readOnly = true
	}
	e.b = b
	if !e.readOnly {
		// ここから閉じるまでの記録は、1 回の作業としてまとめて見せる（開いたときの Doctor の修復などは入れない）
		work := m.opts.Work
		if work == "" {
			work = binder.NewWorkID()
		}
		b.SetWork(work)
	}
	// 開いたときに見つけた外部の変更・修復は、Binder の画面で知らせるもの。ここでは捨てる
	// （binder-last.json は書かないので、次に Binder で開いたときにも知らされる）
	b.TakeDoctorReport()
	b.TakeExternalReport()

	m.open[key] = e
	log.Info("binder-mcp: バインダーを開きました", "dir", dir, "readOnly", e.readOnly)
	return e, nil
}

// resolve はツールに渡されたパス（空なら既定のバインダー）を、バインダーの絶対パスにする。
func (m *Manager) resolve(path string) (string, error) {
	path = cleanPath(path)
	if path == "" {
		path = m.opts.DefaultBinder
	}
	if path == "" {
		return "", errors.New("binder is required: pass the binder path (list_binders shows the binders opened in Binder)")
	}
	dir, err := filepath.Abs(path)
	if err != nil {
		return "", xerrors.Errorf("filepath.Abs(%s) error: %w", path, err)
	}
	if _, err := os.Stat(filepath.Join(dir, fs.BinderMetaFile)); err != nil {
		return "", xerrors.Errorf("%s is not a binder (no %s)", dir, fs.BinderMetaFile)
	}
	return dir, nil
}

// cleanPath は、パスの前後の空白と、前後を囲む引用符（" か '）を外す。
// 設定の args にシェルの癖で "${workdir}" と引用符ごと書く・モデルが引用符ごと渡すことがある。
// 引用符が付いたままだと相対パスとして読まれ、カレントフォルダ（aibow では作業フォルダ）に足されて
// 「作業フォルダ\"作業フォルダ"」のように重なる。
func cleanPath(path string) string {
	path = strings.TrimSpace(path)
	for len(path) >= 2 {
		f, l := path[0], path[len(path)-1]
		if (f != '"' && f != '\'') || f != l {
			break
		}
		path = strings.TrimSpace(path[1 : len(path)-1])
	}
	return path
}

// checkCompat は、このプログラムでそのまま開けるバインダーかを確かめる。
// 移行が要る（古い）・このプログラムより新しい版が要る、なら開かない（移行は Binder の画面でする）。
func (m *Manager) checkCompat(dir string) error {
	if m.version == nil {
		return nil
	}
	res, err := setup.CheckCompat(dir, m.version)
	if err != nil {
		return xerrors.Errorf("setup.CheckCompat(%s) error: %w", dir, err)
	}
	switch res.Status {
	case setup.CompatOK, setup.CompatVersionOnly:
		return nil
	case setup.CompatNeedConvert, setup.CompatBinderTooOld:
		return xerrors.Errorf("%s needs migration (binder version %s). Open it in Binder once, then try again", dir, res.BinderVersion)
	default:
		return xerrors.Errorf("%s needs a newer binder-mcp (binder version %s, this is %s)", dir, res.BinderVersion, res.AppVersion)
	}
}

// closeEntry はバインダーを閉じる。書けるように開いていたなら、記録されていない変更を記録してから閉じる。
// binder-last.json は書かない（MCP での記録を、次に Binder で開いたときに「ほかでの記録」として知らせるため）。
func (m *Manager) closeEntry(e *entry) {
	if !e.readOnly {
		if n, err := e.b.CommitModified(m.opts.Tool + leftoverSuffix); err != nil {
			log.Warnf("binder-mcp: 閉じる前の記録に失敗 (%s):\n%+v", e.dir, err)
		} else if n > 0 {
			log.Info("binder-mcp: 記録されていない変更を記録しました", "dir", e.dir, "files", n)
		}
		fs.SkipLastClose(e.dir)
		e.b.SetWork("")
	}
	if err := e.b.Close(); err != nil {
		log.Warnf("binder-mcp: 閉じるのに失敗 (%s):\n%+v", e.dir, err)
	}
	log.Info("binder-mcp: バインダーを閉じました", "dir", e.dir)
}

// pathKey は同じバインダーを同じキーで引けるようにする（Windows は大文字小文字を区別しない）。
func pathKey(dir string) string {
	p := filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}
