package fs

import (
	"binder/log"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/diff"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"github.com/go-git/go-git/v5/storage/memory"
	"golang.org/x/xerrors"
)

const (
	GitIgnoreFile = ".gitignore"
	IgnoreFiles   = UserFileName + `
.DS_Store
.worktree
`
)

var NoUpdated = fmt.Errorf("updates to the file")
var UpdatedFilesError = fmt.Errorf("No updated files")

func M(header string, name string) string {
	return fmt.Sprintf("DB %s : %s", header, name)
}

type ModifiedFiles []*Modified

func (data ModifiedFiles) Ids() []interface{} {
	ids := make([]interface{}, len(data))
	for idx, m := range data {
		ids[idx] = m.Id
	}
	return ids
}

func (data ModifiedFiles) Exists() bool {
	return len(data) > 0
}

func (data ModifiedFiles) Notes() ModifiedFiles {
	return data.filter("note")
}

func (data ModifiedFiles) Diagrams() ModifiedFiles {
	return data.filter("diagram")
}

func (data ModifiedFiles) Assets() ModifiedFiles {
	return data.filter("asset")
}

func (data ModifiedFiles) Layers() ModifiedFiles {
	return data.filter("layer")
}

func (data ModifiedFiles) Templates() ModifiedFiles {
	return data.filter("template")
}

func (data ModifiedFiles) Files() ModifiedFiles {
	return data.filter("file")
}

func (data ModifiedFiles) filter(t string) ModifiedFiles {
	var files []*Modified
	for _, f := range data {
		if t == f.Typ {
			files = append(files, f)
		}
	}
	return files
}

type Modified struct {
	Id     string
	Typ    string
	Status *git.FileStatus
}

// ListRemoteBranches はリモートURLに接続し、ブランチ一覧を返す。
// Binderが存在しない状態でも使用可能。
func ListRemoteBranches(url string, info *UserInfo) ([]string, error) {
	rem := git.NewRemote(memory.NewStorage(), &config.RemoteConfig{
		Name: "origin",
		URLs: []string{url},
	})

	var auth transport.AuthMethod
	if info != nil && info.AuthType != AuthNone {
		var err error
		auth, err = authMethod(info)
		if err != nil {
			return nil, xerrors.Errorf("authMethod() error: %w", err)
		}
	}

	refs, err := rem.List(&git.ListOptions{Auth: auth})
	if err != nil {
		return nil, xerrors.Errorf("remote.List() error: %w", err)
	}

	var branches []string
	for _, ref := range refs {
		if ref.Name().IsBranch() {
			branches = append(branches, ref.Name().Short())
		}
	}
	sort.Strings(branches)
	return branches, nil
}

func (f *FileSystem) CreateRemote(name, url string) error {

	_, err := f.repo.CreateRemote(&config.RemoteConfig{
		Name: name,
		URLs: []string{url},
	})

	if err != nil {
		return xerrors.Errorf("CreateRemote() error: %w", err)
	}

	return nil
}

func (f *FileSystem) EditRemote(name, url string) error {
	err := f.repo.DeleteRemote(name)
	if err != nil {
		return xerrors.Errorf("DeleteRemote(%s) error: %w", name, err)
	}
	_, err = f.repo.CreateRemote(&config.RemoteConfig{
		Name: name,
		URLs: []string{url},
	})
	if err != nil {
		return xerrors.Errorf("CreateRemote(%s) error: %w", name, err)
	}
	return nil
}

func (f *FileSystem) DeleteRemote(name string) error {
	err := f.repo.DeleteRemote(name)
	if err != nil {
		return xerrors.Errorf("DeleteRemote(%s) error: %w", name, err)
	}
	return nil
}

func (f *FileSystem) GetRemotes() ([]*config.RemoteConfig, error) {
	r, err := f.repo.Remotes()
	if err != nil {
		return nil, xerrors.Errorf("repository.Remotes() error: %w", err)
	}

	rtn := make([]*config.RemoteConfig, len(r))
	for idx, remote := range r {
		rtn[idx] = remote.Config()
	}
	return rtn, nil
}

// Fetch はリモートブランチをフェッチする。
func (f *FileSystem) Fetch(remoteName, branchName string, info *UserInfo) error {

	auth, err := authMethod(info)
	if err != nil {
		return xerrors.Errorf("authMethod() error: %w", err)
	}

	remote, err := f.repo.Remote(remoteName)
	if err != nil {
		return xerrors.Errorf("Remote() error: %w", err)
	}

	refSpec := config.RefSpec(
		fmt.Sprintf("+refs/heads/%s:refs/remotes/%s/%s", branchName, remoteName, branchName))
	err = remote.Fetch(&git.FetchOptions{
		Progress: os.Stdout,
		RefSpecs: []config.RefSpec{refSpec},
		Auth:     auth,
	})

	if err != nil && err != git.NoErrAlreadyUpToDate {
		return xerrors.Errorf("remote Fetch() error: %w", err)
	}

	return nil
}

// MergeFFOnly はフェッチ済みリモートブランチに対してfast-forwardマージを試みる。
// 戻り値: status = "success", "uptodate", "diverged"
func (f *FileSystem) MergeFFOnly(remoteName, branchName string) (string, error) {

	// HEAD のコミットハッシュを取得
	head, err := f.repo.Head()
	if err != nil {
		return "", xerrors.Errorf("repository Head() error: %w", err)
	}
	headHash := head.Hash()

	// リモートブランチの ref を取得
	remoteRef, err := f.repo.Reference(
		plumbing.ReferenceName(fmt.Sprintf("refs/remotes/%s/%s", remoteName, branchName)), true)
	if err != nil {
		return "", xerrors.Errorf("Reference() error: %w", err)
	}
	remoteHash := remoteRef.Hash()

	// 同一ハッシュなら更新不要
	if headHash == remoteHash {
		return "uptodate", nil
	}

	// HEAD がリモートの祖先かチェック（fast-forward 可能か）
	headCommit, err := f.repo.CommitObject(headHash)
	if err != nil {
		return "", xerrors.Errorf("CommitObject(HEAD) error: %w", err)
	}
	remoteCommit, err := f.repo.CommitObject(remoteHash)
	if err != nil {
		return "", xerrors.Errorf("CommitObject(remote) error: %w", err)
	}

	isAncestor, err := headCommit.IsAncestor(remoteCommit)
	if err != nil {
		return "", xerrors.Errorf("IsAncestor() error: %w", err)
	}
	if !isAncestor {
		return "diverged", nil
	}

	// fast-forward: HEAD をリモートのコミットに進める
	wt, err := f.repo.Worktree()
	if err != nil {
		return "", xerrors.Errorf("Worktree() error: %w", err)
	}

	err = wt.Checkout(&git.CheckoutOptions{
		Hash: remoteHash,
	})
	if err != nil {
		return "", xerrors.Errorf("Checkout() error: %w", err)
	}

	// ブランチ参照を更新
	branchRef := plumbing.NewHashReference(head.Name(), remoteHash)
	err = f.repo.Storer.SetReference(branchRef)
	if err != nil {
		return "", xerrors.Errorf("SetReference() error: %w", err)
	}

	f.invalidateStatus()
	return "success", nil
}

