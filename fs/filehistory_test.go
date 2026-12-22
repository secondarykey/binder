package fs

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// putTree は files（「フォルダ/名前」→ 中身）のツリーを作る。フォルダは 1 段まで。
func (c *commitChain) putTree(files map[string]string) plumbing.Hash {
	c.t.Helper()
	st := c.fs.repo.Storer
	put := func(e interface {
		Encode(plumbing.EncodedObject) error
	}) plumbing.Hash {
		obj := st.NewEncodedObject()
		if err := e.Encode(obj); err != nil {
			c.t.Fatal(err)
		}
		h, err := st.SetEncodedObject(obj)
		if err != nil {
			c.t.Fatal(err)
		}
		return h
	}
	blob := func(s string) plumbing.Hash {
		obj := st.NewEncodedObject()
		obj.SetType(plumbing.BlobObject)
		w, err := obj.Writer()
		if err != nil {
			c.t.Fatal(err)
		}
		if _, err := w.Write([]byte(s)); err != nil {
			c.t.Fatal(err)
		}
		w.Close()
		h, err := st.SetEncodedObject(obj)
		if err != nil {
			c.t.Fatal(err)
		}
		return h
	}

	dirs := map[string][]object.TreeEntry{}
	root := []object.TreeEntry{}
	for p, body := range files {
		e := object.TreeEntry{Name: p, Mode: filemode.Regular, Hash: blob(body)}
		if d, n, ok := strings.Cut(p, "/"); ok {
			e.Name = n
			dirs[d] = append(dirs[d], e)
		} else {
			root = append(root, e)
		}
	}
	for d, es := range dirs {
		sort.Sort(object.TreeEntrySorter(es))
		root = append(root, object.TreeEntry{Name: d, Mode: filemode.Dir, Hash: put(&object.Tree{Entries: es})})
	}
	sort.Sort(object.TreeEntrySorter(root))
	return put(&object.Tree{Entries: root})
}

func historyMessages(t *testing.T, f *FileSystem, n string, limit, offset int) ([]string, bool) {
	t.Helper()
	list, more, err := f.GetFileHistory(n, limit, offset)
	if err != nil {
		t.Fatalf("GetFileHistory(%s) error: %+v", n, err)
	}
	msgs := []string{}
	for _, c := range list {
		msgs = append(msgs, c.Message)
	}
	return msgs, more
}

func wantHistory(t *testing.T, f *FileSystem, n string, limit, offset int, more bool, want ...string) {
	t.Helper()
	got, gotMore := historyMessages(t, f, n, limit, offset)
	if want == nil {
		want = []string{}
	}
	if !reflect.DeepEqual(got, want) || gotMore != more {
		t.Errorf("GetFileHistory(%s, %d, %d) = %v, %v; want %v, %v", n, limit, offset, got, gotMore, want, more)
	}
}

