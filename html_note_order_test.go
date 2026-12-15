package binder_test

import (
	"binder"
	"binder/api/json"
	"binder/test"
	"strings"
	"testing"
)

// treeChildNames は GetBinderTree で parentId の子の名前を並びの順で返す。
func treeChildNames(t *testing.T, b *binder.Binder, parentId string) string {
	t.Helper()
	tree, err := b.GetBinderTree()
	if err != nil {
		t.Fatalf("GetBinderTree() error: %v", err)
	}
	var find func(leaves []*json.Leaf) *json.Leaf
	find = func(leaves []*json.Leaf) *json.Leaf {
		for _, l := range leaves {
			if l.Id == parentId {
				return l
			}
			if f := find(l.Children); f != nil {
				return f
			}
		}
		return nil
	}
	p := find(tree.Data)
	if p == nil {
		t.Fatalf("leaf %s not found", parentId)
	}
	var sb strings.Builder
	for _, c := range p.Children {
		sb.WriteString("[")
		sb.WriteString(c.Name)
		sb.WriteString("]")
	}
	return sb.String()
}

// TestNewNoteAtTop は、作ったノートが兄弟の先頭に入り（EditNote）、EditNoteLast では最後に入ること、
// 先頭に入れ続けて seq が 0 や負の数になっても、ツリー・childNotes・前後のノートが同じ順になることを検証する。
func TestNewNoteAtTop(t *testing.T) {
	b := test.CreateBinder(t, "new_note_at_top")
	defer b.Close()

	parent := createDoctorNote(t, b, "parent")
	var ids []string
	for _, name := range []string{"x", "y", "z", "w"} {
		n, err := b.EditNote(&json.Note{Name: name, ParentId: parent}, "")
		if err != nil {
			t.Fatalf("EditNote() error: %v", err)
		}
		ids = append(ids, n.Id)
	}
	last := createChildNote(t, b, parent, "last")

	want := "[w][z][y][x][last]"
	if got := treeChildNames(t, b, parent); got != want {
		t.Errorf("tree = %q, want %q", got, want)
	}
	html, _ := parseNoteHTML(t, b, parent, true, `{{ range childNotes }}[{{ .Name }}]{{ end }}`)
	if html != want {
		t.Errorf("childNotes = %q, want %q", html, want)
	}
	// y（seq は 0 より小さい）の前後も同じ順
	if got := pagerNames(t, b, ids[1], parent, true); got != "z|x" {
		t.Errorf("y: prev|next = %q, want %q", got, "z|x")
	}
	if got := pagerNames(t, b, last, parent, true); got != "x|" {
		t.Errorf("last: prev|next = %q, want %q", got, "x|")
	}
}

// TestChildNotesOrder は childNotes の既定がツリーの順で、並び順を指定するとその順になること、
// ID と並び順はどちらも省略でき順番も問わないこと、読めない並び順は警告を出してツリーの順にすることを検証する。
func TestChildNotesOrder(t *testing.T) {
	b := test.CreateBinder(t, "child_notes_order")
	defer b.Close()

	parent := createDoctorNote(t, b, "parent")
	// ツリーの順は b, c, a
	for _, name := range []string{"b", "c", "a"} {
		createChildNote(t, b, parent, name)
	}

	for _, tt := range []struct {
		elm  string
		want string
	}{
		{`{{ range childNotes }}[{{ .Name }}]{{ end }}`, "[b][c][a]"},
		{`{{ range childNotes -1 "" }}[{{ .Name }}]{{ end }}`, "[b][c][a]"},
		{`{{ range childNotes -1 "" "seq" }}[{{ .Name }}]{{ end }}`, "[b][c][a]"},
		{`{{ range childNotes -1 "" "seq desc" }}[{{ .Name }}]{{ end }}`, "[a][c][b]"},
		{`{{ range childNotes -1 "name" }}[{{ .Name }}]{{ end }}`, "[a][b][c]"},
		{`{{ range childNotes 2 "name desc" }}[{{ .Name }}]{{ end }}`, "[c][b]"},
		{`{{ range childNotes -1 "` + parent + `" "name" }}[{{ .Name }}]{{ end }}`, "[a][b][c]"},
		{`{{ range childNotes -1 "name" "` + parent + `" }}[{{ .Name }}]{{ end }}`, "[a][b][c]"},
	} {
		html, warnings := parseNoteHTML(t, b, parent, true, tt.elm)
		if html != tt.want || len(warnings) != 0 {
			t.Errorf("%s = %q %v, want %q", tt.elm, html, warnings, tt.want)
		}
	}

	// 読めない並び順はツリーの順にして警告する
	for _, elm := range []string{
		`{{ range childNotes -1 "" "name dsc" }}[{{ .Name }}]{{ end }}`,
		`{{ range childNotes -1 "" "title desc" }}[{{ .Name }}]{{ end }}`,
	} {
		html, warnings := parseNoteHTML(t, b, parent, true, elm)
		if html != "[b][c][a]" || len(warnings) == 0 {
			t.Errorf("%s = %q %v, want the tree order and a warning", elm, html, warnings)
		}
	}
}

