package binder_test

import (
	"binder/settings"
	"binder/test"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestNoteListSnippets は、同梱のスニペット「Latest Notes」「Child Notes」がそのままテンプレートとして動き、
// ノートのリンクを並べることを検証する（引数の数を間違えるとエラーになり、range が無いと一覧にならない）。
func TestNoteListSnippets(t *testing.T) {
	data, err := os.ReadFile("setup/_assets/snippets.json")
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	var s settings.Snippets
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("json.Unmarshal() error: %v", err)
	}
	bodies := make(map[string]string)
	for _, sn := range s.Templates {
		bodies[sn.Name] = sn.Body
	}

	b := test.CreateBinder(t, "note_list_snippets")
	defer b.Close()
	createDoctorNote(t, b, "child")

	for _, name := range []string{"Latest Notes", "Child Notes"} {
		body, ok := bodies[name]
		if !ok {
			t.Errorf("snippet %s not found", name)
			continue
		}
		// index で使う（child は index の子）
		html, warnings := parseNoteHTML(t, b, "index", true, body)
		if len(warnings) != 0 || !strings.Contains(html, ">child</a>") {
			t.Errorf("%s = %q %v, want a link to the note", name, html, warnings)
		}
	}
}
