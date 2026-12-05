package binder

import (
	. "binder/internal"

	"binder/api/json"
	"binder/db"
	"binder/fs"
	"binder/log"
	"binder/settings"
	"binder/setup"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/google/uuid"
	"golang.org/x/xerrors"
)

var EmptyError = fmt.Errorf("Binder is empty")

type Binder struct {
	dir               string
	fileSystem        *fs.FileSystem
	db                *db.Instance
	httpServer        *http.Server
	httpServerAddress string
	serveMu           sync.Mutex // httpServer の遅延起動を保護する
	op                db.Op

	// doctorReport は Load() 時の RunDoctor で修復した内容。修復が無ければ nil。
	// 画面で知らせるため TakeDoctorReport() で一度だけ取り出す
	doctorReport *DoctorReport
	// externalReport は Load() 時に見つけた外部の変更（external.go）。無ければ nil。
	// doctorReport と一緒に、開いた直後に一度だけ知らせる
	externalReport *ExternalReport

	// readOnly は LoadReadOnly で開いたとき true。「開いている」印を持たない
	readOnly bool
}

type userOp struct {
	id string
}

func (op userOp) GetOperationId() string {
	return op.id
}

func createUserOp(userId string) db.Op {
	var op userOp
	op.id = userId
	return op
}

func CreateRemote(url, dir, branch, workBranch string, userInfo *json.UserInfo, save bool, version *Version) error {

	// json.UserInfo → fs.UserInfo に変換（Clone認証用）
	var fsInfo *fs.UserInfo
	if userInfo != nil {
		fsInfo = &fs.UserInfo{
			Name:       userInfo.Name,
			Email:      userInfo.Email,
			AuthType:   fs.AuthType(userInfo.AuthType),
			Username:   userInfo.Username,
			Password:   userInfo.Password,
			Token:      userInfo.Token,
			Passphrase: userInfo.Passphrase,
			Filename:   userInfo.Filename,
			Bytes:      userInfo.Bytes,
		}
	}

	bfs, err := fs.Clone(dir, url, branch, fsInfo)
	if err != nil {
		return xerrors.Errorf("fs.Clone() error: %w", err)
	}

	// リモートから取得した場合、既にBinderのファイルシステムであるはず
	err = setup.CheckDirectory(dir, false)
	if err != nil {
		return xerrors.Errorf("setup.CheckDirectory() error: %w", err)
	}

	// 作業ブランチが指定されていれば切り替え
	if workBranch != "" {
		err = bfs.Branch(workBranch)
		if err != nil {
			return xerrors.Errorf("fs.Branch(WorkBranch) error: %w", err)
		}
	}

	// ユーザ情報を暗号化して保存（認証情報の保存 or ユーザ名/メールの保存）
	key, err := setup.GetUserKey()
	if err != nil {
		log.Warnf("CreateRemote: GetUserKey:\n%+v", err)
	} else {
		if save && fsInfo != nil {
			// 認証情報ごと保存
			if err = bfs.SaveUserData(key, fsInfo); err != nil {
				log.Warnf("CreateRemote: SaveUserData:\n%+v", err)
			}
		} else {
			// save=false またはfsInfo==nil でもデフォルトのName/Emailで作成
			s := settings.Get()
			info := &fs.UserInfo{
				Name:  s.Git.Name,
				Email: s.Git.Mail,
			}
			if err = bfs.SaveUserData(key, info); err != nil {
				log.Warnf("CreateRemote: SaveUserData:\n%+v", err)
			}
		}
	}

	return nil
}

func Load(dir string) (rtn *Binder, rtnErr error) {
	return LoadAs(dir, "")
}

