package setup

import (
	"bytes"
	jsonenc "encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"binder/db"
	"binder/db/model"
	"binder/fs"
	"binder/internal"
	"binder/setup/convert"

	"golang.org/x/xerrors"
)

// sharedDiagramStyle は組み込みのテンプレートが共有するダイアグラムのスタイル（_assets/install/shared/）。
// 書き出すバインダーのスタイルがこれと同じなら、ファイルを写さずにこれを指す。
const sharedDiagramStyle = "shared/diagram_style.tmpl"

// ExportPresetOptions は ExportPreset の指定。
type ExportPresetOptions struct {
	// Name / Description はユーザー定義プリセットの一覧に出す名前と説明（manifest.json の name / description）。
	Name        string
	Description string
	// Clean は書き出し先にあるものを消してから書き出す（組み込みのテンプレートを作り直すとき）。
	// 付けなければ、書き出し先は空か無いこと。
	Clean bool
}

// ExportPreset はバインダー dir の中身を、新規作成のテンプレート（manifest.json とファイルの組）として out に書き出す。
// 書き出したものは _assets/install/<種類>/（組み込み）か ~/.binder/install/<名前>/（ユーザー定義）に置けば使える。
//
// ID・alias・親子・兄弟の順・非公開・テンプレートの割り当て・メタ画像はそのまま写す（本文のリンクが ID や alias を指すため）。
// 公開日時・作成者・履歴は写さない（作ったバインダーは未公開から始まる）。
// 同じ親の下で種類が混ざって並んでいれば、その子に seq を書いて順を保つ。
// マニフェストで表せないもの（レイヤー・ルートファイル・プラグイン・binder.json の設定）は写さず、返す警告に並べる。
func ExportPreset(dir, out string, opts ExportPresetOptions) ([]string, error) {

	if err := checkExportVersion(dir); err != nil {
		return nil, err
	}
	if err := prepareExportDir(dir, out, opts.Clean); err != nil {
		return nil, err
	}

	inst, err := db.New(filepath.Join(dir, fs.DBDir), db.ReadOnly())
	if err != nil {
		return nil, xerrors.Errorf("db.New() error: %w", err)
	}
	if err = inst.Open(); err != nil {
		return nil, xerrors.Errorf("db.Open() error: %w", err)
	}
	defer inst.Close()

	e := &exporter{
		dir:  dir,
		out:  out,
		inst: inst,
		used: make(map[string]bool),
		m: &installManifest{
			Name: opts.Name, Description: opts.Description,
			// 無いときも null ではなく [] と書く（手で足しやすいように）
			Templates: []installTemplate{}, Notes: []installNote{},
			Diagrams: []installDiagram{}, Assets: []installAsset{},
		},
		notes: make(map[string]*model.Note),
	}
	if err = e.run(); err != nil {
		return nil, err
	}

	data, err := jsonenc.MarshalIndent(e.m, "", "  ")
	if err != nil {
		return nil, xerrors.Errorf("json.MarshalIndent() error: %w", err)
	}
	data = append(data, '\n')
	if err = os.WriteFile(filepath.Join(out, "manifest.json"), data, 0644); err != nil {
		return nil, xerrors.Errorf("WriteFile(manifest.json) error: %w", err)
	}
	return e.warnings, nil
}

// checkExportVersion は、この版のクエリで読めるバインダーかを確かめる（移行が要る古い版は読めない）。
func checkExportVersion(dir string) error {
	meta, err := loadBinderMeta(dir)
	if err != nil {
		return xerrors.Errorf("%s is not a binder: %w", dir, err)
	}
	ov, err := internal.NewVersion(meta.Version)
	if err != nil {
		return xerrors.Errorf("version parse error: %w", err)
	}
	if convert.NeedsMigration(ov) {
		return xerrors.Errorf("binder version %s needs migration: open it in Binder first", ov)
	}
	return nil
}

// prepareExportDir は書き出し先を用意する。バインダーそのものや、バインダーの中へは書き出さない。
func prepareExportDir(dir, out string, clean bool) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return xerrors.Errorf("filepath.Abs(%s) error: %w", dir, err)
	}
	absOut, err := filepath.Abs(out)
	if err != nil {
		return xerrors.Errorf("filepath.Abs(%s) error: %w", out, err)
	}
	if rel, err := filepath.Rel(absDir, absOut); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return xerrors.Errorf("output %s is inside the binder %s", out, dir)
	}

	entries, err := os.ReadDir(out)
	if errors.Is(err, os.ErrNotExist) {
		return os.MkdirAll(out, 0755)
	}
	if err != nil {
		return xerrors.Errorf("ReadDir(%s) error: %w", out, err)
	}
	if len(entries) == 0 {
		return nil
	}
	if !clean {
		return xerrors.Errorf("output %s is not empty (use clean to replace it)", out)
	}
	// 消す前に、書き出し先がバインダーや Git の作業ディレクトリでないことを確かめる
	for _, e := range entries {
		if e.Name() == fs.BinderMetaFile || e.Name() == ".git" {
			return xerrors.Errorf("output %s looks like a binder or a repository: not cleaned", out)
		}
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(out, e.Name())); err != nil {
			return xerrors.Errorf("RemoveAll(%s) error: %w", e.Name(), err)
		}
	}
	return nil
}

