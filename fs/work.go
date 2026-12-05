package fs

import (
	"io"
	"strings"
	"sync"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"golang.org/x/xerrors"
)

// 1 回の作業（_docs/ai-editing.md の穴 4）。
//
// AI アシスタント・binder-mcp の 1 回の作業や、人の 1 回の取り込みは、いくつもの記録に分かれる。
// 人が「この作業の前に戻す」ために、その間の記録のメッセージの末尾に git の trailer で作業の ID を添える。
// 履歴の画面は、同じ ID の記録が続くところを 1 行にまとめる（GetOverallHistoryRows）。

// WorkTrailer は作業の ID を添える trailer の名前。
// binder-organize スキル（_docs/skills/binder-organize）も、手順の git commit で同じ名前を使う。
const WorkTrailer = "Binder-Work"

// WorkKindTrailer は作業の種類を添える trailer の名前。無ければ AI の作業（WorkKindAgent）。
const WorkKindTrailer = "Binder-Work-Kind"

// 作業の種類。履歴の画面のアイコンと「戻す」の文を変える。
const (
	// WorkKindAgent は AI の作業（AI アシスタント・binder-mcp・binder-organize）。trailer には書かない
	WorkKindAgent = ""
	// WorkKindMerge は人の取り込み（取り込みの記録・開き直したときの直し・行の救済・取り込みの記録のノート）
	WorkKindMerge = "merge"
)

// WorkMark は記録に添える作業の印。ID が空なら作業ではない。
type WorkMark struct {
	ID   string
	Kind string
}

// SetWork は、これからの記録に添える作業の ID を決める（AI の作業）。空なら添えない（作業の終わり）。
func (f *FileSystem) SetWork(id string) {
	f.SetWorkMark(WorkMark{ID: id})
}

// SetWorkMark は、これからの記録に添える作業の印を決める。ID が空なら添えない（作業の終わり）。
func (f *FileSystem) SetWorkMark(m WorkMark) {
	f.gitMu.Lock()
	defer f.gitMu.Unlock()
	m.ID = strings.TrimSpace(m.ID)
	if m.ID == "" {
		m = WorkMark{}
	}
	f.work = m
}

// Work は今の作業の印（作業でなければ ID が空）。
func (f *FileSystem) Work() WorkMark {
	f.gitMu.Lock()
	defer f.gitMu.Unlock()
	return f.work
}

// withWork は、作業の印があればメッセージの末尾に trailer を添える。
// trailer は空行で本文と分けた最後の段落に置く（git interpret-trailers と同じ形）。
func withWork(m string, w WorkMark) string {
	if w.ID == "" {
		return m
	}
	rtn := strings.TrimRight(m, "\n") + "\n\n" + WorkTrailer + ": " + w.ID + "\n"
	if w.Kind != WorkKindAgent {
		rtn += WorkKindTrailer + ": " + w.Kind + "\n"
	}
	return rtn
}

// ParseWork は記録のメッセージから作業の印を取り出し、trailer を外した本文と一緒に返す。
// 最後の段落にある WorkTrailer / WorkKindTrailer の行だけを見る（本文の途中の同じ文字は trailer ではない）。
// 段落にほかの trailer（Co-Authored-By など）があれば、それは本文に残す。
// trailer を外したときは、本文の末尾の改行も外す（Binder の記録のメッセージは改行で終わらない）。
func ParseWork(m string) (body string, w WorkMark) {
	trimmed := strings.TrimRight(m, "\n")
	start := strings.LastIndex(trimmed, "\n\n")
	if start < 0 {
		return m, WorkMark{}
	}
	para := trimmed[start+2:]
	var rest []string
	for _, line := range strings.Split(para, "\n") {
		if v, ok := strings.CutPrefix(line, WorkTrailer+":"); ok && w.ID == "" {
			w.ID = strings.TrimSpace(v)
			continue
		}
		if v, ok := strings.CutPrefix(line, WorkKindTrailer+":"); ok && w.Kind == "" {
			w.Kind = strings.TrimSpace(v)
			continue
		}
		rest = append(rest, line)
	}
	if w.ID == "" {
		return m, WorkMark{}
	}
	body = trimmed[:start]
	if len(rest) > 0 {
		body += "\n\n" + strings.Join(rest, "\n")
	}
	return body, w
}

// commitInfo は記録を CommitInfo にする（trailer を外し、作業の印を Work / WorkKind に入れる）。
func commitInfo(c *object.Commit) *CommitInfo {
	body, w := ParseWork(c.Message)
	return &CommitInfo{
		Hash:     c.Hash.String(),
		Message:  body,
		When:     c.Author.When,
		Work:     w.ID,
		WorkKind: w.Kind,
	}
}

