package fs

import (
	"binder/entity"
	"binder/log"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"golang.org/x/xerrors"
)

// 現行のBinderと同じ
// Binderはルートに移行しておく
type FileSystem struct {
	fs   billy.Filesystem
	repo *git.Repository

	branch  string
	remote  string
	base    string
	userSig *UserInfo // バインダーごとのユーザ署名（nil の場合はアプリ設定を使用）

	// readOnly は LoadReadOnly で開いたとき true（readonly.go）。fs は書き込みを断る readOnlyFS になっている
	readOnly bool

	// Status() の短TTLキャッシュ。ツリー再読込やコミット直後は複数箇所から
	// 連続で Status() が呼ばれるため、フル git status + blob ハッシュ比較の
	// 重複実行を防ぐ。アプリ内の変更操作は invalidateStatus() で即時無効化し、
	// アプリ外での git 操作との不整合は TTL 経過で自然解消する
	statusMu    sync.Mutex
	statusCache ModifiedFiles
	statusAt    time.Time

	// 素の git status（worktree.Status()）の短TTLキャッシュ。1 件ずつの状態確認
	// （getStatus → modified）が毎回ワークツリー全体を調べ直すのを防ぐ。
	// 未公開一覧のように全件を順に確かめる処理では、件数 × 全体の走査になるため。
	// 無効化と TTL は statusCache と同じ（invalidateStatus）。Status() もこれを通す
	rawStatus   git.Status
	rawStatusAt time.Time
	statusGen   uint64 // invalidateStatus のたびに進める
	// rawCall は走査中の worktree.Status()。開いた直後のツリーとエディタのように、
	// キャッシュが埋まる前に重なった呼び出しは、これの結果を待って同じ走査を使う
	rawCall *statusCall

	// ワークツリー・インデックスを変更する操作（create/add/remove/commit）の
	// 直列化。Wails のバインディング呼び出しは並行実行されるため、同時に
	// 走った変更操作同士でステージ内容や HEAD 更新が競合するのを防ぐ
	// （ファイルレベルの排他は lockedStorage が担う。storage.go 参照）
	gitMu sync.Mutex

	// work は記録に添える作業の印（work.go の SetWorkMark）。gitMu で守る
	work WorkMark
}

// TODO 早めに設定しておく必要あり
func (f *FileSystem) GetPublic() string {
	return publishDir
}

func New(dir string) (*FileSystem, error) {
	return NewWithBranch(dir, "")
}

func NewWithBranch(dir string, defaultBranch string) (*FileSystem, error) {
	fs := osfs.New(dir)
	rtn, err := newFileSystem(fs, defaultBranch)
	if err != nil {
		return nil, xerrors.Errorf("newFileSystem() error: %w", err)
	}
	rtn.base = dir
	return rtn, nil
}

// メモリ上で扱う方法
// https://gist.github.com/rogerwelin/7b1d2718bfbd94ecdfef0b9854fff99d
func NewMemory() (*FileSystem, error) {
	fs := memfs.New()
	return newFileSystem(fs, "")
}

func Load(dir string) (*FileSystem, error) {

	fs := osfs.New(dir)
	dot, err := fs.Chroot(git.GitDirName)
	if err != nil {
		return nil, xerrors.Errorf("Chroot() error: %w", err)
	}

	// git.PlainOpen 相当だが、インデックス書き込みを直列化したストレージを使う
	r, err := git.Open(newStorage(dot), fs)
	if err != nil {
		return nil, xerrors.Errorf("error: %w", err)
	}

	var b FileSystem
	b.repo = r
	b.fs = fs
	b.base = dir

	// gitインデックス破損（電源断・強制終了・外部ツール干渉等）を検出した場合のみ
	// 自動復旧する。Load() 時の一回限りのチェックに限定する（詳細は index_recovery.go）。
	//
	// 復旧はこのプロセスが「開いている」印（openmark.go）を持っているときだけ行う。
	// 持たずに読むだけの呼び出し（バインダーを開かずに履歴を見る *ByPath）では、
	// 別の Binder がインデックスを書き直している最中のファイルを読み、
	// 古い前半と新しい後半が混ざってチェックサムが合わないことがある。
	// それを破損と見て書き直すと、相手が使っているインデックスを本当に壊してしまう
	if holdsOpen(dir) {
		b.repairIndexIfCorrupt()
	}

	return &b, nil
}

func Clone(dir string, url string, branch string, info *UserInfo) (*FileSystem, error) {

	opts := &git.CloneOptions{
		URL:      url,
		Progress: os.Stdout,
	}
	if branch != "" {
		opts.ReferenceName = plumbing.ReferenceName(fmt.Sprintf("refs/heads/%s", branch))
		opts.SingleBranch = true
	}
	if info != nil && info.AuthType != AuthNone {
		auth, err := authMethod(info)
		if err != nil {
			return nil, xerrors.Errorf("authMethod() error: %w", err)
		}
		opts.Auth = auth
	}

	// git.PlainClone 相当だが、インデックス書き込みを直列化したストレージを使う。
	// PlainClone と同様、このクローンでディレクトリを作った場合は失敗時に削除する
	created := false
	if _, serr := os.Stat(dir); os.IsNotExist(serr) {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, xerrors.Errorf("MkdirAll() error: %w", err)
		}
		created = true
	}

	fs := osfs.New(dir)
	dot, err := fs.Chroot(git.GitDirName)
	if err != nil {
		return nil, xerrors.Errorf("Chroot() error: %w", err)
	}

	r, err := git.Clone(newStorage(dot), fs, opts)
	if err != nil {
		if created {
			os.RemoveAll(dir) //nolint: errcheck
		}
		return nil, xerrors.Errorf("error: %w", err)
	}

	// SingleBranch=true でクローンすると fetch refspec が単一ブランチ固定になるため、
	// ワイルドカードに更新する
	cfg, err := r.Config()
	if err != nil {
		return nil, xerrors.Errorf("Config() error: %w", err)
	}
	const remoteName = "origin"
	if rc, ok := cfg.Remotes[remoteName]; ok {
		rc.Fetch = []config.RefSpec{
			config.RefSpec(fmt.Sprintf("+refs/heads/*:refs/remotes/%s/*", remoteName)),
		}
		if err := r.SetConfig(cfg); err != nil {
			return nil, xerrors.Errorf("SetConfig() error: %w", err)
		}
	}

	var b FileSystem
	b.repo = r
	b.remote = url
	b.fs = fs
	b.base = dir
	return &b, nil
}

