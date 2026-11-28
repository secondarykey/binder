package setup_test

import (
	"path/filepath"
	"testing"

	"binder/fs"
	"binder/setup"
	"binder/setup/convert"
	"binder/test"

	"github.com/go-git/go-git/v5"
)

// newCompatBinder は指定バージョンの binder.json を持つ最小構成のバインダー
// （gitリポジトリ＋binder.json）を作成する。
func newCompatBinder(t *testing.T, name, version string) string {
	t.Helper()
	dir := filepath.Join(test.Dir, name)
	if _, err := git.PlainInit(dir, false); err != nil {
		t.Fatalf("git.PlainInit error: %v", err)
	}
	if err := fs.SaveMeta(dir, &fs.BinderMeta{Version: version}); err != nil {
		t.Fatalf("SaveMeta error: %v", err)
	}
	return dir
}

// TestCheckCompatBinderTooOld は最小サポートバージョン未満のバインダーが
// CompatBinderTooOld と判定されることを検証する。
func TestCheckCompatBinderTooOld(t *testing.T) {
	dir := newCompatBinder(t, "compat_too_old", "0.4.0")

	res, err := setup.CheckCompat(dir, test.LatestVersion)
	if err != nil {
		t.Fatalf("CheckCompat error: %v", err)
	}
	if res.Status != setup.CompatBinderTooOld {
		t.Errorf("Status = %v, want CompatBinderTooOld", res.Status)
	}
	if res.MinBinderVersion != convert.MinSupportedBinderVersion {
		t.Errorf("MinBinderVersion = %q, want %q", res.MinBinderVersion, convert.MinSupportedBinderVersion)
	}
	if res.BinderVersion != "0.4.0" {
		t.Errorf("BinderVersion = %q, want 0.4.0", res.BinderVersion)
	}
}

// TestCheckCompatNeedConvertAtMinSupported は最小サポートバージョン丁度の
// バインダーが移行可能（CompatNeedConvert）と判定されることを検証する。
func TestCheckCompatNeedConvertAtMinSupported(t *testing.T) {
	dir := newCompatBinder(t, "compat_min_supported", convert.MinSupportedBinderVersion)

	res, err := setup.CheckCompat(dir, test.LatestVersion)
	if err != nil {
		t.Fatalf("CheckCompat error: %v", err)
	}
	if res.Status != setup.CompatNeedConvert {
		t.Errorf("Status = %v, want CompatNeedConvert", res.Status)
	}
	if res.MinBinderVersion != "" {
		t.Errorf("MinBinderVersion = %q, want empty", res.MinBinderVersion)
	}
}

// 作ったバインダー（minAppVersion = MinRequiredAppVersion）は、「開いている」印を出さない
// 0.17.3 以前の Binder では開けない（CompatTooOld）。0.17.4 なら開ける（_docs/ai-editing.md の穴 2）
func TestCheckCompatMinAppVersionOpenMarker(t *testing.T) {
	dir := filepath.Join(test.Dir, "compat_open_marker")
	if err := setup.Install(dir, test.LatestVersion, "simple", ""); err != nil {
		t.Fatalf("Install error: %v", err)
	}
	meta, err := fs.LoadMeta(dir)
	if err != nil {
		t.Fatalf("LoadMeta error: %v", err)
	}
	if meta.MinAppVersion != "0.17.4" {
		t.Errorf("minAppVersion = %q, want 0.17.4", meta.MinAppVersion)
	}

	for _, tc := range []struct {
		app  string
		want setup.CompatStatus
	}{
		{"0.17.3", setup.CompatTooOld},
		{"0.10.2", setup.CompatTooOld},
		{"0.17.4", setup.CompatOK},
	} {
		res, err := setup.CheckCompat(dir, test.NewVer(tc.app))
		if err != nil {
			t.Fatalf("CheckCompat(%s) error: %v", tc.app, err)
		}
		if res.Status != tc.want {
			t.Errorf("app %s: Status = %v, want %v", tc.app, res.Status, tc.want)
		}
	}
}

// TestCheckCompatOK はアプリと同一バージョンのバインダーが
// CompatOK と判定されることを検証する。
func TestCheckCompatOK(t *testing.T) {
	dir := newCompatBinder(t, "compat_ok", test.LatestVersion.String())

	res, err := setup.CheckCompat(dir, test.LatestVersion)
	if err != nil {
		t.Fatalf("CheckCompat error: %v", err)
	}
	if res.Status != setup.CompatOK {
		t.Errorf("Status = %v, want CompatOK", res.Status)
	}
}