// MergeFFOnlyLocal はローカルブランチを fast-forward マージする。
// "success" / "uptodate" / "diverged" のいずれかを返す。
func (f *FileSystem) MergeFFOnlyLocal(branchName string) (string, error) {

	// HEAD のコミットハッシュを取得
	head, err := f.repo.Head()
	if err != nil {
		return "", xerrors.Errorf("repository Head() error: %w", err)
	}
	headHash := head.Hash()

	// ローカルブランチの ref を取得
	branchRef, err := f.repo.Reference(
		plumbing.NewBranchReferenceName(branchName), true)
	if err != nil {
		return "", xerrors.Errorf("Reference(%s) error: %w", branchName, err)
	}
	sourceHash := branchRef.Hash()

	// 同一ハッシュなら更新不要
	if headHash == sourceHash {
		return "uptodate", nil
	}

	// HEAD がソースの祖先かチェック（fast-forward 可能か）
	headCommit, err := f.repo.CommitObject(headHash)
	if err != nil {
		return "", xerrors.Errorf("CommitObject(HEAD) error: %w", err)
	}
	sourceCommit, err := f.repo.CommitObject(sourceHash)
	if err != nil {
		return "", xerrors.Errorf("CommitObject(source) error: %w", err)
	}

	isAncestor, err := headCommit.IsAncestor(sourceCommit)
	if err != nil {
		return "", xerrors.Errorf("IsAncestor() error: %w", err)
	}
	if !isAncestor {
		return "diverged", nil
	}

	// fast-forward: HEAD をソースブランチのコミットに進める
	wt, err := f.repo.Worktree()
	if err != nil {
		return "", xerrors.Errorf("Worktree() error: %w", err)
	}

	err = wt.Checkout(&git.CheckoutOptions{
		Hash: sourceHash,
	})
	if err != nil {
		return "", xerrors.Errorf("Checkout() error: %w", err)
	}

	// ブランチ参照を更新
	branchHeadRef := plumbing.NewHashReference(head.Name(), sourceHash)
	err = f.repo.Storer.SetReference(branchHeadRef)
	if err != nil {
		return "", xerrors.Errorf("SetReference() error: %w", err)
	}

	f.invalidateStatus()
	return "success", nil
}

// Repo はリポジトリを返す（低レベル操作用）。
func (f *FileSystem) Repo() *git.Repository {
	return f.repo
}

// ReadMetaFromHash はコミットハッシュのツリーから binder.json を読む。
// binder.json が存在しない場合は Version="0.0.0" のメタを返す（古いバインダー）。
func (f *FileSystem) ReadMetaFromHash(hash plumbing.Hash) (*BinderMeta, error) {
	commit, err := f.repo.CommitObject(hash)
	if err != nil {
		return nil, xerrors.Errorf("CommitObject() error: %w", err)
	}
	tree, err := commit.Tree()
	if err != nil {
		return nil, xerrors.Errorf("commit.Tree() error: %w", err)
	}
	file, err := tree.File(BinderMetaFile)
	if err != nil {
		// binder.json が存在しない = 旧バインダー（v0.0.0 として扱う）
		return &BinderMeta{Version: "0.0.0"}, nil
	}
	content, err := file.Contents()
	if err != nil {
		return nil, xerrors.Errorf("file.Contents() error: %w", err)
	}
	var meta BinderMeta
	if err = json.Unmarshal([]byte(content), &meta); err != nil {
		return nil, xerrors.Errorf("json.Unmarshal() error: %w", err)
	}
	if meta.Version == "" {
		meta.Version = "0.0.0"
	}
	return &meta, nil
}

// LocalBranchHash はローカルブランチの HEAD ハッシュを返す。
func (f *FileSystem) LocalBranchHash(branchName string) (plumbing.Hash, error) {
	ref, err := f.repo.Reference(plumbing.NewBranchReferenceName(branchName), true)
	if err != nil {
		return plumbing.ZeroHash, xerrors.Errorf("Reference(%s) error: %w", branchName, err)
	}
	return ref.Hash(), nil
}

// RemoteBranchHash はリモートブランチ参照のハッシュを返す。
func (f *FileSystem) RemoteBranchHash(remoteName, branchName string) (plumbing.Hash, error) {
	refName := plumbing.ReferenceName(fmt.Sprintf("refs/remotes/%s/%s", remoteName, branchName))
	ref, err := f.repo.Reference(refName, true)
	if err != nil {
		return plumbing.ZeroHash, xerrors.Errorf("Reference(%s/%s) error: %w", remoteName, branchName, err)
	}
	return ref.Hash(), nil
}

// CheckoutDetached は指定ハッシュでデタッチドHEADにチェックアウトする。
func (f *FileSystem) CheckoutDetached(hash plumbing.Hash) error {
	wt, err := f.repo.Worktree()
	if err != nil {
		return xerrors.Errorf("Worktree() error: %w", err)
	}
	if err = wt.Checkout(&git.CheckoutOptions{Hash: hash, Force: true}); err != nil {
		return xerrors.Errorf("Checkout(detached) error: %w", err)
	}
	f.invalidateStatus()
	return nil
}

