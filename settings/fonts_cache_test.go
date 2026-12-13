package settings

import (
	"slices"
	"testing"
)

// TestFontNamesCached は、2 回目から覚えておいた一覧を返し、返した一覧を書き換えても覚えている側は変わらないことを確かめる
func TestFontNamesCached(t *testing.T) {
	first := FontNames()
	if first == nil {
		t.Fatal("FontNames() が nil を返した（フォントが無くても空の一覧を返す）")
	}
	want := slices.Clone(first)
	if len(first) > 0 {
		first[0] = "changed by caller"
	}
	if got := FontNames(); !slices.Equal(got, want) {
		t.Errorf("2 回目の一覧が 1 回目と違う: got %d names, want %d", len(got), len(want))
	}
	if !slices.IsSorted(want) {
		t.Error("フォント名が並んでいない")
	}
}
