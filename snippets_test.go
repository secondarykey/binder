package binder_test

import (
	"binder/settings"
	"binder/test"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestLatestNotesSnippet は、同梱のスニペット「Latest Notes」がそのままテンプレートとして動き、
// ノートのリンクを並べることを検証する（引数の数を間違えるとプレビューがエラーになる）。
func TestLatestNotesSnippet(t *testing.T) {
	data, err := os.ReadFile("setup/_assets/snippets.json")
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	var s settings.Snippets
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("json.Unmarshal() error: %v", err)
	}
	body := ""
	for _, sn := range s.Templates {
		if sn.Name == "Latest Notes" {
			body = sn.Body
		}
	}
	if body == "" {
		t.Fatal("snippet Latest Notes not found")
	}

	b := test.CreateBinder(t, "latest_notes_snippet")
	defer b.Close()
	createDoctorNote(t, b, "latest")

	html, warnings := parseNoteHTML(t, b, "index", true, body)
	if len(warnings) != 0 || !strings.Contains(html, ">latest</a>") {
		t.Errorf("Latest Notes = %q %v, want a link to the note", html, warnings)
	}
}