// LoadAs は、「開いている」印の持ち主を tool にして開く（fs.AcquireOpenAs）。空なら Load と同じ。
// アプリの中で動く MCP（AI アシスタント）が使う。同じプロセスの中でも、持ち主の違う Load とは同時に開けない。
func LoadAs(dir, tool string) (rtn *Binder, rtnErr error) {

	log.Noticef("Load Binder:%s", dir)

	// 「開いている」印を最初に立てる。この後のインデックス復旧・スキーマ修復・doctor も
	// バインダーへ書き込むため、その前に外部のツールから見えるようにする（fs/openmark.go）。
	// 別のプロセスが開いていれば開かない（同時に書くと .git/index や CSV が壊れる）
	if err := fs.AcquireOpenAs(dir, tool); err != nil {
		return nil, xerrors.Errorf("fs.AcquireOpen() error: %w", err)
	}
	// 印を立てたときの様子（前に閉じたときの HEAD・前に開いていたものが落ちたか）。
	// すでに印を持っていた（閉じて開き直す操作の間）なら nil
	start := fs.TakeOpenStart(dir)
	defer func() {
		if rtnErr != nil {
			// 外部の変更を知らせないまま閉じるので、次に開いたときにまた比べられるよう binder-last.json は書かない
			if start != nil {
				fs.SkipLastClose(dir)
			}
			fs.ReleaseOpen(dir)
		}
	}()

	bfs, err := fs.Load(dir)
	if err != nil {
		return nil, xerrors.Errorf("fs.Load() error: %w", err)
	}
	// 閉じて開き直す操作（取り込み）が置いた作業の印。開くときの直し（スキーマの修復・Doctor）の記録も
	// その作業に入れる（作業の記録の間に印の無い記録が挟まると、履歴で 1 行にまとまらない）。
	// 作業を終えるのは置いた側（api の merge）
	bfs.SetWorkMark(fs.TakePendingWork(dir))

	err = setup.CheckDirectory(dir, false)
	if err != nil {
		return nil, xerrors.Errorf("setup.CheckDirectory() error: %w", err)
	}

	// 外部の変更（前に閉じたあとの記録・記録されていないテーブル）。
	// スキーマの修復・Doctor より前に見る（そのあとは Binder 自身の記録が混ざる）
	external := checkExternal(start, bfs)

	// docsディレクトリが存在しない場合は作成する（リモートClone時など）
	docsDir := filepath.Join(dir, bfs.GetPublic())
	if _, err := os.Stat(docsDir); os.IsNotExist(err) {
		if err := os.MkdirAll(docsDir, 0755); err != nil {
			return nil, xerrors.Errorf("os.MkdirAll(docs) error: %w", err)
		}
	}

	// スキーマ自動修復。過去の移行ラベルの取りこぼしでカラムが欠けたまま
	// 新しいバージョンとして記録されたバインダー（0.9.2/0.9.3 の assets.mime 等）を
	// バージョン判定に依存せず修復する。csvq はカラム欠損時にクエリ自体が失敗するため、
	// db を開く前に実行する。修復に失敗してもロード自体は継続する。
	if repaired, rErr := setup.RepairSchema(dir, bfs.DatabaseDir()); rErr != nil {
		log.Warnf("RepairSchema() error:\n%+v", rErr)
	} else if len(repaired) > 0 {
		log.Noticef("Schema repaired: %v", repaired)
		if cErr := bfs.AutoCommit(fs.M("Schema", "repair columns"), repaired...); cErr != nil {
			if !errors.Is(cErr, fs.UpdatedFilesError) {
				log.Warnf("RepairSchema AutoCommit() error:\n%+v", cErr)
			}
		}
	}

	inst, err := db.New(bfs.DatabaseDir())
	if err != nil {
		return nil, xerrors.Errorf("db.New() error: %w", err)
	}

	err = inst.Open()
	if err != nil {
		return nil, xerrors.Errorf("db.Open() error: %w", err)
	}

	var b Binder
	b.dir = dir
	b.fileSystem = bfs
	b.db = inst
	b.externalReport = external

	// バインダーのユーザ情報をコミット署名に設定
	key, err := setup.GetUserKey()
	if err != nil {
		log.Warnf("Load: GetUserKey():\n%+v", err)
	} else {
		info, err := bfs.LoadUserData(key)
		if err != nil {
			log.Warnf("Load: LoadUserData():\n%+v", err)
		} else if info != nil {
			bfs.SetUserSig(info)
		} else {
			// user-data.enc が存在しない場合はデフォルト設定で作成
			s := settings.Get()
			info = &fs.UserInfo{
				Name:  s.Git.Name,
				Email: s.Git.Mail,
			}
			if err = bfs.SaveUserData(key, info); err != nil {
				log.Warnf("Load: SaveUserData():\n%+v", err)
			}
			bfs.SetUserSig(info)
		}
	}

	b.op = createUserOp(bfs.UserName())

	// 整合性チェック＆修復（doctor）。クラッシュ・電源断等で生じた
	// structures ↔ 実体テーブル ↔ 実体ファイルのズレを修復する。
	// 修復に失敗してもバインダーのロード自体は継続する
	if rep, err := b.RunDoctor(); err != nil {
		log.Warnf("RunDoctor() error:\n%+v", err)
	} else if rep.Repaired() {
		log.Noticef("Doctor repaired: %s", rep.Summary())
		b.doctorReport = rep
	}

	return &b, nil
}

