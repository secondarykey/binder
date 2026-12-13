package binder_test

import (
	"fmt"
	"strings"
	"testing"

	"binder/api/json"
	"binder/test"
)

// TestGetUnreferenced は、どこからも参照されていない図・アセット・レイヤーだけを返すことを検証する。
// 参照元はノートの本文・テンプレート・テキストのアセットで、ID か公開 URL のパスで数える。
func TestGetUnreferenced(t *testing.T) {
	b := test.CreateBinder(t, "unreferenced")
	defer b.Close()

	noteId := getFirstNoteId(t, b)

	newDiagram := func(alias string) *json.Diagram {
		t.Helper()
		// 作るときの alias は ID になるので、作ってから変える
		d, err := b.EditDiagram(&json.Diagram{ParentId: noteId, Name: "D-" + alias})
		if err != nil {
			t.Fatalf("EditDiagram(%s) error: %v", alias, err)
		}
		d.Alias = alias
		if d, err = b.EditDiagram(d); err != nil {
			t.Fatalf("EditDiagram(%s) alias error: %v", alias, err)
		}
		return d
	}
	newLayer := func(parentId, alias string) *json.Layer {
		t.Helper()
		l, err := b.EditLayer(&json.Layer{ParentId: parentId, Name: "L-" + alias})
		if err != nil {
			t.Fatalf("EditLayer(%s) error: %v", alias, err)
		}
		l.Alias = alias
		if l, err = b.EditLayer(l); err != nil {
			t.Fatalf("EditLayer(%s) alias error: %v", alias, err)
		}
		return l
	}
	newTextAsset := func(alias, content string) *json.Asset {
		t.Helper()
		a, err := b.AddTextAsset(noteId, false)
		if err != nil {
			t.Fatalf("AddTextAsset() error: %v", err)
		}
		if alias != "" {
			if err := setAssetAlias(t, b, a.Id, alias); err != nil {
				t.Fatalf("EditAsset(%s) error: %v", alias, err)
			}
		}
		if content != "" {
			if err := b.SaveAssetContent(a.Id, []byte(content)); err != nil {
				t.Fatalf("SaveAssetContent() error: %v", err)
			}
		}
		return a
	}

	floating := newDiagram("floating-diagram")
	byId := newDiagram("by-id")
	byPath := newDiagram("by-path")
	// by-path の頭が同じだけのもの。images/by-path.svg に当たらない
	prefixOnly := newDiagram("by-pa")
	byTemplate := newDiagram("by-template")
	byTextAsset := newDiagram("by-text-asset")

	floatingAsset := newTextAsset("floating.txt", "")
	// 自分の ID を書いているだけのテキストは、参照に数えない
	selfRef := newTextAsset("self.txt", "")
	if err := b.SaveAssetContent(selfRef.Id, []byte(selfRef.Id)); err != nil {
		t.Fatalf("SaveAssetContent(self) error: %v", err)
	}
	// テキストのアセット（CSS など）から図を参照する。このアセット自身は浮いている
	css := newTextAsset("style.css", fmt.Sprintf(`.x { background: url({{ url %q }}); }`, byTextAsset.Id))
	rootAsset := newTextAsset("/robots.txt", "")
	usedAssetByPath := newTextAsset("日本語.txt", "")

	// レイヤー。使われているレイヤーの下敷きは浮いていない
	baseUsed := newTextAsset("base-used.png", "")
	usedLayer := newLayer(baseUsed.Id, "used-layer")
	baseFloating := newTextAsset("base-floating.png", "")
	floatingLayer := newLayer(baseFloating.Id, "floating-layer")

	body := strings.Join([]string{
		fmt.Sprintf(`{{ drawDiagram %q }}`, byId.Id),
		`![](../images/by-path.svg)`,
		`<img src="../layers/used-layer.svg">`,
		// 日本語のエイリアスは URL エンコードして書いてもよい
		`[テキスト](../assets/%E6%97%A5%E6%9C%AC%E8%AA%9E.txt)`,
	}, "\n")
	if err := b.SaveNote(noteId, []byte(body)); err != nil {
		t.Fatalf("SaveNote() error: %v", err)
	}

	layouts, _, _, err := b.GetHTMLTemplates()
	if err != nil || len(layouts) == 0 {
		t.Fatalf("GetHTMLTemplates() = %d layouts, error: %v", len(layouts), err)
	}
	var tmpl strings.Builder
	if err := b.ReadTemplate(&tmpl, layouts[0].Id); err != nil {
		t.Fatalf("ReadTemplate() error: %v", err)
	}
	if err := b.SaveTemplate(layouts[0].Id, []byte(tmpl.String()+fmt.Sprintf("\n{{ drawDiagram %q }}", byTemplate.Id))); err != nil {
		t.Fatalf("SaveTemplate() error: %v", err)
	}

	list, err := b.GetUnreferenced()
	if err != nil {
		t.Fatalf("GetUnreferenced() error: %v", err)
	}
	got := make(map[string]*json.Unreferenced, len(list))
	for _, u := range list {
		got[u.Id] = u
	}

	want := map[string]string{
		floating.Id:      "diagram",
		prefixOnly.Id:    "diagram",
		floatingAsset.Id: "asset",
		selfRef.Id:       "asset",
		css.Id:           "asset",
		baseFloating.Id:  "asset",
		floatingLayer.Id: "layer",
	}
	for id, typ := range want {
		u := got[id]
		if u == nil {
			t.Errorf("%s %s is not listed", typ, id)
			continue
		}
		if u.Type != typ {
			t.Errorf("%s: Type = %q, want %q", id, u.Type, typ)
		}
	}

	notWant := map[string]string{
		byId.Id:            "diagram referenced by id",
		byPath.Id:          "diagram referenced by path",
		byTemplate.Id:      "diagram referenced from a template",
		byTextAsset.Id:     "diagram referenced from a text asset",
		rootAsset.Id:       "root asset",
		usedAssetByPath.Id: "asset referenced by an escaped path",
		baseUsed.Id:        "base of a used layer",
		usedLayer.Id:       "layer referenced by path",
	}
	for id, what := range notWant {
		if got[id] != nil {
			t.Errorf("%s (%s) is listed", what, id)
		}
	}

	if u := got[baseFloating.Id]; u != nil && !u.HasLayers {
		t.Errorf("asset with a layer: HasLayers = false")
	}
	if u := got[floatingAsset.Id]; u != nil && u.HasLayers {
		t.Errorf("asset without layers: HasLayers = true")
	}
	if u := got[floatingLayer.Id]; u != nil && u.ParentId != baseFloating.Id {
		t.Errorf("layer ParentId = %q, want %q", u.ParentId, baseFloating.Id)
	}

	// 図・アセット・レイヤーの順に並ぶ
	order := map[string]int{"diagram": 0, "asset": 1, "layer": 2}
	for i := 1; i < len(list); i++ {
		if order[list[i-1].Type] > order[list[i].Type] {
			t.Errorf("order: %s before %s", list[i-1].Type, list[i].Type)
		}
	}
}