// HeadHash は現在の HEAD コミットハッシュを返す。
func (f *FileSystem) HeadHash() (plumbing.Hash, error) {
	head, err := f.repo.Head()
	if err != nil {
		return plumbing.ZeroHash, xerrors.Errorf("Head() error: %w", err)
	}
	return head.Hash(), nil
}

func (f *FileSystem) Push(r, name string, info *UserInfo) error {

	auth, err := authMethod(info)
	if err != nil {
		return xerrors.Errorf("authMethod() error: %w", err)
	}

	remote, err := f.repo.Remote(r)
	if err != nil {
		return xerrors.Errorf("Remote() error: %w", err)
	}

	refSpec := config.RefSpec(
		fmt.Sprintf("+refs/heads/%s:refs/heads/%s", name, name))
	err = remote.Push(&git.PushOptions{
		Progress: os.Stdout,
		RefSpecs: []config.RefSpec{refSpec},
		Auth:     auth,
	})

	if err != nil {
		return xerrors.Errorf("remote Push() error: %w", err)
	}

	return nil
}

// PushDocs は docs/ ディレクトリのみを指定ブランチに force push する。
// in-memory リポジトリで orphan commit を生成し、リモートの指定ブランチへ強制 push する。
func (f *FileSystem) PushDocs(r, branch, subDir string, info *UserInfo) error {
	auth, err := authMethod(info)
	if err != nil {
		return xerrors.Errorf("authMethod() error: %w", err)
	}

	// リモートURL を取得
	remote, err := f.repo.Remote(r)
	if err != nil {
		return xerrors.Errorf("Remote(%s) error: %w", r, err)
	}
	remoteURL := remote.Config().URLs[0]

	// in-memory ストレージ + memfs で一時リポジトリ作成
	store := memory.NewStorage()
	mfs := memfs.New()
	tmpRepo, err := git.Init(store, mfs)
	if err != nil {
		return xerrors.Errorf("git.Init() error: %w", err)
	}

	wt, err := tmpRepo.Worktree()
	if err != nil {
		return xerrors.Errorf("Worktree() error: %w", err)
	}

	tmpRemote, err := tmpRepo.CreateRemote(&config.RemoteConfig{
		Name: "origin",
		URLs: []string{remoteURL},
	})
	if err != nil {
		return xerrors.Errorf("CreateRemote() error: %w", err)
	}

	// subDir 指定がある場合のみ、既存の公開ブランチを fetch して既存コンテンツを保持する。
	// ルート（subDir 空）の場合は従来どおり全置換する。
	useExisting := subDir != ""
	if useExisting {
		fetchErr := tmpRemote.Fetch(&git.FetchOptions{
			RefSpecs: []config.RefSpec{config.RefSpec(fmt.Sprintf("refs/heads/%s:refs/heads/%s", branch, branch))},
			Auth:     auth,
			Force:    true,
		})
		if fetchErr == nil {
			branchRef := plumbing.NewBranchReferenceName(branch)
			if err = wt.Checkout(&git.CheckoutOptions{Branch: branchRef}); err != nil {
				return xerrors.Errorf("Checkout(%s) error: %w", branch, err)
			}
		}
		removeAllFromMemFS(mfs, subDir)
		if err = mfs.MkdirAll(subDir, 0755); err != nil {
			return xerrors.Errorf("MkdirAll(%s) error: %w", subDir, err)
		}
	}

	destDir := subDir

	// docs/ 以下のファイルを memfs にコピー
	var files []string
	if err = f.copyDocsToMemFS(publishDir, destDir, mfs, &files); err != nil {
		return xerrors.Errorf("copyDocsToMemFS() error: %w", err)
	}
	if len(files) == 0 {
		return fmt.Errorf("no published files found in %s directory", publishDir)
	}

	// コピーした全ファイルをインデックスに追加
	// Add に Status を取らせない（wt.Add は 1 ファイルごとに全体の Status を取るので、件数 × 全体になる）
	for _, file := range files {
		if err = wt.AddWithOptions(&git.AddOptions{Path: file, SkipStatus: true}); err != nil {
			return xerrors.Errorf("Add(%s) error: %w", file, err)
		}
	}

	sig := f.userSigOrDefault()
	commitMsg := "publish docs"
	if subDir != "" {
		commitMsg = fmt.Sprintf("publish docs (%s)", subDir)
	}
	if _, err = wt.Commit(commitMsg, &git.CommitOptions{
		Author: sig,
	}); err != nil {
		return xerrors.Errorf("Commit() error: %w", err)
	}

	head, err := tmpRepo.Head()
	if err != nil {
		return xerrors.Errorf("Head() error: %w", err)
	}

	refSpec := config.RefSpec(fmt.Sprintf("+%s:refs/heads/%s", head.Name(), branch))
	if err = tmpRemote.Push(&git.PushOptions{
		Progress: os.Stdout,
		RefSpecs: []config.RefSpec{refSpec},
		Auth:     auth,
		Force:    true,
	}); err != nil {
		return xerrors.Errorf("remote Push() error: %w", err)
	}

	return nil
}

// removeAllFromMemFS は memfs 上の指定ディレクトリを再帰的に削除する。
func removeAllFromMemFS(mfs billy.Filesystem, dir string) {
	infos, err := mfs.ReadDir(dir)
	if err != nil {
		return
	}
	for _, info := range infos {
		path := dir + "/" + info.Name()
		if info.IsDir() {
			removeAllFromMemFS(mfs, path)
		} else {
			mfs.Remove(path)
		}
	}
	mfs.Remove(dir)
}