// LoadReadOnly はバインダーを読み取り専用で開く（_docs/readonly-open.md）。
// 別の Binder が開いている（「開いている」印をほかのプロセスが持っている）バインダーを見るためのもの。
//
// Load が開くときに行う書き込みはすべてしない: 「開いている」印、インデックスの自動復旧、
// docs/ の作成、スキーマの修復、user_data.enc の作成、整合性の修復（doctor）。
// 書き込みは fs（readOnlyFS）と db（db.ReadOnly）が断る。
// スキーマの移行が要るかどうかはアプリのバージョンが要るので、呼び出し側（api）が先に確かめる。
func LoadReadOnly(dir string) (*Binder, error) {

	log.Noticef("Load Binder (read-only):%s", dir)

	bfs, err := fs.LoadReadOnly(dir)
	if err != nil {
		return nil, xerrors.Errorf("fs.LoadReadOnly() error: %w", err)
	}

	if err := setup.CheckDirectory(dir, false); err != nil {
		return nil, xerrors.Errorf("setup.CheckDirectory() error: %w", err)
	}

	inst, err := db.New(bfs.DatabaseDir(), db.ReadOnly())
	if err != nil {
		return nil, xerrors.Errorf("db.New() error: %w", err)
	}
	if err := inst.Open(); err != nil {
		return nil, xerrors.Errorf("db.Open() error: %w", err)
	}

	var b Binder
	b.dir = dir
	b.fileSystem = bfs
	b.db = inst
	b.readOnly = true

	// 署名は記録しないので要らないが、操作者の名前（op）に使うので読めれば読む。無くても作らない
	if key, err := setup.GetUserKey(); err == nil {
		if info, err := bfs.LoadUserData(key); err == nil && info != nil {
			bfs.SetUserSig(info)
		}
	}
	b.op = createUserOp(bfs.UserName())

	return &b, nil
}

// ReadOnly は読み取り専用で開いているかを返す。
func (b *Binder) ReadOnly() bool {
	if b == nil {
		return false
	}
	return b.readOnly
}

func (b *Binder) GetPlugins(engine string) ([]fs.PluginInfo, error) {
	if b == nil {
		return nil, EmptyError
	}
	return b.fileSystem.ReadPlugins(engine)
}

func (b *Binder) ListPlugins(engine string) ([]fs.PluginInfo, error) {
	if b == nil {
		return nil, EmptyError
	}
	return b.fileSystem.ListPlugins(engine)
}

func (b *Binder) SavePlugin(engine, name, content string) error {
	if b == nil {
		return EmptyError
	}
	fn, err := b.fileSystem.WritePlugin(engine, name, []byte(content))
	if err != nil {
		return xerrors.Errorf("fs.WritePlugin() error: %w", err)
	}
	return b.fileSystem.Commit(fs.M("Save Plugin", name), fn)
}

func (b *Binder) RemovePlugin(engine, name string) error {
	if b == nil {
		return EmptyError
	}
	fn, err := b.fileSystem.DeletePlugin(engine, name)
	if err != nil {
		return xerrors.Errorf("fs.DeletePlugin() error: %w", err)
	}
	// 検証時メジャーの記録も破棄する（失敗は警告のみ）
	if err := settings.DeletePluginVerified(b.dir, engine, name); err != nil {
		log.Warnf("DeletePluginVerified(%s) error: %+v", name, err)
	}
	return b.fileSystem.Commit(fs.M("Remove Plugin", name), fn)
}

