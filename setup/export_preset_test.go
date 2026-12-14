package setup_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"binder/db"
	"binder/setup"
	"binder/test"
)

// 組み込みのテンプレートで作ったバインダーを書き出し、書き出したものから作り直すと同じ中身になる。
func TestExportPresetRoundTrip(t *testing.T) {
	for _, typ := range []string{setup.InstallTypeSimple, setup.InstallTypeDocument, setup.InstallTypeBlog} {
		t.Run(typ, func(t *testing.T) {
			base := filepath.Join(test.Dir, "export_"+typ)
			src := filepath.Join(base, "src")
			out := filepath.Join(base, "preset")
			dst := filepath.Join(base, "dst")

			if err := setup.Install(src, test.LatestVersion, typ, typ); err != nil {
				t.Fatalf("Install() error: %+v", err)
			}
			warnings, err := setup.ExportPreset(src, out, setup.ExportPresetOptions{Name: "My " + typ, Description: "desc"})
			if err != nil {
				t.Fatalf("ExportPreset() error: %+v", err)
			}
			if len(warnings) != 0 {
				t.Errorf("warnings: want none, got %q", warnings)
			}
			if err := setup.InstallFromPresetDir(dst, test.LatestVersion, typ, out); err != nil {
				t.Fatalf("InstallFromPresetDir() error: %+v", err)
			}

			want := snapshotBinder(t, src)
			got := snapshotBinder(t, dst)
			for k, v := range want {
				if got[k] != v {
					t.Errorf("%s:\n want %q\n  got %q", k, v, got[k])
				}
			}
			for k := range got {
				if _, ok := want[k]; !ok {
					t.Errorf("%s: unexpected %q", k, got[k])
				}
			}

			// 名前と説明はユーザー定義プリセットの一覧に出す
			var m struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Templates   []struct {
					Type string `json:"type"`
					File string `json:"file"`
				} `json:"templates"`
			}
			data, err := os.ReadFile(filepath.Join(out, "manifest.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, &m); err != nil {
				t.Fatal(err)
			}
			if m.Name != "My "+typ || m.Description != "desc" {
				t.Errorf("name/description = %q/%q", m.Name, m.Description)
			}
			// 組み込みの共有スタイルと同じダイアグラムのスタイルは、写さずに共有のものを指す
			for _, tm := range m.Templates {
				if tm.Type == "diagram" && tm.File != "shared/diagram_style.tmpl" {
					t.Errorf("diagram style file = %q, want shared/diagram_style.tmpl", tm.File)
				}
			}
		})
	}
}

// 書き出し先が空でなければ断る。clean でも、バインダーやリポジトリは消さない。バインダーの中へは書き出さない。
func TestExportPresetOutputGuard(t *testing.T) {
	base := filepath.Join(test.Dir, "export_guard")
	src := filepath.Join(base, "src")
	if err := setup.Install(src, test.LatestVersion, "simple", setup.InstallTypeSimple); err != nil {
		t.Fatalf("Install() error: %+v", err)
	}

	out := filepath.Join(base, "out")
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "old.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := setup.ExportPreset(src, out, setup.ExportPresetOptions{}); err == nil {
		t.Errorf("non-empty output without clean: want error")
	}
	if _, err := setup.ExportPreset(src, out, setup.ExportPresetOptions{Clean: true}); err != nil {
		t.Fatalf("clean: %+v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "old.txt")); err == nil {
		t.Errorf("clean: old.txt remains")
	}

	// 別のバインダーへ clean で書き出そうとしても消さない
	other := filepath.Join(base, "other")
	if err := setup.Install(other, test.LatestVersion, "other", setup.InstallTypeSimple); err != nil {
		t.Fatalf("Install() error: %+v", err)
	}
	if _, err := setup.ExportPreset(src, other, setup.ExportPresetOptions{Clean: true}); err == nil {
		t.Errorf("clean into a binder: want error")
	}
	if _, err := os.Stat(filepath.Join(other, "binder.json")); err != nil {
		t.Errorf("binder was cleaned: %v", err)
	}

	if _, err := setup.ExportPreset(src, filepath.Join(src, "preset"), setup.ExportPresetOptions{}); err == nil {
		t.Errorf("output inside the binder: want error")
	}
}

// snapshotBinder はバインダーの中身（DB の行とファイル）を比べられる形にする。日時と作成者は除く。
func snapshotBinder(t *testing.T, dir string) map[string]string {
	t.Helper()
	inst, err := db.New(filepath.Join(dir, "db"), db.ReadOnly())
	if err != nil {
		t.Fatal(err)
	}
	if err = inst.Open(); err != nil {
		t.Fatal(err)
	}
	defer inst.Close()

	snap := make(map[string]string)
	structures, err := inst.FindStructures()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range structures {
		snap["structure/"+s.Id] = fmt.Sprintf("%s|%d|%s|%s|%s|%s|%v", s.ParentId, s.Seq, s.Typ, s.Name, s.Detail, s.Alias, s.Private)
	}
	tmpls, err := inst.FindTemplates()
	if err != nil {
		t.Fatal(err)
	}
	for _, tm := range tmpls {
		snap["template/"+tm.Id] = fmt.Sprintf("%s|%s|%s", tm.Typ, tm.Name, tm.Detail)
	}
	notes, err := inst.FindNotes()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		snap["note/"+n.Id] = n.LayoutTemplate + "|" + n.ContentTemplate
	}
	diagrams, err := inst.FindDiagrams()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range diagrams {
		snap["diagram/"+d.Id] = d.StyleTemplate
	}
	assets, err := inst.FindAssets()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range assets {
		snap["asset/"+a.Id] = fmt.Sprintf("%v|%s", a.Binary, a.Mime)
	}

	for _, sub := range []string{"notes", "diagrams", "templates", "assets", filepath.Join("assets", "meta")} {
		entries, err := os.ReadDir(filepath.Join(dir, sub))
		if err != nil {
			continue
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if !e.IsDir() {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names {
			data, err := os.ReadFile(filepath.Join(dir, sub, n))
			if err != nil {
				t.Fatal(err)
			}
			snap["file/"+strings.ReplaceAll(filepath.Join(sub, n), "\\", "/")] = fmt.Sprintf("%x", sha256.Sum256(data))
		}
	}
	return snap
}
