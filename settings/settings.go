package settings

import (
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"golang.org/x/xerrors"

	"binder/log"
)

// saveMu は setting.json への保存（temp 書き込み + rename）を直列化する。
// Wails のメソッドは別 goroutine で実行されるため、SaveHistory / SaveStartupOk /
// SaveLastData / SavePosition 等が並行すると rename が競合し、Windows で
// "Access is denied" になる。プロセス内の保存を直列化してこれを防ぐ。
var saveMu sync.Mutex

const (
	DirName          = ".binder"
	SettingsFileName = "setting.json"
	SnippetsFileName = "snippets.json"
)

type Setting struct {
	Position    *Position `json:"position"`
	Path        *Path     `json:"path"`
	Look        *Look     `json:"lookAndFeel"`
	Git         *Git      `json:"git"`
	AutoSave    *AutoSave `json:"autoSave,omitempty"`
	Language    string    `json:"language"`
	AppVersion  string    `json:"appVersion,omitempty"`
	AllowedCDNs []string  `json:"allowedCdns"`
	// PluginVerified はプラグイン追加・更新時点の marked メジャーを記録する。
	// キー: バインダーのディレクトリパス → "engine/name" → marked メジャー。
	// git 管理外のローカル観測値（@marked 未宣言プラグインの差異警告に使う）。
	PluginVerified map[string]map[string]int `json:"pluginVerified,omitempty"`
	// TrustedBinders はプレビューでスクリプトを動かしてよいバインダーのディレクトリパス。
	// バインダーの中に置くと取り込んだ相手が書き換えられるため、アプリ側に持つ。
	TrustedBinders []string `json:"trustedBinders,omitempty"`
	// Agent は、エージェントを 1 つだけ持っていたころの設定。Get() が読んだときに Agents へ移し、もう書かない（agent.go の migrateAgent）
	Agent *Agent `json:"agent,omitempty"`
	// Agents は Binder から頼むときに起動する外のエージェントの CLI の一覧（agent.go）
	Agents []*Agent `json:"agents,omitempty"`
	// BinderAgents はバインダーごとに、どのエージェントを使うか（Agent.ID）。選んでいなければ既定を使う（agent.go の ResolveAgent）。
	// キーはバインダーのディレクトリ（絶対パス）。エージェントは PC ごとの設定なので binder.json には置かない
	BinderAgents map[string]string `json:"binderAgents,omitempty"`
	// AgentDirs はバインダーごとに、Binder から頼むときにエージェントへ読ませるフォルダ（agent.go）。
	// キーはバインダーのディレクトリ（絶対パス）。PC ごとのパスなので binder.json には置かない。
	// フォルダごとに説明を持てる（AgentDir）。パスの文字列だけの古い形も読む
	AgentDirs map[string][]AgentDir `json:"agentDirs,omitempty"`
}

// AutoSave はバインダーを開いている間の自動保存（全体コミット）設定。
// アプリ全体の設定として setting.json に保持する（個人の作業スタイルの設定）。
type AutoSave struct {
	// Enabled は一定間隔での自動保存を行うかどうか。
	Enabled bool `json:"enabled"`
	// IntervalMinutes は自動保存の間隔（分）。デフォルト30。
	IntervalMinutes int `json:"intervalMinutes"`
	// OnClose はアプリを閉じる時に保存するかどうか（間隔保存とは独立）。
	OnClose bool `json:"onClose"`
	// OnLeave はバインダーを離れる（一覧に戻る）時に保存するかどうか。
	// 未記録の編集はディスクに残るため、既定はOFF（記録を先送りしたいケースを尊重）。
	OnLeave bool `json:"onLeave"`
	// ConfirmOnClose はアプリを閉じる / 一覧に戻る時に、未記録一覧を出して確認するか。
	// 有効時はアプリ内の操作（×ボタン・一覧に戻る）でコミットモーダルを表示し、
	// OnClose/OnLeave の静かな保存より優先する。OSクローズ（Alt+F4・シャットダウン）は
	// モーダルを出すとシャットダウンをブロックし得るため、確認せず何もせず閉じる。
	ConfirmOnClose bool `json:"confirmOnClose"`
}

// DefaultAutoSaveInterval は自動保存間隔のデフォルト値（分）。
const DefaultAutoSaveInterval = 30

func (s Setting) IsDefault() bool {
	if s.Position.Left == -9999 && s.Position.Top == -9999 {
		return true
	}
	return false
}