// GetPluginVerified は開いているバインダーのプラグイン検証時 marked メジャーを返す。
func (b *Binder) GetPluginVerified(engine string) map[string]int {
	if b == nil {
		return map[string]int{}
	}
	return settings.GetPluginVerified(b.dir, engine)
}

// IsTrusted はこのバインダーのプレビューでスクリプトを動かしてよいかを返す。
// 信頼はバインダーの中ではなくアプリの設定に持つ（取り込んだ相手が書き換えられないように）。
func (b *Binder) IsTrusted() bool {
	if b == nil {
		return false
	}
	return settings.IsTrustedBinder(b.dir)
}

// SetTrusted はこのバインダーのプレビューでスクリプトを動かすかを保存する。
func (b *Binder) SetTrusted(trusted bool) error {
	if b == nil {
		return EmptyError
	}
	return settings.SetTrustedBinder(b.dir, trusted)
}

// SetPluginVerified はプラグインの検証時 marked メジャーを記録する。
func (b *Binder) SetPluginVerified(engine, name string, major int) error {
	if b == nil {
		return EmptyError
	}
	return settings.SetPluginVerified(b.dir, engine, name, major)
}

func (b *Binder) InstallAppPlugin(engine, name string) error {
	if b == nil {
		return EmptyError
	}
	content, err := settings.ReadAppPlugin(engine, name)
	if err != nil {
		return xerrors.Errorf("settings.ReadAppPlugin() error: %w", err)
	}
	fn, err := b.fileSystem.WritePlugin(engine, name, []byte(content))
	if err != nil {
		return xerrors.Errorf("fs.WritePlugin() error: %w", err)
	}
	return b.fileSystem.Commit(fs.M("Install Plugin", name), fn)
}

func (b *Binder) RenamePlugin(engine, oldName, newName string) error {
	if b == nil {
		return EmptyError
	}
	files, err := b.fileSystem.RenamePlugin(engine, oldName, newName)
	if err != nil {
		return xerrors.Errorf("fs.RenamePlugin() error: %w", err)
	}
	if err := settings.RenamePluginVerified(b.dir, engine, oldName, newName); err != nil {
		log.Warnf("RenamePluginVerified(%s -> %s) error: %+v", oldName, newName, err)
	}
	return b.fileSystem.Commit(fs.M("Rename Plugin", oldName+" -> "+newName), files...)
}

// ルートファイル（README.md 等）の操作。
// プラグインと異なりコミットは行わず、未記録一覧から記録する。

func (b *Binder) ListRootFiles() ([]fs.RootFileInfo, error) {
	if b == nil {
		return nil, EmptyError
	}
	return b.fileSystem.ListRootFiles()
}

func (b *Binder) ReadRootFile(name string) (string, error) {
	if b == nil {
		return "", EmptyError
	}
	return b.fileSystem.ReadRootFile(name)
}

func (b *Binder) SaveRootFile(name, content string) error {
	if b == nil {
		return EmptyError
	}
	if _, err := b.fileSystem.WriteRootFile(name, []byte(content)); err != nil {
		return xerrors.Errorf("fs.WriteRootFile() error: %w", err)
	}
	return nil
}

func (b *Binder) RemoveRootFile(name string) error {
	if b == nil {
		return EmptyError
	}
	if _, err := b.fileSystem.DeleteRootFile(name); err != nil {
		return xerrors.Errorf("fs.DeleteRootFile() error: %w", err)
	}
	return nil
}

func (b *Binder) RenameRootFile(oldName, newName string) error {
	if b == nil {
		return EmptyError
	}
	if _, err := b.fileSystem.RenameRootFile(oldName, newName); err != nil {
		return xerrors.Errorf("fs.RenameRootFile() error: %w", err)
	}
	return nil
}

