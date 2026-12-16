package binder

import (
	"html/template"
	"sort"

	"binder/api/json"
	"binder/fs"

	"golang.org/x/xerrors"
)

// TemplateFuncNames は {{...}} で使える関数の名前を並べて返す（ノート本文・テンプレートで共通）。
// binder-mcp の関数の説明（mcptool/functions.md）に漏れが無いかをテストで確かめるのに使う。
func TemplateFuncNames() []string {
	m := defineFuncMap(nil)
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// CheckTemplate は、保存する前にテンプレートの構文を確かめる。
// layout / content は描画するとき（createHTMLTemplate）と同じく html/template で読み、
// 閉じていない {{ }}・知らない関数・{{ end }} の数の食い違いを見つける。
// 中で使う ID が実在するかや、実行したときのエラーは見ない。
// diagram は Mermaid の init の設定（Go のテンプレートではない）なので見ない。
func CheckTemplate(typ json.TemplateType, text string) error {
	if !typ.IsHTML() {
		return nil
	}
	raw := fs.StripTemplateFrame(typ, []byte(text))
	if typ.IsContent() {
		raw = fs.AddTemplateFrame(typ, raw)
	}
	// 関数は名前だけが要る（読むだけで呼ばない）ので、wrapper は無しで作る
	_, err := template.New(fs.TemplatePageRoot).Funcs(defineFuncMap(nil)).Parse(string(raw))
	if err != nil {
		return xerrors.Errorf("template parse error: %w", err)
	}
	return nil
}
