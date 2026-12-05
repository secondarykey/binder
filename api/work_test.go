package api

import (
	"binder"
	"binder/api/json"
	"binder/fs"
	"strings"
	"testing"
)

// 作業（_docs/ai-editing.md の穴 4）の記録は、全体の履歴で 1 件にまとまり、作業全体の差と「この作業の前に戻す」が使える。
func TestOverallHistoryWork(t *testing.T) {
	f := newClosedFixture(t, "work_history")

	f.record("before\n")
	history, err := f.app.GetOverallHistory(10, 0)
	if err != nil || len(history.Entries) == 0 {
		t.Fatalf("GetOverallHistory() = %+v, %v", history, err)
	}
	before := history.Entries[0].Hash

	f.app.current.SetWork("w1")
	f.record("a\n")
	f.record("b\n")
	f.app.current.SetWork("")

	history, err = f.app.GetOverallHistory(10, 0)
	if err != nil {
		t.Fatalf("GetOverallHistory() error: %v", err)
	}
	w := history.Entries[0]
	if w.Work != "w1" || w.Base != before || len(w.Commits) != 2 {
		t.Fatalf("作業の件 = work %q, base %s (want %s), %d commits", w.Work, w.Base, before, len(w.Commits))
	}
	if w.Hash != w.Commits[0].Hash || w.Message != "edit: b" || w.Commits[1].Message != "edit: a" {
		t.Fatalf("作業の件 = %+v, commits[1] = %+v", w, w.Commits[1])
	}
	if h := history.Entries[1]; h.Hash != before || h.Work != "" || h.Commits != nil {
		t.Fatalf("作業の前の件 = %+v", h)
	}

	files, err := f.app.GetWorkFiles(w.Base, w.Hash)
	if err != nil {
		t.Fatalf("GetWorkFiles() error: %v", err)
	}
	found := false
	for _, e := range files {
		if e.Typ == "note" && e.Id == f.noteId && e.Action == "modified" {
			found = true
		}
	}
	if !found {
		t.Fatalf("GetWorkFiles() = %+v, want note %s modified", files, f.noteId)
	}

	// ノートごとの履歴にも trailer は出ない
	fileHistory, err := f.app.GetHistory("note", f.noteId, 10, 0)
	if err != nil || len(fileHistory.Entries) == 0 || fileHistory.Entries[0].Message != "edit: b" {
		t.Fatalf("GetHistory() = %+v, %v", fileHistory, err)
	}

	// バインダーを開かずに読んでも同じ
	if err := f.app.CloseBinder(); err != nil {
		t.Fatalf("CloseBinder() error: %v", err)
	}
	page, err := f.app.GetOverallHistoryByPath(f.dir, 10, 0)
	if err != nil || len(page.Entries) == 0 || page.Entries[0].Work != "w1" || len(page.Entries[0].Commits) != 2 {
		t.Fatalf("GetOverallHistoryByPath() = %+v, %v", page, err)
	}
	byPath, err := f.app.GetWorkFilesByPath(f.dir, w.Base, w.Hash)
	if err != nil || len(byPath) != len(files) {
		t.Fatalf("GetWorkFilesByPath() = %+v, %v (want %d files)", byPath, err, len(files))
	}

	// この作業の前に戻す = Base へ戻す
	res, err := f.app.RestoreToCommitByPath(f.dir, w.Base)
	if err != nil || res.Status != statusSuccess {
		t.Fatalf("RestoreToCommitByPath() = %+v, %v", res, err)
	}
	if _, err := f.app.LoadBinder(f.dir); err != nil {
		t.Fatalf("LoadBinder() error: %v", err)
	}
	if got := f.note(); got != "before\n" {
		t.Fatalf("作業の前に戻したあとの中身 = %q, want before", got)
	}
}

// mergeWorkEntry は全体の履歴の先頭が取り込みの作業であることを確かめ、それを返す。
func mergeWorkEntry(t *testing.T, f *closedFixture, before string) *json.HistoryEntry {
	t.Helper()
	history, err := f.app.GetOverallHistory(10, 0)
	if err != nil || len(history.Entries) == 0 {
		t.Fatalf("GetOverallHistory() = %+v, %v", history, err)
	}
	w := history.Entries[0]
	if w.Work == "" || w.WorkKind != fs.WorkKindMerge || w.Base != before {
		t.Fatalf("先頭 = work %q, kind %q, base %s (want %s)", w.Work, w.WorkKind, w.Base, before)
	}
	var msgs []string
	for _, c := range w.Commits {
		msgs = append(msgs, strings.SplitN(c.Message, "\n", 2)[0])
	}
	// 新しい順: 取り込みの記録のノート … 取り込みの記録（いちばん古い）
	if len(msgs) < 2 || !strings.HasPrefix(msgs[0], "DB Merge Log") || msgs[len(msgs)-1] != "Merge remote branch" {
		t.Fatalf("取り込みの作業の記録 = %q", msgs)
	}
	if f.app.current.Work().ID != "" {
		t.Fatalf("取り込みのあとも作業の印が残っている: %+v", f.app.current.Work())
	}
	return w
}