func (b *Binder) Close() error {

	if b == nil {
		return EmptyError
	}

	var rtnErr error

	fp := b.fileSystem
	hp := b.httpServer
	dp := b.db

	b.fileSystem = nil
	b.httpServer = nil
	b.db = nil
	b.op = nil

	if fp != nil {
		log.Notice("FileSystem Close()")
		err := fp.Close()
		if err != nil {
			log.PrintStackTrace(err)
			rtnErr = xerrors.Errorf("fs.Close() error: %w", err)
		}
	}

	if hp != nil {
		log.Notice("HTTP Shutdown()")
		err := hp.Shutdown(context.Background())
		if err != nil {
			log.PrintStackTrace(err)
			rtnErr = xerrors.Errorf("http.Shutdown() error: %w", err)
		}
	}

	if dp != nil {
		log.Notice("DB Close()")
		err := dp.Close()
		if err != nil {
			log.PrintStackTrace(err)
			rtnErr = xerrors.Errorf("db.Close() error: %w", err)
		}
	}

	// Load() で立てた「開いている」印を下ろす。二重に Close されても下ろすのは 1 回だけにする
	// （fileSystem は 1 回目の Close で nil になる）。読み取り専用では印を立てていない
	if fp != nil && !b.readOnly {
		fs.ReleaseOpen(b.dir)
	}

	return rtnErr
}

func (b *Binder) GetRemotes() ([]string, error) {

	if b == nil {
		return nil, EmptyError
	}

	configs, err := b.fileSystem.GetRemotes()
	if err != nil {
		return nil, xerrors.Errorf("fs.GetRemotes() error: %w", err)
	}

	names := make([]string, len(configs))
	for idx, c := range configs {
		names[idx] = c.Name
	}
	return names, nil
}

func (b *Binder) GetCurrentBranch() (string, error) {

	if b == nil {
		return "", EmptyError
	}

	name, err := b.fileSystem.CurrentBranch()
	if err != nil {
		return "", xerrors.Errorf("fs.CurrentBranch() error: %w", err)
	}
	return name, nil
}

func (b *Binder) ListBranches() ([]string, error) {

	if b == nil {
		return nil, EmptyError
	}

	branches, err := b.fileSystem.ListBranches()
	if err != nil {
		return nil, xerrors.Errorf("fs.ListBranches() error: %w", err)
	}
	return branches, nil
}

func (b *Binder) RenameBranch(oldName, newName string) error {

	if b == nil {
		return EmptyError
	}

	err := b.fileSystem.RenameBranch(oldName, newName)
	if err != nil {
		return xerrors.Errorf("fs.RenameBranch() error: %w", err)
	}
	return nil
}

func (b *Binder) GetRemoteList() ([]*json.Remote, error) {

	if b == nil {
		return nil, EmptyError
	}

	configs, err := b.fileSystem.GetRemotes()
	if err != nil {
		return nil, xerrors.Errorf("fs.GetRemotes() error: %w", err)
	}

	remotes := make([]*json.Remote, len(configs))
	for idx, c := range configs {
		url := ""
		if len(c.URLs) > 0 {
			url = c.URLs[0]
		}
		remotes[idx] = &json.Remote{
			Name: c.Name,
			URL:  url,
		}
	}
	return remotes, nil
}

func (b *Binder) CreateRemote(name, url string) error {

	if b == nil {
		return EmptyError
	}

	err := b.fileSystem.CreateRemote(name, url)
	if err != nil {
		return xerrors.Errorf("CreateRemote() error: %w", err)
	}
	return nil
}

func (b *Binder) EditRemote(name, url string) error {

	if b == nil {
		return EmptyError
	}

	err := b.fileSystem.EditRemote(name, url)
	if err != nil {
		return xerrors.Errorf("EditRemote() error: %w", err)
	}
	return nil
}

func (b *Binder) DeleteRemote(name string) error {

	if b == nil {
		return EmptyError
	}

	err := b.fileSystem.DeleteRemote(name)
	if err != nil {
		return xerrors.Errorf("DeleteRemote() error: %w", err)
	}
	return nil
}