type exporter struct {
	dir      string
	out      string
	inst     *db.Instance
	m        *installManifest
	used     map[string]bool // 書き出したファイル名（重ならないようにする）
	notes    map[string]*model.Note
	warnings []string
}

func (e *exporter) warnf(format string, args ...interface{}) {
	e.warnings = append(e.warnings, fmt.Sprintf(format, args...))
}

func (e *exporter) run() error {
	if err := e.exportTemplates(); err != nil {
		return err
	}
	if err := e.exportStructures(); err != nil {
		return err
	}
	e.checkUnsupported()
	return nil
}

func (e *exporter) exportTemplates() error {
	tmpls, err := e.inst.FindTemplates()
	if err != nil {
		return xerrors.Errorf("FindTemplates() error: %w", err)
	}
	// 作るときは並べた順に入るので、一覧の順（種類・seq）に揃える
	sort.SliceStable(tmpls, func(i, j int) bool {
		if tmpls[i].Typ != tmpls[j].Typ {
			return templateTypeOrder(tmpls[i].Typ) < templateTypeOrder(tmpls[j].Typ)
		}
		return tmpls[i].Seq < tmpls[j].Seq
	})

	for _, t := range tmpls {
		data, err := os.ReadFile(filepath.Join(e.dir, fs.TemplateFile(t.Id)))
		if err != nil {
			return xerrors.Errorf("ReadFile(template %s) error: %w", t.Id, err)
		}
		file := ""
		if t.Typ == "diagram" && sameAsSharedDiagramStyle(data) {
			file = sharedDiagramStyle
		} else {
			file, err = e.write(t.Id, ".tmpl", data)
			if err != nil {
				return err
			}
		}
		e.m.Templates = append(e.m.Templates, installTemplate{
			Id:     t.Id,
			Type:   t.Typ,
			Name:   t.Name,
			Detail: t.Detail,
			File:   file,
		})
	}
	return nil
}

func templateTypeOrder(typ string) int {
	switch typ {
	case "layout":
		return 0
	case "content":
		return 1
	case "diagram":
		return 2
	}
	return 3
}

// sameAsSharedDiagramStyle は、組み込みの共有スタイルと（改行の違いを除いて）同じかを返す。
func sameAsSharedDiagramStyle(data []byte) bool {
	shared, err := embFs.ReadFile(installBaseDir + "/" + sharedDiagramStyle)
	if err != nil {
		return false
	}
	norm := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
	return bytes.Equal(norm(data), norm(shared))
}