// copyDocsToMemFS は srcDir 以下のファイルを再帰的に memfs にコピーする。
// relPath は memfs 内の相対ディレクトリ（ルートは ""）。
// files にはコピーしたファイルのパス（memfs 内、/ 区切り）を追記する。
func (f *FileSystem) copyDocsToMemFS(srcDir, relPath string, mfs billy.Filesystem, files *[]string) error {
	infos, err := f.fs.ReadDir(srcDir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s directory not found", srcDir)
		}
		return xerrors.Errorf("ReadDir(%s) error: %w", srcDir, err)
	}

	for _, info := range infos {
		name := info.Name()
		// go-git は / 区切りを期待するため strings.Join で構築する
		var dstPath string
		if relPath == "" {
			dstPath = name
		} else {
			dstPath = relPath + "/" + name
		}
		srcPath := srcDir + "/" + name

		if info.IsDir() {
			if err = mfs.MkdirAll(dstPath, 0755); err != nil {
				return xerrors.Errorf("MkdirAll(%s) error: %w", dstPath, err)
			}
			if err = f.copyDocsToMemFS(srcPath, dstPath, mfs, files); err != nil {
				return err
			}
		} else {
			src, err := f.fs.Open(srcPath)
			if err != nil {
				return xerrors.Errorf("Open(%s) error: %w", srcPath, err)
			}
			data, readErr := io.ReadAll(src)
			src.Close()
			if readErr != nil {
				return xerrors.Errorf("ReadAll(%s) error: %w", srcPath, readErr)
			}

			dst, err := mfs.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
			if err != nil {
				return xerrors.Errorf("OpenFile(%s) error: %w", dstPath, err)
			}
			_, writeErr := dst.Write(data)
			dst.Close()
			if writeErr != nil {
				return xerrors.Errorf("Write(%s) error: %w", dstPath, writeErr)
			}

			*files = append(*files, dstPath)
		}
	}
	return nil
}

// tokenAuthUsername はトークン認証で Basic 認証のユーザ名に入れる値。
const tokenAuthUsername = "x-access-token"

// authMethod はUserInfoの認証種別に応じたtransport.AuthMethodを返す。
func authMethod(info *UserInfo) (transport.AuthMethod, error) {
	switch info.AuthType {
	case AuthBasic:
		return &http.BasicAuth{
			Username: info.Username,
			Password: info.Password,
		}, nil
	case AuthToken:
		// GitHub・GitLab などは Bearer（http.TokenAuth）を受け付けず、
		// Basic 認証のパスワードにトークンを入れる形を求める。ユーザ名は空でなければよい
		return &http.BasicAuth{
			Username: tokenAuthUsername,
			Password: info.Token,
		}, nil
	case AuthSSHKey, AuthSSHFile, AuthSSHBytes:
		key, err := ssh.NewPublicKeys("git", info.Bytes, info.Passphrase)
		if err != nil {
			return nil, xerrors.Errorf("ssh.NewPublicKeys() error: %w", err)
		}
		return key, nil
	case AuthSSHAgent:
		key, err := ssh.NewSSHAgentAuth("git")
		if err != nil {
			return nil, xerrors.Errorf("ssh.NewSSHAgentAuth() error: %w", err)
		}
		return key, nil
	default:
		return nil, fmt.Errorf("unknown AuthType: %s", info.AuthType)
	}
}

// CurrentBranch は現在のブランチ名を返す。
func (f *FileSystem) CurrentBranch() (string, error) {
	head, err := f.repo.Head()
	if err != nil {
		return "", xerrors.Errorf("repository Head() error: %w", err)
	}
	return head.Name().Short(), nil
}

func (f *FileSystem) Branch(name string) error {

	head, err := f.repo.Head()
	if err != nil {
		return xerrors.Errorf("repository Head() error: %w", err)
	}

	branch := plumbing.ReferenceName(fmt.Sprintf("refs/heads/%s", name))
	refName := head.Name()
	if string(branch) == string(refName) {
		return nil
	}

	// 同名ブランチが既に存在する場合はエラー
	_, err = f.repo.Reference(branch, true)
	if err == nil {
		return fmt.Errorf("branch '%s' already exists", name)
	}

	ref := plumbing.NewHashReference(branch, head.Hash())
	err = f.repo.Storer.SetReference(ref)
	if err != nil {
		return xerrors.Errorf("repository SetReference() error: %w", err)
	}

	w, err := f.repo.Worktree()
	if err != nil {
		return xerrors.Errorf("Worktree() error: %w", err)
	}

	err = w.Checkout(&git.CheckoutOptions{Branch: branch})
	if err != nil {
		return xerrors.Errorf("Checkout() error: %w", err)
	}
	f.invalidateStatus()
	return nil
}

// ListBranches はローカルブランチ一覧をソート済みで返す。
func (f *FileSystem) ListBranches() ([]string, error) {
	iter, err := f.repo.Branches()
	if err != nil {
		return nil, xerrors.Errorf("Branches() error: %w", err)
	}
	var branches []string
	err = iter.ForEach(func(ref *plumbing.Reference) error {
		branches = append(branches, ref.Name().Short())
		return nil
	})
	if err != nil {
		return nil, xerrors.Errorf("Branches iteration error: %w", err)
	}
	sort.Strings(branches)
	return branches, nil
}

// ResetHard は git reset --hard HEAD を実行し、ワークツリーをHEADの状態に戻す。
// 移行処理失敗時のロールバックなど、uncommitted な変更を破棄する用途で使用する。
func (f *FileSystem) ResetHard() error {
	return f.ResetHardTo("")
}

// ResetHardTo は作業ツリーを指定コミットの状態にハードリセットする。
// hash が空文字の場合は現在の HEAD にリセットする（ResetHard と同等）。
// 移行ロールバックでは、HEAD ではなく移行前に記録した固定点（安全スナップショット）を
// 指定することで、部分的に成功した移行コミットへ着地するのを防ぎ、
// かつ未記録作業を保全したスナップショットへ確実に戻す。
func (f *FileSystem) ResetHardTo(hash string) error {
	w, err := f.repo.Worktree()
	if err != nil {
		return xerrors.Errorf("Worktree() error: %w", err)
	}
	opt := &git.ResetOptions{Mode: git.HardReset}
	if hash != "" {
		opt.Commit = plumbing.NewHash(hash)
	}
	err = w.Reset(opt)
	if err != nil {
		return xerrors.Errorf("Reset(hard) error: %w", err)
	}
	f.invalidateStatus()
	return nil
}

