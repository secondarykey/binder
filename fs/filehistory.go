package fs

import (
	"io"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"golang.org/x/xerrors"
)

// fileHistory は 1 つのファイルを変えた記録を、HEAD から辿った順（枝分かれが無ければ新しい順）に返すイテレータ。
//
// go-git の LogOptions.PathFilter は使わない。記録ごとにバインダー全体の差を調べてからファイルを選ぶので、
// 記録が 1000 件ほどでも数秒かかる（_docs/frontend-performance.md）。
// ここでは、そのファイルのハッシュが親の記録と違うかだけを見る。
type fileHistory struct {
	repo *git.Repository
	itr  object.CommitIter
	// path はファイルのパスを「/」で分けたもの
	path []string
	// known は、ツリー（path[depth:] を探し始めるところ）ごとの結果。
	// notes/ のようなフォルダは変わらない記録が多いので、同じものを読み直さない
	known map[treeAt]fileState
}

type treeAt struct {
	tree  plumbing.Hash
	depth int
}

// fileState は記録の中でのファイルの状態。ファイルが無ければゼロ値
type fileState struct {
	hash plumbing.Hash
	mode filemode.FileMode
}

// newFileHistory は n（「/」区切りの git のパス）の履歴を辿り始める。
func (f *FileSystem) newFileHistory(n string) (*fileHistory, error) {
	ref, err := f.repo.Head()
	if err != nil {
		return nil, xerrors.Errorf("repo.Head() error: %w", err)
	}
	itr, err := f.repo.Log(&git.LogOptions{From: ref.Hash()})
	if err != nil {
		return nil, xerrors.Errorf("repo.Log() error: %w", err)
	}
	return &fileHistory{repo: f.repo, itr: itr, path: strings.Split(n, "/"), known: map[treeAt]fileState{}}, nil
}

func (h *fileHistory) Close() {
	h.itr.Close()
}

// Next はファイルを変えた次の記録を返す。もう無ければ io.EOF（包まずに返す）。
func (h *fileHistory) Next() (*object.Commit, error) {
	for {
		c, err := h.itr.Next()
		if err == io.EOF {
			return nil, io.EOF
		}
		if err != nil {
			return nil, xerrors.Errorf("itr.Next() error: %w", err)
		}
		changed, err := h.changed(c)
		if err != nil {
			return nil, xerrors.Errorf("changed(%s) error: %w", c.Hash, err)
		}
		if changed {
			return c, nil
		}
	}
}

// changed は、記録 c がファイルを変えたか（作った・消したを含む）を返す。
// 取り込み（親が 2 つ以上）は、どの親とも違うときだけ変えたとみなす
// （どれかの親と同じなら、その親の側の記録で変わっていて、そちらが履歴に出る）。
func (h *fileHistory) changed(c *object.Commit) (bool, error) {

	now, err := h.find(c.TreeHash, 0)
	if err != nil {
		return false, err
	}
	if len(c.ParentHashes) == 0 {
		return now != fileState{}, nil
	}
	for _, p := range c.ParentHashes {
		parent, err := h.repo.CommitObject(p)
		if err != nil {
			return false, xerrors.Errorf("CommitObject(parent) error: %w", err)
		}
		before, err := h.find(parent.TreeHash, 0)
		if err != nil {
			return false, err
		}
		if before == now {
			return false, nil
		}
	}
	return true, nil
}

// find は tree から path[depth:] を探す。
func (h *fileHistory) find(tree plumbing.Hash, depth int) (fileState, error) {

	key := treeAt{tree: tree, depth: depth}
	if s, ok := h.known[key]; ok {
		return s, nil
	}

	t, err := h.repo.TreeObject(tree)
	if err != nil {
		return fileState{}, xerrors.Errorf("TreeObject() error: %w", err)
	}

	var s fileState
	last := depth == len(h.path)-1
	for _, e := range t.Entries {
		if e.Name != h.path[depth] {
			continue
		}
		isDir := e.Mode == filemode.Dir
		if last && !isDir {
			s = fileState{hash: e.Hash, mode: e.Mode}
		} else if !last && isDir {
			if s, err = h.find(e.Hash, depth+1); err != nil {
				return fileState{}, err
			}
		}
		break
	}
	h.known[key] = s
	return s, nil
}
