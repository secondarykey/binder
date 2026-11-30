package binder_test

import (
	"binder/api/json"
	"binder/db"
	"binder/fs"
	"binder/test"

	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// 既にあるアセットと同じ名前のファイルを落とすと alias が重なって断られる。
// そのとき assets.csv にも assets/ にも何も残らないことを確かめる。
// 以前は assets.csv に行を書いてから alias を確かめていたため、structure も実体ファイルも無い行が残り、
// 後で「すべてを最新のデータに更新する」が structure を探して失敗していた。
func TestDropAssetDuplicateAliasLeavesNothing(t *testing.T) {
	const work = "drop_asset_duplicate_alias"
	b := test.CreateBinder(t, work)
	defer b.Close()

	data := base64.StdEncoding.EncodeToString([]byte("body { color: red; }\n"))
	if _, err := b.DropAsset(&json.Asset{ParentId: "index"}, "dup.css", data); err != nil {
		t.Fatalf("1 回目の DropAsset() error: %v", err)
	}

	before, err := b.GetDB().FindAssets()
	if err != nil {
		t.Fatalf("db.FindAssets() error: %v", err)
	}
	files := assetFileCount(t, work)

	_, err = b.DropAsset(&json.Asset{ParentId: "index"}, "dup.css", data)
	if !errors.Is(err, db.DuplicateAlias) {
		t.Fatalf("2 回目の DropAsset() error = %v, want db.DuplicateAlias", err)
	}

	after, err := b.GetDB().FindAssets()
	if err != nil {
		t.Fatalf("db.FindAssets() error: %v", err)
	}
	if len(after) != len(before) {
		t.Errorf("assets.csv の行が %d → %d に増えた", len(before), len(after))
	}
	if got := assetFileCount(t, work); got != files {
		t.Errorf("assets/ のファイルが %d → %d に増えた", files, got)
	}

	// 開き直しても Doctor が直すものは無い
	rep, err := b.RunDoctor()
	if err != nil {
		t.Fatalf("RunDoctor() error: %v", err)
	}
	if rep.Repaired() {
		t.Errorf("修復が発生した: %s", rep.Summary())
	}
}

// undoCreate が structure 行・実体テーブル行・実体ファイルを消すことを確かめる。
func TestUndoCreateRemovesEverything(t *testing.T) {
	const work = "undo_create"
	b := test.CreateBinder(t, work)
	defer b.Close()

	d, err := b.EditDiagram(&json.Diagram{Name: "undo", ParentId: "index"})
	if err != nil {
		t.Fatalf("EditDiagram() error: %v", err)
	}
	fn := fs.DiagramFile(d.Id)

	b.UndoCreate("diagram", d.Id, fn)

	if _, err := b.GetDB().GetStructure(d.Id); !db.IsNotExist(err) {
		t.Errorf("structure 行が残っている: err=%v", err)
	}
	if _, err := b.GetDB().GetDiagram(d.Id); !db.IsNotExist(err) {
		t.Errorf("diagrams.csv の行が残っている: err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(test.Dir, work, filepath.FromSlash(fn))); !os.IsNotExist(err) {
		t.Errorf("実体ファイルが残っている: err=%v", err)
	}
}

func assetFileCount(t *testing.T, work string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(test.Dir, work, "assets"))
	if err != nil {
		t.Fatalf("os.ReadDir(assets) error: %v", err)
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			n++
		}
	}
	return n
}