// CheckoutBranch は既存ブランチにチェックアウトする。
func (f *FileSystem) CheckoutBranch(name string) error {
	branch := plumbing.ReferenceName(fmt.Sprintf("refs/heads/%s", name))

	w, err := f.repo.Worktree()
	if err != nil {
		return xerrors.Errorf("Worktree() error: %w", err)
	}

	err = w.Checkout(&git.CheckoutOptions{Branch: branch})
	if err != nil {
		return xerrors.Errorf("Checkout() error: %w", err)
	}
	f.invalidateStatus()
	return nil
}

// RenameBranch はブランチ名を変更する。
func (f *FileSystem) RenameBranch(oldName, newName string) error {
	oldRef := plumbing.ReferenceName(fmt.Sprintf("refs/heads/%s", oldName))
	newRef := plumbing.ReferenceName(fmt.Sprintf("refs/heads/%s", newName))

	// 旧ブランチの参照を取得
	ref, err := f.repo.Reference(oldRef, true)
	if err != nil {
		return xerrors.Errorf("Reference(%s) error: %w", oldName, err)
	}

	// 新しい参照を作成
	newReference := plumbing.NewHashReference(newRef, ref.Hash())
	err = f.repo.Storer.SetReference(newReference)
	if err != nil {
		return xerrors.Errorf("SetReference(%s) error: %w", newName, err)
	}

	// 現在のブランチがリネーム対象の場合、新ブランチにチェックアウト
	head, err := f.repo.Head()
	if err == nil && head.Name() == oldRef {
		w, err := f.repo.Worktree()
		if err != nil {
			return xerrors.Errorf("Worktree() error: %w", err)
		}
		err = w.Checkout(&git.CheckoutOptions{Branch: newRef})
		if err != nil {
			return xerrors.Errorf("Checkout(%s) error: %w", newName, err)
		}
	}

	// 旧参照を削除
	err = f.repo.Storer.RemoveReference(oldRef)
	if err != nil {
		return xerrors.Errorf("RemoveReference(%s) error: %w", oldName, err)
	}

	return nil
}

// SetUserSig はバインダーごとのユーザ署名を設定する。
func (f *FileSystem) SetUserSig(info *UserInfo) {
	f.userSig = info
}

// defaultUser は、バインダーごとの署名が無いときに使う名前とメールを返す。
// fs は設定（settings）を読まない。アプリの設定から取る関数を、使う側が SetDefaultUser で渡す
// （setup パッケージの init が渡している）。
var defaultUser = func() (name, email string) { return "", "" }

// SetDefaultUser は、バインダーごとの署名が無いときに使う名前とメールの取り方を設定する。
// 記録のたびに呼ばれるので、設定の変更はそのまま反映される。
func SetDefaultUser(fn func() (name, email string)) {
	if fn != nil {
		defaultUser = fn
	}
}

// UserName はバインダーのユーザ名を返す。バインダー固有の設定があればそれを、なければ既定（SetDefaultUser）を使用する。
func (f *FileSystem) UserName() string {
	if f.userSig != nil && f.userSig.Name != "" {
		return f.userSig.Name
	}
	name, _ := defaultUser()
	return name
}

// userSigOrDefault はバインダーのユーザ署名があればそれを、なければ既定（SetDefaultUser）を使用する。
func (f *FileSystem) userSigOrDefault() *object.Signature {
	if f.userSig != nil && f.userSig.Name != "" {
		return &object.Signature{
			Name:  f.userSig.Name,
			Email: f.userSig.Email,
			When:  time.Now(),
		}
	}
	return UserSig()
}

// UserSig は既定（SetDefaultUser）の名前とメールでの署名を返す。
func UserSig() *object.Signature {
	name, email := defaultUser()
	sig := &object.Signature{
		Name:  name,
		Email: email,
		When:  time.Now(),
	}
	return sig
}

func SystemSig() *object.Signature {
	sig := &object.Signature{
		Name:  "Binder System",
		Email: "binder@localhost",
		When:  time.Now(),
	}
	return sig
}

// ファイルをコミットする
func (f *FileSystem) Commit(m string, files ...string) error {
	return f.commit(m, f.userSigOrDefault(), false, files...)
}

func (f *FileSystem) AutoCommit(m string, files ...string) error {
	return f.autoCommit(m, false, files...)
}

// 自動コミット
func (f *FileSystem) autoCommit(m string, all bool, files ...string) error {
	return f.commit(m, SystemSig(), all, files...)
}

func (f *FileSystem) CommitAll(m string) error {
	return f.autoCommit(m, true)
}

// CommitSnapshot は作業ツリーの現在の状態を丸ごと（**未追跡ファイルを含めて**）
// システム署名でコミットする。更新が無い場合は UpdatedFilesError を返す。
//
// CommitAll との違いは未追跡ファイルを含める点。go-git の CommitOptions{All:true} は
// 本家 git の `commit -a` と同じく追跡ファイルの変更しか拾わないため、未追跡ファイル
// （記録前のルートファイル等）はコミットされない。
//
// 一方 go-git の reset --hard は本家 git と異なり**未追跡ファイルも削除する**。
// そのため「移行前に現状を保全して、失敗したらそこへ戻す」用途では、未追跡ファイルまで
// 含めてコミットしておかないとユーザの未記録作業が失われる。
// Status() が未追跡ファイルを変更として数える一方 CommitAll がそれをコミットできず、
// 空コミットで移行が中断する不整合もこれで解消する。
func (f *FileSystem) CommitSnapshot(m string) error {

	f.gitMu.Lock()
	defer f.gitMu.Unlock()

	w, err := f.repo.Worktree()
	if err != nil {
		return xerrors.Errorf("Worktree() error: %w", err)
	}

	// add -A 相当。.gitignore 対象（user_data.enc 等）は go-git 側で除外される
	if err := w.AddWithOptions(&git.AddOptions{All: true}); err != nil {
		return xerrors.Errorf("AddWithOptions(All) error: %w", err)
	}

	_, err = w.Commit(withWork(m, f.work), &git.CommitOptions{Author: SystemSig()})
	if err != nil {
		if errors.Is(err, git.ErrEmptyCommit) {
			// ステージした結果ツリーが変わらなかった（Status() の誤検知など）。
			// 保全すべきものが無いだけなので呼び出し元が続行できるようにする
			f.invalidateStatus()
			return UpdatedFilesError
		}
		return xerrors.Errorf("Commit() error: %w", err)
	}
	f.invalidateStatus()

	return nil
}

