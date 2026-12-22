package binder

import (
	"binder/api/json"
	"binder/db"
	"binder/db/model"
	"binder/fs"
	"binder/internal"
	"binder/log"
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/chai2010/webp"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	"golang.org/x/xerrors"
)

// ErrAssetHasLayers は子要素（レイヤー）を持つアセットの削除不可エラー。
// API 境界で errors.Is により判定し、ユーザ向けメッセージへマッピングする。
var ErrAssetHasLayers = errors.New("asset has layers and cannot be deleted")

// knownMimeTypes はシステムの MIME データベースに依存しない拡張子→MIMEマッピング。
var knownMimeTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".svg":  "image/svg+xml",
	".webp": "image/webp",
	".bmp":  "image/bmp",
	".ico":  "image/x-icon",
	".avif": "image/avif",
	".tiff": "image/tiff",
	".tif":  "image/tiff",
	".txt":  "text/plain",
	".csv":  "text/csv",
	".html": "text/html",
	".htm":  "text/html",
	".css":  "text/css",
	".js":   "text/javascript",
	".json": "application/json",
	".xml":  "text/xml",
	".pdf":  "application/pdf",
	".zip":  "application/zip",
	".md":   "text/markdown",
}

// detectMime はファイル名の拡張子からMIMEタイプを判定する。
// mime.TypeByExtension を試行し、結果が得られない場合は knownMimeTypes にフォールバックする。
// いずれでも判定できない場合はバイナリなら "application/octet-stream"、テキストなら "text/plain" を返す。
//
// mime.TypeByExtension はOSのMIMEデータベース次第で "text/html; charset=utf-8" のような
// パラメータ付きを返すが、それもMIMEとして正しい値なので落とさずそのまま返す。
// 「HTMLかどうか」等の判定側が internal.MediaType でメディアタイプを取り出して比較する。
func detectMime(name string, binary bool) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ext != "" {
		m := mime.TypeByExtension(ext)
		if m != "" {
			return m
		}
		if m, ok := knownMimeTypes[ext]; ok {
			return m
		}
	}
	if binary {
		return "application/octet-stream"
	}
	return "text/plain"
}

// convertToWebP は画像バイト列を WebP 形式に変換して返す。
// SVG・GIF・WebP はそのまま返す。変換失敗時は元データを返す（ベストエフォート）。
func convertToWebP(data []byte, filename string) ([]byte, string) {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".bmp", ".tif", ".tiff":
		// 変換対象
	default:
		return data, filename
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		log.Warnf("convertToWebP: image.Decode failed, keeping original:\n%+v", err)
		return data, filename
	}

	var buf bytes.Buffer
	if err := webp.Encode(&buf, img, &webp.Options{Quality: 80}); err != nil {
		log.Warnf("convertToWebP: webp.Encode failed, keeping original:\n%+v", err)
		return data, filename
	}

	newFilename := strings.TrimSuffix(filename, filepath.Ext(filename)) + ".webp"
	log.Infof("convertToWebP: %s -> %s", filename, newFilename)
	return buf.Bytes(), newFilename
}

func (b *Binder) EditAsset(a *json.Asset, f string) (*json.Asset, error) {

	if b == nil {
		return nil, EmptyError
	}

	var data []byte
	var err error
	//ファイル指定がある場合
	if f != "" {

		data, err = os.ReadFile(f)
		if err != nil {
			return nil, xerrors.Errorf("os.ReadFile() error: %w", err)
		}

		buf := bytes.NewBuffer(data)
		a.Binary = (fs.IsText(buf) == 0)

		fn := filepath.Base(f)
		//指定がない状態だった場合、ファイル名で設定しておく
		if a.Id == "" {
			a.Name = fn
			a.Alias = fn
		}
		a.Mime = detectMime(fn, a.Binary)
	}

	_, err = b.editAsset(a, data)
	if err != nil {
		return nil, xerrors.Errorf("editAsset() error: %w", err)
	}

	return a, nil
}