// 衝突なしの取り込みは 1 つの作業（種類 merge）にまとまり、取り込む前（こちらの HEAD）へ戻せる。
func TestMergeWork(t *testing.T) {
	f := newClosedFixture(t, "work_merge")
	base := f.branch()

	if _, err := f.app.CreateBranch("feature"); err != nil {
		t.Fatalf("CreateBranch() error: %v", err)
	}
	f.record("theirs\n")
	if _, err := f.app.SwitchBranch(base); err != nil {
		t.Fatalf("SwitchBranch() error: %v", err)
	}
	if _, err := f.app.EditNote(&json.Note{ParentId: f.noteId, Name: "ours note"}, ""); err != nil {
		t.Fatalf("EditNote() error: %v", err)
	}
	history, err := f.app.GetOverallHistory(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	before := history.Entries[0].Hash
	notesBefore := f.noteIds()

	res, err := f.app.MergeFromLocal("feature")
	if err != nil || res.Status != statusSuccess {
		t.Fatalf("MergeFromLocal() = %+v, %v", res, err)
	}
	f.requireOpen(res.Address)
	w := mergeWorkEntry(t, f, before)

	// 取り込む前に戻すと、取り込んだ中身も取り込みの記録のノートも無くなる
	restored, err := f.app.RestoreToCommit(w.Base)
	if err != nil || restored.Status != statusSuccess {
		t.Fatalf("RestoreToCommit() = %+v, %v", restored, err)
	}
	f.requireOpen(restored.Address)
	if got := f.note(); got == "theirs\n" {
		t.Fatalf("取り込む前に戻したのに取り込んだ中身のまま")
	}
	if got := f.noteIds(); len(got) != len(notesBefore) {
		t.Fatalf("ノートの数 = %d, want %d", len(got), len(notesBefore))
	}
}

// 衝突を選んで取り込んだときも 1 つの作業にまとまる。早送りでは印を付けない（自分の記録ができない）。
func TestMergeWorkResolvedAndFastForward(t *testing.T) {
	f := newClosedFixture(t, "work_merge_resolved")
	base := f.branch()

	if _, err := f.app.CreateBranch("feature"); err != nil {
		t.Fatalf("CreateBranch() error: %v", err)
	}
	f.record("theirs\n")
	if _, err := f.app.SwitchBranch(base); err != nil {
		t.Fatalf("SwitchBranch() error: %v", err)
	}
	f.record("ours\n")
	history, err := f.app.GetOverallHistory(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	before := history.Entries[0].Hash

	res, err := f.app.MergeFromLocal("feature")
	if err != nil || res.Status != binder.MergeConflicts {
		t.Fatalf("MergeFromLocal() = %+v, %v", res, err)
	}
	f.requireOpen(res.Address)
	// 衝突の時点では記録しないので、作業の印も残らない
	if f.app.current.Work().ID != "" {
		t.Fatalf("衝突の時点で作業の印が残っている")
	}
	applied, err := f.app.ApplyMergeResolution(&json.MergeResolution{
		BaseHash: res.BaseHash, OursHash: res.OursHash, TheirsHash: res.TheirsHash, SourceBranch: "feature",
		Resolutions: []*json.FileResolution{{Path: res.Conflicts[0].Path, Resolution: "theirs"}},
	})
	if err != nil || applied.Status != statusSuccess {
		t.Fatalf("ApplyMergeResolution() = %+v, %v", applied, err)
	}
	f.requireOpen(applied.Address)
	mergeWorkEntry(t, f, before)

	// 早送り: feature を進めて取り込むと、相手の記録がそのまま先頭に来る
	if _, err := f.app.SwitchBranch("feature"); err != nil {
		t.Fatalf("SwitchBranch(feature) error: %v", err)
	}
	if res, err := f.app.MergeFromLocal(base); err != nil || res.Status != statusSuccess {
		t.Fatalf("MergeFromLocal(%s) = %+v, %v", base, res, err)
	}
	history, err = f.app.GetOverallHistory(10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if h := history.Entries[0]; h.WorkKind != fs.WorkKindMerge {
		t.Fatalf("早送りで取り込んだ相手の先頭 = %+v（取り込みの作業がそのまま来るはず）", h)
	}
}