type Position struct {
	Top       int `json:"top"`
	Left      int `json:"left"`
	Width     int `json:"width"`
	Height    int `json:"height"`
	MenuWidth int `json:"menuWidth"`
	Splitter  int `json:"splitter"`
}

type Path struct {
	Default      string   `json:"default"`
	RunWithOpen  bool     `json:"runWithOpen"`
	OpenWithItem bool     `json:"openWithItem"`
	Histories    []string `json:"histories"`
	LastNoteId   string   `json:"lastNoteId"`
	LastDataType string   `json:"lastDataType"`
	// StartupOk は前回の起動が正常終了したかを記録するフラグ。
	// 起動時に false に設定され、正常終了時に true になる。
	// 起動時に false のままなら前回クラッシュと判断し、自動オープンをスキップする。
	StartupOk bool `json:"startupOk"`
}

func (p *Path) AddHistory(h string) {

	newHis := make([]string, 0, 10)
	newHis = append(newHis, h)

	for _, v := range p.Histories {
		if v != h {
			newHis = append(newHis, v)
		}
		if len(newHis) >= 10 {
			break
		}
	}
	p.Histories = newHis
}

type Git struct {
	Branch     string `json:"branch"`
	WorkBranch string `json:"workBranch"`
	Name       string `json:"name"`
	Mail       string `json:"mail"`
	Code       string `json:"code"`
	File       string `json:"file"`
}

type Look struct {
	DarkMode          bool   `json:"darkMode"`
	Theme             string `json:"theme"`
	WholeText         *Font  `json:"whole"`
	TreeNoteNum       int    `json:"treeNoteNum"`
	TreeDisplayMode   string `json:"treeDisplayMode"`
	TreeExpandTargets bool   `json:"treeExpandTargets"`
	// PreviewScrollbar はプレビュー画面のスクロールバーをエディタ画面と同じ見た目にするか。
	// 未設定（既存の setting.json）はデフォルトONとして扱うためポインタで保持する
	PreviewScrollbar *bool   `json:"previewScrollbar,omitempty"`
	Editor           *Editor `json:"editor"`
}

type Editor struct {
	Program         string              `json:"program"`
	Args            string              `json:"args"`
	GitBash         bool                `json:"gitbash"`
	ShowLineNumbers bool                `json:"showLineNumbers"`
	WordWrap        bool                `json:"wordWrap"`
	ShowPreview     bool                `json:"showPreview"`
	AutoComplete    *AutoCompleteConfig `json:"autoComplete,omitempty"`
	TabSize         int                 `json:"tabSize"`
	ThemeFonts      []*ThemeFont        `json:"themeFont"`
}

type AutoCompleteConfig struct {
	Template  bool `json:"template"`
	IdAssist  bool `json:"idAssist"`
	AutoClose bool `json:"autoClose"`
	FuncHint  bool `json:"funcHint"`
	Mermaid   bool `json:"mermaid"`
}