// DropAsset はフロントエンドからのファイルドロップでアセットを登録する。
// filename はドロップされたファイル名、base64data はファイル内容の base64 文字列。
func (b *Binder) DropAsset(a *json.Asset, filename string, base64data string) (*json.Asset, error) {

	if b == nil {
		return nil, EmptyError
	}

	var data []byte
	if base64data != "" {
		var err error
		data, err = base64.StdEncoding.DecodeString(base64data)
		if err != nil {
			return nil, xerrors.Errorf("base64.DecodeString() error: %w", err)
		}
		data = b.prepareDrop(a, filename, data)
	}

	_, err := b.editAsset(a, data)
	if err != nil {
		return nil, xerrors.Errorf("editAsset() error: %w", err)
	}

	return a, nil
}

// prepareDrop は落としたファイルの中身を、アセットとして書く形にする（WebP への変換・テキストかどうか・MIME）。
// 新規なら名前と alias をファイル名にする。書く中身を返す。
func (b *Binder) prepareDrop(a *json.Asset, filename string, data []byte) []byte {

	// WebP変換（バインダー設定が有効な場合。nil=未設定はデフォルトtrue）
	if meta, err := b.fileSystem.LoadMetaData(); err == nil {
		if meta == nil || meta.OptimizeImage == nil || *meta.OptimizeImage {
			data, filename = convertToWebP(data, filename)
		}
	}

	buf := bytes.NewBuffer(data)
	a.Binary = (fs.IsText(buf) == 0)

	// 新規アセットの場合はファイル名で名前・エイリアスを設定
	if a.Id == "" {
		a.Name = filename
		a.Alias = filename
	}
	a.Mime = detectMime(filename, a.Binary)
	return data
}

// DropFile は DropAssets に渡すファイル 1 つ。
type DropFile struct {
	Name string // ファイル名（拡張子を含む）
	Data []byte
}

// DropAssets は幾つものファイルを parentId のノートのアセットとして登録し、まとめて 1 つの記録にする（OS からのドロップ）。
// 1 回の操作でファイルの数だけ記録ができると、履歴でどこへ戻せばよいか分かりにくいため（_docs/ai-editing.md の穴 4）。
// 途中で失敗したら、それまでに登録したものは記録して、登録したアセットと一緒にエラーを返す。
func (b *Binder) DropAssets(parentId string, drops []DropFile) ([]*json.Asset, error) {

	if b == nil {
		return nil, EmptyError
	}

	var assets []*json.Asset
	var files []string
	var names []string
	var dropErr error
	for _, d := range drops {
		a := &json.Asset{ParentId: parentId, Name: d.Name, Alias: d.Name}
		data := b.prepareDrop(a, d.Name, d.Data)
		staged, _, err := b.stageAsset(a, data)
		if err != nil {
			dropErr = xerrors.Errorf("stageAsset(%s) error: %w", d.Name, err)
			break
		}
		assets = append(assets, a)
		files = append(files, staged...)
		names = append(names, a.Name)
	}

	if len(assets) > 0 {
		if err := b.fileSystem.Commit(fs.M("Created Asset", strings.Join(names, ", ")), uniqueFiles(files)...); err != nil {
			return assets, xerrors.Errorf("fs.Commit() error: %w", err)
		}
	}
	return assets, dropErr
}

func (b *Binder) editAsset(a *json.Asset, data []byte) (*json.Asset, error) {

	files, prefix, err := b.stageAsset(a, data)
	if err != nil {
		return nil, err
	}
	if err := b.fileSystem.Commit(fs.M(prefix, a.Name), files...); err != nil {
		return nil, xerrors.Errorf("fs.Commit() error: %w", err)
	}
	return a, nil
}

