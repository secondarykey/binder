package binder_test

import (
	"binder"
	"binder/fs"
	"binder/test"

	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// 外部の変更の知らせ（external.go。_docs/ai-editing.md の穴 3）

// createClosedBinder はバインダーを作って閉じる（閉じたときに .git/binder-last.json が書かれる）。
func createClosedBinder(t *testing.T, work string) string {
	t.Helper()
	b := test.CreateBinder(t, work)
	if err := b.Close(); err != nil {
		t.Fatalf("Close() error: %v", err)
	}
	dir := filepath.Join(test.Dir, work)
	if last, err := fs.ReadLastClose(dir); err != nil || last == nil || last.Head == "" {
		t.Fatalf("閉じたあとに binder-last.json が無い: %+v, %v", last, err)
	}
	return dir
}

// commitOutside は Binder の外（エージェントの git 等）で記録する。
func commitOutside(t *testing.T, dir, name, author string) {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	w, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name+time.Now().String()), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Add(name); err != nil {
		t.Fatal(err)
	}
	sig := &object.Signature{Name: author, Email: "agent@example.com", When: time.Now()}
	if _, err := w.Commit("outside "+name, &git.CommitOptions{Author: sig, Committer: sig}); err != nil {
		t.Fatal(err)
	}
}

func loadAndTake(t *testing.T, dir string) *binder.ExternalReport {
	t.Helper()
	b, err := binder.Load(dir)
	if err != nil {
		t.Fatalf("binder.Load() error: %v", err)
	}
	defer b.Close()
	rep := b.TakeExternalReport()
	if again := b.TakeExternalReport(); again != nil {
		t.Errorf("2 回目の TakeExternalReport() = %+v, want nil", again)
	}
	return rep
}

// 閉じたあとに外で記録されたら、開いたときに件数と一覧が出る。Binder 自身の自動の記録（システム署名）は数えない
func TestExternalCommitsOnLoad(t *testing.T) {
	dir := createClosedBinder(t, "external_commits")
	commitOutside(t, dir, "a.txt", "agent")
	commitOutside(t, dir, "b.txt", fs.SystemSig().Name)
	commitOutside(t, dir, "c.txt", "agent")

	rep := loadAndTake(t, dir)
	if rep == nil || rep.Commits == nil {
		t.Fatalf("TakeExternalReport() = %+v, want commits", rep)
	}
	if rep.Commits.Count != 2 || len(rep.Commits.Commits) != 2 {
		t.Fatalf("Count = %d, len = %d, want 2", rep.Commits.Count, len(rep.Commits.Commits))
	}
	if !strings.HasPrefix(rep.Commits.Commits[0].Message, "outside c.txt") || rep.Commits.Commits[0].Author != "agent" {
		t.Errorf("新しい順になっていない: %+v", rep.Commits.Commits[0])
	}
	if rep.Commits.Rewound || rep.Crashed {
		t.Errorf("Rewound = %v, Crashed = %v", rep.Commits.Rewound, rep.Crashed)
	}

	// 一度知らせて閉じれば、次は出ない
	if again := loadAndTake(t, dir); again != nil {
		t.Errorf("次に開いたとき = %+v, want nil", again)
	}
}

// 外で何もしていなければ知らせない
func TestExternalNothing(t *testing.T) {
	dir := createClosedBinder(t, "external_nothing")
	if rep := loadAndTake(t, dir); rep != nil {
		t.Errorf("TakeExternalReport() = %+v, want nil", rep)
	}
}

// 前の HEAD が今の HEAD の祖先でなければ（巻き戻し）、件数ではなく巻き戻しとして知らせる
func TestExternalRewound(t *testing.T) {
	dir := createClosedBinder(t, "external_rewound")

	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	head, err := repo.Head()
	if err != nil {
		t.Fatal(err)
	}
	c, err := repo.CommitObject(head.Hash())
	if err != nil {
		t.Fatal(err)
	}
	w, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Reset(&git.ResetOptions{Commit: c.ParentHashes[0], Mode: git.HardReset}); err != nil {
		t.Fatal(err)
	}

	rep := loadAndTake(t, dir)
	if rep == nil || rep.Commits == nil || !rep.Commits.Rewound || rep.Commits.Count != 0 {
		t.Fatalf("TakeExternalReport() = %+v, want rewound", rep)
	}
}

