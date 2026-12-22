package binder

import (
	"archive/zip"
	"binder/api/json"
	"binder/fs"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/xerrors"
)

// DownloadDocs は docs/ ディレクトリの内容をZIPファイルとして保存する
func (b *Binder) DownloadDocs(savePath string) error {

	if b == nil {
		return EmptyError
	}

	pub := b.fileSystem.GetPublic()
	docsDir := filepath.Join(b.dir, pub)

	// docsディレクトリの存在確認
	info, err := os.Stat(docsDir)
	if err != nil || !info.IsDir() {
		return xerrors.Errorf("docs directory not found: %s", docsDir)
	}

	return createZip(savePath, docsDir, nil)
}

// DownloadAll はバインダー全体の内容をZIPファイルとして保存する。
// user_data.enc は含めない。
func (b *Binder) DownloadAll(savePath string) error {

	if b == nil {
		return EmptyError
	}

	// 除外ファイル
	excludes := map[string]bool{
		fs.UserFileName:  true,
		fs.GitIgnoreFile: true,
	}

	return createZip(savePath, b.dir, excludes)
}

// createZip は baseDir 以下のファイルをZIPファイルとして savePath に保存する。
// excludes に指定されたファイル名（ベース名）は除外する。
func createZip(savePath, baseDir string, excludes map[string]bool) error {

	outFile, err := os.Create(savePath)
	if err != nil {
		return xerrors.Errorf("os.Create() error: %w", err)
	}
	defer outFile.Close()

	w := zip.NewWriter(outFile)
	defer w.Close()

	err = filepath.Walk(baseDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			// .git ディレクトリはスキップ
			if info.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}

		// 除外ファイルをスキップ
		if excludes != nil && excludes[info.Name()] {
			return nil
		}

		// baseDir からの相対パスをZIP内のパスにする
		rel, err := filepath.Rel(baseDir, path)
		if err != nil {
			return xerrors.Errorf("filepath.Rel() error: %w", err)
		}
		// ZIP内のパス区切りはスラッシュで統一
		rel = strings.ReplaceAll(rel, "\\", "/")

		f, err := w.Create(rel)
		if err != nil {
			return xerrors.Errorf("zip.Create() error: %w", err)
		}

		src, err := os.Open(path)
		if err != nil {
			return xerrors.Errorf("os.Open() error: %w", err)
		}
		defer src.Close()

		_, err = io.Copy(f, src)
		if err != nil {
			return xerrors.Errorf("io.Copy() error: %w", err)
		}

		return nil
	})

	if err != nil {
		return xerrors.Errorf("filepath.Walk() error: %w", err)
	}

	return nil
}

// CollectExportDeps はノートのエクスポートに必要な依存関係を収集し、
// エクスポート用テンプレート展開済みMarkdownとSVG生成が必要なダイアグラムのリストを返す。
func (b *Binder) CollectExportDeps(noteId string, text string) (*json.ExportDeps, error) {

	if b == nil {
		return nil, EmptyError
	}

	note, err := b.GetNoteForPage(noteId)
	if err != nil {
		return nil, xerrors.Errorf("GetNote() error: %w", err)
	}

	expanded, deps, err := b.ParseNoteForExport(note, text)
	if err != nil {
		return nil, xerrors.Errorf("ParseNoteForExport() error: %w", err)
	}

	result := &json.ExportDeps{
		ExpandedMarkdown: expanded,
	}
	for id, diag := range deps.diagrams {
		svgPath := fs.SVGFile(diag)
		if _, err := b.fileSystem.Stat(svgPath); err != nil {
			result.MissingDiagrams = append(result.MissingDiagrams, json.ExportDiagram{
				Id:   id,
				Name: diag.Name,
			})
		}
	}
	return result, nil
}

// DownloadNote はノートを自己完結したZIPとしてエクスポートする。
// text はエディタ上の生Markdown（テンプレート関数展開前）。コンテンツ側の依存関係収集に使用する。
// markedHTML はフロントエンドで Markdown→HTML 変換済み（テンプレート関数展開済み）のコンテンツ。
// diagramSVGs はフロントエンドでMermaid.jsにより生成されたSVGデータ（key=diagramId）。
func (b *Binder) DownloadNote(noteId string, text string, markedHTML string, diagramSVGs map[string]string, savePath string) error {

	if b == nil {
		return EmptyError
	}

	note, err := b.GetNoteForPage(noteId)
	if err != nil {
		return xerrors.Errorf("GetNote() error: %w", err)
	}

	// コンテンツ側の依存関係を収集（assets, diagrams, layers）
	_, contentDeps, err := b.ParseNoteForExport(note, text)
	if err != nil {
		return xerrors.Errorf("ParseNoteForExport() error: %w", err)
	}

	// レイアウトテンプレート側の依存関係を収集しつつ完成HTMLを生成
	htmlStr, layoutDeps, err := b.CreateNoteHTMLForExport(note, markedHTML)
	if err != nil {
		return xerrors.Errorf("CreateNoteHTMLForExport() error: %w", err)
	}

	// 両方の依存関係をマージ
	layoutDeps.merge(contentDeps)

	return b.writeExportZip(savePath, []byte(htmlStr), note, layoutDeps, diagramSVGs)
}

