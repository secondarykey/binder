package fs_test

import (
	"binder/fs"
	"binder/test"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseWork(t *testing.T) {
	tests := []struct {
		name, in, body, id, kind string
	}{
		{"無い", "DB Update : notes\n", "DB Update : notes\n", "", ""},
		{"1 行だけ", "DB Update : notes\n\nBinder-Work: w1\n", "DB Update : notes", "w1", ""},
		{"改行なしで終わる", "msg\n\nBinder-Work: w1", "msg", "w1", ""},
		{"ほかの trailer は残す", "msg\n\nCo-Authored-By: x\nBinder-Work: w1\n", "msg\n\nCo-Authored-By: x", "w1", ""},
		{"本文の途中は trailer ではない", "msg\n\nBinder-Work: w1\n\nmore\n", "msg\n\nBinder-Work: w1\n\nmore\n", "", ""},
		{"段落が 1 つだけ", "Binder-Work: w1\n", "Binder-Work: w1\n", "", ""},
		{"種類", "msg\n\nBinder-Work: w1\nBinder-Work-Kind: merge\n", "msg", "w1", "merge"},
		{"ID の無い種類は作業ではない", "msg\n\nBinder-Work-Kind: merge\n", "msg\n\nBinder-Work-Kind: merge\n", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, w := fs.ParseWork(tt.in)
			if body != tt.body || w.ID != tt.id || w.Kind != tt.kind {
				t.Errorf("ParseWork(%q) = %q, %+v, want %q, %q, %q", tt.in, body, w, tt.body, tt.id, tt.kind)
			}
		})
	}
}

// commitText は file を content にして記録する。
func commitText(t *testing.T, f *fs.FileSystem, dir, file, content, msg string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}
	if err := f.AddFile(file); err != nil {
		t.Fatalf("AddFile() error: %v", err)
	}
	if err := f.Commit(msg, file); err != nil {
		t.Fatalf("Commit(%s) error: %v", msg, err)
	}
}

// rowShape は行を「作業の ID:件数」の並びにする。作業でない行は「-:1」。
func rowShape(rows []*fs.HistoryRow) string {
	var s []string
	for _, r := range rows {
		w := r.Work
		if w == "" {
			w = "-"
		}
		s = append(s, w+":"+string(rune('0'+len(r.Commits))))
	}
	return strings.Join(s, " ")
}

func TestWorkRows(t *testing.T) {

	dir := filepath.Join(test.Dir, "work_rows")
	f, err := fs.New(dir)
	if err != nil {
		t.Fatalf("fs.New() error: %v", err)
	}

	// 古い順: a(作業 w1 の 2 件) → b → c,d(作業 w2 の 2 件) → e(作業 w1 だが続いていない)
	f.SetWork("w1")
	commitText(t, f, dir, "a.txt", "1", "a1")
	commitText(t, f, dir, "a.txt", "2", "a2")
	f.SetWork("")
	commitText(t, f, dir, "b.txt", "1", "b")
	f.SetWork("w2")
	commitText(t, f, dir, "c.txt", "1", "c")
	commitText(t, f, dir, "d.txt", "1", "d")
	f.SetWork("w1")
	commitText(t, f, dir, "e.txt", "1", "e")
	f.SetWork("")

	rows, hasMore, err := f.GetOverallHistoryRows(10, 0)
	if err != nil {
		t.Fatalf("GetOverallHistoryRows() error: %v", err)
	}
	if hasMore {
		t.Errorf("hasMore = true")
	}
	if got := rowShape(rows); got != "w1:1 w2:2 -:1 w1:2" {
		t.Fatalf("rows = %s", got)
	}

	// trailer は外してある
	if rows[1].Commits[0].Message != "d" || rows[1].Commits[1].Message != "c" {
		t.Errorf("messages = %q, %q", rows[1].Commits[0].Message, rows[1].Commits[1].Message)
	}
	// Base は作業のいちばん古い記録の親
	if rows[1].Base != rows[2].Commits[0].Hash {
		t.Errorf("w2 Base = %s, want b (%s)", rows[1].Base, rows[2].Commits[0].Hash)
	}
	// 最初の記録から始まる作業には Base が無い
	if rows[3].Base != "" {
		t.Errorf("first work Base = %s, want empty", rows[3].Base)
	}
	// 作業でない行には Base を入れない
	if rows[2].Base != "" {
		t.Errorf("plain row Base = %s", rows[2].Base)
	}

	// ページは行で数える
	page, hasMore, err := f.GetOverallHistoryRows(2, 1)
	if err != nil {
		t.Fatalf("GetOverallHistoryRows(2, 1) error: %v", err)
	}
	if got := rowShape(page); got != "w2:2 -:1" || !hasMore {
		t.Errorf("page = %s, hasMore = %v", got, hasMore)
	}
	page, hasMore, err = f.GetOverallHistoryRows(2, 3)
	if err != nil {
		t.Fatalf("GetOverallHistoryRows(2, 3) error: %v", err)
	}
	if got := rowShape(page); got != "w1:2" || hasMore {
		t.Errorf("last page = %s, hasMore = %v", got, hasMore)
	}
	page, _, err = f.GetOverallHistoryRows(2, 4)
	if err != nil || len(page) != 0 {
		t.Errorf("past the end = %v, %v", page, err)
	}

	// 1 件ずつの履歴でも trailer を外し、作業の ID を持つ
	flat, _, err := f.GetOverallHistory(10, 0)
	if err != nil {
		t.Fatalf("GetOverallHistory() error: %v", err)
	}
	if flat[0].Message != "e" || flat[0].Work != "w1" || flat[2].Work != "w2" {
		t.Errorf("flat[0] = %+v, flat[2] = %+v", flat[0], flat[2])
	}

	// 作業全体で変わったファイル
	files, err := f.GetWorkFiles(rows[1].Base, rows[1].Commits[0].Hash)
	if err != nil {
		t.Fatalf("GetWorkFiles() error: %v", err)
	}
	var paths []string
	for _, file := range files {
		paths = append(paths, file.Path+":"+file.Action)
	}
	if got := strings.Join(paths, " "); got != "c.txt:added d.txt:added" {
		t.Errorf("work files = %s", got)
	}
	files, err = f.GetWorkFiles("", rows[3].Commits[0].Hash)
	if err != nil {
		t.Fatalf("GetWorkFiles(empty) error: %v", err)
	}
	if len(files) != 1 || files[0].Path != "a.txt" || files[0].Action != "added" {
		t.Errorf("first work files = %+v", files)
	}
}
