package binder_test

import (
	"binder/api/json"
	"binder/test"
	"bytes"
	"testing"
)

func createDiagram(t *testing.T, b interface {
	GetBinderTree() (*json.Tree, error)
	EditDiagram(d *json.Diagram) (*json.Diagram, error)
}) *json.Diagram {
	t.Helper()
	tree, err := b.GetBinderTree()
	if err != nil {
		t.Fatalf("GetBinderTree() error: %v", err)
	}
	// Use the first note as parent
	noteLeaf := findLeafByType(tree.Data, "note")
	if noteLeaf == nil {
		t.Fatal("no note found in binder tree for diagram parent")
	}

	d := &json.Diagram{
		ParentId: noteLeaf.Id,
		Name:     "TestDiagram",
	}
	created, err := b.EditDiagram(d)
	if err != nil {
		t.Fatalf("EditDiagram() create error: %v", err)
	}
	return created
}

func TestGetDiagram(t *testing.T) {
	b := test.CreateBinder(t, "get_diagram")
	defer b.Close()

	created := createDiagram(t, b)

	got, err := b.GetDiagram(created.Id)
	if err != nil {
		t.Fatalf("GetDiagram(%q) error: %v", created.Id, err)
	}
	if got == nil {
		t.Fatal("GetDiagram() returned nil")
	}
	if got.Id != created.Id {
		t.Errorf("GetDiagram().Id = %q, want %q", got.Id, created.Id)
	}
	if got.Name != "TestDiagram" {
		t.Errorf("GetDiagram().Name = %q, want %q", got.Name, "TestDiagram")
	}
}

func TestEditDiagram(t *testing.T) {
	b := test.CreateBinder(t, "edit_diagram")
	defer b.Close()

	created := createDiagram(t, b)

	created.Name = "EditedDiagram"
	edited, err := b.EditDiagram(created)
	if err != nil {
		t.Fatalf("EditDiagram() update error: %v", err)
	}
	if edited.Name != "EditedDiagram" {
		t.Errorf("EditDiagram().Name = %q, want %q", edited.Name, "EditedDiagram")
	}

	got, err := b.GetDiagram(created.Id)
	if err != nil {
		t.Fatalf("GetDiagram() after edit error: %v", err)
	}
	if got.Name != "EditedDiagram" {
		t.Errorf("Name after edit = %q, want %q", got.Name, "EditedDiagram")
	}
}

// スタイルテンプレートを指定せずに作ると、先頭の図のスタイルテンプレートが入る
// （画面以外＝MCP から作ったときも画面と同じになる）。指定したものはそのまま残す。
func TestEditDiagramDefaultStyleTemplate(t *testing.T) {
	b := test.CreateBinder(t, "edit_diagram_default_style")
	defer b.Close()

	_, _, diagrams, err := b.GetHTMLTemplates()
	if err != nil {
		t.Fatalf("GetHTMLTemplates() error: %v", err)
	}
	if len(diagrams) == 0 {
		t.Fatal("no diagram template in the test binder")
	}
	want := diagrams[0].Id

	created := createDiagram(t, b)
	got, err := b.GetDiagram(created.Id)
	if err != nil {
		t.Fatalf("GetDiagram() error: %v", err)
	}
	if got.StyleTemplate != want {
		t.Errorf("StyleTemplate = %q, want %q", got.StyleTemplate, want)
	}

	// 指定したものは置き換えない
	d, err := b.EditDiagram(&json.Diagram{ParentId: created.ParentId, Name: "Styled", StyleTemplate: "other_style"})
	if err != nil {
		t.Fatalf("EditDiagram() error: %v", err)
	}
	got, err = b.GetDiagram(d.Id)
	if err != nil {
		t.Fatalf("GetDiagram() error: %v", err)
	}
	if got.StyleTemplate != "other_style" {
		t.Errorf("StyleTemplate = %q, want %q", got.StyleTemplate, "other_style")
	}
}