func (f *FileSystem) modified(files ...string) ([]string, error) {

	status, err := f.worktreeStatus()
	if err != nil {
		return nil, xerrors.Errorf("worktreeStatus() error: %w", err)
	}

	names := make([]string, 0, len(files))
	gp := convertPaths(files...)

	for idx, path := range gp {
		s, ok := status[path]
		if ok {
			// StagingはUNMODIFIEDでWorkTreeのみModifiedの場合はblobハッシュで確認
			if s.Staging == git.Unmodified && s.Worktree == git.Modified {
				changed, err := f.isActuallyModified(path)
				if err != nil || !changed {
					continue
				}
			}
			names = append(names, files[idx])
		}
	}

	if len(names) == 0 {
		//更新がない場合
		//log.Info("names is zero")
	}
	return names, nil
}

// statusCacheTTL は Status() キャッシュの有効期間。
// アプリ外での git 操作による不整合はこの時間で自然解消する
const statusCacheTTL = 2 * time.Second

// invalidateStatus は Status() のキャッシュを破棄する。
// ワークツリー・インデックスを変更する操作の後に呼ぶ
func (f *FileSystem) invalidateStatus() {
	f.statusMu.Lock()
	f.statusCache = nil
	f.statusAt = time.Time{}
	f.rawStatus = nil
	f.rawStatusAt = time.Time{}
	f.statusGen++
	f.statusMu.Unlock()
}

// statusCall は走査中の worktree.Status() 1 回分。done が閉じたら status / err が決まっている
type statusCall struct {
	gen    uint64
	done   chan struct{}
	status git.Status
	err    error
}

// worktreeStatus は素の git status（worktree.Status()）を返す。
// ワークツリー全体を調べるため重く、短TTLでキャッシュする。
// 走査中に重なった呼び出しは、新たに走査せずその結果を待つ（singleflight 相当）。
// 返したマップは共有しているので、呼び出し側は書き換えない（読むだけ）。
func (f *FileSystem) worktreeStatus() (git.Status, error) {

	f.statusMu.Lock()
	if f.rawStatus != nil && time.Since(f.rawStatusAt) < statusCacheTTL {
		cached := f.rawStatus
		f.statusMu.Unlock()
		return cached, nil
	}
	// 相乗りするのは、無効化より後に始まった走査だけ。
	// 無効化より前に始まった走査は、その後の書き込みを見ていないかもしれないため
	if c := f.rawCall; c != nil && c.gen == f.statusGen {
		f.statusMu.Unlock()
		<-c.done
		return c.status, c.err
	}
	// 調べている間に無効化されたら、その結果は覚えない（古い状態を残さないため）
	c := &statusCall{gen: f.statusGen, done: make(chan struct{})}
	f.rawCall = c
	f.statusMu.Unlock()

	// 走査が panic しても待っている側を止めたままにしない（待っている側はこのエラーを受け取る）
	c.err = xerrors.Errorf("worktree status was not completed")
	defer func() {
		f.statusMu.Lock()
		if f.rawCall == c {
			f.rawCall = nil
		}
		f.statusMu.Unlock()
		close(c.done)
	}()

	c.status, c.err = f.scanWorktree()

	f.statusMu.Lock()
	if c.err == nil && f.statusGen == c.gen {
		f.rawStatus = c.status
		f.rawStatusAt = time.Now()
	}
	f.statusMu.Unlock()

	return c.status, c.err
}

// scanWorktreeHook はテストが走査の回数を数え、走査中で止めるためのもの（本番では nil）
var scanWorktreeHook func()

// scanWorktree はワークツリー全体を調べる（worktreeStatus からだけ呼ぶ）
func (f *FileSystem) scanWorktree() (git.Status, error) {
	if scanWorktreeHook != nil {
		scanWorktreeHook()
	}
	w, err := f.repo.Worktree()
	if err != nil {
		return nil, xerrors.Errorf("Worktree() error: %w", err)
	}
	status, err := w.Status()
	if err != nil {
		return nil, xerrors.Errorf("Status() error: %w", err)
	}
	return status, nil
}

func (f *FileSystem) Status() (ModifiedFiles, error) {

	// フル git status + blob ハッシュ比較は重いため短TTLでキャッシュする
	f.statusMu.Lock()
	if !f.statusAt.IsZero() && time.Since(f.statusAt) < statusCacheTTL {
		cached := make(ModifiedFiles, len(f.statusCache))
		copy(cached, f.statusCache)
		f.statusMu.Unlock()
		return cached, nil
	}
	// 調べている間に無効化されたら、その結果は覚えない（worktreeStatus と同じ）
	gen := f.statusGen
	f.statusMu.Unlock()

	// 素の git status は 1 件ずつの状態確認（getStatus）と同じキャッシュを使う。
	// 開いた直後はツリー（GetModifiedIds）とエディタ（GetNote）が同時に呼ぶため
	status, err := f.worktreeStatus()
	if err != nil {
		return nil, xerrors.Errorf("worktreeStatus() error: %w", err)
	}

	// HEADツリーを一度だけ取得してキャッシュ。
	// go-gitはWindows上でmtime不一致やコミット後のインデックス更新漏れにより
	// 実際は変更されていないファイルを誤検知することがある。
	// blobハッシュで全エントリの実際の変更有無を確認する。
	headTree := f.getHeadTree()

	var rtn ModifiedFiles
	for path, s := range status {
		if headTree != nil {
			changed, err := f.isActuallyModifiedWithTree(headTree, path)
			if err != nil || !changed {
				continue
			}
		}

		mod, err := getModelType(path)
		if err != nil {
			// db/・binder.json など管理外のファイルは無視（Debugレベル）
			log.Debugf("getModelType() error: %+v", err)
		} else {
			mod.Status = s
			rtn = append(rtn, mod)
		}
	}

	f.statusMu.Lock()
	if f.statusGen == gen {
		f.statusCache = rtn
		f.statusAt = time.Now()
	}
	f.statusMu.Unlock()

	return rtn, nil
}

