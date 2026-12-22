package binder

import (
	"binder/api/json"
	"binder/db/model"
	"binder/fs"
	"errors"
	"io"

	"golang.org/x/xerrors"
)

// ノート操作の sentinel エラー。API 層で errors.Is により判定し、
// ユーザ向けメッセージ（api.MessageError）へマッピングする。
var (
	ErrIndexNoteUndeletable = errors.New("index note cannot be deleted")
	ErrNoteHasChildren      = errors.New("note has children and cannot be deleted")
)

// GetNote はノートの情報を、未記録・未公開の状態を付けて返す。
func (b *Binder) GetNote(id string) (*json.Note, error) {

	rtn, err := b.GetNoteForPage(id)
	if err != nil {
		return nil, err
	}
	if err := b.fileSystem.SetNoteStatus(rtn); err != nil {
		return nil, xerrors.Errorf("fs.SetNoteStatus() error: %w", err)
	}
	return rtn, nil
}

// GetNoteForPage は GetNote と同じ情報を、状態（UpdatedStatus / PublishStatus）を付けずに返す。
// ページを作る・参照を集めるときに使う（状態はテンプレートに渡らない）。
//
// 状態を付けるとワークツリー全体の git status が要る。公開は 1 件書くたびにそのキャッシュが無効になるので、
// まとめて公開すると件数 × 全体の走査になる（_docs/frontend-performance.md）。
func (b *Binder) GetNoteForPage(id string) (*json.Note, error) {

	if b == nil {
		return nil, EmptyError
	}

	n, err := b.db.GetNote(id)
	if err != nil {
		return nil, xerrors.Errorf("db.GetNote() error: %w", err)
	}

	rtn := n.To()

	s, err := b.db.GetStructure(id)
	if err != nil {
		return nil, xerrors.Errorf("db.GetStructure() error: %w", err)
	}
	rtn.ApplyStructure(s.To())
	return rtn, nil
}

