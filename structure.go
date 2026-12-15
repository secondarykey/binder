package binder

import (
	"binder/db"
	"binder/db/model"
	"binder/fs"
	"binder/log"
	"errors"
	"time"

	"golang.org/x/xerrors"
)

// ExistData は、エディタで開く種類（note / diagram / asset / layer / template）の id がまだあるかを返す。
// 開き直したあとに見ていたものへ戻るかの判断に使う（AI アシスタントが消していれば戻らない）。知らない種類は false。
func (b *Binder) ExistData(mode, id string) bool {
	if b == nil || b.db == nil {
		return false
	}
	switch mode {
	case "note":
		return b.db.ExistNote(id)
	case "diagram":
		return b.db.ExistDiagram(id)
	case "asset":
		return b.db.ExistAsset(id)
	case "layer":
		return b.db.ExistLayer(id)
	case "template":
		t, err := b.db.GetTemplate(id)
		return t != nil && err == nil
	}
	return false
}

// GetStructure は指定IDのStructureを返す
func (b *Binder) GetStructure(id string) (*model.Structure, error) {
	return b.db.GetStructure(id)
}

// HasChildren は id の下に何か（ノート・ダイアグラム・アセット・レイヤー）があるかを返す。
func (b *Binder) HasChildren(id string) (bool, error) {
	if b == nil {
		return false, EmptyError
	}
	children, err := b.db.FindStructuresByParent(id)
	if err != nil {
		return false, xerrors.Errorf("db.FindStructuresByParent() error: %w", err)
	}
	return len(children) > 0, nil
}

// ResolveLinkPath は公開URLのパス（/pages/x.html、/images/x.svg 等）から
// 対応するStructureを返す。
// エンティティURLでないパス、または未登録のエイリアスの場合は nil を返す。
// プレビュー内のバインダー内リンクを実体へ解決するために使う。
func (b *Binder) ResolveLinkPath(path string) (*model.Structure, error) {

	// index ノートだけは docs/ 直下に置かれるため、エイリアス表記のURLにならない
	if path == "/" || path == "/index.html" {
		s, err := b.db.GetStructure("index")
		if db.IsNotExist(err) {
			return nil, nil
		}
		return s, err
	}

	info := parseAliasFromPath(path)
	if info == nil {
		return nil, nil
	}
	return b.db.FindStructureByAlias(info.alias, info.typ)
}

// createStructure は新しいエンティティのStructure行を作成する。
// 兄弟の先頭に置く（新しく足したものが一番上に来る）。seq は兄弟の一番小さい値より 1 小さくし、
// ほかの兄弟は書き換えない（振り直すと structures.csv の兄弟の行がすべて変わる）。そのため 0 や負の数にもなる。
// private は Structure にしか持たないので、作る側が渡す（画面は親の非公開を渡して引き継ぐ）
func (b *Binder) createStructure(id, parentId, typ, name, detail, alias string, private bool) error {
	return b.createStructureAt(id, parentId, typ, name, detail, alias, private, false)
}

// createStructureAt は createStructure と同じだが、last なら兄弟の最後に置く（seq は兄弟の一番大きい値より 1 大きい）。
func (b *Binder) createStructureAt(id, parentId, typ, name, detail, alias string, private bool, last bool) error {

	seq, err := b.newSeq(parentId, last)
	if err != nil {
		return err
	}

	var s model.Structure
	s.Id = id
	s.ParentId = parentId
	s.Seq = seq
	s.Typ = typ
	s.Name = name
	s.Detail = detail
	s.Alias = alias
	s.Private = private

	if err := b.checkNewAlias(typ, alias); err != nil {
		return err
	}

	err = b.db.InsertStructure(&s, b.op)
	if err != nil {
		return xerrors.Errorf("db.InsertStructure() error: %w", err)
	}
	return nil
}

