package binder_test

import (
	"binder/settings"
	"binder/test"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestNoteListSnippets は、同梱のスニペット「Latest Notes」「Child Notes」「Breadcrumb」がそのままテンプレートとして動き、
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
	child := createDoctorNote(t, b, "child")

	// Latest Notes・Child Notes は index（child は index の子）、Breadcrumb は child で使う
	for _, tt := range []struct {
		name, page string
	}{
		{"Latest Notes", "index"},
		{"Child Notes", "index"},
		{"Breadcrumb", child},
	} {
		body, ok := bodies[tt.name]
		if !ok {
			t.Errorf("snippet %s not found", tt.name)
			continue
		}
		html, warnings := parseNoteHTML(t, b, tt.page, true, body)
		if len(warnings) != 0 || !strings.Contains(html, ">child</a>") {
			t.Errorf("%s = %q %v, want a link to the note", tt.name, html, warnings)
		}
	}
}
