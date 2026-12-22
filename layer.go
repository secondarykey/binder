package binder

import (
	"binder/api/json"
	"binder/db/model"
	"binder/fs"
	"bytes"
	jsonenc "encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"image"
	"io"
	"math"
	"strings"

	"golang.org/x/xerrors"
)

// LayerShape は layers/{id}.json の shapes 配列の要素を表す。
// 正規化座標 (0.0-1.0) で保存される。Type によって使用される座標フィールドが異なる。
type LayerShape struct {
	Id          string  `json:"id"`
	Type        string  `json:"type"`
	Color       string  `json:"color"`
	StrokeWidth float64 `json:"strokeWidth"`
	Fill        string  `json:"fill,omitempty"`

	// 回転角度 (degrees, 時計回り)。省略時は 0（無回転）。
	// 各 shape の視覚中心を軸に回転させる。
	Rotation float64 `json:"rotation,omitempty"`

	// 矢印属性 (line, polyline, curve 共通)。
	// ArrowHead: "" or "none"=なし, "start"=始点, "end"=終点, "both"=両端。
	// ArrowSize: 矢印ヘッドの大きさ係数。0 のときデフォルト (3.5)。
	ArrowHead string  `json:"arrowHead,omitempty"`
	ArrowSize float64 `json:"arrowSize,omitempty"`

	// line: x1,y1,x2,y2
	X1 float64 `json:"x1,omitempty"`
	Y1 float64 `json:"y1,omitempty"`
	X2 float64 `json:"x2,omitempty"`
	Y2 float64 `json:"y2,omitempty"`

	// curve: 二次ベジェ制御点 (normalized 0-1)
	Cpx float64 `json:"cpx,omitempty"`
	Cpy float64 `json:"cpy,omitempty"`

	// polyline: 頂点群 (normalized 0-1)
	Points []LayerPoint `json:"points,omitempty"`

	// rect: x,y,width,height
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Height float64 `json:"height,omitempty"`

	// ellipse: cx,cy,rx,ry
	Cx float64 `json:"cx,omitempty"`
	Cy float64 `json:"cy,omitempty"`
	Rx float64 `json:"rx,omitempty"`
	Ry float64 `json:"ry,omitempty"`

	// text: x,y (rect と共用), text, fontSize, fontFamily
	Text       string  `json:"text,omitempty"`
	FontSize   float64 `json:"fontSize,omitempty"`
	FontFamily string  `json:"fontFamily,omitempty"`
	// 改行間の追加スペース (px)。0 のとき通常 (1.2em) の行間。
	// 正値を設定すると各行間にその px ぶん余白が追加される。
	LineSpacing float64 `json:"lineSpacing,omitempty"`
}

type LayerPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type LayerContent struct {
	Shapes []LayerShape `json:"shapes"`
}

