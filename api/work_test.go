package api

import (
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
