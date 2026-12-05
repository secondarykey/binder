package binder_test

import (
	"binder/test"
	"testing"
)

// TestExistData は、開き直したあとに見ていたものへ戻るかの判断（ExistData）を検証する
func TestExistData(t *testing.T) {
	b := test.CreateBinder(t, "exist_data")
	defer b.Close()

	id := getFirstNoteId(t, b)
	if !b.ExistData("note", id) {
		t.Errorf("ExistData(note, %q) = false, want true", id)
	}
	if b.ExistData("diagram", id) {
		t.Errorf("ExistData(diagram, %q) = true, want false (種類が違う)", id)
	}
	if b.ExistData("note", "no-such-id") {
		t.Error("ExistData(note, no-such-id) = true, want false")
	}
	if b.ExistData("unknown", id) {
		t.Error("ExistData(unknown) = true, want false")
	}
}

// TestResolveLinkPath はプレビュー内のバインダー内リンクの解決を検証する
func TestResolveLinkPath(t *testing.T) {
	b := test.CreateBinder(t, "resolve_link_path")
	defer b.Close()

	id := getFirstNoteId(t, b)
	s, err := b.GetStructure(id)
	if err != nil {
		t.Fatalf("GetStructure(%q) error: %v", id, err)
	}
	if s.Alias == "" {
		t.Skip("note has no alias")
	}

	t.Run("note", func(t *testing.T) {
		got, err := b.ResolveLinkPath("/pages/" + s.Alias + ".html")
		if err != nil {
			t.Fatalf("ResolveLinkPath() error: %v", err)
		}
		if got == nil {
			t.Fatal("ResolveLinkPath() returned nil, want the note structure")
		}
		if got.Id != id {
			t.Errorf("ResolveLinkPath().Id = %q, want %q", got.Id, id)
		}
	})

	t.Run("unknown alias", func(t *testing.T) {
		got, err := b.ResolveLinkPath("/pages/no-such-alias.html")
		if err != nil {
			t.Fatalf("ResolveLinkPath() error: %v", err)
		}
		if got != nil {
			t.Errorf("ResolveLinkPath() = %v, want nil", got)
		}
	})

	t.Run("index note", func(t *testing.T) {
		// index ノートは docs/ 直下（/index.html）に置かれエイリアス表記にならない
		for _, path := range []string{"/", "/index.html"} {
			got, err := b.ResolveLinkPath(path)
			if err != nil {
				t.Fatalf("ResolveLinkPath(%q) error: %v", path, err)
			}
			if got == nil {
				t.Fatalf("ResolveLinkPath(%q) returned nil, want the index note", path)
			}
			if got.Id != "index" {
				t.Errorf("ResolveLinkPath(%q).Id = %q, want %q", path, got.Id, "index")
			}
		}
	})

	t.Run("not an entity path", func(t *testing.T) {
		// エンティティURLでないパスはエラーにせず nil を返す
		for _, path := range []string{"/style.css", "/pages/", "/images/x.png"} {
			got, err := b.ResolveLinkPath(path)
			if err != nil {
				t.Fatalf("ResolveLinkPath(%q) error: %v", path, err)
			}
			if got != nil {
				t.Errorf("ResolveLinkPath(%q) = %v, want nil", path, got)
			}
		}
	})
}