// 閉じて開き直す操作（取り込み）が、開き直したバインダーへ作業の印を渡すためのもの。
// 開き直すと FileSystem が新しくなり、開くときの直し（スキーマの修復・Doctor）の記録が作業の間に挟まって行が分かれるため。
var (
	pendingMu   sync.Mutex
	pendingWork = map[string]WorkMark{}
)

// SetPendingWork は、次に dir をバインダーとして開いたときに使う作業の印を置く（binder.LoadAs が TakePendingWork で取り出す）。
func SetPendingWork(dir string, w WorkMark) {
	pendingMu.Lock()
	defer pendingMu.Unlock()
	if w.ID == "" {
		delete(pendingWork, openKey(dir))
		return
	}
	pendingWork[openKey(dir)] = w
}

// TakePendingWork は SetPendingWork で置いた印を一度だけ取り出す。無ければ ID が空。
func TakePendingWork(dir string) WorkMark {
	pendingMu.Lock()
	defer pendingMu.Unlock()
	key := openKey(dir)
	w := pendingWork[key]
	delete(pendingWork, key)
	return w
}

// HistoryRow は全体の履歴の 1 行。作業（Work が空でない）なら、同じ ID の記録が続くところをまとめたもの。
// 作業でなければ記録 1 つ。
type HistoryRow struct {
	// Work は作業の ID。記録 1 つの行なら空
	Work string
	// Kind は作業の種類（WorkKindAgent / WorkKindMerge）
	Kind string
	// Base は作業の前の記録（いちばん古い記録の最初の親）。親が無ければ空（バインダーの最初の記録から始まる作業）
	Base string
	// Commits は行の記録。新しい順
	Commits []*CommitInfo
}

// GetOverallHistoryRows は全体の履歴を、作業を 1 行にまとめて limit 行返す。offset も行で数える。
// まとめるのは、同じ作業の ID の記録が続いているところだけ（取り込みで間に別の記録が挟まれば、そこで分ける）。
func (f *FileSystem) GetOverallHistoryRows(limit, offset int) ([]*HistoryRow, bool, error) {

	ref, err := f.repo.Head()
	if err != nil {
		return nil, false, xerrors.Errorf("repo.Head() error: %w", err)
	}
	itr, err := f.repo.Log(&git.LogOptions{From: ref.Hash()})
	if err != nil {
		return nil, false, xerrors.Errorf("repo.Log() error: %w", err)
	}
	defer itr.Close()

	var rows []*HistoryRow
	var cur *HistoryRow
	var curLast *object.Commit // cur のいちばん古い記録（Base を出すため）

	// flush は cur を行として確定する。limit+1 行目まで集まったら true
	flush := func() bool {
		if cur == nil {
			return false
		}
		if cur.Work != "" && curLast.NumParents() > 0 {
			cur.Base = curLast.ParentHashes[0].String()
		}
		rows = append(rows, cur)
		cur = nil
		return len(rows) >= offset+limit+1
	}

	for {
		c, err := itr.Next()
		if err == io.EOF {
			flush()
			break
		}
		if err != nil {
			return nil, false, xerrors.Errorf("itr.Next() error: %w", err)
		}
		info := commitInfo(c)
		if cur != nil && cur.Work != "" && cur.Work == info.Work {
			cur.Commits = append(cur.Commits, info)
			if cur.Kind == "" {
				cur.Kind = info.WorkKind
			}
			curLast = c
			continue
		}
		if flush() {
			break
		}
		cur = &HistoryRow{Work: info.Work, Kind: info.WorkKind, Commits: []*CommitInfo{info}}
		curLast = c
	}

	if offset >= len(rows) {
		return nil, false, nil
	}
	rows = rows[offset:]
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return rows, hasMore, nil
}

// GetWorkFiles は from の記録から to の記録までに変わったファイルを返す（作業全体の差）。
// from が空なら、何も無いところから（バインダーの最初の記録から始まる作業）。
func (f *FileSystem) GetWorkFiles(from, to string) ([]*CommitFile, error) {

	toCommit, err := f.repo.CommitObject(plumbing.NewHash(to))
	if err != nil {
		return nil, xerrors.Errorf("CommitObject(%s) error: %w", to, err)
	}
	toTree, err := toCommit.Tree()
	if err != nil {
		return nil, xerrors.Errorf("Tree() error: %w", err)
	}

	fromTree := &object.Tree{}
	if from != "" {
		fromCommit, err := f.repo.CommitObject(plumbing.NewHash(from))
		if err != nil {
			return nil, xerrors.Errorf("CommitObject(%s) error: %w", from, err)
		}
		if fromTree, err = fromCommit.Tree(); err != nil {
			return nil, xerrors.Errorf("Tree() error: %w", err)
		}
	}

	files, err := treeFiles(fromTree, toTree)
	if err != nil {
		return nil, xerrors.Errorf("treeFiles() error: %w", err)
	}
	return files, nil
}
