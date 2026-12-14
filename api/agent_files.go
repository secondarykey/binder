package api

import (
	"binder/api/json"
	"binder/log"
	"binder/settings"

	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/xerrors"
)

// AI アシスタントへファイルを渡す（_docs/ai-editing.md の「ファイルを渡す」）。
//
// 会話のウィンドウに落とした・選んだ・貼り付けたファイルは、会話の記録の横のフォルダ（settings.AgentFilesDirPath）へ写す。
// 元のファイルを渡さないのは、CLI に読ませるには親のフォルダごと読める形（--add-dir）で渡すことになるのと、
// 貼り付けた画像はそもそもファイルになっていないため。
// 送るときは、RunAgent が写したファイルのパスを前置きに並べ、写したフォルダを ${dir} に足す。
// 写したものは会話の記録と同じだけ残し（2 通目からも前に渡したものを読める）、「新しい会話」で消す。

// ErrAgentAttachDir はフォルダを添付しようとしたときのエラー（フォルダは「読ませるフォルダ」で足す）
var ErrAgentAttachDir = errors.New("a folder cannot be attached")

// AttachAgentFiles は、paths のファイルを開いているバインダーの会話の添付のフォルダへ写し、写したものを返す。
// 会話のウィンドウにファイルを落としたとき・ファイルを選んだときに呼ぶ。フォルダは断る。
// 同じ名前が既にあれば「名前 (2).拡張子」のようにずらす（前の 1 通に添付したものを書き換えない）。
func (a *App) AttachAgentFiles(paths []string) ([]*json.AgentFile, error) {
	defer log.PrintTrace(log.Func("AttachAgentFiles()", paths))
	dir, err := a.agentFilesDir()
	if err != nil {
		return nil, userError(err)
	}
	var rtn []*json.AgentFile
	for _, p := range paths {
		f, err := attachAgentFile(dir, p)
		if err != nil {
			log.PrintStackTrace(err)
			return rtn, agentAttachError(err)
		}
		rtn = append(rtn, f)
	}
	return rtn, nil
}

// AttachAgentData は、data（Base64）を name の名前で開いているバインダーの会話の添付のフォルダへ書き、書いたものを返す。
// 入力欄にクリップボードの画像を貼り付けたときに呼ぶ（ファイルになっていないので、画面から中身を渡す）。
func (a *App) AttachAgentData(name, data string) (*json.AgentFile, error) {
	defer log.PrintTrace(log.Func("AttachAgentData()", name))
	dir, err := a.agentFilesDir()
	if err != nil {
		return nil, userError(err)
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		log.PrintStackTrace(err)
		return nil, userError(xerrors.Errorf("base64 decode error: %w", err))
	}
	f, err := writeAgentFile(dir, name, strings.NewReader(string(b)))
	if err != nil {
		log.PrintStackTrace(err)
		return nil, userError(err)
	}
	return f, nil
}

// RemoveAgentFile は、送る前に外した添付を消す。添付のフォルダの外のパスは消さない（何もしない）。
func (a *App) RemoveAgentFile(path string) error {
	defer log.PrintTrace(log.Func("RemoveAgentFile()", path))
	dir, err := a.agentFilesDir()
	if err != nil {
		return userError(err)
	}
	if !insideDir(dir, path) {
		log.Warn("RemoveAgentFile: 添付のフォルダの外なので消しません", "path", path)
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		log.PrintStackTrace(err)
		return userError(err)
	}
	return nil
}

// agentFilesDir は、開いているバインダーの会話の添付のフォルダ。
func (a *App) agentFilesDir() (string, error) {
	key, err := a.agentBinderKey()
	if err != nil {
		return "", err
	}
	return settings.AgentFilesDirPath(key), nil
}

// attachAgentFile は src のファイルを dir へ写す。
func attachAgentFile(dir, src string) (*json.AgentFile, error) {
	fi, err := os.Stat(src)
	if err != nil {
		return nil, xerrors.Errorf("os.Stat(%s) error: %w", src, err)
	}
	if fi.IsDir() {
		return nil, xerrors.Errorf("%s: %w", src, ErrAgentAttachDir)
	}
	r, err := os.Open(src)
	if err != nil {
		return nil, xerrors.Errorf("os.Open(%s) error: %w", src, err)
	}
	defer r.Close()
	return writeAgentFile(dir, filepath.Base(src), r)
}

// writeAgentFile は r の中身を dir の下に name（使えない文字を置き換えたもの）で書く。名前が重なればずらす。
func writeAgentFile(dir, name string, r io.Reader) (*json.AgentFile, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, xerrors.Errorf("os.MkdirAll(%s) error: %w", dir, err)
	}
	name = agentFileName(name)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	var w *os.File
	var p string
	for i := 1; ; i++ {
		n := name
		if i > 1 {
			n = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		p = filepath.Join(dir, n)
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err == nil {
			w = f
			break
		}
		if !os.IsExist(err) || i >= 1000 {
			return nil, xerrors.Errorf("os.OpenFile(%s) error: %w", p, err)
		}
	}
	size, err := io.Copy(w, r)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(p)
		return nil, xerrors.Errorf("io.Copy(%s) error: %w", p, err)
	}
	return &json.AgentFile{Path: p, Name: filepath.Base(p), Size: size}, nil
}

// agentFileName は、ファイル名に使えない文字（Windows で使えないものと制御文字）を _ にする。空なら file。
func agentFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	// 末尾の点と空白は Windows で落とされる
	name = strings.TrimRight(name, ". ")
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	return name
}

// insideDir は path が dir の下にあるか（dir そのものは含めない）。
func insideDir(dir, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// agentFiles は、RunAgent に渡された添付のうち、添付のフォルダの下に今あるものだけを返す。
func agentFiles(dir string, files []string) []string {
	var rtn []string
	for _, f := range files {
		f = filepath.Clean(f)
		if !insideDir(dir, f) {
			log.Warn("RunAgent: 添付のフォルダの外のファイルは渡しません", "file", f)
			continue
		}
		if fi, err := os.Stat(f); err != nil || fi.IsDir() {
			log.Warn("RunAgent: 添付したファイルがありません", "file", f)
			continue
		}
		rtn = append(rtn, f)
	}
	return rtn
}

// pruneAgentFiles は、添付のフォルダから keep にないものを消す（新しい会話で起動するとき、前の会話の添付を残さない）。
func pruneAgentFiles(dir string, keep []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	k := map[string]bool{}
	for _, f := range keep {
		k[strings.ToLower(filepath.Clean(f))] = true
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if k[strings.ToLower(p)] {
			continue
		}
		if err := os.RemoveAll(p); err != nil {
			log.Warn("RunAgent: 前の会話の添付を消せません", "file", p, "err", err)
		}
	}
}

// hasEntries は dir があって中に何かあるか。
func hasEntries(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

// agentAttachError は添付のエラーをユーザ向けにする。
func agentAttachError(err error) error {
	if errors.Is(err, ErrAgentAttachDir) {
		return Warning(err, tOr("go.error.agentAttachDir", "A folder cannot be attached. Add it with \"Add a folder\" instead"))
	}
	return userError(err)
}
