package binder_test

import (
	"binder"
	"binder/db"
	"binder/test"

	"errors"
	"strings"
	"testing"
)

// OS から幾つものファイルを落としても、記録は 1 つ（_docs/ai-editing.md の穴 4）。
// 途中で断られたら、それまでのものは記録して、未記録を残さない。
func TestDropAssetsOneRecord(t *testing.T) {
	b := test.CreateBinder(t, "drop_assets_one_record")
	defer b.Close()

	before, _, err := b.GetOverallHistory(100, 0)
	if err != nil {
		t.Fatal(err)
	}

	css := []byte("body { color: red; }\n")
	assets, err := b.DropAssets("index", []binder.DropFile{
		{Name: "a.css", Data: css},
		{Name: "b.css", Data: css},
		{Name: "c.css", Data: css},
	})
	if err != nil || len(assets) != 3 {
		t.Fatalf("DropAssets() = %d assets, %v", len(assets), err)
	}
	after, _, err := b.GetOverallHistory(100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before)+1 {
		t.Fatalf("記録の数 = %d → %d, want +1", len(before), len(after))
	}
	if msg := after[0].Message; !strings.Contains(msg, "a.css, b.css, c.css") {
		t.Errorf("記録のメッセージ = %q", msg)
	}

	// 2 つ目が既にある名前で断られる: 1 つ目だけ登録して記録する
	assets, err = b.DropAssets("index", []binder.DropFile{
		{Name: "d.css", Data: css},
		{Name: "a.css", Data: css},
		{Name: "e.css", Data: css},
	})
	if !errors.Is(err, db.DuplicateAlias) {
		t.Fatalf("DropAssets() error = %v, want db.DuplicateAlias", err)
	}
	if len(assets) != 1 || assets[0].Name != "d.css" {
		t.Fatalf("登録したアセット = %+v", assets)
	}
	last, _, err := b.GetOverallHistory(100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(last) != len(after)+1 || !strings.Contains(last[0].Message, "d.css") {
		t.Fatalf("断られたあとの記録 = %d 件, 先頭 %q", len(last)-len(after), last[0].Message)
	}
	if ids, err := b.GetModifiedIds(); err != nil || len(ids) != 0 {
		t.Fatalf("未記録が残っている: %v, %v", ids, err)
	}
}