// 比べる相手（binder-last.json）が無ければ知らせない（初めて・古い版で閉じた）
func TestExternalNoBaseline(t *testing.T) {
	dir := createClosedBinder(t, "external_nobaseline")
	if err := os.Remove(filepath.Join(dir, ".git", fs.LastCloseName)); err != nil {
		t.Fatal(err)
	}
	commitOutside(t, dir, "a.txt", "agent")

	if rep := loadAndTake(t, dir); rep != nil {
		t.Errorf("TakeExternalReport() = %+v, want nil", rep)
	}
	// 閉じたので、次からは比べられる
	if last, _ := fs.ReadLastClose(dir); last == nil {
		t.Error("閉じたあとに binder-last.json が書かれていない")
	}
}

// 記録されていない binder.json・db/*.csv は、開いたときにシステム署名で記録して知らせる
// （放っておくと、次にノートを作ったときの記録に黙って混ざる）
func TestExternalUnrecordedTables(t *testing.T) {
	dir := createClosedBinder(t, "external_unrecorded")

	p := filepath.Join(dir, fs.BinderMetaFile)
	buf, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal(buf, &meta); err != nil {
		t.Fatal(err)
	}
	meta["detail"] = "外で書き換えた"
	buf, _ = json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(p, buf, 0644); err != nil {
		t.Fatal(err)
	}

	rep := loadAndTake(t, dir)
	if rep == nil || len(rep.Unrecorded) != 1 || rep.Unrecorded[0] != fs.BinderMetaFile {
		t.Fatalf("TakeExternalReport() = %+v, want unrecorded binder.json", rep)
	}
	// 外で記録されたものではないので、記録の件数には入らない（自分のシステム署名の記録は数えない）
	if rep.Commits != nil && rep.Commits.Count != 0 {
		t.Errorf("Count = %d, want 0", rep.Commits.Count)
	}

	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	head, _ := repo.Head()
	c, _ := repo.CommitObject(head.Hash())
	if !strings.Contains(c.Message, "External") || c.Author.Name != fs.SystemSig().Name {
		t.Errorf("記録が見当たらない: %q by %s", c.Message, c.Author.Name)
	}
	if f, err := c.File(fs.BinderMetaFile); err != nil {
		t.Error(err)
	} else if s, _ := f.Contents(); !strings.Contains(s, "外で書き換えた") {
		t.Error("binder.json の変更が記録に入っていない")
	}
}

// 前に開いていた Binder が落ちた（binder-open.json が残っている）なら、添え書きの印を立てる。
// 外部のツール（tool がある）が落ちたものなら立てない
func TestExternalCrashed(t *testing.T) {
	for _, tc := range []struct {
		work string
		tool string
		want bool
	}{
		{"external_crashed_binder", "", true},
		{"external_crashed_tool", "binder-organize", false},
	} {
		dir := createClosedBinder(t, tc.work)
		info, _ := json.Marshal(fs.OpenInfo{PID: 1, Host: "h", App: "x", OpenedAt: time.Now(), Tool: tc.tool})
		if err := os.WriteFile(filepath.Join(dir, ".git", fs.OpenInfoName), info, 0644); err != nil {
			t.Fatal(err)
		}
		commitOutside(t, dir, "a.txt", "agent")

		rep := loadAndTake(t, dir)
		if rep == nil {
			t.Fatalf("%s: TakeExternalReport() = nil", tc.work)
		}
		if rep.Crashed != tc.want {
			t.Errorf("%s: Crashed = %v, want %v", tc.work, rep.Crashed, tc.want)
		}
	}
}

// 閉じて開き直す操作の間（このプロセスが印を持ち続けている）は、HEAD の動きは Binder 自身のものなので知らせない
func TestExternalSkippedWhileHeld(t *testing.T) {
	dir := createClosedBinder(t, "external_held")
	b, err := binder.Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	// api.App.holdOpen（runClosed）と同じ順: 開いている間に印をもう 1 つ持ち、閉じて、HEAD を動かし、開き直す
	if err := fs.AcquireOpen(dir); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	commitOutside(t, dir, "a.txt", "agent")

	b2, err := binder.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if rep := b2.TakeExternalReport(); rep != nil {
		t.Errorf("印を持っている間に開き直した = %+v, want nil", rep)
	}
	b2.Close()
	fs.ReleaseOpen(dir)
}

// バインダーを開かずに書く操作（LockRepository）は binder-last.json を上書きしない。
// 上書きすると、まだ知らせていない外部の変更が消える
func TestExternalKeptAcrossLockRepository(t *testing.T) {
	dir := createClosedBinder(t, "external_lockrepo")
	commitOutside(t, dir, "a.txt", "agent")

	r, err := binder.LockRepository(dir)
	if err != nil {
		t.Fatal(err)
	}
	r.Close()

	rep := loadAndTake(t, dir)
	if rep == nil || rep.Commits == nil || rep.Commits.Count != 1 {
		t.Fatalf("TakeExternalReport() = %+v, want 1 commit", rep)
	}
}