func (b *Binder) EditLayer(l *json.Layer) (*json.Layer, error) {

	if b == nil {
		return nil, EmptyError
	}

	var prefix string
	var files []string

	if l.Id == "" {

		l.Id = b.generateId()
		l.Alias = l.Id

		f, err := b.fileSystem.CreateLayerFile(l)
		if err != nil {
			return nil, xerrors.Errorf("fs.CreateLayerFile() error: %w", err)
		}
		files = append(files, f)

		m := model.ConvertLayer(l)
		err = b.db.InsertLayer(m, b.op)
		if err != nil {
			b.undoCreate("layer", l.Id, f)
			return nil, xerrors.Errorf("db.InsertLayer() error: %w", err)
		}

		err = b.createStructure(l.Id, l.ParentId, "layer", l.Name, l.Detail, l.Alias, l.Private)
		if err != nil {
			b.undoCreate("layer", l.Id, f)
			return nil, xerrors.Errorf("createStructure() error: %w", err)
		}

		prefix = "Create Layer"
	} else {

		_, err := b.db.GetLayer(l.Id)
		if err != nil {
			return nil, xerrors.Errorf("db.GetLayer() error: %w", err)
		}

		oldS, err := b.db.GetStructure(l.Id)
		if err != nil {
			return nil, xerrors.Errorf("db.GetStructure() error: %w", err)
		}
		willPrivatize := l.Private && !oldS.Publish.IsZero()
		if willPrivatize {
			oldLayer := &json.Layer{Alias: oldS.Alias}
			fn, err := b.fileSystem.UnpublishLayer(oldLayer)
			if err != nil {
				return nil, xerrors.Errorf("fs.UnpublishLayer() error: %w", err)
			}
			files = append(files, fn)
		} else if oldS.Alias != l.Alias {
			renamedFiles, err := b.fileSystem.RenamePublishedLayer(oldS.Alias, l.Alias)
			if err != nil {
				return nil, xerrors.Errorf("fs.RenamePublishedLayer() error: %w", err)
			}
			files = append(files, renamedFiles...)
		}

		m := model.ConvertLayer(l)
		err = b.db.UpdateLayer(m, b.op)
		if err != nil {
			return nil, xerrors.Errorf("db.UpdateLayer() error: %w", err)
		}

		err = b.updateStructure(l.Id, l.ParentId, l.Name, l.Detail, l.Alias, l.Private, l.Publish, l.Republish)
		if err != nil {
			return nil, xerrors.Errorf("updateStructure() error: %w", err)
		}

		prefix = "Edit Layer"
	}

	files = append(files, fs.LayerTableFile(), fs.StructureTableFile())
	err := b.fileSystem.Commit(fs.M(prefix, l.Name), files...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return l, nil
}

func (b *Binder) GetLayer(id string) (*json.Layer, error) {
	m, err := b.layerForPage(id)
	if err != nil {
		return nil, err
	}
	if err := b.fileSystem.SetLayerStatus(m); err != nil {
		return nil, xerrors.Errorf("fs.SetLayerStatus() error: %w", err)
	}
	return m, nil
}

// layerForPage は GetLayer と同じ情報を、状態を付けずに返す（GetNoteForPage と同じ理由）。
func (b *Binder) layerForPage(id string) (*json.Layer, error) {
	if b == nil {
		return nil, EmptyError
	}
	l, err := b.db.GetLayer(id)
	if err != nil {
		return nil, xerrors.Errorf("db.GetLayer() error: %w", err)
	}

	m := l.To()

	s, err := b.db.GetStructure(id)
	if err != nil {
		return nil, xerrors.Errorf("db.GetStructure() error: %w", err)
	}
	m.ApplyStructure(s.To())
	return m, nil
}

// GetLayerWithParent はレイヤーと親アセット情報を返す。
func (b *Binder) GetLayerWithParent(id string) (*json.Layer, error) {
	if b == nil {
		return nil, EmptyError
	}

	m, err := b.GetLayer(id)
	if err != nil {
		return nil, xerrors.Errorf("GetLayer() error: %w", err)
	}

	a, err := b.GetAsset(m.ParentId)
	if err != nil {
		return nil, xerrors.Errorf("GetAsset() error: %w", err)
	}
	m.Parent = a

	return m, nil
}

// layerWithParentForPage は GetLayerWithParent と同じ情報を、状態を付けずに返す（GetNoteForPage と同じ理由）。
func (b *Binder) layerWithParentForPage(id string) (*json.Layer, error) {

	m, err := b.layerForPage(id)
	if err != nil {
		return nil, xerrors.Errorf("layerForPage() error: %w", err)
	}

	a, err := b.assetForPage(m.ParentId)
	if err != nil {
		return nil, xerrors.Errorf("assetForPage() error: %w", err)
	}
	m.Parent = a

	return m, nil
}

func (b *Binder) ReadLayer(w io.Writer, id string) error {
	if b == nil {
		return EmptyError
	}
	err := b.fileSystem.ReadLayer(w, id)
	if err != nil {
		return xerrors.Errorf("fs.ReadLayer() error: %w", err)
	}
	return nil
}

func (b *Binder) SaveLayer(id string, data []byte) error {
	if b == nil {
		return EmptyError
	}
	err := b.fileSystem.WriteLayer(id, data)
	if err != nil {
		return xerrors.Errorf("fs.WriteLayer() error: %w", err)
	}
	return nil
}

func (b *Binder) RemoveLayer(id string) (*json.Layer, error) {
	if b == nil {
		return nil, EmptyError
	}

	m, files, err := b.deleteLayer(id)
	if err != nil {
		return nil, xerrors.Errorf("deleteLayer() error: %w", err)
	}

	files = append(files, fs.LayerTableFile(), fs.StructureTableFile())

	err = b.fileSystem.Commit(fs.M("Remove Layer", m.Name), files...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return m, nil
}

// deleteLayer はレイヤーの実体ファイル（公開済みのファイルを含む）とテーブルの行を消す。
// 記録はしない。返すファイルにテーブルのファイルは含まない。
func (b *Binder) deleteLayer(id string) (*json.Layer, []string, error) {

	l, err := b.db.GetLayer(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.GetLayer() error: %w", err)
	}

	s, err := b.db.GetStructure(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.GetStructure() error: %w", err)
	}

	m := l.To()
	m.ApplyStructure(s.To())

	files, err := b.fileSystem.DeleteLayer(m)
	if err != nil {
		return nil, nil, xerrors.Errorf("fs.DeleteLayer() error: %w", err)
	}

	err = b.db.DeleteLayer(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.DeleteLayer() error: %w", err)
	}

	err = b.db.DeleteStructure(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.DeleteStructure() error: %w", err)
	}

	return m, files, nil
}

func (b *Binder) GetUnpublishedLayers() ([]*json.Layer, error) {

	all, err := b.db.FindLayers()
	if err != nil {
		return nil, xerrors.Errorf("db.FindLayers() error: %w", err)
	}

	ids := make([]interface{}, len(all))
	for i, l := range all {
		ids[i] = l.Id
	}
	structMap, err := b.getStructureMap(ids...)
	if err != nil {
		return nil, xerrors.Errorf("getStructureMap() error: %w", err)
	}

	pr := make([]*json.Layer, 0, len(all))

	for _, l := range all {
		m := l.To()
		if s, ok := structMap[l.Id]; ok {
			m.ApplyStructure(s.To())
		}

		err = b.fileSystem.SetLayerStatus(m)
		if err != nil {
			return nil, xerrors.Errorf("SetLayerStatus() error: %w", err)
		}

		if m.Private || m.PublishStatus == json.LatestStatus {
			continue
		}
		pr = append(pr, m)
	}
	return pr, nil
}

// PublishLayerStage はレイヤーのSVGを公開ディレクトリに書き出し、DBを更新するが git コミットは行わない。
// 変更したファイルパス一覧と更新済みの Layer を返す。
func (b *Binder) PublishLayerStage(id string) ([]string, *json.Layer, error) {

	var files []string

	m, err := b.layerWithParentForPage(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("layerWithParentForPage() error: %w", err)
	}

	s, err := b.db.PublishStructure(id, b.op)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.PublishStructure() error: %w", err)
	}
	m.ApplyStructure(s.To())

	files = append(files, fs.StructureTableFile())

	var buf strings.Builder
	if err := b.fileSystem.ReadLayer(&buf, id); err != nil {
		return nil, nil, xerrors.Errorf("ReadLayer() error: %w", err)
	}

	// 親アセット画像のアスペクト比と自然高さを取得する。
	// アスペクト比は viewBox 計算、自然高さは fontSize の px→viewBox 変換に使う。
	var aspect float64
	var imgH int
	if data, _, err := b.ReadAssetBytes(m.ParentId); err == nil {
		aspect = getImageAspect(data)
		_, imgH = getImageSize(data)
	}

	svg, err := BuildLayerSVG(buf.String(), aspect, imgH)
	if err != nil {
		return nil, nil, xerrors.Errorf("BuildLayerSVG() error: %w", err)
	}

	fn, err := b.fileSystem.PublishLayer([]byte(svg), m)
	if err != nil {
		return nil, nil, xerrors.Errorf("fs.PublishLayer() error: %w", err)
	}

	files = append(files, fn)

	return files, m, nil
}

func (b *Binder) PublishLayer(id string) (*json.Layer, error) {

	files, m, err := b.PublishLayerStage(id)
	if err != nil {
		return nil, err
	}

	err = b.fileSystem.Commit(fs.M("Publish Layer", m.Name), files...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return m, nil
}

func (b *Binder) UnpublishLayer(id string) error {

	l, err := b.db.GetLayer(id)
	if err != nil {
		return xerrors.Errorf("db.GetLayer() error: %w", err)
	}

	s, err := b.db.GetStructure(id)
	if err != nil {
		return xerrors.Errorf("db.GetStructure() error: %w", err)
	}

	m := l.To()
	m.ApplyStructure(s.To())

	err = b.db.UnpublishStructure(id, b.op)
	if err != nil {
		return xerrors.Errorf("db.UnpublishStructure() error: %w", err)
	}

	fn, err := b.fileSystem.UnpublishLayer(m)
	if err != nil {
		return xerrors.Errorf("fs.UnpublishLayer() error: %w", err)
	}

	err = b.fileSystem.Commit(fs.M("Unpublish Layer", m.Name), fn, fs.StructureTableFile())
	if err != nil && !errors.Is(err, fs.UpdatedFilesError) {
		return xerrors.Errorf("Commit() error: %w", err)
	}
	return nil
}

// BuildLayerSVG は shapes JSON 文字列から viewBox="0 0 aspect 1" の SVG を生成する。
// エディタプレビューと公開SVG書き出しの両方で使用する。
// imgAspect は画像の width/height（未知なら 0、その場合は 1 として扱う）。
// imgHeightPx は画像の自然ピクセル高さ（fontSize・strokeWidth の px → viewBox 変換に使う。
//
//	0 なら fallback 値を使用）。
//
// viewBox を画像アスペクト比に合わせることで viewBox→表示が等比スケールとなり、
// ストロークの太さが方向で変わらず、テキストの字形も自然な縦横比で表示される。
// shape データは正規化 (0-1) で保存されているため、出力時に x 方向のみ aspect 倍する。
// ストロークは viewBox 単位で指定し、画像の表示サイズに比例してスケールされる。
// エディタ側は vector-effect="non-scaling-stroke" + CSS transform で同じ比率を実現する。
func BuildLayerSVG(shapesJSON string, imgAspect float64, imgHeightPx int) (string, error) {
	aspect := imgAspect
	if aspect <= 0 {
		aspect = 1
	}

	if strings.TrimSpace(shapesJSON) == "" {
		return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g 1" preserveAspectRatio="none"></svg>`, aspect), nil
	}

	var c LayerContent
	if err := jsonenc.Unmarshal([]byte(shapesJSON), &c); err != nil {
		return "", xerrors.Errorf("json.Unmarshal() error: %w", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g 1" preserveAspectRatio="none">`, aspect)
	for _, s := range c.Shapes {
		fill := s.Fill
		if fill == "" {
			fill = "none"
		}
		color := s.Color
		if color == "" {
			color = "#ff0000"
		}
		// stroke-width: まず px 単位に正規化し、次に viewBox 単位に変換する。
		// 出力 SVG では vector-effect="non-scaling-stroke" を使わず、画像の
		// 表示サイズに比例してストロークがスケールされるようにする。
		// エディタ側は non-scaling-stroke + CSS transform で同じ比率を実現する。
		swPx := normalizeStrokeWidth(s.StrokeWidth)
		sw := strokeWidthViewBox(swPx, imgHeightPx)
		// 回転指定があれば <g transform="rotate(angle cx cy)"> でラップする
		if s.Rotation != 0 {
			cx, cy := shapeCenterViewBox(s, aspect, imgHeightPx)
			fmt.Fprintf(&b, `<g transform="rotate(%g %g %g)">`, s.Rotation, cx, cy)
		}
		switch s.Type {
		case "line":
			fmt.Fprintf(&b,
				`<line x1="%g" y1="%g" x2="%g" y2="%g" stroke="%s" stroke-width="%g" stroke-linecap="round"/>`,
				s.X1*aspect, s.Y1, s.X2*aspect, s.Y2, color, sw)
			writeShapeArrowheads(&b, s,
				s.X1*aspect, s.Y1, s.X2*aspect, s.Y2,
				s.X2*aspect, s.Y2, s.X1*aspect, s.Y1,
				color, sw, imgHeightPx)
		case "polyline":
			if len(s.Points) >= 2 {
				b.WriteString(`<polyline points="`)
				for i, p := range s.Points {
					if i > 0 {
						b.WriteByte(' ')
					}
					fmt.Fprintf(&b, "%g,%g", p.X*aspect, p.Y)
				}
				fmt.Fprintf(&b,
					`" stroke="%s" stroke-width="%g" fill="none" stroke-linecap="round" stroke-linejoin="round"/>`,
					color, sw)
				first := s.Points[0]
				second := s.Points[1]
				last := s.Points[len(s.Points)-1]
				prev := s.Points[len(s.Points)-2]
				writeShapeArrowheads(&b, s,
					first.X*aspect, first.Y, last.X*aspect, last.Y,
					second.X*aspect, second.Y, prev.X*aspect, prev.Y,
					color, sw, imgHeightPx)
			}
		case "curve":
			fmt.Fprintf(&b,
				`<path d="M %g %g Q %g %g %g %g" stroke="%s" stroke-width="%g" fill="none" stroke-linecap="round"/>`,
				s.X1*aspect, s.Y1, s.Cpx*aspect, s.Cpy, s.X2*aspect, s.Y2, color, sw)
			writeShapeArrowheads(&b, s,
				s.X1*aspect, s.Y1, s.X2*aspect, s.Y2,
				s.Cpx*aspect, s.Cpy, s.Cpx*aspect, s.Cpy,
				color, sw, imgHeightPx)
		case "rect":
			fmt.Fprintf(&b,
				`<rect x="%g" y="%g" width="%g" height="%g" stroke="%s" stroke-width="%g" fill="%s"/>`,
				s.X*aspect, s.Y, s.Width*aspect, s.Height, color, sw, fill)
		case "ellipse":
			fmt.Fprintf(&b,
				`<ellipse cx="%g" cy="%g" rx="%g" ry="%g" stroke="%s" stroke-width="%g" fill="%s"/>`,
				s.Cx*aspect, s.Cy, s.Rx*aspect, s.Ry, color, sw, fill)
		case "text":
			// fontSize は px 単位で保存。viewBox 単位 (0-1) へ変換して描画する。
			// 画像を自然サイズで表示したときに指定 px で描画される。
			fSize := normalizeFontSizeViewBox(s.FontSize, imgHeightPx)
			ff := ""
			if strings.TrimSpace(s.FontFamily) != "" {
				ff = fmt.Sprintf(` font-family="%s"`, html.EscapeString(s.FontFamily))
			}
			// 改行を <tspan dy="..."> で行へ変換し縦に積む。
			// 行間は lineDyViewBox (= fs_vb * 1.2 + lineSpacing_vb) の絶対値で指定する。
			// em 単位だと lineSpacing の px を反映できないため viewBox 単位を使う。
			// 等比スケールなので counter-scale 不要、x のみ aspect 倍して配置。
			lines := strings.Split(s.Text, "\n")
			dy := lineDyViewBox(s, imgHeightPx)
			fmt.Fprintf(&b,
				`<text x="%g" y="%g" font-size="%g"%s fill="%s" dominant-baseline="hanging" style="white-space:pre;">`,
				s.X*aspect, s.Y, fSize, ff, color)
			for i, ln := range lines {
				// SVG は先頭/末尾スペースを保持しないことがあるため空行は半角空白で埋める。
				if ln == "" {
					ln = " "
				}
				if i == 0 {
					fmt.Fprintf(&b, `<tspan x="%g">%s</tspan>`, s.X*aspect, html.EscapeString(ln))
				} else {
					fmt.Fprintf(&b, `<tspan x="%g" dy="%g">%s</tspan>`, s.X*aspect, dy, html.EscapeString(ln))
				}
			}
			b.WriteString(`</text>`)
		}
		if s.Rotation != 0 {
			b.WriteString(`</g>`)
		}
	}
	b.WriteString(`</svg>`)
	return b.String(), nil
}

// textLineHeight は複数行テキストの行間 (em 単位)。フロント側 TEXT_LINE_HEIGHT と
// 一致させる必要がある。<tspan dy="1.2em"> の値。
const textLineHeight = 1.2

// defaultFontSizePx は新規テキストのデフォルトフォントサイズ (px)。
// フロント側 DEFAULT_FONT_SIZE_PX と同じ値にする。
const defaultFontSizePx = 16

// defaultReferenceHeightPx は imgHeightPx が未知 (0) の場合に使う fallback。
// フロント側 DEFAULT_REFERENCE_HEIGHT_PX と同じ値にする。
const defaultReferenceHeightPx = 400

// normalizeFontSizeViewBox は保存された fontSize 値を viewBox (0-1) 座標系の
// font-size へ変換する。
//   - 新形式: px 単位 (>= 1) → imgHeightPx で割って viewBox 単位へ。
//     画像を自然サイズで表示したときに指定 px で描画される。
//   - legacy: 正規化値 (< 1) → そのまま viewBox 単位とみなす。
//   - 空/負: デフォルト 16px を使用。
//
// フロント側 effectiveFontSizeVB と同一ロジック。
func normalizeFontSizeViewBox(fs float64, imgHeightPx int) float64 {
	if fs <= 0 {
		fs = defaultFontSizePx
	}
	if fs < 1 {
		// legacy normalized value
		return fs
	}
	h := imgHeightPx
	if h <= 0 {
		h = defaultReferenceHeightPx
	}
	return fs / float64(h)
}

// textLineCount はテキストの行数を返す。空文字でも 1 行とする。
func textLineCount(text string) int {
	if text == "" {
		return 1
	}
	n := strings.Count(text, "\n") + 1
	if n <= 0 {
		return 1
	}
	return n
}

// lineSpacingViewBox は LineSpacing (px) を viewBox y 単位へ変換する。
// 負値やゼロは 0 として扱う。
func lineSpacingViewBox(lineSpacingPx float64, imgHeightPx int) float64 {
	if lineSpacingPx <= 0 {
		return 0
	}
	h := imgHeightPx
	if h <= 0 {
		h = defaultReferenceHeightPx
	}
	return lineSpacingPx / float64(h)
}

// lineDyViewBox は複数行テキストの連続する行間の dy 値 (viewBox y 単位) を返す。
// = 通常の行間 (1.2em = 1.2 * fs_vb) + lineSpacing_vb。
func lineDyViewBox(s LayerShape, imgHeightPx int) float64 {
	fs := normalizeFontSizeViewBox(s.FontSize, imgHeightPx)
	ls := lineSpacingViewBox(s.LineSpacing, imgHeightPx)
	return fs*textLineHeight + ls
}

// textTotalHeight はテキスト全体の高さ (viewBox y 単位) を返す。
// dominant-baseline="hanging" で y は最上行の top、最上行の占める高さは fs_vb。
// 各行間は lineDyViewBox ぶん下へ移動し、最終行の bottom は
// y + fs_vb + (n-1) * dy と直接対応しないが、bbox としては
// 最上行 top から最終行 top + fs_vb までを高さとする。
// 全体高 = fs_vb + (n-1) * dy_vb。
func textTotalHeight(s LayerShape, imgHeightPx int) float64 {
	fs := normalizeFontSizeViewBox(s.FontSize, imgHeightPx)
	n := textLineCount(s.Text)
	if n <= 1 {
		return fs
	}
	return fs + float64(n-1)*lineDyViewBox(s, imgHeightPx)
}

// normalizeStrokeWidth は stored strokeWidth をピクセル単位に正規化する。
// エディタでは vector-effect="non-scaling-stroke" 付きで描画するため、
// stroke-width は表示ピクセル値として解釈される（デフォルト 2px）。
// 過去の正規化座標 (0.005 等) で保存された値は legacy とみなして 400 倍する
// ことで旧 0.005 ≒ 2px にマップし、見た目の継続性を維持する。
func normalizeStrokeWidth(sw float64) float64 {
	if sw <= 0 {
		return 2
	}
	if sw < 1 {
		// legacy normalized value (e.g. 0.005) → pixel (e.g. 2)
		return sw * 400
	}
	return sw
}

// strokeWidthViewBox はピクセル単位の stroke-width を viewBox 単位に変換する。
// 出力 SVG では vector-effect="non-scaling-stroke" を使わず、viewBox 座標系で
// ストロークを指定する。画像を自然サイズで表示したとき元のピクセル値と一致し、
// 拡大縮小時は画像に比例してスケールされる。
func strokeWidthViewBox(swPx float64, imgHeightPx int) float64 {
	h := imgHeightPx
	if h <= 0 {
		h = defaultReferenceHeightPx
	}
	return swPx / float64(h)
}

// defaultArrowWingFactor は矢印ヘッドの翼のデフォルト大きさ係数。
const defaultArrowWingFactor = 5

// arrowWingAngle は矢印ヘッドの翼の開き角 (radian)。±30度。
const arrowWingAngle = 0.5236 // math.Pi / 6

// effectiveArrowFactor は ArrowSize から翼の長さ係数を返す。0 以下ならデフォルト。
func effectiveArrowFactor(arrowSize float64) float64 {
	if arrowSize > 0 {
		return arrowSize
	}
	return defaultArrowWingFactor
}

// writeArrowhead は矢印ヘッドを2本の <line> で書き出す。
// tipX,tipY: 矢先 (viewBox座標、x は aspect 倍済み)
// fromX,fromY: 矢先に向かう方向を決める参照点 (viewBox座標)
// sw は viewBox 単位のストローク幅。
func writeArrowhead(b *strings.Builder, tipX, tipY, fromX, fromY float64, color string, sw float64, arrowSize float64, imgHeightPx int) {
	dx := tipX - fromX
	dy := tipY - fromY
	dist := math.Sqrt(dx*dx + dy*dy)
	if dist < 1e-9 {
		return
	}
	// wingLen: sw は既に viewBox 単位なので、factor 倍するだけでよい。
	factor := effectiveArrowFactor(arrowSize)
	wingLen := sw * factor

	angle := math.Atan2(dy, dx)
	for _, sign := range []float64{1, -1} {
		a := angle + math.Pi + sign*arrowWingAngle
		wx := tipX + wingLen*math.Cos(a)
		wy := tipY + wingLen*math.Sin(a)
		fmt.Fprintf(b,
			`<line x1="%g" y1="%g" x2="%g" y2="%g" stroke="%s" stroke-width="%g" stroke-linecap="round"/>`,
			tipX, tipY, wx, wy, color, sw)
	}
}

// writeShapeArrowheads は shape の ArrowHead 属性に基づいて矢印ヘッドを描画する。
// startX,startY: 始点 (viewBox), endX,endY: 終点 (viewBox)
// fromStartX,fromStartY: 始点矢印の方向参照点, fromEndX,fromEndY: 終点矢印の方向参照点
func writeShapeArrowheads(b *strings.Builder, s LayerShape, startX, startY, endX, endY, fromStartX, fromStartY, fromEndX, fromEndY float64, color string, sw float64, imgHeightPx int) {
	ah := s.ArrowHead
	if ah == "" || ah == "none" {
		return
	}
	if ah == "end" || ah == "both" {
		writeArrowhead(b, endX, endY, fromEndX, fromEndY, color, sw, s.ArrowSize, imgHeightPx)
	}
	if ah == "start" || ah == "both" {
		writeArrowhead(b, startX, startY, fromStartX, fromStartY, color, sw, s.ArrowSize, imgHeightPx)
	}
}

// shapeCenterViewBox は shape の視覚中心を viewBox 座標 (x は aspect 倍済み) で返す。
// rotation の回転中心に使う。text では fontSize の px→viewBox 変換に imgHeightPx を使う。
func shapeCenterViewBox(s LayerShape, aspect float64, imgHeightPx int) (float64, float64) {
	switch s.Type {
	case "line":
		return (s.X1 + s.X2) * aspect / 2, (s.Y1 + s.Y2) / 2
	case "polyline":
		if len(s.Points) > 0 {
			var sx, sy float64
			for _, p := range s.Points {
				sx += p.X
				sy += p.Y
			}
			n := float64(len(s.Points))
			return sx / n * aspect, sy / n
		}
		return 0, 0
	case "curve":
		return (s.X1 + s.Cpx + s.X2) / 3 * aspect, (s.Y1 + s.Cpy + s.Y2) / 3
	case "rect":
		return (s.X + s.Width/2) * aspect, s.Y + s.Height/2
	case "ellipse":
		return s.Cx * aspect, s.Cy
	case "text":
		// アンカー (x,y) + 視覚アンカー (幅 fs × 高さは行数分)。
		fs := normalizeFontSizeViewBox(s.FontSize, imgHeightPx)
		return s.X*aspect + fs/2, s.Y + textTotalHeight(s, imgHeightPx)/2
	}
	return 0, 0
}

// getImageAspect は画像バイト列から width/height を返す。
// 失敗時や 0 除算になる場合は 0 を返す（呼び出し側で補正なしを意味する）。
func getImageAspect(data []byte) float64 {
	if len(data) == 0 {
		return 0
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0
	}
	if cfg.Height <= 0 {
		return 0
	}
	return float64(cfg.Width) / float64(cfg.Height)
}

// getImageSize は画像バイト列から自然ピクセルサイズ (width, height) を返す。
// 失敗時は (0, 0)。fontSize の px → viewBox 変換用に使う。
func getImageSize(data []byte) (int, int) {
	if len(data) == 0 {
		return 0, 0
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// BuildLayerSVGForId は id からレイヤーの shapes JSON と親アセットのアスペクト比を読み、
// counter-scale 補正つきの SVG 文字列を生成する。ライブプレビュー用。
func (b *Binder) BuildLayerSVGForId(id string) (string, error) {
	if b == nil {
		return "", EmptyError
	}
	m, err := b.GetLayer(id)
	if err != nil {
		return "", xerrors.Errorf("GetLayer() error: %w", err)
	}
	var buf strings.Builder
	if err := b.fileSystem.ReadLayer(&buf, id); err != nil {
		return "", xerrors.Errorf("ReadLayer() error: %w", err)
	}
	var aspect float64
	var imgH int
	if data, _, err := b.ReadAssetBytes(m.ParentId); err == nil {
		aspect = getImageAspect(data)
		_, imgH = getImageSize(data)
	}
	svg, err := BuildLayerSVG(buf.String(), aspect, imgH)
	if err != nil {
		return "", xerrors.Errorf("BuildLayerSVG() error: %w", err)
	}
	return svg, nil
}

// BuildLayerHTML は layer id から画像 + SVG オーバーレイの合成HTMLを返す。
// local=true: エディタプレビュー（インラインSVG + private assetのHTTP URL）
// local=false: 公開（公開済みSVGを <img> で参照）
// extraClass は外側 div に追加するクラス名（空文字なら追加しない）。
func (b *Binder) BuildLayerHTML(id string, local bool, imageSrc string, svgSrc string, extraClass string) (template.HTML, error) {
	m, err := b.layerWithParentForPage(id)
	if err != nil {
		return "", xerrors.Errorf("layerWithParentForPage() error: %w", err)
	}

	var inner string
	if local {
		var buf strings.Builder
		if err := b.fileSystem.ReadLayer(&buf, id); err != nil {
			return "", xerrors.Errorf("ReadLayer() error: %w", err)
		}
		// 親アセット画像のアスペクト比と自然高さを取得する。
		// fontSize の px→viewBox 変換に自然高さを使う。
		var aspect float64
		var imgH int
		if data, _, err := b.ReadAssetBytes(m.ParentId); err == nil {
			aspect = getImageAspect(data)
			_, imgH = getImageSize(data)
		}
		svg, err := BuildLayerSVG(buf.String(), aspect, imgH)
		if err != nil {
			return "", xerrors.Errorf("BuildLayerSVG() error: %w", err)
		}
		// width/height 100% + absolute でインラインSVGを重ねる
		inner = fmt.Sprintf(
			`<img src="%s" style="display:block;width:100%%;height:auto;"/><div style="position:absolute;inset:0;pointer-events:none;">%s</div>`,
			imageSrc, injectOverlayStyle(svg))
	} else {
		// 公開版: 公開アセットと公開SVGを重ねる
		inner = fmt.Sprintf(
			`<img src="%s" style="display:block;width:100%%;height:auto;"/><img src="%s" style="position:absolute;inset:0;width:100%%;height:100%%;pointer-events:none;"/>`,
			imageSrc, svgSrc)
	}

	// 外側 div のクラス名: デフォルト "binderLayer" に追加クラスを連結。
	classAttr := "binderLayer"
	if strings.TrimSpace(extraClass) != "" {
		classAttr = classAttr + " " + extraClass
	}
	// インラインスタイルは overlay を成立させる最小限だけにし、サイズ調整は
	// .binderLayer もしくはユーザー指定の追加クラスで行えるようにする。
	// display:inline-block は overlay SVG の基準となる position:relative 箱を
	// 自然サイズで確保するために残す。
	html := fmt.Sprintf(
		`<div class="%s" id="%s" style="position:relative;display:inline-block;">%s</div>`,
		classAttr, id, inner)
	return template.HTML(html), nil
}

// injectOverlayStyle はインラインSVGに absolute 配置用のスタイルを追加する。
func injectOverlayStyle(svg string) string {
	return strings.Replace(svg,
		`<svg `,
		`<svg style="position:absolute;inset:0;width:100%;height:100%;" `,
		1)
}