func newFileSystem(fs billy.Filesystem, defaultBranch string) (*FileSystem, error) {

	dot, err := fs.Chroot(git.GitDirName)
	if err != nil {
		return nil, xerrors.Errorf("error: %w", err)
	}
	s := newStorage(dot)

	opts := git.InitOptions{}
	if defaultBranch != "" {
		opts.DefaultBranch = plumbing.ReferenceName(fmt.Sprintf("refs/heads/%s", defaultBranch))
	}

	rep, err := git.InitWithOptions(s, fs, opts)
	if err != nil {
		return nil, xerrors.Errorf("error: %w", err)
	}

	var b FileSystem
	b.fs = fs
	b.repo = rep

	return &b, nil
}

func (f *FileSystem) Close() error {
	return nil
}

// ディレクトリを親ごと作成
func (f *FileSystem) mkdir(n string) error {
	err := f.fs.MkdirAll(n, 0755)
	if err != nil {
		return xerrors.Errorf("MkdirAll() error: %w", err)
	}
	return nil
}

func (f *FileSystem) isExist(n string) bool {
	_, err := f.fs.Stat(n)
	if err != nil {
		return false
	}
	return true
}

func (f *FileSystem) Create(n string) (*File, error) {
	fp, _, err := f.create(n)
	return fp, err
}

// ファイルを作成し、Addする
func (f *FileSystem) create(n string) (*File, bool, error) {

	f.invalidateStatus()

	f.gitMu.Lock()
	defer f.gitMu.Unlock()

	index := true
	if f.isExist(n) {
		index = false
	}

	fp, err := f.fs.Create(n)
	if err != nil {
		return nil, index, xerrors.Errorf("Create() error: %w", err)
	}

	if index {
		err = f.addLocked(n)
		if err != nil {
			return nil, index, xerrors.Errorf("Add() error: %w", err)
		}
	}

	var file File
	file.name = n
	file.root = f.fs
	file.File = fp

	return &file, index, nil
}

func (f *FileSystem) DeprecatedRemove(n string) error {

	if !f.isExist(n) {
		return fmt.Errorf("%s not exist", n)
	}

	err := f.fs.Remove(n)
	if err != nil {
		return xerrors.Errorf("Remove() error: %w", err)
	}
	f.invalidateStatus()

	//TODO インデックスを削除

	return nil
}

func (f *FileSystem) readFile(w io.Writer, n string) error {

	fp, err := f.Open(n)
	if err != nil {
		return xerrors.Errorf("Open() error: %w", err)
	}
	defer fp.Close()

	_, err = io.Copy(w, fp)
	if err != nil {
		return xerrors.Errorf("io.Copy() error: %w", err)
	}

	return nil
}

func (f *FileSystem) writeFile(n string, r io.Reader) error {
	fp, err := f.Create(n)
	if err != nil {
		return xerrors.Errorf("Create() error: %w", err)
	}
	defer fp.Close()

	_, err = io.Copy(fp, r)
	if err != nil {
		return xerrors.Errorf("io.Copy() error: %w", err)
	}
	// 内容の書き込み完了後にも無効化する（create 時点のキャッシュ再生成で
	// 書き込み途中の状態が保持されるのを防ぐ）
	f.invalidateStatus()
	return nil
}

func (f *FileSystem) copyFile(out string, in string) error {

	fp, err := f.Open(in)
	if err != nil {
		return xerrors.Errorf("Open() error: %w", err)
	}
	defer fp.Close()

	err = f.copyReader(out, fp)
	if err != nil {
		return xerrors.Errorf("copyReader() error: %w", err)
	}

	return nil
}

func (f *FileSystem) copyReader(out string, r io.Reader) error {

	p := filepath.Dir(out)
	f.mkdir(p)

	err := f.writeFile(out, r)
	if err != nil {
		return xerrors.Errorf("writeFile() error: %w", err)
	}

	return nil
}

func (f *FileSystem) getStatus(source string, republish, structureUpdated time.Time) (entity.Status, entity.Status, error) {

	us := entity.ErrorStatus
	ps := entity.ErrorStatus

	p := ConvertPaths(source)
	sfn := p[0]

	m, err := f.modified(sfn)
	if err == nil {
		if len(m) > 0 {
			us = entity.UpdatedStatus
		} else {
			us = entity.NothingStatus
		}
	} else {
		log.Warnf("modified error %s:\n%+v", sfn, err)
	}

	// DB の republish_date でまず非公開判定
	if republish.IsZero() {
		ps = entity.PrivateStatus
		return us, ps, nil
	}

	// ソースファイルの ModTime と republish_date を比較
	bi, err := f.Stat(sfn)
	if err != nil {
		return us, ps, fmt.Errorf("source file Nothing[%s]", sfn)
	}

	if bi.ModTime().After(republish) || structureUpdated.After(republish) {
		ps = entity.UpdatedStatus
	} else {
		ps = entity.LatestStatus
	}

	return us, ps, nil
}