// stageAsset はアセットを書く（DB・structure・実体ファイル）。記録はしない。
// 記録するファイルと、記録のメッセージの頭（Created Asset / Updated Asset）を返す。
func (b *Binder) stageAsset(a *json.Asset, data []byte) ([]string, string, error) {

	var prefix string
	var files []string

	// 外部（フロント・MIME修正ダイアログ・メタ編集の手入力）から渡されたMIMEは、
	// 妥当ならパラメータごと原文を保持し、MIMEとして成立しない値だけを捨てる。
	// 空になった場合は下の分岐で拡張子からの自動判定にフォールバックする。
	a.Mime = internal.SanitizeMime(a.Mime)

	// alias は公開先のパスを兼ねるため、docs の外を指すもの・予約名と重なるものは保存しない
	if err := fs.ValidateAssetAlias(a.Alias); err != nil {
		return nil, "", xerrors.Errorf("fs.ValidateAssetAlias() error: %w", err)
	}

	//新規指定だった場合
	created := a.Id == ""
	if created {

		// alias はファイル名から付くので、同じ名前のファイルを落とすと重なる。何かを書く前に断る
		if err := b.checkNewAlias("asset", a.Alias); err != nil {
			return nil, "", xerrors.Errorf("checkNewAlias() error: %w", err)
		}

		// MimeがなければAliasの拡張子から自動導出（ユーザーがMIMEを意識しなくて済むように）
		if a.Mime == "" {
			a.Mime = detectMime(a.Alias, a.Binary)
		}

		a.Id = b.generateId()

		m := model.ConvertAsset(a)

		err := b.db.InsertAsset(m, b.op)
		if err != nil {
			return nil, "", xerrors.Errorf("db.InsertAsset() error: %w", err)
		}

		// Structure作成（ParentIdはフロントから渡される）
		err = b.createStructure(a.Id, a.ParentId, "asset", a.Name, a.Detail, a.Alias, a.Private)
		if err != nil {
			b.undoCreate("asset", a.Id)
			return nil, "", xerrors.Errorf("createStructure() error: %w", err)
		}

		prefix = "Created Asset"

	} else {

		// MIMEが未指定（ファイル変更なし）の場合は既存値を保持
		if a.Mime == "" {
			existing, err := b.db.GetAsset(a.Id)
			if err == nil && existing != nil {
				a.Mime = existing.Mime
			}
		}
		// 既存値もなければAliasの拡張子から自動導出
		if a.Mime == "" {
			a.Mime = detectMime(a.Alias, a.Binary)
		}

		// alias変更時に公開済みファイルをリネーム
		oldS, err := b.db.GetStructure(a.Id)
		if err != nil {
			return nil, "", xerrors.Errorf("db.GetStructure() error: %w", err)
		}
		// 重なる alias は updateStructure でも断るが、そこまでに公開済みファイルの改名と実体テーブルの書き換えが済んでしまう。何かを書く前に断る
		if oldS.Alias != a.Alias && a.Alias != "" {
			exists, err := b.db.ExistsStructureAlias(a.Alias, "asset", a.Id)
			if err != nil {
				return nil, "", xerrors.Errorf("db.ExistsStructureAlias() error: %w", err)
			}
			if exists {
				return nil, "", db.DuplicateAlias
			}
		}
		willPrivatize := a.Private && !oldS.Publish.IsZero()
		if willPrivatize {
			// 非公開化: 旧aliasで公開済みファイルを削除（リネームはしない）
			oldAsset := &json.Asset{Alias: oldS.Alias}
			fn, err := b.fileSystem.UnpublishAsset(oldAsset)
			if err != nil {
				return nil, "", xerrors.Errorf("fs.UnpublishAsset() error: %w", err)
			}
			files = append(files, fn)
		} else if oldS.Alias != a.Alias {
			renamedFiles, err := b.fileSystem.RenamePublishedAsset(oldS.Alias, a.Alias)
			if err != nil {
				return nil, "", xerrors.Errorf("fs.RenamePublishedAsset() error: %w", err)
			}
			files = append(files, renamedFiles...)
		}

		m := model.ConvertAsset(a)

		err = b.db.UpdateAsset(m, b.op)
		if err != nil {
			return nil, "", xerrors.Errorf("db.UpdateAsset() error: %w", err)
		}

		// Structure更新（willPrivatize の場合は publish/republish もゼロにリセット）
		err = b.updateStructure(a.Id, a.ParentId, a.Name, a.Detail, a.Alias, a.Private, a.Publish, a.Republish)
		if err != nil {
			return nil, "", xerrors.Errorf("updateStructure() error: %w", err)
		}

		prefix = "Updated Asset"
	}

	// データ指定がある場合
	if data != nil {
		fn, err := b.fileSystem.CreateAsset(a, data)
		if err != nil {
			if created {
				b.undoCreate("asset", a.Id, fs.AssetFile(a))
			}
			return nil, "", xerrors.Errorf("fs.CreateAsset() error: %w", err)
		}
		files = append(files, fn)
	}

	files = append(files, fs.AssetTableFile(), fs.StructureTableFile())
	return files, prefix, nil
}