// 作るときに渡した非公開は残る（画面は親の非公開を渡して引き継ぐ。前は Structure に入らず消えていた）
func TestCreateKeepsPrivate(t *testing.T) {
	b := test.CreateBinder(t, "create_keeps_private")
	defer b.Close()

	parent := createDiagram(t, b).ParentId

	n, err := b.EditNote(&json.Note{ParentId: parent, Name: "PrivateNote", Private: true}, "")
	if err != nil {
		t.Fatalf("EditNote() error: %v", err)
	}
	if got, err := b.GetNote(n.Id); err != nil || !got.Private {
		t.Errorf("note Private = %v (err %v), want true", got != nil && got.Private, err)
	}

	d, err := b.EditDiagram(&json.Diagram{ParentId: parent, Name: "PrivateDiagram", Private: true})
	if err != nil {
		t.Fatalf("EditDiagram() error: %v", err)
	}
	if got, err := b.GetDiagram(d.Id); err != nil || !got.Private {
		t.Errorf("diagram Private = %v (err %v), want true", got != nil && got.Private, err)
	}

	a, err := b.AddTextAsset(parent, true)
	if err != nil {
		t.Fatalf("AddTextAsset() error: %v", err)
	}
	if got, err := b.GetAsset(a.Id); err != nil || !got.Private {
		t.Errorf("asset Private = %v (err %v), want true", got != nil && got.Private, err)
	}

	// 渡さなければ公開のまま
	pub, err := b.EditNote(&json.Note{ParentId: parent, Name: "PublicNote"}, "")
	if err != nil {
		t.Fatalf("EditNote() error: %v", err)
	}
	if got, err := b.GetNote(pub.Id); err != nil || got.Private {
		t.Errorf("public note Private = %v (err %v), want false", got != nil && got.Private, err)
	}
}

func TestRemoveDiagram(t *testing.T) {
	b := test.CreateBinder(t, "remove_diagram")
	defer b.Close()

	created := createDiagram(t, b)

	_, err := b.RemoveDiagram(created.Id)
	if err != nil {
		t.Fatalf("RemoveDiagram() error: %v", err)
	}

	_, err = b.GetDiagram(created.Id)
	if err == nil {
		t.Error("GetDiagram() after RemoveDiagram should return error")
	}
}

func TestOpenDiagram(t *testing.T) {
	b := test.CreateBinder(t, "open_diagram")
	defer b.Close()

	created := createDiagram(t, b)

	var buf bytes.Buffer
	err := b.ReadDiagram(&buf, created.Id)
	if err != nil {
		t.Fatalf("ReadDiagram() error: %v", err)
	}
	// Newly created diagram content may be empty, just verify no error
}

func TestSaveDiagram(t *testing.T) {
	b := test.CreateBinder(t, "save_diagram")
	defer b.Close()

	created := createDiagram(t, b)

	content := []byte("graph TD;\n    A-->B;")
	err := b.SaveDiagram(created.Id, content)
	if err != nil {
		t.Fatalf("SaveDiagram() error: %v", err)
	}

	var buf bytes.Buffer
	err = b.ReadDiagram(&buf, created.Id)
	if err != nil {
		t.Fatalf("ReadDiagram() after save error: %v", err)
	}
	if buf.String() != string(content) {
		t.Errorf("ReadDiagram() after save = %q, want %q", buf.String(), string(content))
	}
}

func TestGetUnpublishedDiagrams(t *testing.T) {
	b := test.CreateBinder(t, "publish_diagrams")

	// 作ったばかりのバインダーにあるダイアグラム（テンプレートの分）も未公開に数える
	before, err := b.GetUnpublishedDiagrams()
	if err != nil {
		t.Fatalf("GetUnpublishedDiagrams() error: %v", err)
	}

	// ダイアグラムを作成
	d := &json.Diagram{
		ParentId:      "index",
		Name:          "TestDiagram",
		StyleTemplate: "diagram_style",
	}
	_, err = b.EditDiagram(d)
	if err != nil {
		t.Fatalf("EditDiagram() error: %v", err)
	}

	all, err := b.GetUnpublishedDiagrams()
	if err != nil {
		t.Errorf("GetUnpublishedDiagrams() error: %v", err)
	} else if len(all) != len(before)+1 {
		t.Errorf("GetUnpublishedDiagrams() length want %d got %d", len(before)+1, len(all))
	}

	//公開する

	//更新する

	//非公開にする
}
