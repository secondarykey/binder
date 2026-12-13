package binder

import (
	"net/url"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"binder/api/json"
	"binder/fs"

	"golang.org/x/xerrors"
)

// GetUnreferenced は、どこからも参照されていない（浮いている）図・アセット・レイヤーを返す。
//
// 参照元はノートの本文・テンプレート（レイアウト・コンテンツ・図のスタイル）・テキストのアセット（CSS など）。
// 公開時に参照を解決する仕組み（html_func.go）は ID か公開 URL のパスで引くので、次のどちらかが書かれていれば参照されているとする。
//   - ID（{{drawDiagram "ID"}}・{{assetsImage "ID"}}・{{link "ID"}} など、テンプレート関数の引数）
//   - エイリアスで書いた公開 URL のパス（images/<alias>.svg・layers/<alias>.svg・assets/<alias>。
//     プレビューでも ResolveLinkPath が同じ形で引く）
//
// テンプレートを実行せずに文字列で探す。{{ if }} の中にあるだけのものや、変数に入れてから渡すものも参照として数え、
// 使っているものを浮いていると見せない側に倒す。
//
// 次のものは一覧に出さない。
//   - 使われているレイヤーの下敷きのアセット（drawLayer が描くのに使う）
//   - ルートのアセット（alias が "/" で始まる robots.txt など。参照されなくても公開サイトのルートに置くためにある）
//
// 並びは図・アセット・レイヤーの順、名前順。
func (b *Binder) GetUnreferenced() ([]*json.Unreferenced, error) {

	if b == nil {
		return nil, EmptyError
	}

	structures, err := b.db.FindStructures()
	if err != nil {
		return nil, xerrors.Errorf("db.FindStructures() error: %w", err)
	}

	names := make(map[string]string, len(structures))
	// レイヤーを持つアセット
	hasLayers := make(map[string]bool)
	for _, s := range structures {
		names[s.Id] = s.Name
		if s.Typ == "layer" {
			hasLayers[s.ParentId] = true
		}
	}

	srcs, err := b.referenceSources()
	if err != nil {
		return nil, xerrors.Errorf("referenceSources() error: %w", err)
	}

	referenced := func(id, typ, alias string) bool {
		for _, src := range srcs {
			// テキストのアセットが自分の ID や URL を書いていても、参照とは数えない
			if src.id == id {
				continue
			}
			if strings.Contains(src.text, id) {
				return true
			}
			if alias != "" && containsAliasPath(src.text, typ, alias) {
				return true
			}
		}
		return false
	}

	var rtn []*json.Unreferenced
	// 使われているレイヤーの下敷きのアセット
	layerUsed := make(map[string]bool)
	for _, s := range structures {
		if s.Typ != "layer" {
			continue
		}
		if referenced(s.Id, s.Typ, s.Alias) {
			layerUsed[s.ParentId] = true
			continue
		}
		rtn = append(rtn, newUnreferenced(s.Id, s.Typ, s.Name, s.Alias, s.ParentId, names[s.ParentId], s.Private))
	}

	for _, s := range structures {
		switch s.Typ {
		case "diagram":
		case "asset":
			if fs.IsRootAlias(s.Alias) || layerUsed[s.Id] {
				continue
			}
		default:
			continue
		}
		if referenced(s.Id, s.Typ, s.Alias) {
			continue
		}
		u := newUnreferenced(s.Id, s.Typ, s.Name, s.Alias, s.ParentId, names[s.ParentId], s.Private)
		u.HasLayers = s.Typ == "asset" && hasLayers[s.Id]
		rtn = append(rtn, u)
	}

	order := map[string]int{"diagram": 0, "asset": 1, "layer": 2}
	sort.SliceStable(rtn, func(i, j int) bool {
		if rtn[i].Type != rtn[j].Type {
			return order[rtn[i].Type] < order[rtn[j].Type]
		}
		if rtn[i].Name != rtn[j].Name {
			return rtn[i].Name < rtn[j].Name
		}
		return rtn[i].Id < rtn[j].Id
	})

	return rtn, nil
}