// AddTextAsset はテキストファイルアセットを空コンテンツで作成する。
// Name="Text"、MIME="text/plain"、Alias="{id}.txt" で即座に登録する。
func (b *Binder) AddTextAsset(parentId string, isPrivate bool) (*json.Asset, error) {
	if b == nil {
		return nil, EmptyError
	}

	a := &json.Asset{
		ParentId: parentId,
		Name:     "Text",
		Binary:   false,
		Mime:     "text/plain",
		Private:  isPrivate,
	}

	// ID を事前生成して Alias に使用
	a.Id = b.generateId()
	a.Alias = a.Id + ".txt"

	m := model.ConvertAsset(a)
	if err := b.db.InsertAsset(m, b.op); err != nil {
		return nil, xerrors.Errorf("db.InsertAsset() error: %w", err)
	}

	if err := b.createStructure(a.Id, a.ParentId, "asset", a.Name, a.Detail, a.Alias, a.Private); err != nil {
		b.undoCreate("asset", a.Id)
		return nil, xerrors.Errorf("createStructure() error: %w", err)
	}

	// 空ファイルを作成
	fn, err := b.fileSystem.CreateAsset(a, []byte{})
	if err != nil {
		b.undoCreate("asset", a.Id, fs.AssetFile(a))
		return nil, xerrors.Errorf("fs.CreateAsset() error: %w", err)
	}

	files := []string{fn, fs.AssetTableFile(), fs.StructureTableFile()}
	if err := b.fileSystem.Commit(fs.M("Created Asset", a.Name), files...); err != nil {
		return nil, xerrors.Errorf("fs.Commit() error: %w", err)
	}

	return a, nil
}

// GetAsset はアセットの情報を、未記録・未公開の状態を付けて返す。
func (b *Binder) GetAsset(id string) (*json.Asset, error) {
	m, err := b.assetForPage(id)
	if err != nil {
		return nil, err
	}
	if err := b.fileSystem.SetAssetStatus(m); err != nil {
		return nil, xerrors.Errorf("fs.SetAssetStatus() error: %w", err)
	}
	return m, nil
}

// assetForPage は GetAsset と同じ情報を、状態を付けずに返す（GetNoteForPage と同じ理由）。
func (b *Binder) assetForPage(id string) (*json.Asset, error) {
	if b == nil {
		return nil, EmptyError
	}

	a, err := b.db.GetAsset(id)
	if err != nil {
		return nil, xerrors.Errorf("db.GetAsset() error: %w", err)
	}

	m := a.To()

	s, err := b.db.GetStructure(id)
	if err != nil {
		return nil, xerrors.Errorf("db.GetStructure() error: %w", err)
	}
	m.ApplyStructure(s.To())
	return m, nil
}

func (b *Binder) GetAssetWithParent(id string) (*json.Asset, error) {
	if b == nil {
		return nil, EmptyError
	}
	a, err := b.db.GetAssetWithParent(id)
	if err != nil {
		return nil, xerrors.Errorf("db.GetAssetWithParent() error: %w", err)
	}
	return a, nil
}

