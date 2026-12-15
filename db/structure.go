package db

import (
	"fmt"
	"time"

	"binder/db/model"

	"golang.org/x/xerrors"
)

func (inst *Instance) FindStructures() ([]*model.Structure, error) {
	return inst.findStructure("", "parent_id,seq", -1, -1)
}

func (inst *Instance) FindStructuresByParent(parentId string) ([]*model.Structure, error) {
	return inst.findStructure("parent_id = ?", "seq", -1, -1, parentId)
}

func (inst *Instance) FindInStructureId(ids ...interface{}) ([]*model.Structure, error) {
	return inst.findStructure("id in ("+csvQ(ids)+")", "parent_id,seq", -1, -1, ids...)
}

// FindStructureByAlias は alias と type でエントリを検索する。見つからない場合は nil を返す。
func (inst *Instance) FindStructureByAlias(alias, typ string) (*model.Structure, error) {
	structures, err := inst.findStructure("alias = ? AND type = ?", "", 1, 0, alias, typ)
	if err != nil {
		return nil, xerrors.Errorf("findStructure() error: %w", err)
	}
	if len(structures) == 0 {
		return nil, nil
	}
	return structures[0], nil
}

// ExistsStructureAlias は同一 type 内に alias が既に存在するか確認する。
// excludeId が非空の場合はそのIDを除外する（更新時用）。
func (inst *Instance) ExistsStructureAlias(alias, typ, excludeId string) (bool, error) {
	var structures []*model.Structure
	var err error
	if excludeId != "" {
		structures, err = inst.findStructure("alias = ? AND type = ? AND id != ?", "", 1, 0, alias, typ, excludeId)
	} else {
		structures, err = inst.findStructure("alias = ? AND type = ?", "", 1, 0, alias, typ)
	}
	if err != nil {
		return false, xerrors.Errorf("findStructure() error: %w", err)
	}
	return len(structures) > 0, nil
}

// GetMinSeq は parentId の子の一番小さい seq を返す。子が無ければ ok は false。
// 新しく作るものを兄弟の先頭に置くのに使う（ほかの兄弟の seq を振り直さないよう、これより 1 小さい値を付ける）。
func (inst *Instance) GetMinSeq(parentId string) (seq int, ok bool, err error) {
	structures, err := inst.findStructure("parent_id = ?", "seq", 1, 0, parentId)
	if err != nil {
		return 0, false, xerrors.Errorf("findStructure() error: %w", err)
	}
	if len(structures) == 0 {
		return 0, false, nil
	}
	return structures[0].Seq, true, nil
}

func (inst *Instance) GetMaxSeq(parentId string) (int, error) {
	structures, err := inst.findStructure("parent_id = ?", "seq desc", 1, 0, parentId)
	if err != nil {
		return 0, xerrors.Errorf("findStructure() error: %w", err)
	}
	if len(structures) == 0 {
		return 0, nil
	}
	return structures[0].Seq, nil
}

// PublishStructure は republish_date と updated_date を同一タイムスタンプで更新する。
// UpdateStructure() は内部で updated_date を time.Now() で上書きするため、
// republish_date と updated_date がずれる問題を防ぐため直接 updateStructure を呼ぶ。
// 初回公開時は publish_date も同時に設定する。
func (inst *Instance) PublishStructure(id string, op Op) (*model.Structure, error) {
	s, err := inst.GetStructure(id)
	if err != nil {
		return nil, xerrors.Errorf("GetStructure() error: %w", err)
	}
	now := time.Now()
	var num int64
	if s.Publish.IsZero() {
		num, err = inst.updateStructure(
			"publish_date = ?,republish_date = ?,updated_date = ?,updated_user = ?",
			"id = ?", now, now, now, op.GetOperationId(), id)
		s.Publish = now
	} else {
		num, err = inst.updateStructure(
			"republish_date = ?,updated_date = ?,updated_user = ?",
			"id = ?", now, now, op.GetOperationId(), id)
	}
	if err != nil {
		return nil, xerrors.Errorf("updateStructure() error: %w", err)
	}
	if num != 1 {
		return nil, fmt.Errorf("updateStructure() non single error: %v == %d", id, num)
	}
	s.Republish = now
	s.Updated = now
	s.UpdatedUser = op.GetOperationId()
	return s, nil
}

// PrivatizeStructure は private=true に設定し、publish_date/republish_date をゼロにリセットする。
func (inst *Instance) PrivatizeStructure(id string, op Op) error {
	now := time.Now()
	num, err := inst.updateStructure(
		"private = ?,publish_date = ?,republish_date = ?,updated_date = ?,updated_user = ?",
		"id = ?", true, time.Time{}, time.Time{}, now, op.GetOperationId(), id)
	if err != nil {
		return xerrors.Errorf("updateStructure() error: %w", err)
	}
	if num != 1 {
		return fmt.Errorf("updateStructure() non single error: %v == %d", id, num)
	}
	return nil
}

// UnpublishStructure は republish_date をゼロにリセットして非公開扱いにする。
func (inst *Instance) UnpublishStructure(id string, op Op) error {
	now := time.Now()
	num, err := inst.updateStructure(
		"republish_date = ?,updated_date = ?,updated_user = ?",
		"id = ?", time.Time{}, now, op.GetOperationId(), id)
	if err != nil {
		return xerrors.Errorf("updateStructure() error: %w", err)
	}
	if num != 1 {
		return fmt.Errorf("updateStructure() non single error: %v == %d", id, num)
	}
	return nil
}

// RestorePublishStructure は PublishStructure の前に取っておいた s の公開日時と更新日時を書き戻す。
// UpdateStructure は updated_date を現在時刻にするため使わない。
func (inst *Instance) RestorePublishStructure(s *model.Structure) error {
	num, err := inst.updateStructure(
		"publish_date = ?,republish_date = ?,updated_date = ?,updated_user = ?",
		"id = ?", s.Publish, s.Republish, s.Updated, s.UpdatedUser, s.Id)
	if err != nil {
		return xerrors.Errorf("updateStructure() error: %w", err)
	}
	if num != 1 {
		return fmt.Errorf("updateStructure() non single error: %v == %d", s.Id, num)
	}
	return nil
}