// getHeadTree はHEADコミットのtreeを返す。HEADが存在しない場合（初回コミット前）は nil を返す。
func (f *FileSystem) getHeadTree() *object.Tree {
	headRef, err := f.repo.Head()
	if err != nil {
		return nil
	}
	commit, err := f.repo.CommitObject(headRef.Hash())
	if err != nil {
		return nil
	}
	tree, err := commit.Tree()
	if err != nil {
		return nil
	}
	return tree
}

// isActuallyModifiedWithTree はHEADツリーを受け取り、パスのファイルが実際に変更されているかを返す。
func (f *FileSystem) isActuallyModifiedWithTree(tree *object.Tree, path string) (bool, error) {
	headFile, err := tree.File(path)
	if err != nil {
		// HEADツリーに存在しない = 新規ファイル = 変更あり
		return true, nil
	}

	fp, err := f.fs.Open(path)
	if err != nil {
		// ファイルが削除されている = 変更あり
		return true, nil
	}
	defer fp.Close()

	workContent, err := io.ReadAll(fp)
	if err != nil {
		return true, nil
	}

	workHash := plumbing.ComputeHash(plumbing.BlobObject, workContent)
	return workHash != headFile.Hash, nil
}

// isActuallyModified はHEADコミットのblobハッシュと作業ツリーのファイル内容を比較し、
// 実際に内容が変わっているかを返す。
func (f *FileSystem) isActuallyModified(path string) (bool, error) {
	tree := f.getHeadTree()
	if tree == nil {
		// HEADなし（初回コミット前）は変更ありとみなす
		return true, nil
	}
	return f.isActuallyModifiedWithTree(tree, path)
}

func getModelType(f string) (*Modified, error) {

	var mod Modified

	data := strings.Split(f, "/")
	if len(data) < 2 {
		// ルート直下のユーザーファイル（README.md 等）は "file" として扱う。
		// binder.json 等の予約ファイルは管理外として無視する。
		if isReservedRootName(f) || strings.HasPrefix(f, ".") {
			return nil, fmt.Errorf("Path error")
		}
		mod.Typ = "file"
		mod.Id = f
		return &mod, nil
	}

	fn := data[1]
	if strings.Index(f, NoteDir) == 0 {
		mod.Typ = "note"
		//".md"
		mod.Id = fn[:len(fn)-3]
	} else if strings.Index(f, DiagramDir) == 0 {
		mod.Typ = "diagram"
		//".md"
		mod.Id = fn[:len(fn)-3]
	} else if strings.Index(f, AssetDir) == 0 {
		// 0.2.2以降フラット構造: assets/{assetId}
		// 0.4.8以降メタファイル: assets/meta/{noteId}
		if strings.HasPrefix(f, AssetDir+"/"+MetaSubDir+"/") {
			return nil, fmt.Errorf("MetaFile skip [%s]", f)
		}
		mod.Typ = "asset"
		mod.Id = fn
	} else if strings.Index(f, LayerDir) == 0 {
		mod.Typ = "layer"
		//".json"
		mod.Id = fn[:len(fn)-5]
	} else if strings.Index(f, TemplateDir) == 0 {
		mod.Typ = "template"
		//".tmpl"
		mod.Id = fn[:len(fn)-5]
	} else {
		return nil, fmt.Errorf("ModelType not found.[%s]", f)
	}

	return &mod, nil
}

func (f *FileSystem) commit(m string, sig *object.Signature, all bool, files ...string) error {

	// 並行するバインディング呼び出し（例: ノート追加の二度押し）で
	// コミット同士がステージ内容・HEAD 更新を取り合わないよう直列化する
	f.gitMu.Lock()
	defer f.gitMu.Unlock()

	w, err := f.repo.Worktree()
	if err != nil {
		return xerrors.Errorf("Worktree() error: %w", err)
	}

	status, err := w.Status()
	if err != nil {
		return xerrors.Errorf("Status() error: %w", err)
	}

	commitOk := false
	if all {
		commitOk = true
	} else {

		gp := convertPaths(files...)
		for _, f := range gp {

			s, ok := status[f]
			if !ok {
				continue
			}

			//fmt.Printf("%c %c\n", s.Worktree, s.Staging)
			if s.Worktree == git.Modified {
				// 変わっていることは上の Status で分かっているので、Add に Status を取り直させない。
				// w.Add(f) は 1 ファイルごとに作業ツリー全体の Status を取るため、公開のように
				// ファイルが多い記録ではそれだけで数秒かかっていた
				err := w.AddWithOptions(&git.AddOptions{Path: f, SkipStatus: true})
				if err != nil {
					return xerrors.Errorf("Modified Add(%s) error: %w", f, err)
				}
				commitOk = true
			} else if s.Worktree == git.Deleted {
				//w.Remove(f)
				//w.Add(f)
				//w.Clean(&git.CleanOptions{})
				commitOk = true
			} else if s.Staging == git.Added {
				log.Warn("s.Staging is added")
				commitOk = true
			} else if s.Staging == git.Modified {
				// 事前に w.Add() でステージング済みのファイル
				commitOk = true
			} else if s.Staging == git.Deleted {
				// 事前に w.Remove() でステージング済みの削除
				commitOk = true
			} else if s.Staging == git.Untracked {
				log.Warn("s.Staging is untracked?")
				//commitOk = true
			}
		}
	}

	if !commitOk {
		// update file nothing
		log.Warn("update file nothing")
		return UpdatedFilesError
	}

	_, err = w.Commit(withWork(m, f.work),
		&git.CommitOptions{
			All:    all,
			Author: sig,
		})
	if err != nil {
		return xerrors.Errorf("Commit() error: %w", err)
	}
	f.invalidateStatus()

	return nil
}

func (f *FileSystem) remove(files ...string) error {

	f.gitMu.Lock()
	defer f.gitMu.Unlock()

	w, err := f.repo.Worktree()
	if err != nil {
		return xerrors.Errorf("Worktree() error: %w", err)
	}

	for _, f := range files {
		w.Remove(f)
	}
	f.invalidateStatus()
	return nil
}

// 存在するファイルをadd()する
func (f *FileSystem) add(files ...string) error {
	f.gitMu.Lock()
	defer f.gitMu.Unlock()
	return f.addLocked(files...)
}

