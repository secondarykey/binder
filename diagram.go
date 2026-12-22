package binder

import (
	"binder/api/json"
	"binder/db/model"
	"binder/fs"
	"errors"
	"io"

	"golang.org/x/xerrors"
)

// EditDiagram はダイアグラムを作るか更新する（Id が空なら作る）。作ったものは兄弟の先頭に置く。
func (b *Binder) EditDiagram(d *json.Diagram) (*json.Diagram, error) {
	return b.editDiagram(d, false)
}

// EditDiagramLast は EditDiagram と同じだが、作ったものを兄弟の最後に置く（EditNoteLast と同じ理由）。
func (b *Binder) EditDiagramLast(d *json.Diagram) (*json.Diagram, error) {
	return b.editDiagram(d, true)
}

func (b *Binder) editDiagram(d *json.Diagram, last bool) (*json.Diagram, error) {

	if b == nil {
		return nil, EmptyError
	}

	var prefix string
	var files []string

	//新規指定だった場合
	if d.Id == "" {

		d.Id = b.generateId()
		d.Alias = d.Id

		// StyleTemplateが未指定の場合、先頭の図のスタイルテンプレートをデフォルトとして設定する
		// （画面以外の作成元＝MCP などでも、画面から作ったときと同じになるように）
		if d.StyleTemplate == "" {
			st, err := b.db.FindDefaultDiagramTemplate()
			if err != nil {
				return nil, xerrors.Errorf("db.FindDefaultDiagramTemplate() error: %w", err)
			}
			if st != nil {
				d.StyleTemplate = st.Id
			}
		}

		f, err := b.fileSystem.CreateDiagramFile(d)
		if err != nil {
			return nil, xerrors.Errorf("fs.CreateDiagramFile() error: %w", err)
		}
		files = append(files, f)

		m := model.ConvertDiagram(d)
		//DB設定
		err = b.db.InsertDiagram(m, b.op)
		if err != nil {
			b.undoCreate("diagram", d.Id, f)
			return nil, xerrors.Errorf("db.InsertDiagram() error: %w", err)
		}

		// Structure作成
		err = b.createStructureAt(d.Id, d.ParentId, "diagram", d.Name, d.Detail, d.Alias, d.Private, last)
		if err != nil {
			b.undoCreate("diagram", d.Id, f)
			return nil, xerrors.Errorf("createStructure() error: %w", err)
		}

		prefix = "Create Diagram"
	} else {

		_, err := b.db.GetDiagram(d.Id)
		if err != nil {
			return nil, xerrors.Errorf("db.GetDiagram() error: %w", err)
		}

		// alias変更時に公開済みファイルをリネーム
		oldS, err := b.db.GetStructure(d.Id)
		if err != nil {
			return nil, xerrors.Errorf("db.GetStructure() error: %w", err)
		}
		willPrivatize := d.Private && !oldS.Publish.IsZero()
		if willPrivatize {
			// 非公開化: 旧aliasで公開済みファイルを削除（リネームはしない）
			oldDiagram := &json.Diagram{Alias: oldS.Alias}
			fn, err := b.fileSystem.UnpublishDiagram(oldDiagram)
			if err != nil {
				return nil, xerrors.Errorf("fs.UnpublishDiagram() error: %w", err)
			}
			files = append(files, fn)
		} else if oldS.Alias != d.Alias {
			renamedFiles, err := b.fileSystem.RenamePublishedDiagram(oldS.Alias, d.Alias)
			if err != nil {
				return nil, xerrors.Errorf("fs.RenamePublishedDiagram() error: %w", err)
			}
			files = append(files, renamedFiles...)
		}

		m := model.ConvertDiagram(d)
		err = b.db.UpdateDiagram(m, b.op)
		if err != nil {
			return nil, xerrors.Errorf("db.UpdateDiagram() error: %w", err)
		}

		// Structure更新（willPrivatize の場合は publish/republish もゼロにリセット）
		err = b.updateStructure(d.Id, d.ParentId, d.Name, d.Detail, d.Alias, d.Private, d.Publish, d.Republish)
		if err != nil {
			return nil, xerrors.Errorf("updateStructure() error: %w", err)
		}

		prefix = "Edit Diagram"
	}

	files = append(files, fs.DiagramTableFile(), fs.StructureTableFile())
	//コミット
	err := b.fileSystem.Commit(fs.M(prefix, d.Name), files...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return d, nil
}

// GetDiagram は図の情報を、未記録・未公開の状態を付けて返す。
func (b *Binder) GetDiagram(id string) (*json.Diagram, error) {
	m, err := b.GetDiagramForPage(id)
	if err != nil {
		return nil, err
	}
	if err := b.fileSystem.SetDiagramStatus(m); err != nil {
		return nil, xerrors.Errorf("fs.SetDiagramStatus() error: %w", err)
	}
	return m, nil
}

// GetDiagramForPage は GetDiagram と同じ情報を、状態を付けずに返す（GetNoteForPage と同じ理由）。
func (b *Binder) GetDiagramForPage(id string) (*json.Diagram, error) {
	if b == nil {
		return nil, EmptyError
	}
	d, err := b.db.GetDiagram(id)
	if err != nil {
		return nil, xerrors.Errorf("db.GetDiagram() error: %w", err)
	}

	m := d.To()

	s, err := b.db.GetStructure(id)
	if err != nil {
		return nil, xerrors.Errorf("db.GetStructure() error: %w", err)
	}
	m.ApplyStructure(s.To())
	return m, nil
}

func (b *Binder) ReadDiagram(w io.Writer, id string) error {
	if b == nil {
		return EmptyError
	}
	err := b.fileSystem.ReadDiagram(w, id)
	if err != nil {
		return xerrors.Errorf("fs.ReadDiagram() error: %w", err)
	}
	return nil
}

func (b *Binder) SaveDiagram(id string, data []byte) error {

	if b == nil {
		return EmptyError
	}
	err := b.fileSystem.WriteDiagram(id, data)
	if err != nil {
		return xerrors.Errorf("fs.WriteDiagram() error: %w", err)
	}

	return nil
}

func (b *Binder) RemoveDiagram(id string) (*json.Diagram, error) {

	if b == nil {
		return nil, EmptyError
	}

	m, files, err := b.deleteDiagram(id)
	if err != nil {
		return nil, xerrors.Errorf("deleteDiagram() error: %w", err)
	}

	files = append(files, fs.DiagramTableFile(), fs.StructureTableFile())

	//コミット
	err = b.fileSystem.Commit(fs.M("Remove Diagram", m.Name), files...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return m, nil
}

// deleteDiagram はダイアグラムの実体ファイル（公開済みの SVG を含む）とテーブルの行を消す。
// 記録はしない。返すファイルにテーブルのファイルは含まない。
func (b *Binder) deleteDiagram(id string) (*json.Diagram, []string, error) {

	d, err := b.db.GetDiagram(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.GetDiagram() error: %w", err)
	}

	s, err := b.db.GetStructure(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.GetStructure() error: %w", err)
	}

	m := d.To()
	m.ApplyStructure(s.To())

	//ファイルを削除
	files, err := b.fileSystem.DeleteDiagram(m)
	if err != nil {
		return nil, nil, xerrors.Errorf("fs.DeleteDiagram() error: %w", err)
	}

	//DBを削除
	err = b.db.DeleteDiagram(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.DeleteDiagram() error: %w", err)
	}

	err = b.db.DeleteStructure(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.DeleteStructure() error: %w", err)
	}

	return m, files, nil
}

func (b *Binder) GetUnpublishedDiagrams() ([]*json.Diagram, error) {

	all, err := b.db.FindDiagrams()
	if err != nil {
		return nil, xerrors.Errorf("db.FindDiagrams() error: %w", err)
	}

	// Structure情報を取得
	ids := make([]interface{}, len(all))
	for i, d := range all {
		ids[i] = d.Id
	}
	structMap, err := b.getStructureMap(ids...)
	if err != nil {
		return nil, xerrors.Errorf("getStructureMap() error: %w", err)
	}

	pr := make([]*json.Diagram, 0, len(all))

	for _, d := range all {

		m := d.To()
		if s, ok := structMap[d.Id]; ok {
			m.ApplyStructure(s.To())
		}

		err = b.fileSystem.SetDiagramStatus(m)
		if err != nil {
			return nil, xerrors.Errorf("SetDiagramStatus() error: %w", err)
		}

		//非公開または最新の場合はスキップ
		if m.Private || m.PublishStatus == json.LatestStatus {
			continue
		}
		pr = append(pr, m)
	}
	return pr, nil
}

// PublishDiagramStage はダイアグラムを公開ファイルに書き出し、DBを更新するが git コミットは行わない。
// 変更したファイルパス一覧と更新済みの Diagram を返す。
func (b *Binder) PublishDiagramStage(id string, data []byte) ([]string, *json.Diagram, error) {

	var files []string

	d, err := b.db.GetDiagram(id)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.GetDiagram() error: %w", err)
	}

	m := d.To()

	// publish/republish タイムスタンプを設定（updated_date と republish_date を同一時刻にするため PublishStructure を使用）
	s, err := b.db.PublishStructure(id, b.op)
	if err != nil {
		return nil, nil, xerrors.Errorf("db.PublishStructure() error: %w", err)
	}
	m.ApplyStructure(s.To())

	files = append(files, fs.StructureTableFile())

	fn, err := b.fileSystem.PublishDiagram(data, m)
	if err != nil {
		return nil, nil, xerrors.Errorf("fs.PublishDiagram() error: %w", err)
	}

	files = append(files, fn)

	return files, m, nil
}

func (b *Binder) PublishDiagram(id string, data []byte) (*json.Diagram, error) {

	files, m, err := b.PublishDiagramStage(id, data)
	if err != nil {
		return nil, err
	}

	err = b.fileSystem.Commit(fs.M("Publish Diagram", m.Name), files...)
	if err != nil {
		return nil, xerrors.Errorf("Commit() error: %w", err)
	}

	return m, nil
}

func (b *Binder) UnpublishDiagram(id string) error {

	d, err := b.db.GetDiagram(id)
	if err != nil {
		return xerrors.Errorf("db.GetDiagram() error: %w", err)
	}

	s, err := b.db.GetStructure(id)
	if err != nil {
		return xerrors.Errorf("db.GetStructure() error: %w", err)
	}

	m := d.To()
	m.ApplyStructure(s.To())

	// republish_date をリセットして非公開扱いにする
	err = b.db.UnpublishStructure(id, b.op)
	if err != nil {
		return xerrors.Errorf("db.UnpublishStructure() error: %w", err)
	}

	fn, err := b.fileSystem.UnpublishDiagram(m)
	if err != nil {
		return xerrors.Errorf("fs.UnpublishDiagram() error: %w", err)
	}

	err = b.fileSystem.Commit(fs.M("Unpublish Diagram", m.Name), fn, fs.StructureTableFile())
	if err != nil && !errors.Is(err, fs.UpdatedFilesError) {
		return xerrors.Errorf("Commit() error: %w", err)
	}
	return nil
}