func (b *Binder) RemoveAsset(id string) (*json.Asset, error) {

	if b == nil {
		return nil, EmptyError
	}

	// 子要素（レイヤー）が存在する場合は削除不可（子を持つノートと同様）
	children, err := b.db.FindStructuresByParent(id)
	if err != nil {
		return nil, xerrors.Errorf("db.FindStructuresByParent() error: %w", err)
	}
	if len(children) > 0 {
		return nil, xerrors.Errorf("%w: %s", ErrAssetHasLayers, id)
	}

	a, files, err := b.deleteAsset(id)
	if err != nil {
		return nil, xerrors.Errorf("deleteAsset() error: %w", err)
	}

	files = append(files, fs.AssetTableFile(), fs.StructureTableFile())

	err = b.fileSystem.Commit(fs.M("Remove Asset", a.Name), files...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return a, nil
}

// deleteAsset はアセットのテーブルの行と実体ファイル（公開済みのファイルを含む）を消す。
// 記録はしない。返すファイルにテーブルのファイルは含まない。
// 子（レイヤー）の有無は見ないので、呼ぶ側で先に消しておく。
func (b *Binder) deleteAsset(id string) (*json.Asset, []string, error) {

	a, err := b.db.GetAssetWithParent(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.GetAssetWithParent() error: %w", err)
	}

	//DBから削除
	err = b.db.DeleteAsset(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.DeleteAsset() error: %w", err)
	}

	err = b.db.DeleteStructure(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.DeleteStructure() error: %w", err)
	}

	//ファイルを削除
	files, err := b.fileSystem.DeleteAsset(a)
	if err != nil {
		return nil, nil, xerrors.Errorf("fs.DeleteAsset() error: %w", err)
	}

	return a, files, nil
}

// SetAssetAsMetaImage はアセット画像を親ノートのメタ画像として設定する。
// deleteAsset が true の場合、アセットをDBおよびファイルシステムから削除する。
func (b *Binder) SetAssetAsMetaImage(assetId string, deleteAsset bool) error {
	if b == nil {
		return EmptyError
	}

	// アセット情報を取得（parentId = ノートID）
	a, err := b.db.GetAssetWithParent(assetId)
	if err != nil {
		return xerrors.Errorf("db.GetAssetWithParent() error: %w", err)
	}

	// アセットのバイナリを読み込む
	data, _, err := b.ReadAssetBytes(assetId)
	if err != nil {
		return xerrors.Errorf("ReadAssetBytes() error: %w", err)
	}

	// 親ノートのメタ画像として書き込む
	n := &json.Note{Id: a.ParentId}
	mf, err := b.fileSystem.WriteMetaData(n, data)
	if err != nil {
		return xerrors.Errorf("fs.WriteMetaData() error: %w", err)
	}

	var commitFiles []string
	commitFiles = append(commitFiles, mf)
	commitMsg := "Set Asset as Meta Image, " + a.Name

	// アセット削除
	if deleteAsset {
		err = b.db.DeleteAsset(assetId)
		if err != nil {
			return xerrors.Errorf("db.DeleteAsset() error: %w", err)
		}
		err = b.db.DeleteStructure(assetId)
		if err != nil {
			return xerrors.Errorf("db.DeleteStructure() error: %w", err)
		}
		files, err := b.fileSystem.DeleteAsset(a)
		if err != nil {
			return xerrors.Errorf("fs.DeleteAsset() error: %w", err)
		}
		commitFiles = append(commitFiles, files...)
		commitFiles = append(commitFiles, fs.AssetTableFile(), fs.StructureTableFile())
		commitMsg += " (asset deleted)"
	}

	err = b.fileSystem.Commit(fs.M(commitMsg, a.ParentId), commitFiles...)
	if err != nil {
		return xerrors.Errorf("Commit() error: %w", err)
	}

	return nil
}

// PublishAssetStage はアセットを公開ディレクトリにコピーし、DBを更新するが git コミットは行わない。
// 変更したファイルパス一覧と更新済みの Asset を返す。
func (b *Binder) PublishAssetStage(id string) ([]string, *json.Asset, error) {

	a, err := b.db.GetAssetWithParent(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.GetAsset() error: %w", err)
	}

	// publish/republish タイムスタンプを更新（updated_date と republish_date を同一時刻にするため PublishStructure を使用）
	s, err := b.db.PublishStructure(id, b.op)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.PublishStructure() error: %w", err)
	}
	a.ApplyStructure(s.To())

	fn, err := b.fileSystem.PublishAsset(a)
	if err != nil {
		return nil, nil, xerrors.Errorf("fs.PublishAsset() error: %w", err)
	}

	return []string{fn, fs.StructureTableFile()}, a, nil
}