func (e *exporter) exportStructures() error {
	structures, err := e.inst.FindStructures()
	if err != nil {
		return xerrors.Errorf("FindStructures() error: %w", err)
	}
	notes, err := e.inst.FindNotes()
	if err != nil {
		return xerrors.Errorf("FindNotes() error: %w", err)
	}
	for _, n := range notes {
		e.notes[n.Id] = n
	}
	diagrams, err := e.inst.FindDiagrams()
	if err != nil {
		return xerrors.Errorf("FindDiagrams() error: %w", err)
	}
	diagramMap := make(map[string]*model.Diagram)
	for _, d := range diagrams {
		diagramMap[d.Id] = d
	}
	assets, err := e.inst.FindAssets()
	if err != nil {
		return xerrors.Errorf("FindAssets() error: %w", err)
	}
	assetMap := make(map[string]*model.Asset)
	for _, a := range assets {
		assetMap[a.Id] = a
	}

	children := make(map[string][]*model.Structure)
	for _, s := range structures {
		children[s.ParentId] = append(children[s.ParentId], s)
	}
	for _, list := range children {
		sort.SliceStable(list, func(i, j int) bool { return list[i].Seq < list[j].Seq })
	}

	// 親を先に作る必要があるので、根（親なし）から深さ優先でたどる
	visited := make(map[string]bool)
	var walk func(parentId string) error
	walk = func(parentId string) error {
		list := children[parentId]
		// 種類が混ざって並んでいる親の子にだけ seq を書く（混ざっていなければ、作るときの順で元どおりになる）
		mixed := mixedSiblings(list)
		pos := 0
		for _, s := range list {
			if visited[s.Id] {
				continue
			}
			visited[s.Id] = true
			seq := 0
			if _, ok := siblingRank[s.Typ]; ok {
				pos++
				if mixed {
					seq = pos
				}
			}
			var err error
			switch s.Typ {
			case "note":
				err = e.exportNote(s, seq)
			case "diagram":
				err = e.exportDiagram(s, diagramMap[s.Id], seq)
			case "asset":
				err = e.exportAsset(s, assetMap[s.Id], seq)
			case "layer":
				e.warnf("layer %q (%s) is not exported: install templates cannot hold layers", s.Name, s.Id)
				continue
			default:
				e.warnf("%s %q (%s) is not exported: unknown type", s.Typ, s.Name, s.Id)
				continue
			}
			if err != nil {
				return err
			}
			if err = walk(s.Id); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(""); err != nil {
		return err
	}

	for _, s := range structures {
		if !visited[s.Id] {
			e.warnf("%s %q (%s) is not exported: its parent %q is missing", s.Typ, s.Name, s.Id, s.ParentId)
		}
	}
	return nil
}

// siblingRank は、作るときに入れる種類の順（ノート → ダイアグラム → アセット）。
var siblingRank = map[string]int{"note": 0, "diagram": 1, "asset": 2}

// mixedSiblings は、seq を書かないと作り直したときに兄弟の順が変わるかを返す。
// 作るときは種類ごとに入れて、それぞれ末尾に足すので、同じ親の下で種類が混ざって並んでいると順が変わる。
func mixedSiblings(list []*model.Structure) bool {
	last := -1
	for _, s := range list {
		r, ok := siblingRank[s.Typ]
		if !ok {
			continue
		}
		if r < last {
			return true
		}
		last = r
	}
	return false
}

func (e *exporter) exportNote(s *model.Structure, seq int) error {
	n := e.notes[s.Id]
	if n == nil {
		e.warnf("note %q (%s) has no row in notes.csv: exported without templates", s.Name, s.Id)
		n = &model.Note{Id: s.Id}
	}
	data, err := os.ReadFile(filepath.Join(e.dir, fs.NoteFile(s.Id)))
	if err != nil {
		return xerrors.Errorf("ReadFile(note %s) error: %w", s.Id, err)
	}
	file, err := e.write(fileBase(s), ".md", data)
	if err != nil {
		return err
	}

	alias := s.Alias
	if alias == s.Id {
		alias = "" // 既定（ID）と同じなら省く
	}
	in := installNote{
		Id:              s.Id,
		Alias:           alias,
		Name:            s.Name,
		Detail:          s.Detail,
		ParentId:        s.ParentId,
		Seq:             seq,
		Private:         s.Private,
		LayoutTemplate:  n.LayoutTemplate,
		ContentTemplate: n.ContentTemplate,
		File:            file,
	}

	// メタ画像（assets/meta/<ID>）
	meta, err := os.ReadFile(filepath.Join(e.dir, fs.AssetDir, fs.MetaSubDir, s.Id))
	if err == nil && len(meta) > 0 {
		in.MetaFile, err = e.write(fileBase(s)+"_meta", imageExt(meta), meta)
		if err != nil {
			return err
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return xerrors.Errorf("ReadFile(meta %s) error: %w", s.Id, err)
	}

	e.m.Notes = append(e.m.Notes, in)
	return nil
}

func (e *exporter) exportDiagram(s *model.Structure, d *model.Diagram, seq int) error {
	style := ""
	if d != nil {
		style = d.StyleTemplate
	} else {
		e.warnf("diagram %q (%s) has no row in diagrams.csv: exported without a style template", s.Name, s.Id)
	}
	data, err := os.ReadFile(filepath.Join(e.dir, fs.DiagramFile(s.Id)))
	if err != nil {
		return xerrors.Errorf("ReadFile(diagram %s) error: %w", s.Id, err)
	}
	file, err := e.write(fileBase(s), ".md", data)
	if err != nil {
		return err
	}
	alias := s.Alias
	if alias == s.Id {
		alias = "" // 既定（ID）と同じなら省く
	}
	e.m.Diagrams = append(e.m.Diagrams, installDiagram{
		Id:            s.Id,
		Alias:         alias,
		Name:          s.Name,
		Detail:        s.Detail,
		ParentId:      s.ParentId,
		Seq:           seq,
		Private:       s.Private,
		StyleTemplate: style,
		File:          file,
	})
	return nil
}

func (e *exporter) exportAsset(s *model.Structure, a *model.Asset, seq int) error {
	if a == nil {
		e.warnf("asset %q (%s) has no row in assets.csv: not exported", s.Name, s.Id)
		return nil
	}
	data, err := os.ReadFile(filepath.Join(e.dir, fs.AssetDir, s.Id))
	if err != nil {
		return xerrors.Errorf("ReadFile(asset %s) error: %w", s.Id, err)
	}
	// 拡張子は alias から取る。名前の元は fileBase と同じ（alias が ID のままなら名前）
	ext := filepath.Ext(aliasBase(s.Alias))
	base := strings.TrimSuffix(fileBase(s), ext)
	file, err := e.write(base, ext, data)
	if err != nil {
		return err
	}
	e.m.Assets = append(e.m.Assets, installAsset{
		Id:       s.Id,
		Name:     s.Name,
		Detail:   s.Detail,
		Alias:    s.Alias,
		ParentId: s.ParentId,
		Seq:      seq,
		Private:  s.Private,
		Binary:   a.Binary,
		Mime:     a.Mime,
		File:     file,
	})
	return nil
}

// checkUnsupported は、マニフェストで表せないものがバインダーにあれば警告に並べる。
func (e *exporter) checkUnsupported() {
	entries, err := os.ReadDir(e.dir)
	if err == nil {
		for _, en := range entries {
			if !fs.IsReservedRootName(en.Name()) {
				e.warnf("root file %q is not exported", en.Name())
			}
		}
	}
	if plugins, err := os.ReadDir(filepath.Join(e.dir, fs.PluginDir)); err == nil && len(plugins) > 0 {
		e.warnf("plugins (%s/) are not exported", fs.PluginDir)
	}
	var raw map[string]interface{}
	if data, err := os.ReadFile(filepath.Join(e.dir, fs.BinderMetaFile)); err == nil && jsonenc.Unmarshal(data, &raw) == nil {
		var keys []string
		for k := range raw {
			switch k {
			case "version", "minAppVersion", "name":
				// 作るときに決まる
			default:
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		if len(keys) > 0 {
			e.warnf("binder settings in %s are not exported: %s", fs.BinderMetaFile, strings.Join(keys, ", "))
		}
	}
}

// write は書き出し先へファイルを書き、マニフェストに書くファイル名を返す。名前が重なれば _2, _3 … を付ける。
func (e *exporter) write(base, ext string, data []byte) (string, error) {
	base = safeFileName(base)
	name := base + ext
	for i := 2; e.used[strings.ToLower(name)]; i++ {
		name = fmt.Sprintf("%s_%d%s", base, i, ext)
	}
	e.used[strings.ToLower(name)] = true
	if err := os.WriteFile(filepath.Join(e.out, name), data, 0644); err != nil {
		return "", xerrors.Errorf("WriteFile(%s) error: %w", name, err)
	}
	return name, nil
}

// fileBase は書き出すファイルの名前の元。alias を付けていればそれを、
// alias が ID のまま（"<ID>" や "<ID>.txt"）なら名前を、それも無ければ ID を使う。
func fileBase(s *model.Structure) string {
	a := aliasBase(s.Alias)
	if a != "" && strings.TrimSuffix(a, filepath.Ext(a)) != s.Id {
		return a
	}
	if s.Name != "" {
		return s.Name
	}
	return s.Id
}

// aliasBase は alias（"/favicon.ico" や "img/logo.png" のこともある）の最後の部分。
func aliasBase(alias string) string {
	alias = strings.Trim(alias, "/")
	if i := strings.LastIndex(alias, "/"); i >= 0 {
		alias = alias[i+1:]
	}
	return alias
}

var unsafeFileChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

// safeFileName はファイル名に使えない文字と空白を _ にし、小文字にする（日本語はそのまま）。
// 小文字に揃えるのは、組み込みを作り直したときに大文字小文字だけ違う名前にならないようにするため
// （Windows と macOS の Git はその違いを見せないが、Linux で取ってくると埋め込みがファイルを見つけられない）。
func safeFileName(s string) string {
	s = unsafeFileChars.ReplaceAllString(s, "_")
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ToLower(s)
	s = strings.Trim(s, ". ")
	if s == "" {
		return "_"
	}
	return s
}

// imageExt はメタ画像の中身から拡張子を決める（作るときは中身をそのまま使うので、見分けやすくするためだけ）。
func imageExt(data []byte) string {
	switch http.DetectContentType(data) {
	case "image/webp":
		return ".webp"
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	}
	return ""
}
