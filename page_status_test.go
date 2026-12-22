package binder_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"binder/entity"
	"binder/fs"
	"binder/test"
)

// ページを作るときの情報（GetNoteForPage / GetDiagramForPage）は、状態のほかは GetNote / GetDiagram と同じ
func TestForPageHasSameInfo(t *testing.T) {
	b := test.CreateBinder(t, "for_page_same")
	defer b.Close()

	noteId := getFirstNoteId(t, b)
	diag := createDiagram(t, b)
	if _, err := b.PublishNote(noteId, []byte("<p>x</p>")); err != nil {
		t.Fatalf("PublishNote() error: %v", err)
	}

	n, err := b.GetNote(noteId)
	if err != nil {
		t.Fatalf("GetNote() error: %v", err)
	}
	pn, err := b.GetNoteForPage(noteId)
	if err != nil {
		t.Fatalf("GetNoteForPage() error: %v", err)
	}
	pn.UpdatedStatus, pn.PublishStatus = n.UpdatedStatus, n.PublishStatus
	if !reflect.DeepEqual(n, pn) {
		t.Errorf("GetNoteForPage() = %+v, want %+v", pn, n)
	}

	d, err := b.GetDiagram(diag.Id)
	if err != nil {
		t.Fatalf("GetDiagram() error: %v", err)
	}
	if d.PublishStatus != entity.PrivateStatus {
		t.Errorf("GetDiagram().PublishStatus = %v, want %v（状態が付いていない）", d.PublishStatus, entity.PrivateStatus)
	}
	pd, err := b.GetDiagramForPage(diag.Id)
	if err != nil {
		t.Fatalf("GetDiagramForPage() error: %v", err)
	}
	pd.UpdatedStatus, pd.PublishStatus = d.UpdatedStatus, d.PublishStatus
	if !reflect.DeepEqual(d, pd) {
		t.Errorf("GetDiagramForPage() = %+v, want %+v", pd, d)
	}
}

// ページを作るときに状態を調べない（調べると、まとめて公開するときに件数 × 全体の git status になる）。
// 公開したものの実体が無いと、状態を調べる GetNote / GetDiagram は失敗する。それを目印にする
func TestCreateNoteHTMLDoesNotCheckStatus(t *testing.T) {
	const work = "for_page_status"
	b := test.CreateBinder(t, work)
	defer b.Close()

	noteId := getFirstNoteId(t, b)
	diag := createDiagram(t, b)
	if _, err := b.PublishNote(noteId, []byte("<p>x</p>")); err != nil {
		t.Fatalf("PublishNote() error: %v", err)
	}
	if _, err := b.PublishDiagram(diag.Id, []byte("<svg></svg>")); err != nil {
		t.Fatalf("PublishDiagram() error: %v", err)
	}
	for _, fn := range []string{fs.NoteFile(noteId), fs.DiagramFile(diag.Id)} {
		if err := os.Remove(filepath.Join(test.Dir, work, filepath.FromSlash(fn))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.GetNote(noteId); err == nil {
		t.Fatal("GetNote() が失敗しない（このテストの前提が崩れている）")
	}
	if _, err := b.GetDiagram(diag.Id); err == nil {
		t.Fatal("GetDiagram() が失敗しない（このテストの前提が崩れている）")
	}

	n, err := b.GetNoteForPage(noteId)
	if err != nil {
		t.Fatalf("GetNoteForPage() error: %v", err)
	}
	body, warnings, err := b.ParseNote(n, false, `{{ drawDiagram "`+diag.Id+`" }}`)
	if err != nil {
		t.Fatalf("ParseNote() error: %v", err)
	}
	if !strings.Contains(body, "<img src=") || len(warnings) != 0 {
		t.Errorf("ParseNote() = %q, warnings %v", body, warnings)
	}
	html, _, err := b.CreateNoteHTML(n, false, body)
	if err != nil {
		t.Fatalf("CreateNoteHTML() error: %v", err)
	}
	if !strings.Contains(html, body) {
		t.Errorf("CreateNoteHTML() に本文が無い: %s", html)
	}
}
