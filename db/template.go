package db

import (
	"binder/db/model"
	"binder/entity"

	"golang.org/x/xerrors"
)

func (inst *Instance) FindLayoutTemplates() ([]*model.Template, error) {
	return inst.findTypeTemplates(entity.LayoutTemplateType)
}

func (inst *Instance) FindContentTemplates() ([]*model.Template, error) {
	return inst.findTypeTemplates(entity.ContentTemplateType)
}

func (inst *Instance) FindDiagramTemplates() ([]*model.Template, error) {
	return inst.findTypeTemplates(entity.DiagramTemplateType)
}

func (inst *Instance) findTypeTemplates(t entity.TemplateType) ([]*model.Template, error) {
	return inst.findTemplate("type = ?", "seq asc, updated_date desc", -1, -1, string(t))
}

// UpdateTemplateSeq は指定IDのテンプレートのseqのみを更新する。
// バッチ順序更新（UpdateTemplateSeqs）から呼ばれる。
func (inst *Instance) UpdateTemplateSeq(id string, seq int) error {
	num, err := inst.updateTemplate("seq = ?", "id = ?", seq, from(id))
	if err != nil {
		return xerrors.Errorf("updateTemplate() error: %w", err)
	}
	if num != 1 {
		return xerrors.Errorf("UpdateTemplateSeq non single error: id=%s", id)
	}
	return nil
}

// FindDefaultContentTemplate はseqが最小のcontentテンプレートを返す。
// ノート新規作成時のデフォルトテンプレート選択に使用する。
func (inst *Instance) FindDefaultContentTemplate() (*model.Template, error) {
	results, err := inst.findTemplate("type = ?", "seq asc", 1, 0, string(entity.ContentTemplateType))
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, nil
	}
	return results[0], nil
}

// FindDefaultLayoutTemplate はseqが最小のlayoutテンプレートを返す。
// ノート新規作成時のデフォルトテンプレート選択に使用する。
func (inst *Instance) FindDefaultLayoutTemplate() (*model.Template, error) {
	results, err := inst.findTemplate("type = ?", "seq asc", 1, 0, string(entity.LayoutTemplateType))
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, nil
	}
	return results[0], nil
}

// FindDefaultDiagramTemplate は図のスタイルテンプレートの先頭（画面の選択肢と同じ並びの 1 件目）を返す。
// ダイアグラム新規作成時のデフォルトテンプレート選択に使用する。無ければ nil。
func (inst *Instance) FindDefaultDiagramTemplate() (*model.Template, error) {
	results, err := inst.findTemplate("type = ?", "seq asc, updated_date desc", 1, 0, string(entity.DiagramTemplateType))
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, nil
	}
	return results[0], nil
}

func (inst *Instance) FindTemplates() ([]*model.Template, error) {
	return inst.findTemplate("", "seq asc, updated_date desc", -1, -1)
}

func (inst *Instance) FindInTemplateId(ids ...interface{}) ([]*model.Template, error) {
	return inst.findTemplate("id in ("+csvQ(ids)+")", "seq asc, updated_date desc", -1, -1, ids...)
}