// TestPrevNextNoteOrder は prevNote / nextNote に並び順を渡すと、同じ親の子をその順でたどること、
// 起点と並び順はどちらも省略でき順番も問わないことを検証する。
func TestPrevNextNoteOrder(t *testing.T) {
	b := test.CreateBinder(t, "prev_next_note_order")
	defer b.Close()

	root := createDoctorNote(t, b, "root")
	// ツリーの順は b, c, a。名前の順は a, b, c
	bb := createChildNote(t, b, root, "b")
	createChildNote(t, b, root, "c")
	a := createChildNote(t, b, root, "a")

	for _, tt := range []struct {
		id   string
		args string
		want string
	}{
		{bb, ``, "root|c"},
		{a, ` "` + root + `"`, "c|"},
		{bb, ` "` + root + `" "name"`, "a|c"},
		{bb, ` "name" "` + root + `"`, "a|c"},
		{a, ` "` + root + `" "name"`, "root|b"},
		{bb, ` "` + root + `" "name desc"`, "c|a"},
		{bb, ` "name"`, "a|c"}, // 起点を省略するとバインダー全体
		{bb, ` "" "name"`, "a|c"},
	} {
		elm := `{{ with prevNote` + tt.args + ` }}{{ .Name }}{{ end }}|{{ with nextNote` + tt.args + ` }}{{ .Name }}{{ end }}`
		html, warnings := parseNoteHTML(t, b, tt.id, true, elm)
		if html != tt.want || len(warnings) != 0 {
			t.Errorf("%s: %s = %q %v, want %q", tt.id, elm, html, warnings, tt.want)
		}
	}

	// childNotes と同じ並び順を渡せば、一覧の次と nextNote が揃う
	list, _ := parseNoteHTML(t, b, root, true, `{{ range childNotes -1 "" "name desc" }}[{{ .Name }}]{{ end }}`)
	if list != "[c][b][a]" {
		t.Fatalf("childNotes name desc = %q", list)
	}
	html, _ := parseNoteHTML(t, b, bb, true, `{{ with nextNote "`+root+`" "name desc" }}{{ .Name }}{{ end }}`)
	if html != "a" {
		t.Errorf("nextNote name desc of b = %q, want a", html)
	}
}

// TestMoveNodeKeepsUnchangedRows は、MoveNode が親も seq も変わらない行を書き換えない（更新日時が変わらない）ことを検証する。
func TestMoveNodeKeepsUnchangedRows(t *testing.T) {
	b := test.CreateBinder(t, "move_node_unchanged")
	defer b.Close()

	parent := createDoctorNote(t, b, "parent")
	a := createChildNote(t, b, parent, "a")
	bb := createChildNote(t, b, parent, "b")
	c := createChildNote(t, b, parent, "c")

	before, err := b.GetNote(a)
	if err != nil {
		t.Fatalf("GetNote() error: %v", err)
	}
	// a はそのまま、b と c を入れ替える
	if err := b.MoveNode(parent, []string{a, c, bb}); err != nil {
		t.Fatalf("MoveNode() error: %v", err)
	}
	after, err := b.GetNote(a)
	if err != nil {
		t.Fatalf("GetNote() error: %v", err)
	}
	if !after.StructureUpdated.Equal(before.StructureUpdated) {
		t.Errorf("a was rewritten: %v -> %v", before.StructureUpdated, after.StructureUpdated)
	}
	if got := treeChildNames(t, b, parent); got != "[a][c][b]" {
		t.Errorf("tree = %q, want [a][c][b]", got)
	}
}