// 作った・直した・消した・作り直した記録だけが、新しい順に出る
func TestFileHistory(t *testing.T) {
	c := newCommitChain(t)
	var last plumbing.Hash
	add := func(msg string, files map[string]string) {
		var parents []plumbing.Hash
		if !last.IsZero() {
			parents = append(parents, last)
		}
		last = c.addTree(msg, "user", c.putTree(files), parents...)
	}
	add("first", map[string]string{"binder.json": "1", "notes/a.md": "a1"})
	add("other note", map[string]string{"binder.json": "1", "notes/a.md": "a1", "notes/b.md": "b1"})
	add("edit", map[string]string{"binder.json": "1", "notes/a.md": "a2", "notes/b.md": "b1"})
	add("other folder", map[string]string{"binder.json": "1", "notes/a.md": "a2", "notes/b.md": "b1", "docs/a.md": "x"})
	add("delete", map[string]string{"binder.json": "1", "notes/b.md": "b1", "docs/a.md": "x"})
	add("delete folder", map[string]string{"binder.json": "2", "docs/a.md": "x"})
	add("again", map[string]string{"binder.json": "2", "notes/a.md": "a1", "docs/a.md": "x"})
	add("last", map[string]string{"binder.json": "2", "notes/a.md": "a1", "docs/a.md": "y"})

	wantHistory(t, c.fs, "notes/a.md", 10, 0, false, "again", "delete", "edit", "first")
	wantHistory(t, c.fs, "notes/b.md", 10, 0, false, "delete folder", "other note")
	wantHistory(t, c.fs, "binder.json", 10, 0, false, "delete folder", "first")
	wantHistory(t, c.fs, "notes/none.md", 10, 0, false)
	wantHistory(t, c.fs, "notes", 10, 0, false)

	// ページ送り
	wantHistory(t, c.fs, "notes/a.md", 2, 0, true, "again", "delete")
	wantHistory(t, c.fs, "notes/a.md", 2, 2, false, "edit", "first")
	wantHistory(t, c.fs, "notes/a.md", 4, 0, false, "again", "delete", "edit", "first")
	wantHistory(t, c.fs, "notes/a.md", 2, 9, false)

	if got, err := c.fs.getLastCommit("notes/a.md"); err != nil || got.Message != "again" {
		t.Errorf("getLastCommit() = %v, %v; want again", got, err)
	}

	// 枝分かれの無い履歴では、go-git の PathFilter と同じになる
	for _, n := range []string{"notes/a.md", "notes/b.md", "binder.json", "docs/a.md"} {
		itr, err := c.fs.repo.Log(&git.LogOptions{PathFilter: func(p string) bool { return p == n }})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{}
		if err := itr.ForEach(func(c *object.Commit) error { want = append(want, c.Message); return nil }); err != nil {
			t.Fatal(err)
		}
		if got, _ := historyMessages(t, c.fs, n, 100, 0); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, PathFilter は %v", n, got, want)
		}
	}
}

// 取り込みは、どの親とも違うとき（衝突を直したときなど）だけ出る。
// 並びは記録を辿った順（最初の親の側が先）
func TestFileHistoryMerge(t *testing.T) {
	c := newCommitChain(t)
	tree := func(a, b string) plumbing.Hash {
		return c.putTree(map[string]string{"notes/a.md": a, "notes/b.md": b})
	}
	root := c.addTree("root", "user", tree("1", "1"))
	mine := c.addTree("mine", "user", tree("2", "1"), root)
	side := c.addTree("side", "user", tree("3", "2"), root)
	c.addTree("merge", "user", tree("4", "2"), mine, side)

	wantHistory(t, c.fs, "notes/a.md", 10, 0, false, "merge", "mine", "root", "side")
	wantHistory(t, c.fs, "notes/b.md", 10, 0, false, "root", "side")
}

// 関係の無いフォルダは読まない（バインダー全体の差を調べると、記録の数に比例して数秒かかる）
func TestFileHistoryReadsOnlyThePath(t *testing.T) {
	c := newCommitChain(t)
	first := c.addTree("first", "user", c.putTree(map[string]string{"notes/a.md": "1", "docs/x.html": "1"}))
	second := c.addTree("second", "user", c.putTree(map[string]string{"notes/a.md": "2", "docs/x.html": "2"}), first)

	commit, err := c.fs.repo.CommitObject(second)
	if err != nil {
		t.Fatal(err)
	}
	root, err := commit.Tree()
	if err != nil {
		t.Fatal(err)
	}
	docs, err := root.FindEntry("docs")
	if err != nil {
		t.Fatal(err)
	}
	h := docs.Hash.String()
	p := filepath.Join(c.dir, ".git", "objects", h[:2], h[2:])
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
	wantHistory(t, f, "notes/a.md", 10, 0, false, "second", "first")
}

// 一度も記録されていないファイルは io.EOF
func TestFileHistoryNone(t *testing.T) {
	c := newCommitChain(t)
	c.addTree("first", "user", c.putTree(map[string]string{"notes/a.md": "1"}))
	itr, err := c.fs.newFileHistory("notes/none.md")
	if err != nil {
		t.Fatal(err)
	}
	defer itr.Close()
	if got, err := itr.Next(); err != io.EOF {
		t.Errorf("Next() = %v, %v; want io.EOF", got, err)
	}
}