// newSeq は parentId の下に新しく作るものの seq を返す。last でなければ先頭、last なら最後。
func (b *Binder) newSeq(parentId string, last bool) (int, error) {
	if last {
		maxSeq, err := b.db.GetMaxSeq(parentId)
		if err != nil {
			return 0, xerrors.Errorf("db.GetMaxSeq() error: %w", err)
		}
		return maxSeq + 1, nil
	}
	minSeq, ok, err := b.db.GetMinSeq(parentId)
	if err != nil {
		return 0, xerrors.Errorf("db.GetMinSeq() error: %w", err)
	}
	if !ok {
		return 1, nil
	}
	return minSeq - 1, nil
}

// checkNewAlias は新しく作るものの alias が、同じ種類のほかのものと重なっていないかを確かめる。
// 重なっていれば db.DuplicateAlias。実体テーブル行やファイルを書く前に呼ぶ
// （createStructure でだけ確かめると、先に書いた行やファイルが残る）。
func (b *Binder) checkNewAlias(typ, alias string) error {
	if alias == "" {
		return nil
	}
	exists, err := b.db.ExistsStructureAlias(alias, typ, "")
	if err != nil {
		return xerrors.Errorf("db.ExistsStructureAlias() error: %w", err)
	}
	if exists {
		return db.DuplicateAlias
	}
	return nil
}

// undoCreate は新しく作る途中で失敗したときに、それまでに書いた structure 行・実体テーブル行・
// 実体ファイル（files）を消す。記録の前に止まったものが、行やファイルだけ残らないようにする
// （残った行は一覧の取り方によっては公開の対象に入り、公開を失敗させる。Doctor の removeStaleEntityRows）。
// 消すのに失敗してもログに残すだけにする（呼ぶ側は元のエラーを返す。残りは次に開いたときに Doctor が直す）。
func (b *Binder) undoCreate(typ, id string, files ...string) {

	if err := b.db.DeleteStructure(id); err != nil && !db.IsNotExist(err) {
		log.Warnf("undoCreate: DeleteStructure(%s) error: %v", id, err)
	}

	var err error
	switch typ {
	case "note":
		err = b.db.DeleteNote(id)
	case "diagram":
		err = b.db.DeleteDiagram(id)
	case "layer":
		err = b.db.DeleteLayer(id)
	case "asset":
		err = b.db.DeleteAsset(id)
	}
	if err != nil && !db.IsNotExist(err) {
		log.Warnf("undoCreate: delete %s row(%s) error: %v", typ, id, err)
	}

	for _, fn := range files {
		if err := b.fileSystem.RemoveFile(fn); err != nil {
			log.Warnf("undoCreate: RemoveFile(%s) error: %v", fn, err)
		}
	}
}

// updateStructure は既存のStructure行を更新する。
// private=true かつ公開済み（publish_date != zero）の場合は
// publish_date/republish_date を両方ゼロにリセットする。
// それ以外の場合は引数の publish/republish をそのまま適用する。
func (b *Binder) updateStructure(id, parentId, name, detail, alias string, private bool, publish, republish time.Time) error {

	s, err := b.db.GetStructure(id)
	if err != nil {
		return xerrors.Errorf("db.GetStructure() error: %w", err)
	}

	s.ParentId = parentId
	s.Name = name
	s.Detail = detail
	s.Alias = alias
	s.Private = private

	if alias != "" {
		exists, err := b.db.ExistsStructureAlias(alias, s.Typ, id)
		if err != nil {
			return xerrors.Errorf("db.ExistsStructureAlias() error: %w", err)
		}
		if exists {
			return db.DuplicateAlias
		}
	}

	if private && !s.Publish.IsZero() {
		s.Publish = time.Time{}
		s.Republish = time.Time{}
	} else {
		s.Publish = publish
		s.Republish = republish
	}

	err = b.db.UpdateStructure(s, b.op)
	if err != nil {
		return xerrors.Errorf("db.UpdateStructure() error: %w", err)
	}
	return nil
}

