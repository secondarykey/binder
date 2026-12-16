package binder_test

import (
	"binder"
	"binder/api/json"
	"testing"
)

func TestCheckTemplate(t *testing.T) {
	tests := []struct {
		name string
		typ  json.TemplateType
		text string
		ok   bool
	}{
		{"layout", json.LayoutTemplateType, `<html><body>{{ template "Content" . }}{{ range childNotes 3 "" "seq" }}{{ .Name }}{{ end }}</body></html>`, true},
		{"content", json.ContentTemplateType, `<article>{{ .Marked }}{{ with nextNote }}{{ .Link }}{{ end }}</article>`, true},
		{"old frame", json.ContentTemplateType, `{{ define "Content" }}{{ .Marked }}{{ end }}`, true},
		{"unknown function", json.LayoutTemplateType, `{{ noSuchFunc }}`, false},
		{"unclosed action", json.ContentTemplateType, `{{ .Marked `, false},
		{"missing end", json.LayoutTemplateType, `{{ range breadcrumb }}{{ .Name }}`, false},
		{"diagram is not a Go template", json.DiagramTemplateType, `{'theme':'base'} {{`, true},
	}
	for _, tt := range tests {
		err := binder.CheckTemplate(tt.typ, tt.text)
		if (err == nil) != tt.ok {
			t.Errorf("%s: CheckTemplate() = %v, want ok=%v", tt.name, err, tt.ok)
		}
	}
}

func TestTemplateFuncNames(t *testing.T) {
	names := binder.TemplateFuncNames()
	want := map[string]bool{"childNotes": false, "childrenNotes": false, "link": false, "formatDate": false}
	for _, n := range names {
		if _, ok := want[n]; ok {
			want[n] = true
		}
	}
	for n, found := range want {
		if !found {
			t.Errorf("%s が無い: %v", n, names)
		}
	}
}
