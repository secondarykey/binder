package api

import (
	"os"
	"path/filepath"
	"testing"

	"binder/fs"
)

// 画面が呼ぶページ作りの API も、状態を調べない（CreateNoteHTML は、まとめて公開するときに 1 件ごとに通る）。
// 公開したノートの実体が無いと、状態を調べる GetNote は失敗する。それを目印にする
func TestCreateNoteHTMLAPIDoesNotCheckStatus(t *testing.T) {
	f := newClosedFixture(t, "api_for_page_status")
	if _, err := f.app.Generate("note", f.noteId, "<p>x</p>"); err != nil {
		t.Fatalf("Generate() error: %v", err)
	}
	if err := os.Remove(filepath.Join(f.dir, filepath.FromSlash(fs.NoteFile(f.noteId)))); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.GetNote(f.noteId); err == nil {
		t.Fatal("GetNote() が失敗しない（このテストの前提が崩れている）")
	}

	for _, local := range []bool{true, false} {
		if r, err := f.app.CreateNoteHTML(f.noteId, local, "<p>x</p>"); err != nil || r.Error != "" {
			t.Errorf("CreateNoteHTML(local=%v) = %+v, %v", local, r, err)
		}
		if r, err := f.app.ParseNote(f.noteId, local, "x"); err != nil || r.Error != "" {
			t.Errorf("ParseNote(local=%v) = %+v, %v", local, r, err)
		}
	}
}
