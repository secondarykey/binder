package fs

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// 公開データの送信は docs/ の中身をそのまま送る。subDir を付けたときは、ほかの場所にあるものを残す
func TestPushDocs(t *testing.T) {
	f, dir, _ := newStatusTestFS(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if _, err := git.PlainInit(remote, true); err != nil {
		t.Fatal(err)
	}
	if err := f.CreateRemote("origin", remote); err != nil {
		t.Fatalf("CreateRemote() error: %v", err)
	}

	docs := func(files map[string]string) {
		t.Helper()
		if err := os.RemoveAll(filepath.Join(dir, publishDir)); err != nil {
			t.Fatal(err)
		}
		for n, body := range files {
			p := filepath.Join(dir, publishDir, filepath.FromSlash(n))
			if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	push := func(subDir string) {
		t.Helper()
		if err := f.PushDocs("origin", "gh-pages", subDir, &UserInfo{AuthType: AuthBasic, Name: "t", Email: "t@example.com"}); err != nil {
			t.Fatalf("PushDocs(%q) error: %+v", subDir, err)
		}
	}
	want := func(files map[string]string) {
		t.Helper()
		repo, err := git.PlainOpen(remote)
		if err != nil {
			t.Fatal(err)
		}
		ref, err := repo.Reference(plumbing.NewBranchReferenceName("gh-pages"), true)
		if err != nil {
			t.Fatal(err)
		}
		c, err := repo.CommitObject(ref.Hash())
		if err != nil {
			t.Fatal(err)
		}
		itr, err := c.Files()
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		if err := itr.ForEach(func(o *object.File) error {
			body, err := o.Contents()
			got[o.Name] = body
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, files) {
			t.Errorf("送られたもの = %v, want %v", got, files)
		}
	}

	docs(map[string]string{"index.html": "1", "pages/a.html": "a1", "pages/b.html": "b1", "images/meta/x": "x"})
	push("")
	want(map[string]string{"index.html": "1", "pages/a.html": "a1", "pages/b.html": "b1", "images/meta/x": "x"})

	// 全部を置き換える
	docs(map[string]string{"index.html": "2", "pages/a.html": "a1"})
	push("")
	want(map[string]string{"index.html": "2", "pages/a.html": "a1"})

	// サブフォルダへ。直した・変わらない・足した
	docs(map[string]string{"index.html": "s1", "pages/a.html": "a", "pages/b.html": "b"})
	push("sub")
	want(map[string]string{"index.html": "2", "pages/a.html": "a1", "sub/index.html": "s1", "sub/pages/a.html": "a", "sub/pages/b.html": "b"})
	docs(map[string]string{"index.html": "s2", "pages/a.html": "a", "pages/b.html": "b", "pages/c.html": "c"})
	push("sub")
	want(map[string]string{"index.html": "2", "pages/a.html": "a1", "sub/index.html": "s2", "sub/pages/a.html": "a", "sub/pages/b.html": "b", "sub/pages/c.html": "c"})
}
