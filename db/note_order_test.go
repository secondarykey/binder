package db_test

import (
	"binder/db"
	"binder/db/model"
	"testing"

	"github.com/google/uuid"
)

func TestParseNoteOrder(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want db.NoteOrder
		err  bool
	}{
		{"", db.SeqOrder, false},
		{"seq", db.NoteOrder{Column: "seq"}, false},
		{"seq desc", db.NoteOrder{Column: "seq", Desc: true}, false},
		{"  Publish_Date   DESC ", db.NoteOrder{Column: "publish_date", Desc: true}, false},
		{"name asc", db.NoteOrder{Column: "name"}, false},
		{"updated_date", db.NoteOrder{Column: "updated_date"}, false},
		{"title", db.SeqOrder, true},
		{"seq down", db.SeqOrder, true},
		{"seq desc, name", db.SeqOrder, true},
		{"name; drop table notes", db.SeqOrder, true},
	} {
		got, err := db.ParseNoteOrder(tt.in)
		if got != tt.want || (err != nil) != tt.err {
			t.Errorf("ParseNoteOrder(%q) = %+v, %v; want %+v, err=%v", tt.in, got, err, tt.want, tt.err)
		}
	}
}

func TestIsNoteOrder(t *testing.T) {
	for in, want := range map[string]bool{
		"seq":                                  true,
		"Name desc":                            true,
		"publish_date":                         true,
		"index":                                false,
		"":                                     false,
		"01a27640-22b5-7539-ac16-7bda7b982b6b": false,
	} {
		if got := db.IsNoteOrder(in); got != want {
			t.Errorf("IsNoteOrder(%q) = %v, want %v", in, got, want)
		}
	}
}

// 新しく作るものを先頭に置くと seq は 0 や負の数になる。csvq でも数の順で並ぶこと
func TestNegativeSeqOrder(t *testing.T) {
	inst := open()
	defer inst.Close()

	parent, _ := uuid.NewV7()
	// seq の順は 4,1,3,0,2 番目（-10,-1,0,2,10）
	ids := insertChildNotes(t, inst, parent.String(), 2, -1, 10, 0, -10)
	want := []string{ids[4], ids[1], ids[3], ids[0], ids[2]}

	if seq, ok, err := inst.GetMinSeq(parent.String()); err != nil || !ok || seq != -10 {
		t.Errorf("GetMinSeq() = %d, %v, %v; want -10", seq, ok, err)
	}
	if seq, err := inst.GetMaxSeq(parent.String()); err != nil || seq != 10 {
		t.Errorf("GetMaxSeq() = %d, %v; want 10", seq, err)
	}
	empty, _ := uuid.NewV7()
	if _, ok, err := inst.GetMinSeq(empty.String()); err != nil || ok {
		t.Errorf("GetMinSeq(no children) ok = %v, %v; want false", ok, err)
	}

	structs, err := inst.FindStructuresByParent(parent.String())
	if err != nil {
		t.Fatalf("FindStructuresByParent() error:%v", err)
	}
	got := make([]string, len(structs))
	for i, s := range structs {
		got[i] = s.Id
	}
	if !equalIds(got, want) {
		t.Errorf("FindStructuresByParent()\n got:%v\nwant:%v", got, want)
	}

	notes, err := inst.FindOrderedNotes(parent.String(), db.SeqOrder, -1, -1)
	if err != nil {
		t.Fatalf("FindOrderedNotes() error:%v", err)
	}
	if got := noteIds(notes); !equalIds(got, want) {
		t.Errorf("FindOrderedNotes(seq)\n got:%v\nwant:%v", got, want)
	}

	notes, err = inst.FindOrderedNotes(parent.String(), db.NoteOrder{Column: "seq", Desc: true}, -1, -1)
	if err != nil {
		t.Fatalf("FindOrderedNotes(seq desc) error:%v", err)
	}
	rev := []string{want[4], want[3], want[2], want[1], want[0]}
	if got := noteIds(notes); !equalIds(got, rev) {
		t.Errorf("FindOrderedNotes(seq desc)\n got:%v\nwant:%v", got, rev)
	}
}