// RemoveNote はノートを削除する。
//
// 子要素（ノート・ダイアグラム・アセット・レイヤー）を持つノートは、withChildren が true の
// ときだけ子孫ごと削除し、1 回の記録にまとめる。false のときは ErrNoteHasChildren を返す
// （画面の「階層データの削除」にチェックを入れたときだけ true で呼ばれる）。
func (b *Binder) RemoveNote(id string, withChildren bool) (*json.Note, error) {

	if b == nil {
		return nil, EmptyError
	}

	// index ノートは削除不可
	if id == "index" {
		return nil, ErrIndexNoteUndeletable
	}

	children, err := b.db.FindStructuresByParent(id)
	if err != nil {
		return nil, xerrors.Errorf("db.FindStructuresByParent() error: %w", err)
	}
	if len(children) > 0 && !withChildren {
		return nil, xerrors.Errorf("%w: %s", ErrNoteHasChildren, id)
	}

	var files []string
	if len(children) > 0 {
		files, err = b.removeDescendants(id)
		if err != nil {
			return nil, xerrors.Errorf("removeDescendants() error: %w", err)
		}
	}

	j, nf, err := b.deleteNote(id)
	if err != nil {
		return nil, xerrors.Errorf("deleteNote() error: %w", err)
	}
	files = append(files, nf...)
	files = append(files, fs.NoteTableFile(), fs.StructureTableFile())

	//コミット
	err = b.fileSystem.Commit(fs.M("Remove Note", j.Name), uniqueFiles(files)...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return j, nil
}

// deleteNote はノートの実体ファイル（公開済みのファイル・メタ画像を含む）とテーブルの行を消す。
// 記録はしない。返すファイルにテーブルのファイルは含まない。
func (b *Binder) deleteNote(id string) (*json.Note, []string, error) {

	n, err := b.db.GetNote(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.GetNote() error: %w", err)
	}

	s, err := b.db.GetStructure(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.GetStructure() error: %w", err)
	}

	j := n.To()
	j.ApplyStructure(s.To())

	//ファイルを削除
	files, err := b.fileSystem.DeleteNote(j)
	if err != nil {
		return nil, nil, xerrors.Errorf("fs.DeleteNote() error: %w", err)
	}

	//DBを削除
	err = b.db.DeleteNote(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.DeleteNote() error: %w", err)
	}

	err = b.db.DeleteStructure(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.DeleteStructure() error: %w", err)
	}

	return j, files, nil
}

// removeDescendants は parentId の下にあるものをすべて消し、記録に含めるファイル
// （テーブルのファイルを含む）を返す。記録はしない。
//
// 途中で知らない種類に当たって半端に消えないよう、先に下層をすべて集めて種類を確かめてから、
// 葉の側から消す（アセットはレイヤーを消してから消す）。
func (b *Binder) removeDescendants(parentId string) ([]string, error) {

	var targets []*model.Structure
	if err := b.collectDescendants(parentId, &targets); err != nil {
		return nil, xerrors.Errorf("collectDescendants() error: %w", err)
	}

	for _, s := range targets {
		switch s.Typ {
		case "note", "diagram", "asset", "layer":
		default:
			return nil, xerrors.Errorf("unknown structure type %q: %s", s.Typ, s.Id)
		}
	}

	var files []string
	for _, s := range targets {

		var df []string
		var err error

		switch s.Typ {
		case "note":
			_, df, err = b.deleteNote(s.Id)
			df = append(df, fs.NoteTableFile())
		case "diagram":
			_, df, err = b.deleteDiagram(s.Id)
			df = append(df, fs.DiagramTableFile())
		case "asset":
			_, df, err = b.deleteAsset(s.Id)
			df = append(df, fs.AssetTableFile())
		case "layer":
			_, df, err = b.deleteLayer(s.Id)
			df = append(df, fs.LayerTableFile())
		}
		if err != nil {
			return nil, xerrors.Errorf("delete %s(%s) error: %w", s.Typ, s.Id, err)
		}
		files = append(files, df...)
	}

	if len(targets) > 0 {
		files = append(files, fs.StructureTableFile())
	}
	return files, nil
}

// collectDescendants は parentId の下にあるものを、子が親より先に来る順（帰りがけ順）で集める。
func (b *Binder) collectDescendants(parentId string, targets *[]*model.Structure) error {

	children, err := b.db.FindStructuresByParent(parentId)
	if err != nil {
		return xerrors.Errorf("db.FindStructuresByParent(%s) error: %w", parentId, err)
	}

	for _, s := range children {
		if err := b.collectDescendants(s.Id, targets); err != nil {
			return err
		}
		*targets = append(*targets, s)
	}
	return nil
}

// uniqueFiles は順序を保ったまま重複を除く。
func uniqueFiles(files []string) []string {
	seen := make(map[string]struct{}, len(files))
	rtn := make([]string, 0, len(files))
	for _, f := range files {
		if _, ok := seen[f]; ok {
			continue
		}
		seen[f] = struct{}{}
		rtn = append(rtn, f)
	}
	return rtn
}

// EditNote はノートを作るか更新する（Id が空なら作る）。作ったノートは兄弟の先頭に置く。
func (b *Binder) EditNote(n *json.Note, metaName string) (*json.Note, error) {
	return b.editNote(n, metaName, false)
}

// EditNoteLast は EditNote と同じだが、作ったノートを兄弟の最後に置く。
// エージェントが章などを順に作るとき用（先頭に置くと作った順と逆に並ぶ）。
func (b *Binder) EditNoteLast(n *json.Note, metaName string) (*json.Note, error) {
	return b.editNote(n, metaName, true)
}

func (b *Binder) editNote(n *json.Note, metaName string, last bool) (*json.Note, error) {

	if b == nil {
		return nil, EmptyError
	}

	var prefix string
	var files []string

	if n.Id == "" {

		n.Id = b.generateId()
		n.Alias = n.Id

		// LayoutTemplateが未指定の場合、seqが最小のlayoutテンプレートをデフォルトとして設定する
		if n.LayoutTemplate == "" {
			lt, err := b.db.FindDefaultLayoutTemplate()
			if err != nil {
				return nil, xerrors.Errorf("db.FindDefaultLayoutTemplate() error: %w", err)
			}
			if lt != nil {
				n.LayoutTemplate = lt.Id
			}
		}

		// ContentTemplateが未指定の場合、seqが最小のcontentテンプレートをデフォルトとして設定する
		if n.ContentTemplate == "" {
			dt, err := b.db.FindDefaultContentTemplate()
			if err != nil {
				return nil, xerrors.Errorf("db.FindDefaultContentTemplate() error: %w", err)
			}
			if dt != nil {
				n.ContentTemplate = dt.Id
			}
		}

		fn, err := b.createNote(n)

		if err != nil {
			return nil, xerrors.Errorf("createNote() error: %w", err)
		}

		files = append(files, fn)

		// Structure作成
		err = b.createStructureAt(n.Id, n.ParentId, "note", n.Name, n.Detail, n.Alias, n.Private, last)
		if err != nil {
			b.undoCreate("note", n.Id, fn)
			return nil, xerrors.Errorf("createStructure() error: %w", err)
		}

		prefix = "Create Note"

	} else {

		_, err := b.db.GetNote(n.Id)
		if err != nil {
			return nil, xerrors.Errorf("db.GetNote() error: %w", err)
		}

		// alias は公開先のパスを兼ねるため、docs/pages の外を指すものは保存しない。
		// "/404" は 404 ページ（docs/404.html）。alias の重複チェックでバインダーに 1 つだけになる
		if err := fs.ValidateNoteAlias(n.Id, n.Alias); err != nil {
			return nil, xerrors.Errorf("fs.ValidateNoteAlias() error: %w", err)
		}

		// alias変更時に公開済みファイルをリネーム
		oldS, err := b.db.GetStructure(n.Id)
		if err != nil {
			return nil, xerrors.Errorf("db.GetStructure() error: %w", err)
		}
		willPrivatize := n.Private && !oldS.Publish.IsZero()
		if willPrivatize {
			// 非公開化: 旧aliasで公開済みファイルを削除（リネームはしない）
			oldNote := &json.Note{Id: n.Id, Alias: oldS.Alias}
			fn, err := b.fileSystem.UnpublishNote(oldNote)
			if err != nil {
				return nil, xerrors.Errorf("fs.UnpublishNote() error: %w", err)
			}
			files = append(files, fn)
			if mf, ok := b.fileSystem.UnpublishNoteMeta(oldNote); ok {
				files = append(files, mf)
			}
		} else if oldS.Alias != n.Alias {
			renamedFiles, err := b.fileSystem.RenamePublishedNote(oldS.Alias, n.Alias)
			if err != nil {
				return nil, xerrors.Errorf("fs.RenamePublishedNote() error: %w", err)
			}
			files = append(files, renamedFiles...)
		}

		m := model.ConvertNote(n)
		err = b.db.UpdateNote(m, b.op)
		if err != nil {
			return nil, xerrors.Errorf("db.UpdateNote() error: %w", err)
		}

		// Structure更新（willPrivatize の場合は publish/republish もゼロにリセット）
		err = b.updateStructure(n.Id, n.ParentId, n.Name, n.Detail, n.Alias, n.Private, n.Publish, n.Republish)
		if err != nil {
			return nil, xerrors.Errorf("updateStructure() error: %w", err)
		}

		prefix = "Update Note"
	}

	//メタデータ指定がある場合
	if metaName != "" {
		meta, err := b.fileSystem.EditMetadata(n, metaName)
		if err != nil {
			return nil, xerrors.Errorf("fs.EditMetadata() error: %w", err)
		}

		files = append(files, meta)
	}

	files = append(files, fs.NoteTableFile(), fs.StructureTableFile())
	//コミット
	err := b.fileSystem.Commit(fs.M(prefix, n.Name), files...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return n, nil
}

// ノートの作成を行う
func (b *Binder) createNote(n *json.Note) (string, error) {

	fn, err := b.fileSystem.CreateNoteFile(n)
	if err != nil {
		return "", xerrors.Errorf("fs.CreateNoteFile() error: %w", err)
	}

	m := model.ConvertNote(n)
	err = b.db.InsertNote(m, b.op)
	if err != nil {
		b.undoCreate("note", n.Id, fn)
		return "", xerrors.Errorf("db.InsertNote() error: %w", err)
	}
	return fn, nil
}

func (b *Binder) ReadNote(w io.Writer, noteId string) error {

	if b == nil {
		return EmptyError
	}

	err := b.fileSystem.ReadNoteText(w, noteId)
	if err != nil {
		return xerrors.Errorf("fs.ReadNoteText() error: %w", err)
	}
	return nil
}

// ReadMetaBytes はノートのメタ画像ファイル（assets/meta/{noteId}）をバイト列で返す。
// ファイルが存在しない場合は nil を返す。
func (b *Binder) ReadMetaBytes(noteId string) ([]byte, error) {
	if b == nil {
		return nil, EmptyError
	}

	n := &json.Note{Id: noteId}
	fn := fs.MetaFile(n)

	f, err := b.fileSystem.Open(fn)
	if err != nil {
		// ファイルが存在しない場合は nil を返す（エラーではない）
		return nil, nil
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, xerrors.Errorf("io.ReadAll() error: %w", err)
	}

	return data, nil
}

// UploadNoteImage はノートのメタ画像ファイルをアップロードする。
func (b *Binder) UploadNoteImage(noteId string, filePath string) error {
	if b == nil {
		return EmptyError
	}

	n := &json.Note{Id: noteId}
	mf, err := b.fileSystem.EditMetadata(n, filePath)
	if err != nil {
		return xerrors.Errorf("fs.EditMetadata() error: %w", err)
	}

	err = b.fileSystem.Commit(fs.M("Upload Note Image", noteId), mf)
	if err != nil {
		return xerrors.Errorf("Commit() error: %w", err)
	}
	return nil
}

// DeleteNoteImage はノートのメタ画像ファイルを削除する。
// ファイルが存在しない場合は何もしない。
func (b *Binder) DeleteNoteImage(noteId string) error {
	if b == nil {
		return EmptyError
	}

	n := &json.Note{Id: noteId}
	mf, ok := b.fileSystem.DeleteMetaFile(n)
	if !ok {
		return nil
	}

	err := b.fileSystem.Commit(fs.M("Delete Note Image", noteId), mf)
	if err != nil {
		return xerrors.Errorf("Commit() error: %w", err)
	}
	return nil
}

func (b *Binder) SaveNote(noteId string, data []byte) error {
	if b == nil {
		return EmptyError
	}
	err := b.fileSystem.WriteNoteText(noteId, data)
	if err != nil {
		return xerrors.Errorf("fs.WriteNoteText() error: %w", err)
	}
	return nil
}

func (b *Binder) GetUnpublishedNotes() ([]*json.Note, error) {

	all, err := b.db.FindNotes()
	if err != nil {
		return nil, xerrors.Errorf("db.FindNotes() error: %w", err)
	}

	// Structure情報を取得
	ids := make([]interface{}, len(all))
	for i, n := range all {
		ids[i] = n.Id
	}
	structMap, err := b.getStructureMap(ids...)
	if err != nil {
		return nil, xerrors.Errorf("getStructureMap() error: %w", err)
	}

	pr := make([]*json.Note, 0, len(all))
	for _, n := range all {

		m := n.To()
		if s, ok := structMap[n.Id]; ok {
			m.ApplyStructure(s.To())
		}

		err = b.fileSystem.SetNoteStatus(m)
		if err != nil {
			return nil, xerrors.Errorf("fs.SetNoteStatus() error: %w", err)
		}
		//非公開または最新の場合はスキップ
		if m.Private || m.PublishStatus == json.LatestStatus {
			continue
		}
		pr = append(pr, m)
	}
	return pr, nil
}

// PublishNoteStage はノートを公開ファイルに書き出し、DBを更新するが git コミットは行わない。
// 変更したファイルパス一覧と更新済みの Note を返す。
func (b *Binder) PublishNoteStage(id string, data []byte) ([]string, *json.Note, error) {

	var files []string
	n, err := b.db.GetNote(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.GetNote() error: %w", err)
	}

	rtn := n.To()

	// publish/republish タイムスタンプを設定（updated_date と republish_date を同一時刻にするため PublishStructure を使用）
	s, err := b.db.PublishStructure(id, b.op)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.PublishStructure() error: %w", err)
	}
	rtn.ApplyStructure(s.To())

	files = append(files, fs.StructureTableFile())

	fn, err := b.fileSystem.PublishNote(data, rtn)
	if err != nil {
		return nil, nil, xerrors.Errorf("fs.PublishNote() error: %w", err)
	}

	files = append(files, fn)

	// メタ画像が存在する場合は docs/images/meta/{alias} にコピー
	metaData, err := b.ReadMetaBytes(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("ReadMetaBytes() error: %w", err)
	}
	if metaData != nil {
		mf, err := b.fileSystem.PublishNoteMeta(metaData, rtn)
		if err != nil {
			return nil, nil, xerrors.Errorf("fs.PublishNoteMeta() error: %w", err)
		}
		files = append(files, mf)
	}

	return files, rtn, nil
}

func (b *Binder) PublishNote(id string, data []byte) (*json.Note, error) {

	files, rtn, err := b.PublishNoteStage(id, data)
	if err != nil {
		return nil, err
	}

	err = b.fileSystem.Commit(fs.M("Publish Note", rtn.Name), files...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return rtn, nil
}

// GetPublishedNotesByTemplate はテンプレートを使用している公開済みノートの一覧を返す。
// 一度も公開されていないノートは含まれない。
func (b *Binder) GetPublishedNotesByTemplate(templateId string) ([]*json.Leaf, error) {

	if b == nil {
		return nil, EmptyError
	}

	notes, err := b.db.FindNotesByTemplate(templateId)
	if err != nil {
		return nil, xerrors.Errorf("db.FindNotesByTemplate() error: %w", err)
	}
	if len(notes) == 0 {
		return nil, nil
	}

	ids := make([]interface{}, len(notes))
	for i, n := range notes {
		ids[i] = n.Id
	}
	structMap, err := b.getStructureMap(ids...)
	if err != nil {
		return nil, xerrors.Errorf("getStructureMap() error: %w", err)
	}

	var leaves []*json.Leaf
	for _, n := range notes {
		s, ok := structMap[n.Id]
		if !ok || s.Publish.IsZero() || s.Private {
			continue
		}
		leaves = append(leaves, &json.Leaf{Id: n.Id, Name: s.Name, Type: "note"})
	}
	return leaves, nil
}

func (b *Binder) UnpublishNote(id string) error {

	n, err := b.db.GetNote(id)
	if err != nil {
		return xerrors.Errorf("db.GetNote() error: %w", err)
	}

	s, err := b.db.GetStructure(id)
	if err != nil {
		return xerrors.Errorf("db.GetStructure() error: %w", err)
	}

	rtn := n.To()
	rtn.ApplyStructure(s.To())

	// republish_date をリセットして非公開扱いにする
	err = b.db.UnpublishStructure(id, b.op)
	if err != nil {
		return xerrors.Errorf("db.UnpublishStructure() error: %w", err)
	}

	var files []string

	fn, err := b.fileSystem.UnpublishNote(rtn)
	if err != nil {
		return xerrors.Errorf("fs.UnpublishNote() error: %w", err)
	}
	files = append(files, fn, fs.StructureTableFile())

	// メタ画像が存在する場合も docs/images/meta/{alias} を削除
	if mf, ok := b.fileSystem.UnpublishNoteMeta(rtn); ok {
		files = append(files, mf)
	}

	err = b.fileSystem.Commit(fs.M("Unpublish Note", rtn.Name), files...)
	if err != nil && !errors.Is(err, fs.UpdatedFilesError) {
		return xerrors.Errorf("Commit() error: %w", err)
	}
	return nil
}

// PrivatizeChildren は指定ノートの全子孫データ（ノート・ダイアグラム・アセット・レイヤー）を
// private=true に設定し、publish/republish をゼロにリセットする。
// 公開済みファイルが存在する場合は削除する。変更は1コミットにまとめる。
func (b *Binder) PrivatizeChildren(noteId string) error {

	if b == nil {
		return EmptyError
	}

	var allFiles []string
	if err := b.privatizeDescendants(noteId, &allFiles); err != nil {
		return xerrors.Errorf("privatizeDescendants() error: %w", err)
	}

	if len(allFiles) == 0 {
		return nil
	}

	allFiles = append(allFiles, fs.StructureTableFile())
	if err := b.fileSystem.Commit(fs.M("Privatize Children", noteId), allFiles...); err != nil && !errors.Is(err, fs.UpdatedFilesError) {
		return xerrors.Errorf("Commit() error: %w", err)
	}
	return nil
}

func (b *Binder) privatizeDescendants(parentId string, allFiles *[]string) error {

	children, err := b.db.FindStructuresByParent(parentId)
	if err != nil {
		return xerrors.Errorf("db.FindStructuresByParent(%s) error: %w", parentId, err)
	}

	for _, s := range children {
		// 公開済みファイルがあれば削除（republish がゼロでない = 公開中）
		if !s.Republish.IsZero() {
			switch s.Typ {
			case "note":
				n := &json.Note{Id: s.Id, Alias: s.Alias}
				fn, err := b.fileSystem.UnpublishNote(n)
				if err != nil {
					return xerrors.Errorf("fs.UnpublishNote(%s) error: %w", s.Id, err)
				}
				*allFiles = append(*allFiles, fn)
				if mf, ok := b.fileSystem.UnpublishNoteMeta(n); ok {
					*allFiles = append(*allFiles, mf)
				}
			case "diagram":
				d := &json.Diagram{Alias: s.Alias}
				fn, err := b.fileSystem.UnpublishDiagram(d)
				if err != nil {
					return xerrors.Errorf("fs.UnpublishDiagram(%s) error: %w", s.Id, err)
				}
				*allFiles = append(*allFiles, fn)
			case "asset":
				a := &json.Asset{Alias: s.Alias}
				fn, err := b.fileSystem.UnpublishAsset(a)
				if err != nil {
					return xerrors.Errorf("fs.UnpublishAsset(%s) error: %w", s.Id, err)
				}
				*allFiles = append(*allFiles, fn)
			case "layer":
				l := &json.Layer{Alias: s.Alias}
				fn, err := b.fileSystem.UnpublishLayer(l)
				if err != nil {
					return xerrors.Errorf("fs.UnpublishLayer(%s) error: %w", s.Id, err)
				}
				*allFiles = append(*allFiles, fn)
			}
		}

		// private=true、publish/republish をゼロ化
		if err := b.db.PrivatizeStructure(s.Id, b.op); err != nil {
			return xerrors.Errorf("db.PrivatizeStructure(%s) error: %w", s.Id, err)
		}

		// ノート・ダイアグラム・アセットは子を持つため再帰（レイヤーはアセットの子）
		if s.Typ == "note" || s.Typ == "diagram" || s.Typ == "asset" {
			if err := b.privatizeDescendants(s.Id, allFiles); err != nil {
				return err
			}
		}
	}
	return nil
}