func (e *Editor) UnmarshalJSON(data []byte) error {
	type Alias Editor
	aux := &struct {
		*Alias
		RawAutoComplete json.RawMessage `json:"autoComplete,omitempty"`
	}{Alias: (*Alias)(e)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if len(aux.RawAutoComplete) > 0 {
		var boolVal bool
		if err := json.Unmarshal(aux.RawAutoComplete, &boolVal); err == nil {
			if boolVal {
				e.AutoComplete = defaultAutoCompleteConfig()
			} else {
				e.AutoComplete = &AutoCompleteConfig{}
			}
			return nil
		}
		var cfg AutoCompleteConfig
		if err := json.Unmarshal(aux.RawAutoComplete, &cfg); err == nil {
			e.AutoComplete = &cfg
		}
	}
	return nil
}

func defaultAutoCompleteConfig() *AutoCompleteConfig {
	return &AutoCompleteConfig{
		Template:  true,
		IdAssist:  true,
		AutoClose: true,
		FuncHint:  true,
		Mermaid:   true,
	}
}

type ThemeFont struct {
	Theme string `json:"theme"`
	Font  *Font
}

type Font struct {
	Name            string `json:"name"`
	Color           string `json:"color"`
	BackgroundColor string `json:"backgroundColor"`
	Size            int    `json:"size"`
}

type Vim struct {
	Use      bool `json:"use"`
	OpenWith bool `json:"openWith"`
}

var pSet *Setting

func Get() *Setting {
	var err error
	if pSet == nil {
		pSet, err = load()
		if err != nil {
			pSet = def()
		}
	}

	if pSet.Look == nil {
		ds := def()
		pSet.Look = ds.Look
	}
	if pSet.Look.Editor == nil {
		ds := def()
		pSet.Look.Editor = ds.Look.Editor
	}
	if pSet.Look.Editor.TabSize <= 0 {
		pSet.Look.Editor.TabSize = 4
	}
	if pSet.Look.Editor.AutoComplete == nil {
		pSet.Look.Editor.AutoComplete = defaultAutoCompleteConfig()
	}
	if pSet.Look.PreviewScrollbar == nil {
		pSet.Look.PreviewScrollbar = boolPtr(true)
	}
	if pSet.AllowedCDNs == nil {
		pSet.AllowedCDNs = defaultAllowedCDNs()
	}
	if pSet.AutoSave == nil {
		pSet.AutoSave = def().AutoSave
	}
	if pSet.AutoSave.IntervalMinutes <= 0 {
		pSet.AutoSave.IntervalMinutes = DefaultAutoSaveInterval
	}
	pSet.migrateAgent()
	return pSet
}

func def() *Setting {

	var set Setting
	//位置
	var pos Position
	pos.Left = -9999
	pos.Top = -9999
	pos.Width = 1280
	pos.Height = 768
	pos.MenuWidth = 320
	pos.Splitter = 400

	set.Position = &pos
	//デフォルトのパス
	var path Path
	p := "."
	exe, err := os.Executable()
	if err == nil {
		p = filepath.Dir(exe)
	}
	//新規作成時などのデフォルトパス
	path.Default = p
	//開いた履歴
	path.Histories = make([]string, 0)
	//起動と同時に最終バインダーを開く
	path.RunWithOpen = true
	//起動と同時に最終アイテムを開く
	path.OpenWithItem = false
	set.Path = &path
	//最後に開いていたバインダーを開く

	var look Look
	look.DarkMode = true
	look.Theme = "dark"
	look.TreeDisplayMode = "commit"
	look.PreviewScrollbar = boolPtr(true)

	var darkf Font

	darkf.Name = "Arial"
	darkf.Size = 16
	darkf.Color = "#cccccc"
	darkf.BackgroundColor = "#333333"

	var lightf Font
	lightf.Name = "Arial"
	lightf.Size = 16
	lightf.Color = "#eeeeee"
	lightf.BackgroundColor = "#111111"

	var dtf ThemeFont
	dtf.Theme = "dark"
	dtf.Font = &darkf

	var ltf ThemeFont
	ltf.Theme = "light"
	ltf.Font = &lightf

	var editor Editor
	editor.ShowLineNumbers = true
	editor.WordWrap = true
	editor.ShowPreview = true
	editor.TabSize = 4
	editor.ThemeFonts = append(editor.ThemeFonts, &dtf, &ltf)

	look.Editor = &editor
	set.Look = &look

	//Git設定
	var auth Git
	auth.Branch = "main"

	host, err := os.Hostname()
	if err != nil {
		log.Warnf("os.Hostname() error:\n%+v", err)
		host = "binder"
	}
	auth.WorkBranch = host

	// os/user からユーザ名を取得
	u, err := user.Current()
	if err != nil {
		log.Warnf("user.Current() error:\n%+v", err)
		auth.Name = ""
	} else {
		auth.Name = u.Name
		if auth.Name == "" {
			auth.Name = u.Username
		}
	}

	auth.Mail = "noreply@localhost"
	auth.Code = ""
	auth.File = ""
	set.Git = &auth

	// CDNホワイトリストのデフォルト
	set.AllowedCDNs = defaultAllowedCDNs()

	// 自動保存のデフォルト（間隔30分・閉じる時保存・一覧に戻る時は保存しない）
	set.AutoSave = &AutoSave{
		Enabled:         true,
		IntervalMinutes: DefaultAutoSaveInterval,
		OnClose:         true,
		OnLeave:         false,
		ConfirmOnClose:  false,
	}

	return &set
}

func defaultAllowedCDNs() []string {
	return []string{
		"cdn.jsdelivr.net",
		"cdnjs.cloudflare.com",
		"unpkg.com",
	}
}

func GetFont(theme string) *Font {
	obj := Get()
	tfs := obj.Look.Editor.ThemeFonts
	for _, tf := range tfs {
		if tf.Theme == theme {
			return tf.Font
		}
	}
	return nil
}

func SaveFont(theme string, f *Font) error {
	obj := Get()
	tfs := obj.Look.Editor.ThemeFonts
	for _, tf := range tfs {
		if tf.Theme == theme {
			tf.Font = f
		}
	}
	return obj.save()
}

func GetPath() *Path {
	obj := Get()
	return obj.Path
}

func SaveBasePath(p *Path) error {

	obj := Get()

	obj.Path.Default = p.Default
	obj.Path.RunWithOpen = p.RunWithOpen
	obj.Path.OpenWithItem = p.OpenWithItem

	return obj.save()
}

func GetHistories() []string {
	obj := Get()
	return obj.Path.Histories
}

func SaveHistory(h string) error {
	obj := Get()
	list := []string{h}
	for _, v := range obj.Path.Histories {
		if h != v {
			list = append(list, v)
		}
		if len(list) >= 10 {
			break
		}
	}
	obj.Path.Histories = list
	return obj.save()
}

// SaveStartupOk は StartupOk フラグを保存する。
// 起動時: false（クラッシュ検出用マーク）
// 正常終了時: true（次回起動で自動オープンを許可）
func SaveStartupOk(ok bool) error {
	obj := Get()
	obj.Path.StartupOk = ok
	return obj.save()
}

// MarkStartupOk は StartupOk フラグをメモリ上で true にするだけで保存はしない。
// 直後に走る別の保存（LoadBinder の SaveHistory 等）に相乗りして永続化させることで、
// 余計なファイル書き込みを増やさずに済ませるために使う。
func MarkStartupOk() {
	Get().Path.StartupOk = true
}

func SaveLastData(dataType, id string) error {
	obj := Get()
	obj.Path.LastDataType = dataType
	obj.Path.LastNoteId = id
	return obj.save()
}

func SaveLanguage(lang string) error {
	obj := Get()
	obj.Language = lang
	return obj.save()
}

func GetEditor() *Editor {
	obj := Get()
	return obj.Look.Editor
}

func SaveEditor(e *Editor) error {
	obj := Get()
	obj.Look.Editor.Program = e.Program
	obj.Look.Editor.Args = e.Args
	obj.Look.Editor.GitBash = e.GitBash
	obj.Look.Editor.ShowLineNumbers = e.ShowLineNumbers
	obj.Look.Editor.WordWrap = e.WordWrap
	obj.Look.Editor.ShowPreview = e.ShowPreview
	if e.AutoComplete != nil {
		obj.Look.Editor.AutoComplete = e.AutoComplete
	}
	obj.Look.Editor.TabSize = e.TabSize
	obj.Look.Editor.ThemeFonts = e.ThemeFonts
	return obj.save()
}

func GetGit() *Git {
	obj := Get()
	return obj.Git
}

func SaveGit(g *Git) error {
	obj := Get()
	obj.Git.Branch = g.Branch
	obj.Git.WorkBranch = g.WorkBranch
	obj.Git.Name = g.Name
	obj.Git.Mail = g.Mail
	return obj.save()
}

func GetTreeDisplayMode() string {
	obj := Get()
	mode := obj.Look.TreeDisplayMode
	if mode == "" {
		return "commit"
	}
	return mode
}

func SaveTreeDisplayMode(mode string) error {
	obj := Get()
	obj.Look.TreeDisplayMode = mode
	return obj.save()
}

// GetAutoSave は自動保存設定を返す（nil/不正値は Get() 内で補正済み）。
func GetAutoSave() *AutoSave {
	return Get().AutoSave
}

// SaveAutoSave は自動保存設定を保存する。間隔が0以下の場合はデフォルトに丸める。
func SaveAutoSave(a *AutoSave) error {
	obj := Get()
	interval := a.IntervalMinutes
	if interval <= 0 {
		interval = DefaultAutoSaveInterval
	}
	obj.AutoSave = &AutoSave{
		Enabled:         a.Enabled,
		IntervalMinutes: interval,
		OnClose:         a.OnClose,
		OnLeave:         a.OnLeave,
		ConfirmOnClose:  a.ConfirmOnClose,
	}
	return obj.save()
}

func GetTreeExpandTargets() bool {
	obj := Get()
	return obj.Look.TreeExpandTargets
}

func SaveTreeExpandTargets(v bool) error {
	obj := Get()
	obj.Look.TreeExpandTargets = v
	return obj.save()
}

func boolPtr(v bool) *bool {
	return &v
}

// GetPreviewScrollbar はプレビューのスクロールバーをエディタと同じ見た目にするかを返す。
// 未設定はデフォルトON。
func GetPreviewScrollbar() bool {
	obj := Get()
	if obj.Look.PreviewScrollbar == nil {
		return true
	}
	return *obj.Look.PreviewScrollbar
}

func SavePreviewScrollbar(v bool) error {
	obj := Get()
	obj.Look.PreviewScrollbar = boolPtr(v)
	return obj.save()
}

func SaveTheme(theme string) error {
	obj := Get()
	obj.Look.Theme = theme
	return obj.save()
}

// GetAllowedCDNs はスクリプト読み込みを許可するCDNドメインの一覧を返す。
func GetAllowedCDNs() []string {
	obj := Get()
	return obj.AllowedCDNs
}

// SaveAllowedCDNs はスクリプト読み込みを許可するCDNドメインの一覧を保存する。
func SaveAllowedCDNs(cdns []string) error {
	obj := Get()
	obj.AllowedCDNs = cdns
	return obj.save()
}

// GetAppVersion は setting.json に保存された前回起動時のアプリバージョンを返す。
// 未設定の場合は空文字を返す。
func GetAppVersion() string {
	obj := Get()
	return obj.AppVersion
}

// SaveAppVersion は現在のアプリバージョンを setting.json に保存する。
func SaveAppVersion(ver string) error {
	obj := Get()
	obj.AppVersion = ver
	return obj.save()
}

func SavePosition(pos *Position) error {
	obj := Get()
	obj.Position = pos
	return obj.save()
}

func (s *Setting) save() error {

	// プロセス内の保存を直列化（並行 rename による Windows "Access is denied" 回避）
	saveMu.Lock()
	defer saveMu.Unlock()

	fn := getFilePath()

	data, err := json.Marshal(s)
	if err != nil {
		return xerrors.Errorf("json.Marshal() error: %w", err)
	}

	dir := filepath.Dir(fn)
	tmp, err := os.CreateTemp(dir, "setting-*.json.tmp")
	if err != nil {
		return xerrors.Errorf("os.CreateTemp() error: %w", err)
	}
	tmpName := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return xerrors.Errorf("tmp.Write() error: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return xerrors.Errorf("tmp.Close() error: %w", err)
	}

	// Windows ではウイルス対策・インデクサ等が対象ファイルを一時的にロックして
	// rename が Access denied になることがあるため、数回リトライする。
	var renameErr error
	for i := 0; i < 5; i++ {
		if renameErr = os.Rename(tmpName, fn); renameErr == nil {
			pSet = s
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}

	os.Remove(tmpName)
	return xerrors.Errorf("os.Rename() error: %w", renameErr)
}

func load() (*Setting, error) {

	fn := getFilePath()
	if _, err := os.Stat(fn); err != nil {
		return def(), nil
	}

	data, err := os.ReadFile(fn)
	if err != nil {
		return nil, xerrors.Errorf("os.ReadFile() error: %w", err)
	}

	var obj Setting
	err = json.Unmarshal(data, &obj)
	if err != nil {
		return nil, xerrors.Errorf("json.Unmarshal() error: %w", err)
	}
	return &obj, nil
}

// EnsureDir は ~/.binder ディレクトリと setting.json が存在しない場合に作成する。
func EnsureDir() error {
	dir := DirPath()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return xerrors.Errorf("os.MkdirAll(%s) error: %w", dir, err)
	}

	fn := getFilePath()
	if _, err := os.Stat(fn); err != nil {
		// setting.json が存在しない場合、デフォルト設定で作成
		d := def()
		if err := d.save(); err != nil {
			return xerrors.Errorf("save() error: %w", err)
		}
	}
	return nil
}

func DirPath() string {
	return filepath.Join(Home(), DirName)
}

func getFilePath() string {
	return filepath.Join(DirPath(), SettingsFileName)
}

func Home() string {

	//os/user .Current()が正しい？

	if runtime.GOOS == "windows" {
		return os.Getenv("USERPROFILE")
	}
	return os.Getenv("HOME")
}