func (b *Binder) writeExportZip(savePath string, html []byte, note *json.Note, d *exportDeps, diagramSVGs map[string]string) error {

	outFile, err := os.Create(savePath)
	if err != nil {
		return xerrors.Errorf("os.Create() error: %w", err)
	}
	defer outFile.Close()

	w := zip.NewWriter(outFile)
	defer w.Close()

	// SVGをData URIとしてHTMLに埋め込む
	htmlStr := string(html)
	htmlStr = b.embedDiagramDataURIs(htmlStr, d, diagramSVGs)
	htmlStr = b.embedLayerDataURIs(htmlStr, d)

	// index.html
	f, err := w.Create("index.html")
	if err != nil {
		return xerrors.Errorf("zip create index.html error: %w", err)
	}
	if _, err := f.Write([]byte(htmlStr)); err != nil {
		return xerrors.Errorf("zip write index.html error: %w", err)
	}

	// assets
	for id, a := range d.assets {
		if a.Alias == "" {
			continue
		}
		data, _, err := b.ReadAssetBytes(id)
		if err != nil {
			continue
		}
		// HTML 側の参照（convertURL）と同じく、公開先のパスから公開ディレクトリを除いたもの。
		// サイトのルートに置くアセット（alias "/robots.txt"）は zip の直下になる
		zipPath := exportAssetPath(a)
		af, err := w.Create(zipPath)
		if err != nil {
			continue
		}
		af.Write(data)
	}

	// meta image
	metaData, err := b.ReadMetaBytes(note.Id)
	if err == nil && metaData != nil && note.Alias != "" {
		// 404 ページ（"/404"）の "/" は外す（PublicMetaFile と同じ）
		zipPath := "images/meta/" + strings.TrimPrefix(note.Alias, "/")
		mf, err := w.Create(zipPath)
		if err == nil {
			mf.Write(metaData)
		}
	}

	return nil
}

// embedDiagramDataURIs はHTML内のダイアグラムSVGパス参照をData URIに置換する。
func (b *Binder) embedDiagramDataURIs(html string, d *exportDeps, diagramSVGs map[string]string) string {
	for id, diag := range d.diagrams {
		if diag.Alias == "" {
			continue
		}

		var svgData []byte
		if data, ok := diagramSVGs[id]; ok && data != "" {
			svgData = []byte(data)
		} else {
			svgPath := fs.SVGFile(diag)
			sf, err := b.fileSystem.Open(svgPath)
			if err != nil {
				continue
			}
			svgData, err = io.ReadAll(sf)
			sf.Close()
			if err != nil {
				continue
			}
		}

		oldSrc := "./images/" + diag.Alias + ".svg"
		dataURI := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svgData)
		html = strings.ReplaceAll(html, oldSrc, dataURI)
	}
	return html
}

// embedLayerDataURIs はHTML内のレイヤーSVGパス参照をData URIに置換する。
func (b *Binder) embedLayerDataURIs(html string, d *exportDeps) string {
	for id, l := range d.layers {
		if l.Alias == "" {
			continue
		}
		svg, err := b.BuildLayerSVGForId(id)
		if err != nil {
			continue
		}

		oldSrc := "./layers/" + l.Alias + ".svg"
		dataURI := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
		html = strings.ReplaceAll(html, oldSrc, dataURI)
	}
	return html
}

// GetBinderName はバインダー名を返す（ダウンロードファイル名生成用）
func (b *Binder) GetBinderName() (string, error) {

	if b == nil {
		return "", EmptyError
	}

	conf, err := b.GetConfig()
	if err != nil {
		return "", xerrors.Errorf("GetConfig() error: %w", err)
	}
	return conf.Name, nil
}

// exportAssetPath はエクスポートの zip 内でのアセットのパスを返す。
// 公開時のパス（docs/assets/x・docs/x）から公開ディレクトリを除いた形で、
// エクスポートした HTML の参照（"./assets/x"・"./x"）と一致する。
func exportAssetPath(a *json.Asset) string {
	if fs.IsRootAlias(a.Alias) {
		return strings.TrimPrefix(a.Alias, "/")
	}
	return "assets/" + a.Alias
}