// MoveNode はノードの親と並び順を更新する。
// parentId が空文字の場合はルート配置。childIds はその親配下の全ノードIDを順序通りに指定する。
// 親も seq も変わらない行は書き換えない（更新日時が変わらず、structures.csv の差分も動かしたものだけになる）。
func (b *Binder) MoveNode(parentId string, childIds []string) error {

	if b == nil {
		return EmptyError
	}

	for i, id := range childIds {
		s, err := b.db.GetStructure(id)
		if err != nil {
			return xerrors.Errorf("db.GetStructure(%s) error: %w", id, err)
		}
		if s.ParentId == parentId && s.Seq == i+1 {
			continue
		}
		s.ParentId = parentId
		s.Seq = i + 1
		err = b.db.UpdateStructure(s, b.op)
		if err != nil {
			return xerrors.Errorf("db.UpdateStructure(%s) error: %w", id, err)
		}
	}

	// csvq の書き込みを git インデックスに反映するため明示的にステージング
	if err := b.fileSystem.AddFile(fs.StructureTableFile()); err != nil {
		return xerrors.Errorf("AddFile() error: %w", err)
	}

	err := b.fileSystem.Commit(fs.M("Move", "node"), fs.StructureTableFile())
	if err != nil {
		if errors.Is(err, fs.UpdatedFilesError) {
			// 変更なし（同一位置へのドロップ等）は正常扱い
			return nil
		}
		return xerrors.Errorf("Commit() error: %w", err)
	}
	return nil
}

// getStructureMap はIDのリストからStructureのマップを返す
func (b *Binder) getStructureMap(ids ...interface{}) (map[string]*model.Structure, error) {
	if len(ids) == 0 {
		return make(map[string]*model.Structure), nil
	}

	structures, err := b.db.FindInStructureId(ids...)
	if err != nil {
		return nil, xerrors.Errorf("db.FindInStructureId() error: %w", err)
	}

	m := make(map[string]*model.Structure, len(structures))
	for _, s := range structures {
		m[s.Id] = s
	}
	return m, nil
}

// PublishBatch はまとめて公開するときに、HTML を作る前に公開済みにしておいたものを管理する。
// 同時に公開するもの同士の参照（childNotes・link・assetsImage 等）を、公開済みとして扱うために使う。
type PublishBatch struct {
	b    *Binder
	orig []*model.Structure
	done map[string]bool
}

// BeginPublish は ids をまとめて公開済みにする。
// 書き出しを終えたものは Done で知らせ、途中で失敗したら Rollback でまだのものを元に戻す。
func (b *Binder) BeginPublish(ids ...string) (*PublishBatch, error) {

	if b == nil {
		return nil, EmptyError
	}

	p := &PublishBatch{b: b, done: make(map[string]bool)}
	for _, id := range ids {
		s, err := b.db.GetStructure(id)
		if err != nil {
			p.Rollback()
			return nil, xerrors.Errorf("db.GetStructure() error: %w", err)
		}
		if _, err := b.db.PublishStructure(id, b.op); err != nil {
			p.Rollback()
			return nil, xerrors.Errorf("db.PublishStructure() error: %w", err)
		}
		p.orig = append(p.orig, s)
	}
	return p, nil
}

// Done は id の書き出しを終えたことを記録する。Rollback で元に戻さなくなる。
func (p *PublishBatch) Done(id string) {
	p.done[id] = true
}

// Rollback はまだ書き出していないものの公開日時を BeginPublish の前に戻す。
func (p *PublishBatch) Rollback() error {
	var errs []error
	for _, s := range p.orig {
		if p.done[s.Id] {
			continue
		}
		if err := p.b.db.RestorePublishStructure(s); err != nil {
			errs = append(errs, xerrors.Errorf("db.RestorePublishStructure(%s) error: %w", s.Id, err))
		}
	}
	return errors.Join(errs...)
}