func newUnreferenced(id, typ, name, alias, parentId, parentName string, private bool) *json.Unreferenced {
	return &json.Unreferenced{
		Id: id, Type: typ, Name: name, Alias: alias,
		ParentId: parentId, ParentName: parentName, Private: private,
	}
}

// referenceSource は参照を探す文章 1 つ。id はその文章の持ち主（ノート・テンプレート・アセット）。
type referenceSource struct {
	id   string
	text string
}

// referenceSources は参照を探す文章（ノートの本文・テンプレート・テキストのアセット）を集める。
// 読めないものがあればエラーにする（読めないまま続けると、使っているものを浮いていると見せてしまう）。
func (b *Binder) referenceSources() ([]*referenceSource, error) {

	var srcs []*referenceSource

	notes, err := b.db.FindNotes()
	if err != nil {
		return nil, xerrors.Errorf("db.FindNotes() error: %w", err)
	}
	for _, n := range notes {
		var w strings.Builder
		if err := b.ReadNote(&w, n.Id); err != nil {
			return nil, xerrors.Errorf("ReadNote(%s) error: %w", n.Id, err)
		}
		srcs = append(srcs, &referenceSource{id: n.Id, text: w.String()})
	}

	templates, err := b.db.FindTemplates()
	if err != nil {
		return nil, xerrors.Errorf("db.FindTemplates() error: %w", err)
	}
	for _, t := range templates {
		var w strings.Builder
		if err := b.fileSystem.ReadTemplate(&w, t.To()); err != nil {
			return nil, xerrors.Errorf("fs.ReadTemplate(%s) error: %w", t.Id, err)
		}
		srcs = append(srcs, &referenceSource{id: t.Id, text: w.String()})
	}

	assets, err := b.db.FindAssets()
	if err != nil {
		return nil, xerrors.Errorf("db.FindAssets() error: %w", err)
	}
	for _, a := range assets {
		if a.Binary {
			continue
		}
		data, _, err := b.ReadAssetBytes(a.Id)
		if err != nil {
			return nil, xerrors.Errorf("ReadAssetBytes(%s) error: %w", a.Id, err)
		}
		srcs = append(srcs, &referenceSource{id: a.Id, text: string(data)})
	}

	return srcs, nil
}

// containsAliasPath は text にエイリアスで書いた公開 URL のパス（parseAliasFromPath が引く形）があるかを返す。
// 日本語などのエイリアスは URL エンコードして書くこともあるので、その形も探す。
func containsAliasPath(text, typ, alias string) bool {
	var prefix, suffix string
	switch typ {
	case "diagram":
		prefix, suffix = "images/", ".svg"
	case "layer":
		prefix, suffix = "layers/", ".svg"
	case "asset":
		prefix = "assets/"
	default:
		return false
	}

	forms := []string{alias}
	if esc := (&url.URL{Path: alias}).EscapedPath(); esc != alias {
		forms = append(forms, esc)
	}
	for _, a := range forms {
		if containsPath(text, prefix+a+suffix) {
			return true
		}
	}
	return false
}

// containsPath は text に p がパスとして（後ろにパスの文字が続かずに）あるかを返す。
// assets/a が assets/abc.png に当たらないようにする。
func containsPath(text, p string) bool {
	for i := 0; ; {
		k := strings.Index(text[i:], p)
		if k < 0 {
			return false
		}
		end := i + k + len(p)
		if end >= len(text) {
			return true
		}
		r, _ := utf8.DecodeRuneInString(text[end:])
		if !isPathRune(r) {
			return true
		}
		i = i + k + 1
	}
}

func isPathRune(r rune) bool {
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return true
	}
	return strings.ContainsRune("._-/~%", r)
}
