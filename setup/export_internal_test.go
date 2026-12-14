package setup

import (
	"os"
	"path/filepath"

	"binder/internal"
)

// InstallFromPresetDir は、書き出したテンプレート（presetDir の manifest.json）からバインダーを作る。
// ユーザー定義プリセット（~/.binder/install/<名前>/）を読むときと同じ読み方をする（テスト用）。
func InstallFromPresetDir(dir string, ver *internal.Version, name, presetDir string) error {
	data, err := os.ReadFile(filepath.Join(presetDir, "manifest.json"))
	if err != nil {
		return err
	}
	m, err := parseManifest(data, os.DirFS(presetDir), ".")
	if err != nil {
		return err
	}
	return installWithManifest(dir, ver, name, m)
}