// Push はリモートリポジトリにpushする。
// save が true の場合、認証情報を user_data.enc に保存する。
func (b *Binder) Push(remoteName string, info *json.UserInfo, save bool) error {

	if b == nil {
		return EmptyError
	}

	fsInfo := &fs.UserInfo{
		Name:       info.Name,
		Email:      info.Email,
		AuthType:   fs.AuthType(info.AuthType),
		Username:   info.Username,
		Password:   info.Password,
		Token:      info.Token,
		Passphrase: info.Passphrase,
		Filename:   info.Filename,
		Bytes:      info.Bytes,
	}

	if save {
		key, err := setup.GetUserKey()
		if err != nil {
			return xerrors.Errorf("setup.GetUserKey() error: %w", err)
		}
		if err = b.fileSystem.SaveUserData(key, fsInfo); err != nil {
			return xerrors.Errorf("SaveUserData() error: %w", err)
		}
		b.fileSystem.SetUserSig(fsInfo)
	}

	branchName, err := b.fileSystem.CurrentBranch()
	if err != nil {
		return xerrors.Errorf("CurrentBranch() error: %w", err)
	}

	if err = b.fileSystem.Push(remoteName, branchName, fsInfo); err != nil {
		return xerrors.Errorf("Push() error: %w", err)
	}

	return nil
}

// PushDocs は docs/ ディレクトリのみを指定ブランチに push する。
// subDir が指定された場合、公開ブランチ上の該当サブディレクトリのみを差し替える。
// save が true の場合、認証情報を user_data.enc に保存する。
// 公開設定（publishBranch, publishSubDir）は binder.json に保存しコミットする。
func (b *Binder) PushDocs(remoteName, publishBranch, subDir string, info *json.UserInfo, save bool) error {
	if b == nil {
		return EmptyError
	}

	fsInfo := &fs.UserInfo{
		Name:       info.Name,
		Email:      info.Email,
		AuthType:   fs.AuthType(info.AuthType),
		Username:   info.Username,
		Password:   info.Password,
		Token:      info.Token,
		Passphrase: info.Passphrase,
		Filename:   info.Filename,
		Bytes:      info.Bytes,
	}

	if save {
		key, err := setup.GetUserKey()
		if err != nil {
			return xerrors.Errorf("setup.GetUserKey() error: %w", err)
		}
		if err = b.fileSystem.SaveUserData(key, fsInfo); err != nil {
			return xerrors.Errorf("SaveUserData() error: %w", err)
		}
		b.fileSystem.SetUserSig(fsInfo)
	}

	// 公開設定を保存（変更があった場合のみコミット）
	if err := b.SavePublishSettings(true, publishBranch, subDir); err != nil {
		return xerrors.Errorf("SavePublishSettings() error: %w", err)
	}

	if err := b.fileSystem.PushDocs(remoteName, publishBranch, subDir, fsInfo); err != nil {
		return xerrors.Errorf("PushDocs() error: %w", err)
	}

	return nil
}

// Dir はバインダーのディレクトリパスを返す。
func (b *Binder) Dir() string {
	return b.dir
}

// GetFullPath はmode(note/diagram等)とidからファイルのフルパスを返す
func (b *Binder) GetFullPath(mode, id string) string {
	return b.fileSystem.ToFullPath(mode, id)
}

// Fetch はリモートブランチをフェッチする。
func (b *Binder) Fetch(remoteName, branchName string, info *fs.UserInfo) error {
	if b == nil {
		return EmptyError
	}
	return b.fileSystem.Fetch(remoteName, branchName, info)
}

// SaveUserInfo は認証情報を保存する。
func (b *Binder) SaveUserInfo(info *fs.UserInfo) {
	key, err := setup.GetUserKey()
	if err != nil {
		log.Warnf("setup.GetUserKey() error:\n%+v", err)
		return
	}
	if err = b.fileSystem.SaveUserData(key, info); err != nil {
		log.Warnf("SaveUserData() error:\n%+v", err)
		return
	}
	b.fileSystem.SetUserSig(info)
}

func (b *Binder) generateId() string {

	id, err := uuid.NewV7()
	if err != nil {
		log.Errorf("UUID v7 generate error:\n%+v", err)
		return ""
	}
	return id.String()
}
