package db

import (
	"cmp"
	"slices"
	"strings"

	"binder/db/model"

	"golang.org/x/xerrors"
)

// NoteOrder はノートの一覧（テンプレート関数の childNotes・prevNote・nextNote）の並び順。
// 同じ値のものは seq（ツリーの順）で並べる。
type NoteOrder struct {
	Column string
	Desc   bool
}

// SeqOrder はツリーの順。並び順を指定しないときはこれ。
var SeqOrder = NoteOrder{Column: "seq"}

// noteOrderColumns は並べられる列。ORDER BY にそのまま入るので、ここにある名前だけを受け付ける。
var noteOrderColumns = []string{"seq", "name", "publish_date", "republish_date", "updated_date", "created_date"}

func isNoteOrderColumn(c string) bool {
	return slices.Contains(noteOrderColumns, c)
}

// IsNoteOrder は s が並び順の指定に見えるか（最初の語が並べられる列の名前か）を返す。
// テンプレート関数で、渡された文字列が ID か並び順かを見分けるのに使う（ノートの ID は列の名前にならない）。
func IsNoteOrder(s string) bool {
	f := strings.Fields(strings.ToLower(s))
	return len(f) > 0 && isNoteOrderColumn(f[0])
}

// ParseNoteOrder は "列名 [asc|desc]" を読む。空なら SeqOrder。
// 読めないときは SeqOrder とエラーを返す。
func ParseNoteOrder(s string) (NoteOrder, error) {
	f := strings.Fields(strings.ToLower(s))
	if len(f) == 0 {
		return SeqOrder, nil
	}
	if len(f) > 2 || !isNoteOrderColumn(f[0]) {
		return SeqOrder, xerrors.Errorf("unknown order %q: write \"column [asc|desc]\" (column: %s)", s, strings.Join(noteOrderColumns, ", "))
	}
	o := NoteOrder{Column: f[0]}
	if len(f) == 2 {
		switch f[1] {
		case "asc":
		case "desc":
			o.Desc = true
		default:
			return SeqOrder, xerrors.Errorf("unknown order %q: the direction is asc or desc", s)
		}
	}
	return o, nil
}

// sql は ORDER BY に書く文字列を返す。
func (o NoteOrder) sql() string {
	rtn := o.Column
	if o.Desc {
		rtn += " desc"
	}
	if o.Column != "seq" {
		rtn += ", seq"
	}
	return rtn
}

// Less は a を b より前に並べるかを返す（SQL の ORDER BY と同じ並び）。
func (o NoteOrder) Less(a, b *model.Structure) bool {
	c := o.compare(a, b)
	if o.Desc {
		c = -c
	}
	if c != 0 {
		return c < 0
	}
	return a.Seq < b.Seq
}

func (o NoteOrder) compare(a, b *model.Structure) int {
	switch o.Column {
	case "name":
		return strings.Compare(a.Name, b.Name)
	case "publish_date":
		return a.Publish.Compare(b.Publish)
	case "republish_date":
		return a.Republish.Compare(b.Republish)
	case "updated_date":
		return a.Updated.Compare(b.Updated)
	case "created_date":
		return a.Created.Compare(b.Created)
	}
	return cmp.Compare(a.Seq, b.Seq)
}