// addLocked は gitMu を保持した状態で呼び出すこと
func (f *FileSystem) addLocked(files ...string) error {

	w, err := f.repo.Worktree()
	if err != nil {
		return xerrors.Errorf("Worktree() error: %w", err)
	}

	for _, n := range files {
		// w.Add(n) は 1 ファイルごとに作業ツリー全体の Status を取る（ファイルを作るたびに呼ばれるので、
		// 初めての公開のように新しいファイルが多いと、それだけで秒単位になる）。
		// SkipStatus でも、ディレクトリと無いパスは go-git が Status を取って扱う。
		// ファイルは変わっていなくても索引を書き直すだけで、中身は同じ
		err = w.AddWithOptions(&git.AddOptions{Path: n, SkipStatus: true})
		if err != nil {
			return xerrors.Errorf("Add(%s) error: %w", n, err)
		}
	}
	f.invalidateStatus()
	return nil
}

func (f *FileSystem) GetNowPatch(file string) (string, string, error) {

	fn := convertPath(file)

	var now strings.Builder
	//現在のファイルシステムから取得
	err := f.readFile(&now, fn)
	if err != nil {
		return "", "", xerrors.Errorf("readTextFile() error: %w", err)
	}

	source := now.String()

	p, err := f.getLatestPatch(fn, source)
	if err != nil {
		return "", "", xerrors.Errorf("Patch() error: %w", err)
	}

	var w strings.Builder
	err = writePatch(&w, p)
	if err != nil {
		return "", "", xerrors.Errorf("writePatch() error: %w", err)
	}
	return source, w.String(), nil
}

// GetOverallHistory はリポジトリ全体のコミット履歴を limit 件取得する。
func (f *FileSystem) GetOverallHistory(limit, offset int) ([]*CommitInfo, bool, error) {

	result, hasMore, err := f.getOverallHistory(limit, offset)
	if err != nil {
		return nil, false, xerrors.Errorf("getOverallHistory() error: %w", err)
	}
	return result, hasMore, nil
}

// GetCommitFiles は指定コミットで変更されたファイル一覧を返す。
func (f *FileSystem) GetCommitFiles(hash string) ([]*CommitFile, error) {

	result, err := f.getCommitFiles(hash)
	if err != nil {
		return nil, xerrors.Errorf("getCommitFiles() error: %w", err)
	}
	return result, nil
}

// RestoreToCommit は指定コミットの状態にワーキングツリーを復元し、auto-commit する。
func (f *FileSystem) RestoreToCommit(hash string) error {

	err := f.restoreToCommit(hash)
	if err != nil {
		return xerrors.Errorf("restoreToCommit() error: %w", err)
	}
	f.invalidateStatus()
	return nil
}

// GetFileHistory は指定ファイルのgit履歴を limit 件取得する。
// offset でスキップ件数を指定する。hasMore は次のページが存在するかを示す。
func (f *FileSystem) GetFileHistory(file string, limit, offset int) ([]*CommitInfo, bool, error) {

	fn := convertPath(file)

	result, hasMore, err := f.getFileHistory(fn, limit, offset)
	if err != nil {
		return nil, false, xerrors.Errorf("getFileHistory() error: %w", err)
	}
	return result, hasMore, nil
}

// RestoreFile は指定ハッシュのコミット時点のファイル内容で現在のファイルを上書きする。
// コミットは行わない。
func (f *FileSystem) RestoreFile(file string, hash string) error {

	fn := convertPath(file)

	c, err := f.repo.CommitObject(plumbing.NewHash(hash))
	if err != nil {
		return xerrors.Errorf("CommitObject() error: %w", err)
	}

	historical, err := getCommitContent(c, fn)
	if err != nil {
		return xerrors.Errorf("getCommitContent() error: %w", err)
	}

	err = f.writeFile(fn, strings.NewReader(historical))
	if err != nil {
		return xerrors.Errorf("writeFile() error: %w", err)
	}
	return nil
}

// GetHistoryPatch は指定ハッシュのコミット時点と現在のファイルの差分を返す
// returns: (現在のファイル内容, 指定コミット時点のファイル内容, unified patch string, error)
func (f *FileSystem) GetHistoryPatch(file string, hash string) (string, string, string, error) {

	fn := convertPath(file)

	var now strings.Builder
	// 現在のファイルシステムから取得（表示用 source）
	err := f.readFile(&now, fn)
	if err != nil {
		return "", "", "", xerrors.Errorf("readFile() error: %w", err)
	}

	source := now.String()

	// 指定コミット時点のファイル内容を取得
	c, err := f.repo.CommitObject(plumbing.NewHash(hash))
	if err != nil {
		return "", "", "", xerrors.Errorf("CommitObject() error: %w", err)
	}
	historical, err := getCommitContent(c, fn)
	if err != nil {
		return "", "", "", xerrors.Errorf("getCommitContent() error: %w", err)
	}

	// historical → source のパッチを生成（過去 → 現在方向）
	// buildDiffView は source を "to" ファイルとして扱うため、パッチは historical を from にする必要がある
	p, err := createSinglePatch(fn, historical, source)
	if err != nil {
		return "", "", "", xerrors.Errorf("createSinglePatch() error: %w", err)
	}

	var w strings.Builder
	err = writePatch(&w, p)
	if err != nil {
		return "", "", "", xerrors.Errorf("writePatch() error: %w", err)
	}
	return source, historical, w.String(), nil
}

// Patch内からFilePatchを探す
func filterFilePatch(name string, patch diff.Patch) (diff.FilePatch, error) {

	for _, fp := range patch.FilePatches() {

		from, to := fp.Files()

		if from != nil {
			if from.Path() == name {
				return fp, nil
			}
		}
		if to != nil {
			if to.Path() == name {
				return fp, nil
			}
		}
	}

	return nil, fmt.Errorf("Not Found FilePatch: %s", name)
}

func writePatch(w io.Writer, p diff.Patch) error {
	ue := diff.NewUnifiedEncoder(w, diff.DefaultContextLines)
	err := ue.Encode(p)
	if err != nil {
		return xerrors.Errorf("Encode() error: %w", err)
	}
	return nil
}
