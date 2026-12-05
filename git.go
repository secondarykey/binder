package binder

import (
	"binder/fs"
	"binder/log"

	"fmt"
	"time"

	"github.com/google/uuid"
	"golang.org/x/xerrors"
)

func (b *Binder) ToFile(mode string, id string) string {
	f := ""
	switch mode {
	case "note":
		f = fs.NoteFile(id)
	case "diagram":
		f = fs.DiagramFile(id)
	case "asset", "assets":
		f = b.AssetFile(id)
	case "layer":
		f = fs.LayerFile(id)
	case "template":
		f = fs.TemplateFile(id)
	case "file":
		// ルートファイルは id がファイル名そのもの
		f = id
	default:
		log.Warnf("leaf is template type? %s", mode)
	}
	return f
}

func (b *Binder) CommitFiles(m string, files ...string) error {
	err := b.fileSystem.Commit(m, files...)
	if err != nil {
		return xerrors.Errorf("fs.Commit() error: %w", err)
	}
	return nil
}

type Patch struct {
	Patch      string `json:"patch"`
	Source     string `json:"source"`
	Historical string `json:"historical"`
}

func (b *Binder) getFilename(typ, id string) (string, error) {
	fn := ""
	switch typ {
	case "note":
		fn = fs.NoteFile(id)
	case "diagram":
		fn = fs.DiagramFile(id)
	case "asset":
		a, err := b.db.GetAssetWithParent(id)
		if err != nil {
			return "", xerrors.Errorf("GetAssetWithParent() error: %w", err)
		}
		fn = fs.AssetFile(a)
	case "template":
		fn = fs.TemplateFile(id)
	case "file":
		// ルートファイルは id がファイル名そのもの
		if err := fs.ValidateRootFileName(id); err != nil {
			return "", xerrors.Errorf("ValidateRootFileName() error: %w", err)
		}
		fn = id
	default:
		return "", fmt.Errorf("Not Found Type: %s", typ)
	}

	return fn, nil
}

func (b *Binder) GetModifiedIds() ([]string, error) {
	if b == nil {
		return nil, EmptyError
	}
	files, err := b.fileSystem.Status()
	if err != nil {
		return nil, xerrors.Errorf("fs.Status() error: %w", err)
	}
	ids := make([]string, len(files))
	for i, f := range files {
		ids[i] = f.Id
	}
	return ids, nil
}

func (b *Binder) GetNowPatch(typ string, id string) (*Patch, error) {

	fn, err := b.getFilename(typ, id)
	if err != nil {
		return nil, xerrors.Errorf("getFilename() error: %w", err)
	}

	now, patch, err := b.fileSystem.GetNowPatch(fn)
	if err != nil {
		return nil, xerrors.Errorf("WriteFilePatch() error: %w", err)
	}

	var p Patch
	p.Patch = patch
	p.Source = now

	return &p, nil
}

// RestoreHistory は指定コミット時点のファイル内容で現在のファイルを上書きする。
// コミットは行わない（呼び出し元が任意でコミットする）。
func (b *Binder) RestoreHistory(typ, id, hash string) error {

	fn, err := b.getFilename(typ, id)
	if err != nil {
		return xerrors.Errorf("getFilename() error: %w", err)
	}

	err = b.fileSystem.RestoreFile(fn, hash)
	if err != nil {
		return xerrors.Errorf("RestoreFile() error: %w", err)
	}
	return nil
}

func (b *Binder) GC() *fs.GCResult {
	return b.fileSystem.GC()
}

func (b *Binder) GetCleanupInfo(before time.Time) (*fs.CleanupInfo, error) {
	info, err := b.fileSystem.GetCleanupInfo(before)
	if err != nil {
		return nil, xerrors.Errorf("GetCleanupInfo() error: %w", err)
	}
	return info, nil
}

func (b *Binder) GetOverallHistory(limit, offset int) ([]*fs.CommitInfo, bool, error) {

	result, hasMore, err := b.fileSystem.GetOverallHistory(limit, offset)
	if err != nil {
		return nil, false, xerrors.Errorf("GetOverallHistory() error: %w", err)
	}
	return result, hasMore, nil
}

// GetOverallHistoryRows は全体の履歴を、作業（_docs/ai-editing.md の穴 4）を 1 行にまとめて返す。
func (b *Binder) GetOverallHistoryRows(limit, offset int) ([]*fs.HistoryRow, bool, error) {

	result, hasMore, err := b.fileSystem.GetOverallHistoryRows(limit, offset)
	if err != nil {
		return nil, false, xerrors.Errorf("GetOverallHistoryRows() error: %w", err)
	}
	return result, hasMore, nil
}

// NewWorkID は作業の ID を作る（UUID v7）。
func NewWorkID() string {
	id, err := uuid.NewV7()
	if err != nil {
		log.Errorf("UUID v7 generate error:\n%+v", err)
		return ""
	}
	return id.String()
}

// SetWork は、これからの記録に添える作業の ID を決める（fs.SetWork）。空なら作業の終わり。
// AI アシスタント・binder-mcp が、書けるように開いてから閉じるまでの間に使う（mcptool.Manager）。
func (b *Binder) SetWork(id string) {
	b.fileSystem.SetWork(id)
}

// Work は今の作業の印（作業でなければ ID が空）。
func (b *Binder) Work() fs.WorkMark {
	return b.fileSystem.Work()
}

func (b *Binder) GetCommitFiles(hash string) ([]*fs.CommitFile, error) {

	files, err := b.fileSystem.GetCommitFiles(hash)
	if err != nil {
		return nil, xerrors.Errorf("GetCommitFiles() error: %w", err)
	}
	return files, nil
}

func (b *Binder) GetHistory(typ, id string, limit, offset int) ([]*fs.CommitInfo, bool, error) {

	fn, err := b.getFilename(typ, id)
	if err != nil {
		return nil, false, xerrors.Errorf("getFilename() error: %w", err)
	}

	result, hasMore, err := b.fileSystem.GetFileHistory(fn, limit, offset)
	if err != nil {
		return nil, false, xerrors.Errorf("GetFileHistory() error: %w", err)
	}
	return result, hasMore, nil
}

func (b *Binder) GetHistoryPatch(typ, id, hash string) (*Patch, error) {

	fn, err := b.getFilename(typ, id)
	if err != nil {
		return nil, xerrors.Errorf("getFilename() error: %w", err)
	}

	source, historical, patch, err := b.fileSystem.GetHistoryPatch(fn, hash)
	if err != nil {
		return nil, xerrors.Errorf("GetHistoryPatch() error: %w", err)
	}

	var p Patch
	p.Patch = patch
	p.Source = source
	p.Historical = historical

	return &p, nil
}
