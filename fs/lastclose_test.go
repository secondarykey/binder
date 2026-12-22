package fs

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// commitChain はテスト用の記録を、ファイルを触らずに作る（CommitsSince・filehistory_test.go）。
type commitChain struct {
	t    *testing.T
	fs   *FileSystem
	dir  string
	tick time.Time
}

func newCommitChain(t *testing.T) *commitChain {
	t.Helper()
	dir := t.TempDir()
	if _, err := git.PlainInit(dir, false); err != nil {
		t.Fatal(err)
	}
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return &commitChain{t: t, fs: f, dir: dir, tick: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

// add は parents を親に持つ記録を作り、HEAD をそこへ動かす。
func (c *commitChain) add(msg, author string, parents ...plumbing.Hash) plumbing.Hash {
	c.t.Helper()
	return c.addTree(msg, author, c.putTree(nil), parents...)
}

// addTree は add と同じ。記録の中身を tree（putTree で作る）にする。
func (c *commitChain) addTree(msg, author string, tree plumbing.Hash, parents ...plumbing.Hash) plumbing.Hash {
	c.t.Helper()
	c.tick = c.tick.Add(time.Minute)
	sig := object.Signature{Name: author, Email: "a@example.com", When: c.tick}

	st := c.fs.repo.Storer
	obj := st.NewEncodedObject()
	if err := (&object.Commit{Author: sig, Committer: sig, Message: msg, TreeHash: tree, ParentHashes: parents}).Encode(obj); err != nil {
		c.t.Fatal(err)
	}
	h, err := st.SetEncodedObject(obj)
	if err != nil {
		c.t.Fatal(err)
	}
	c.head(h)
	return h
}

func (c *commitChain) head(h plumbing.Hash) {
	c.t.Helper()
	if err := c.fs.repo.Storer.SetReference(plumbing.NewHashReference("refs/heads/master", h)); err != nil {
		c.t.Fatal(err)
	}
}

func (c *commitChain) since(base plumbing.Hash, limit int) *ExternalCommits {
	c.t.Helper()
	rep, err := c.fs.CommitsSince(&LastClose{Head: base.String()}, limit)
	if err != nil {
		c.t.Fatalf("CommitsSince() error: %+v", err)
	}
	return rep
}

func wantMessages(t *testing.T, rep *ExternalCommits, count int, msgs ...string) {
	t.Helper()
	if rep.Rewound || rep.Count != count || len(rep.Commits) != len(msgs) {
		t.Fatalf("CommitsSince() = rewound %v, count %d, commits %d; want false, %d, %d",
			rep.Rewound, rep.Count, len(rep.Commits), count, len(msgs))
	}
	for i, m := range msgs {
		if rep.Commits[i].Message != m {
			t.Errorf("Commits[%d] = %q, want %q", i, rep.Commits[i].Message, m)
		}
	}
}

// 増えた記録だけを読む。前に閉じたときより古い記録には触らない（全部を辿ると、記録の数に比例して開くのが遅くなる）
func TestCommitsSinceReadsOnlyAdded(t *testing.T) {
	c := newCommitChain(t)
	old := c.add("old", "user")
	base := c.add("base", "user", old)
	a := c.add("a", "agent", base)
	s := c.add("auto", SystemSig().Name, a)
	c.add("b", "agent", s)

	// 古い記録を読めなくする
	p := filepath.Join(c.dir, ".git", "objects", old.String()[:2], old.String()[2:])
	if err := os.Chmod(p, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	f, err := Load(c.dir) // 読んだものを覚えていないものを使う
	if err != nil {
		t.Fatal(err)
	}
	c.fs = f

	wantMessages(t, c.since(base, 10), 2, "b", "a")
	wantMessages(t, c.since(base, 1), 2, "b")
}

// 前の HEAD が祖先でなければ、数えずに Rewound にする
func TestCommitsSinceRewound(t *testing.T) {
	c := newCommitChain(t)
	root := c.add("root", "user")
	base := c.add("base", "user", root)
	c.add("other", "agent", root)

	if rep := c.since(base, 10); !rep.Rewound || rep.Count != 0 {
		t.Errorf("枝分かれ: CommitsSince() = %+v, want Rewound", rep)
	}
	c.head(root)
	if rep := c.since(base, 10); !rep.Rewound || rep.Count != 0 {
		t.Errorf("巻き戻し: CommitsSince() = %+v, want Rewound", rep)
	}
}

// 増えた記録に取り込みがあっても、前からあった枝の記録は数えない
func TestCommitsSinceMerge(t *testing.T) {
	c := newCommitChain(t)
	root := c.add("root", "user")
	known := c.add("known", "user", root) // base の側にすでに入っている枝
	base := c.add("base", "user", root, known)
	side := c.add("side", "agent", known)
	merge := c.add("merge", "agent", base, side)
	c.add("after", "agent", merge)

	rep := c.since(base, 10)
	if rep.Rewound || rep.Count != 3 {
		t.Fatalf("CommitsSince() = %+v, want 3 件（after・merge・side）", rep)
	}
	for _, e := range rep.Commits {
		if e.Message == "known" || e.Message == "root" || e.Message == "base" {
			t.Errorf("前からある記録 %q を数えている", e.Message)
		}
	}

	// 取り込みの先に前の HEAD が無い
	c.add("m2", "agent", known, side)
	if rep := c.since(base, 10); !rep.Rewound {
		t.Errorf("CommitsSince() = %+v, want Rewound", rep)
	}
}