// 列を指定すると、その列の順（同じ値は seq の順）で返す
func TestFindOrderedNotesByColumn(t *testing.T) {
	inst := open()
	defer inst.Close()

	parent, _ := uuid.NewV7()
	ids := insertChildNotes(t, inst, parent.String(), 1, 2, 3, 4)
	// 名前: b, a, b, c（同じ名前の 0 と 2 は seq の順）
	for i, name := range []string{"b", "a", "b", "c"} {
		s, err := inst.GetStructure(ids[i])
		if err != nil {
			t.Fatalf("GetStructure() error:%v", err)
		}
		s.Name = name
		if err := inst.UpdateStructure(s, testOp()); err != nil {
			t.Fatalf("UpdateStructure() error:%v", err)
		}
	}

	check := func(name string, notes []*model.Note, err error, want []string) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s error:%v", name, err)
		}
		if got := noteIds(notes); !equalIds(got, want) {
			t.Errorf("%s\n got:%v\nwant:%v", name, got, want)
		}
	}

	notes, err := inst.FindOrderedNotes(parent.String(), db.NoteOrder{Column: "name"}, -1, -1)
	check("name", notes, err, []string{ids[1], ids[0], ids[2], ids[3]})
	notes, err = inst.FindOrderedNotes(parent.String(), db.NoteOrder{Column: "name", Desc: true}, -1, -1)
	check("name desc", notes, err, []string{ids[3], ids[0], ids[2], ids[1]})

	// 公開の順: 3 → 0 → 2。1 は公開しない
	for _, i := range []int{3, 0, 2} {
		if _, err := inst.PublishStructure(ids[i], testOp()); err != nil {
			t.Fatalf("PublishStructure() error:%v", err)
		}
	}
	notes, err = inst.FindPublishOrderedNotes(parent.String(), db.NoteOrder{Column: "publish_date", Desc: true}, -1, -1)
	check("publish publish_date desc", notes, err, []string{ids[2], ids[0], ids[3]})
	// プレビューでは公開していないものも出る（公開日が空なので desc では最後）
	notes, err = inst.FindOrderedNotes(parent.String(), db.NoteOrder{Column: "publish_date", Desc: true}, -1, -1)
	check("preview publish_date desc", notes, err, []string{ids[2], ids[0], ids[3], ids[1]})
	// 件数の指定は並べた先頭から
	notes, err = inst.FindPublishOrderedNotes(parent.String(), db.NoteOrder{Column: "publish_date"}, 2, -1)
	check("publish publish_date limit 2", notes, err, []string{ids[3], ids[0]})
}

// Less は SQL と同じ並び（同じ値は seq の順）にする
func TestNoteOrderLess(t *testing.T) {
	a := &model.Structure{Seq: 2, Name: "x"}
	b := &model.Structure{Seq: 1, Name: "x"}
	c := &model.Structure{Seq: 3, Name: "a"}
	for _, tt := range []struct {
		order db.NoteOrder
		x, y  *model.Structure
		want  bool
	}{
		{db.SeqOrder, b, a, true},
		{db.SeqOrder, a, b, false},
		{db.NoteOrder{Column: "seq", Desc: true}, a, b, true},
		{db.NoteOrder{Column: "name"}, c, a, true},
		{db.NoteOrder{Column: "name"}, b, a, true}, // 同じ名前は seq の順
		{db.NoteOrder{Column: "name", Desc: true}, b, a, true},
		{db.NoteOrder{Column: "name", Desc: true}, c, a, false},
	} {
		if got := tt.order.Less(tt.x, tt.y); got != tt.want {
			t.Errorf("%+v.Less(seq %d, seq %d) = %v, want %v", tt.order, tt.x.Seq, tt.y.Seq, got, tt.want)
		}
	}
}