func (b *Binder) PublishAsset(id string) (*json.Asset, error) {

	files, a, err := b.PublishAssetStage(id)
	if err != nil {
		return nil, err
	}

	err = b.fileSystem.Commit(fs.M("Publish Asset", a.Name), files...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return a, nil
}

func (b *Binder) UnpublishAsset(id string) error {

	a, err := b.db.GetAssetWithParent(id)
	if err != nil {
		return xerrors.Errorf("db.GetAsset() error: %w", err)
	}

	// republish_date をリセットして非公開扱いにする
	err = b.db.UnpublishStructure(id, b.op)
	if err != nil {
		return xerrors.Errorf("db.UnpublishStructure() error: %w", err)
	}

	fn, err := b.fileSystem.UnpublishAsset(a)
	if err != nil {
		return xerrors.Errorf("fs.UnpublishAsset() error: %w", err)
	}

	err = b.fileSystem.Commit(fs.M("Unpublish Asset", a.Name), fn, fs.StructureTableFile())
	if err != nil && !errors.Is(err, fs.UpdatedFilesError) {
		return xerrors.Errorf("Commit() error: %w", err)
	}
	return nil
}

func (b *Binder) GetUnpublishedAssets() ([]*json.Asset, error) {

	all, err := b.db.FindAssetWithParent()
	if err != nil {
		return nil, xerrors.Errorf("db.FindAssetWithParent() error: %w", err)
	}

	pr := make([]*json.Asset, 0, len(all))

	for _, a := range all {

		err = b.fileSystem.SetAssetStatus(a)
		if err != nil {
			return nil, xerrors.Errorf("fs.SetAssetStatus() error: %w", err)
		}
		//非公開または最新の場合はスキップ
		if a.Private || a.PublishStatus == json.LatestStatus {
			continue
		}
		pr = append(pr, a)
	}
	return pr, nil
}

// MigrateAssetToNote はテキストアセットをノートに移行する。
// アセットの内容をノートのMarkdownとして登録し、deleteAsset が true の場合は元のアセットを削除する。
func (b *Binder) MigrateAssetToNote(assetId string, deleteAsset bool) (*json.Note, error) {

	if b == nil {
		return nil, EmptyError
	}

	// アセット情報を取得
	a, err := b.db.GetAssetWithParent(assetId)
	if err != nil {
		return nil, xerrors.Errorf("db.GetAssetWithParent() error: %w", err)
	}

	// バイナリアセットは移行不可
	if a.Binary {
		return nil, xerrors.Errorf("cannot migrate binary asset to note: %s", a.Name)
	}

	// アセットの内容を読み込む
	data, _, err := b.ReadAssetBytes(assetId)
	if err != nil {
		return nil, xerrors.Errorf("ReadAssetBytes() error: %w", err)
	}

	// 新規ノートを作成
	n := &json.Note{
		Name:     a.Name,
		Detail:   a.Detail,
		ParentId: a.ParentId,
	}
	n.Id = b.generateId()
	// エイリアスは元アセットのエイリアスから拡張子を除いたものを使用
	// サイトのルートに置くアセット（"/robots.txt"）の "/" はノートの alias には持ち込まない
	n.Alias = strings.TrimSuffix(strings.TrimPrefix(a.Alias, "/"), filepath.Ext(a.Alias))

	// デフォルトレイアウトテンプレートを設定
	lt, err := b.db.FindDefaultLayoutTemplate()
	if err != nil {
		return nil, xerrors.Errorf("db.FindDefaultLayoutTemplate() error: %w", err)
	}
	if lt != nil {
		n.LayoutTemplate = lt.Id
	}

	// デフォルトコンテンツテンプレートを設定
	dt, err := b.db.FindDefaultContentTemplate()
	if err != nil {
		return nil, xerrors.Errorf("db.FindDefaultContentTemplate() error: %w", err)
	}
	if dt != nil {
		n.ContentTemplate = dt.Id
	}

	// ノートを作成してDBに登録
	fn, err := b.createNote(n)
	if err != nil {
		return nil, xerrors.Errorf("createNote() error: %w", err)
	}

	// アセット内容をノートファイルに書き込む
	err = b.fileSystem.WriteNoteText(n.Id, data)
	if err != nil {
		b.undoCreate("note", n.Id, fn)
		return nil, xerrors.Errorf("WriteNoteText() error: %w", err)
	}

	// Structure作成
	err = b.createStructure(n.Id, n.ParentId, "note", n.Name, n.Detail, n.Alias, n.Private)
	if err != nil {
		b.undoCreate("note", n.Id, fn)
		return nil, xerrors.Errorf("createStructure() error: %w", err)
	}

	// 全変更をコミット
	files := []string{fn}
	files = append(files, fs.NoteTableFile(), fs.StructureTableFile())

	if deleteAsset {
		// アセットをDBから削除
		err = b.db.DeleteAsset(assetId)
		if err != nil {
			return nil, xerrors.Errorf("db.DeleteAsset() error: %w", err)
		}
		err = b.db.DeleteStructure(assetId)
		if err != nil {
			return nil, xerrors.Errorf("db.DeleteStructure() error: %w", err)
		}

		// アセットファイルを削除
		assetFiles, err := b.fileSystem.DeleteAsset(a)
		if err != nil {
			return nil, xerrors.Errorf("fs.DeleteAsset() error: %w", err)
		}
		files = append(files, assetFiles...)
		files = append(files, fs.AssetTableFile())
	}

	err = b.fileSystem.Commit(fs.M("Migrate Asset to Note", n.Name), files...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return n, nil
}

func (b *Binder) AssetFile(id string) string {
	a, err := b.db.GetAssetWithParent(id)
	if err != nil {
		return ""
	}
	return fs.AssetFile(a)
}

// SaveAssetContent はテキストアセットの内容を保存する。
func (b *Binder) SaveAssetContent(assetId string, data []byte) error {
	if b == nil {
		return EmptyError
	}
	err := b.fileSystem.WriteAssetText(assetId, data)
	if err != nil {
		return xerrors.Errorf("fs.WriteAssetText() error: %w", err)
	}
	return nil
}

// ReadAssetBytes はアセットファイルの内容をバイト列で返す。
// メタデータ（名前・バイナリフラグ）も合わせて返す。
func (b *Binder) ReadAssetBytes(id string) ([]byte, *json.Asset, error) {
	if b == nil {
		return nil, nil, EmptyError
	}
	a, err := b.db.GetAssetWithParent(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.GetAssetWithParent() error: %w", err)
	}

	fn := fs.AssetFile(a)
	f, err := b.fileSystem.Open(fn)
	if err != nil {
		return nil, nil, xerrors.Errorf("Open() error: %w", err)
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, nil, xerrors.Errorf("io.ReadAll() error: %w", err)
	}

	return data, a, nil
}

// DetectAssetMimeFromContent はアセットファイルの先頭バイトを読み取り、
// コンテンツからMIMEタイプを推定して返す。
// 拡張子なしで登録されたファイルのMIME修正時に利用する。
// http.DetectContentType が返す "text/html; charset=utf-8" のようなパラメータも
// 推定結果の情報なので落とさずそのまま返す（選択肢との突き合わせは呼び出し側が行う）。
func (b *Binder) DetectAssetMimeFromContent(id string) (string, error) {
	if b == nil {
		return "", EmptyError
	}
	data, _, err := b.ReadAssetBytes(id)
	if err != nil {
		return "", xerrors.Errorf("ReadAssetBytes() error: %w", err)
	}
	return http.DetectContentType(data), nil
}
