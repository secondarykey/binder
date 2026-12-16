package main

import (
	"binder/api"
	"binder/fs"
	"binder/log"
	"binder/settings"
	"errors"
	"fmt"
	"log/slog"
	filedialog "main/dialog"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"golang.org/x/xerrors"
)

type Window struct {
	app *api.App

	runtime              *application.App
	window               *application.WebviewWindow
	commitWindow         *application.WebviewWindow
	historyWindows       map[string]*application.WebviewWindow // key: typ+":"+id
	overallHistoryWindow *application.WebviewWindow
	previewWindow        *application.WebviewWindow
	syslogWindow         *application.WebviewWindow
	searchWindow         *application.WebviewWindow
	// agentWindow は Binder から頼む会話のウィンドウ。バインダーを開き直しても閉じない（CloseBinderWindows に入れない）
	agentWindow *application.WebviewWindow
}

func NewWindow(app *api.App) *Window {
	var win Window
	win.app = app
	return &win
}

func (win *Window) OpenURL(url string) {
	win.runtime.Browser.OpenURL(url)
}

// CopyToClipboard はテキストを OS のクリップボードにコピーする。
// フロントの navigator.clipboard が使えない・失敗したときの代わり（src/clipboard.js）。
// SetText の戻り値は Windows でだけ失敗を表す（ほかのアプリがクリップボードを開いている間など）。
// Linux の実装は常に true を返すので、失敗しても分からない。
func (win *Window) CopyToClipboard(text string) error {
	if !win.runtime.Clipboard.SetText(text) {
		return errors.New(settings.T("go.error.clipboard"))
	}
	return nil
}

func (r *Window) OpenFileDialog(create bool, defaultDir string) (string, error) {

	dialog := r.runtime.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(create).
		SetTitle(settings.T("go.dialog.selectBinderDir"))
	if defaultDir != "" {
		if _, err := os.Stat(defaultDir); err == nil {
			dialog.SetDirectory(defaultDir)
		}
	}

	// 取り消しは空文字（Windows だけエラーで返るのを揃える）
	result, err := filedialog.Path(dialog.PromptForSingleSelection())
	if err != nil {
		return "", fmt.Errorf("OpenFileDialog() error\n%+v", err)
	}
	return result, nil
}

// SelectFolder はフォルダを 1 つ選ぶダイアログを出す（Binder から頼むときに読ませるフォルダなど）。取り消しは空文字。
func (r *Window) SelectFolder(defaultDir string) (string, error) {
	dialog := r.runtime.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		SetTitle(settings.T("go.dialog.selectFolder"))
	if defaultDir != "" {
		if _, err := os.Stat(defaultDir); err == nil {
			dialog.SetDirectory(defaultDir)
		}
	}
	// 取り消しは空文字（Windows だけエラーで返るのを揃える）
	result, err := filedialog.Path(dialog.PromptForSingleSelection())
	if err != nil {
		return "", fmt.Errorf("SelectFolder() error\n%+v", err)
	}
	return result, nil
}

// SelectFiles はファイルを幾つでも選べるダイアログを出す（AI アシスタントに渡すファイル）。取り消しは空の一覧。
func (r *Window) SelectFiles() ([]string, error) {
	result, err := r.runtime.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		SetTitle(settings.T("go.dialog.selectFile")).
		PromptForMultipleSelection()
	// 取り消しは空の一覧（Windows だけエラーで返るのを揃える。dialog.Path と同じ）
	if filedialog.IsCancelled(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("SelectFiles() error\n%+v", err)
	}
	if result == nil {
		result = []string{}
	}
	return result, nil
}

func (r *Window) OpenFilePicker(name, ptn string) (string, error) {
	// 取り消しは空文字（Windows だけエラーで返るのを揃える）
	result, err := filedialog.Path(r.runtime.Dialog.OpenFile().
		SetTitle(settings.T("go.dialog.selectFile")).
		AddFilter(name, ptn).
		PromptForSingleSelection())
	if err != nil {
		return "", fmt.Errorf("OpenFilePicker() error\n%+v", err)
	}
	return result, nil
}

func (win *Window) mainScreen() *application.Screen {
	if win.window == nil {
		log.Debug("mainScreen: window is nil")
		return nil
	}
	s, err := win.window.GetScreen()
	if err != nil {
		log.Debugf("mainScreen: GetScreen error: %+v", err)
		return nil
	}
	if s == nil {
		log.Debug("mainScreen: screen is nil")
		return nil
	}
	log.Debugf("mainScreen: id=%s name=%s workArea=%+v", s.ID, s.Name, s.WorkArea)
	return s
}

func (win *Window) WindowSize() (int, int) {
	return win.window.Size()
}

func (r *Window) WindowPosition() (int, int) {
	return r.window.Position()
}

func (r *Window) OpenHistoryWindow(typ, id, name string) error {
	key := typ + ":" + id

	if r.historyWindows == nil {
		r.historyWindows = make(map[string]*application.WebviewWindow)
	}

	// 既に開いていれば前面に出すだけ
	if w, ok := r.historyWindows[key]; ok {
		w.Focus()
		return nil
	}

	w := r.runtime.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            settings.T("go.window.history"),
		Width:            900,
		Height:           600,
		MinWidth:         600,
		MinHeight:        400,
		Frameless:        true,
		BackgroundColour: application.NewRGBA(27, 38, 54, 255),
		URL:              "/?history=1&type=" + typ + "&id=" + id + "&name=" + url.QueryEscape(name),
		Screen:           r.mainScreen(),
	})

	r.historyWindows[key] = w

	// ウィンドウが閉じられたらリセット
	w.OnWindowEvent(events.Common.WindowClosing, func(event *application.WindowEvent) {
		delete(r.historyWindows, key)
	})

	return nil
}

func (r *Window) OpenOverallHistoryWindow(binderPath string) error {
	// 既に開いていれば前面に出すだけ
	if r.overallHistoryWindow != nil {
		r.overallHistoryWindow.Focus()
		return nil
	}

	windowURL := "/?overallHistory=1"
	if binderPath != "" {
		windowURL += "&binderPath=" + url.QueryEscape(binderPath)
	}

	w := r.runtime.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            settings.T("go.window.overallHistory"),
		Width:            1000,
		Height:           600,
		MinWidth:         700,
		MinHeight:        400,
		Frameless:        true,
		BackgroundColour: application.NewRGBA(27, 38, 54, 255),
		URL:              windowURL,
		Screen:           r.mainScreen(),
	})

	r.overallHistoryWindow = w

	// ウィンドウが閉じられたらリセット
	w.OnWindowEvent(events.Common.WindowClosing, func(event *application.WindowEvent) {
		r.overallHistoryWindow = nil
	})

	return nil
}

func (r *Window) OpenPreviewWindow(typ, id, name string) error {
	// 既に開いていれば前面に出すだけ
	if r.previewWindow != nil {
		r.previewWindow.Focus()
		return nil
	}

	w := r.runtime.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            settings.T("go.window.preview"),
		Width:            800,
		Height:           600,
		MinWidth:         480,
		MinHeight:        320,
		Frameless:        true,
		BackgroundColour: application.NewRGBA(27, 38, 54, 255),
		URL:              "/?preview=1&type=" + typ + "&id=" + id + "&name=" + url.QueryEscape(name),
		Screen:           r.mainScreen(),
	})

	r.previewWindow = w

	// ウィンドウが閉じられたらリセット
	w.OnWindowEvent(events.Common.WindowClosing, func(event *application.WindowEvent) {
		r.previewWindow = nil
	})

	return nil
}

// setting.go
func (win *Window) SavePosition() error {

	w, h := win.window.Size()
	x, y := win.window.Position()

	log.Debugf("SavePosition: x=%d y=%d w=%d h=%d", x, y, w, h)

	cur := settings.Get().Position
	var pos settings.Position

	pos.Left = x
	pos.Top = y
	pos.Width = w
	pos.Height = h
	pos.MenuWidth = cur.MenuWidth
	pos.Splitter = cur.Splitter

	err := win.app.SavePosition(&pos)
	if err != nil {
		log.PrintStackTrace(err)
		return fmt.Errorf("SaveSetting() error:\n%+v", err)
	}

	return nil
}

func (win *Window) SelectDirectory(create bool) (string, error) {
	defer log.PrintTrace(log.Func("SelectDirectory()"))

	s := settings.Get()
	dir, err := win.OpenFileDialog(create, s.Path.Default)
	if err != nil {
		log.PrintStackTrace(err)
		return "", fmt.Errorf("SelectDirectory() error\n%+v", err)
	}
	return dir, nil
}

func (win *Window) SelectFile(name string, ptn string) (string, error) {
	defer log.PrintTrace(log.Func("SelectFile()"))

	selection, err := win.OpenFilePicker(name, ptn)
	if err != nil {
		log.PrintStackTrace(err)
		return "", fmt.Errorf("SelectFile() error\n%+v", err)
	}
	return selection, nil
}

// SelectFileContent はファイル選択ダイアログを表示し、選択されたファイルの内容をテキストとして返す。
func (win *Window) SelectFileContent(name string, ptn string) (string, error) {
	defer log.PrintTrace(log.Func("SelectFileContent()"))

	selection, err := win.OpenFilePicker(name, ptn)
	if err != nil {
		log.PrintStackTrace(err)
		return "", fmt.Errorf("SelectFileContent() error\n%+v", err)
	}
	if selection == "" {
		return "", nil
	}

	data, err := os.ReadFile(selection)
	if err != nil {
		return "", fmt.Errorf("ReadFile() error\n%+v", err)
	}
	return string(data), nil
}

// JSFileInfo はJSファイルの名前と内容を保持する。
type JSFileInfo struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// SelectJSFile はJSファイル選択ダイアログを表示し、ファイル名（拡張子なし）と内容を返す。
// キャンセル時は nil を返す。
func (win *Window) SelectJSFile() (*JSFileInfo, error) {
	defer log.PrintTrace(log.Func("SelectJSFile()"))

	selection, err := win.OpenFilePicker(settings.T("go.filter.javascript"), "*.js")
	if err != nil {
		log.PrintStackTrace(err)
		return nil, fmt.Errorf("SelectJSFile() error\n%+v", err)
	}
	if selection == "" {
		return nil, nil
	}

	data, err := os.ReadFile(selection)
	if err != nil {
		return nil, fmt.Errorf("ReadFile() error\n%+v", err)
	}

	base := fs.BaseWithoutExt(selection)
	return &JSFileInfo{Name: base, Content: string(data)}, nil
}

func (win *Window) OpenBinderSite() error {
	defer log.PrintTrace(log.Func("OpenBinderSite()"))

	address, _ := win.app.Address()
	win.runtime.Browser.OpenURL(address)

	return nil
}

const (
	editorFileMark     = "{file}"
	editorBashFileMark = "{bfile}"
)

func (win *Window) RunEditor(mode, id string) error {
	defer log.PrintTrace(log.Func("RunEditor()", mode, id))

	editor := settings.GetEditor()
	program := editor.Program
	argsStr := editor.Args

	fn := win.app.GetFullPath(mode, id)
	log.Info("RunEditor() open", "path", fn)

	ch, err := runEditor(program, argsStr, fn)
	if err != nil {
		return xerrors.Errorf("runEditor() error: %w", err)
	}

	err = <-ch
	if err != nil {
		return xerrors.Errorf("editor channel error: %w", err)
	}
	return nil
}

func runEditor(program, argsStr, fn string) (chan error, error) {

	if program == "" {
		return nil, xerrors.Errorf("editor program is not set")
	}

	if argsStr == "" {
		argsStr = editorFileMark
	}

	// {bfile} がある場合は GitBash 形式のパスに変換して置換
	bashFn := fs.ToGitBash(fn)

	// 引数をダブルクォート考慮で分割し、{file}/{bfile} を実パスに置換
	tokens := splitDQSpace(argsStr)
	fm := false
	var args []string
	for _, token := range tokens {
		if strings.Contains(token, editorBashFileMark) {
			token = strings.ReplaceAll(token, editorBashFileMark, bashFn)
			fm = true
		}
		if strings.Contains(token, editorFileMark) {
			token = strings.ReplaceAll(token, editorFileMark, fn)
			fm = true
		}
		args = append(args, token)
	}

	if !fm {
		return nil, xerrors.Errorf("file mark[%s] error", editorFileMark)
	}

	exe := exec.Command(program, args...)
	err := exe.Start()
	if err != nil {
		return nil, xerrors.Errorf("command start error: %w", err)
	}

	ch := make(chan error)
	go func(ch chan error) {
		err := exe.Wait()
		ch <- err
	}(ch)

	return ch, nil
}

// splitDQSpace はダブルコーテーション込のスペース区切りを行う
func splitDQSpace(v string) []string {

	// ダブルコーテーションで分割
	parts := strings.Split(v, "\"")
	var result []string

	for i, part := range parts {
		if i%2 == 0 {
			// ダブルコーテーション外の部分をスペースで分割
			words := strings.Fields(part)
			result = append(result, words...)
		} else {
			// ダブルコーテーション内の部分をそのまま追加
			result = append(result, part)
		}
	}

	return result
}

// DownloadDocs はdocsディレクトリをZIPファイルとしてダウンロードする。
// 保存先ダイアログを表示し、選択されたパスにZIPを書き出す。
func (win *Window) DownloadDocs() error {
	defer log.PrintTrace(log.Func("DownloadDocs()"))

	savePath, err := win.downloadSaveDialog("_docs")
	if err != nil {
		return err
	}
	if savePath == "" {
		return nil
	}

	err = win.app.DownloadDocs(savePath)
	if err != nil {
		log.PrintStackTrace(err)
		return fmt.Errorf("DownloadDocs() error\n%+v", err)
	}

	return nil
}

// DownloadNote はノートを自己完結したZIPとしてダウンロードする。
// 保存先ダイアログを表示し、選択されたパスにZIPを書き出す。
func (win *Window) DownloadNote(noteId string, text string, markedHTML string, diagramSVGs map[string]string) error {
	defer log.PrintTrace(log.Func("DownloadNote()"))

	savePath, err := win.downloadSaveDialog("_note")
	if err != nil {
		return err
	}
	if savePath == "" {
		return nil
	}

	err = win.app.DownloadNote(noteId, text, markedHTML, diagramSVGs, savePath)
	if err != nil {
		log.PrintStackTrace(err)
		return fmt.Errorf("DownloadNote() error\n%+v", err)
	}

	return nil
}

// DownloadAll はバインダー全体をZIPファイルとしてダウンロードする。
// 保存先ダイアログを表示し、選択されたパスにZIPを書き出す。
func (win *Window) DownloadAll() error {
	defer log.PrintTrace(log.Func("DownloadAll()"))

	savePath, err := win.downloadSaveDialog("")
	if err != nil {
		return err
	}
	if savePath == "" {
		return nil
	}

	err = win.app.DownloadAll(savePath)
	if err != nil {
		log.PrintStackTrace(err)
		return fmt.Errorf("DownloadAll() error\n%+v", err)
	}

	return nil
}

// downloadSaveDialog はダウンロード用の保存先ダイアログを表示し、保存パスを返す。
// suffix はファイル名のバインダー名の後に付加する文字列（例: "_docs"）。
func (win *Window) downloadSaveDialog(suffix string) (string, error) {

	// バインダー名を取得してファイル名を生成
	name, err := win.app.GetBinderName()
	if err != nil {
		log.PrintStackTrace(err)
		return "", fmt.Errorf("GetBinderName() error\n%+v", err)
	}

	// yyyyMMddHHmmss_{バインダー名}{suffix}.zip
	now := time.Now().Format("20060102150405")
	defaultName := fmt.Sprintf("%s_%s%s.zip", now, name, suffix)

	// 保存先ダイアログを表示（取り消しは空文字）
	savePath, err := filedialog.Path(win.runtime.Dialog.SaveFile().
		SetButtonText(settings.T("go.dialog.save")).
		AddFilter(settings.T("go.filter.zip"), "*.zip").
		SetFilename(defaultName).
		PromptForSingleSelection())
	if err != nil {
		log.PrintStackTrace(err)
		return "", fmt.Errorf("SaveFile dialog error\n%+v", err)
	}

	return savePath, nil
}

func (r *Window) OpenSyslogWindow() error {
	// 既に開いていれば前面に出すだけ
	if r.syslogWindow != nil {
		r.syslogWindow.Focus()
		return nil
	}

	w := r.runtime.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            settings.T("go.window.syslog"),
		Width:            900,
		Height:           500,
		MinWidth:         600,
		MinHeight:        320,
		Frameless:        true,
		BackgroundColour: application.NewRGBA(27, 38, 54, 255),
		URL:              "/?syslog=1",
		Screen:           r.mainScreen(),
	})

	r.syslogWindow = w

	w.OnWindowEvent(events.Common.WindowClosing, func(event *application.WindowEvent) {
		r.syslogWindow = nil
	})

	return nil
}

// OpenSearchWindow はバインダー全体検索ウィンドウを開く。
// 既に開いていれば前面に出す。
func (r *Window) OpenSearchWindow() error {
	if r.searchWindow != nil {
		r.searchWindow.Focus()
		return nil
	}

	w := r.runtime.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            settings.T("go.window.search"),
		Width:            700,
		Height:           46,
		MinWidth:         500,
		MinHeight:        46,
		Frameless:        true,
		AlwaysOnTop:      true,
		BackgroundColour: application.NewRGBA(27, 38, 54, 255),
		URL:              "/?search=1",
		Screen:           r.mainScreen(),
	})

	r.searchWindow = w
	w.SetAlwaysOnTop(true)
	r.runtime.Event.Emit("binder:search:open")

	w.OnWindowEvent(events.Common.WindowClosing, func(event *application.WindowEvent) {
		r.searchWindow = nil
		r.runtime.Event.Emit("binder:search:close")
	})

	return nil
}

// OpenSearchWindowWithQuery はクエリを初期値としてバインダー全体検索ウィンドウを開く。
// 既に開いていればクエリをイベントで送信して前面に出す。
func (r *Window) OpenSearchWindowWithQuery(query string) error {
	if r.searchWindow != nil {
		r.runtime.Event.Emit("binder:search:query", query)
		r.searchWindow.Focus()
		return nil
	}

	w := r.runtime.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            settings.T("go.window.search"),
		Width:            700,
		Height:           46,
		MinWidth:         500,
		MinHeight:        46,
		Frameless:        true,
		AlwaysOnTop:      true,
		BackgroundColour: application.NewRGBA(27, 38, 54, 255),
		URL:              "/?search=1&q=" + url.QueryEscape(query),
		Screen:           r.mainScreen(),
	})

	r.searchWindow = w
	w.SetAlwaysOnTop(true)
	r.runtime.Event.Emit("binder:search:open")

	w.OnWindowEvent(events.Common.WindowClosing, func(event *application.WindowEvent) {
		r.searchWindow = nil
		r.runtime.Event.Emit("binder:search:close")
	})

	return nil
}

// OpenAgentWindow は Binder から頼む会話のウィンドウを開く（_docs/ai-editing.md の「Binder から頼む」）。既に開いていれば前面に出す。
//
// 会話の間、メインウィンドウはバインダーを読み取り専用で開き直す。開き直すたびに CloseBinderWindows が呼ばれるので、
// このウィンドウはそこで閉じない。別のバインダーへ移るときは、メインウィンドウが CloseAgentWindow を呼ぶ。
// 閉じたら、動いているエージェントを止め、メインウィンドウへ binder:agent:closed を送る（書ける形で開き直す）。
func (r *Window) OpenAgentWindow() error {
	if r.agentWindow != nil {
		r.agentWindow.Focus()
		return nil
	}

	w := r.runtime.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     settings.T("go.window.agent"),
		Width:     520,
		Height:    700,
		MinWidth:  360,
		MinHeight: 400,
		Frameless: true,
		// メインウィンドウで変更を見ながら話すので、最初から前面に固定する（画面の固定のボタンで外せる）
		AlwaysOnTop:      true,
		BackgroundColour: application.NewRGBA(27, 38, 54, 255),
		URL:              "/?agent=1",
		Screen:           r.mainScreen(),
		// 会話のウィンドウに落としたファイルを AI アシスタントに渡す（data-file-drop-target の上に落としたものだけ）
		EnableFileDrop: true,
	})

	r.agentWindow = w
	w.SetAlwaysOnTop(true)

	// 前面に戻ったときに知らせる（IME の状態を戻すため。メインウィンドウの binder:window:focus と同じ。main.go）。
	// メインウィンドウのエディタが反応しないよう、別の名前で送る
	w.OnWindowEvent(events.Windows.WindowSetFocus, func(event *application.WindowEvent) {
		r.runtime.Event.Emit("binder:agent:focus")
	})

	// 落としたファイルのパスを会話の画面へ送る。写すのは画面が AttachAgentFiles で行う（送る前に外せるように、画面が並べて持つ）
	w.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		files := event.Context().DroppedFiles()
		if len(files) == 0 {
			return
		}
		r.runtime.Event.Emit("binder:agent:files", files)
	})

	w.OnWindowEvent(events.Common.WindowClosing, func(event *application.WindowEvent) {
		r.agentWindow = nil
		if err := r.app.StopAgent(); err != nil {
			log.Warnf("StopAgent() error:\n%+v", err)
		}
		r.runtime.Event.Emit("binder:agent:closed")
	})

	return nil
}

// CloseAgentWindow は会話のウィンドウを閉じる（別のバインダーへ移る・一覧へ戻るとき）。開いていなければ何もしない。
func (r *Window) CloseAgentWindow() {
	if r.agentWindow != nil {
		r.agentWindow.Close()
	}
}

// CloseBinderWindows はバインダー切り替え時に関連ウィンドウを閉じる。
// システムログウィンドウはバインダー非依存のため閉じない。
func (r *Window) CloseBinderWindows() {
	if r.searchWindow != nil {
		r.searchWindow.Close()
		r.searchWindow = nil
	}
	if r.previewWindow != nil {
		r.previewWindow.Close()
		r.previewWindow = nil
	}
	if r.overallHistoryWindow != nil {
		r.overallHistoryWindow.Close()
		r.overallHistoryWindow = nil
	}
	for key, w := range r.historyWindows {
		w.Close()
		delete(r.historyWindows, key)
	}
}

// SetLogLevel はログレベルを動的に変更する。
func (r *Window) SetLogLevel(level int) {
	log.SetLevel(slog.Level(level))
}

// GetLogLevel は現在のログレベルを返す。
func (r *Window) GetLogLevel() int {
	return int(log.GetLevel())
}

// ReadLogTail はログファイルの末尾を読み取って返す。
// offset が指定された場合、そのバイト位置以降の新しい内容のみを返す。
func (r *Window) ReadLogTail(offset int64) (map[string]interface{}, error) {
	path := log.Path()
	if path == "" {
		return map[string]interface{}{
			"content": "",
			"offset":  int64(0),
		}, nil
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("ReadLogTail() open error: %+v", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("ReadLogTail() stat error: %+v", err)
	}

	size := info.Size()

	// 初回呼び出し（offset=0）: 末尾から最大 64KB を読む
	if offset <= 0 {
		readStart := size - 64*1024
		if readStart < 0 {
			readStart = 0
		}
		buf := make([]byte, size-readStart)
		_, err = f.ReadAt(buf, readStart)
		if err != nil {
			return nil, fmt.Errorf("ReadLogTail() read error: %+v", err)
		}
		return map[string]interface{}{
			"content": string(buf),
			"offset":  size,
		}, nil
	}

	// 日付が変わってファイルが切り替わると、前のファイルの offset が今のサイズを超える。
	// そのときは新しいファイルの先頭から読む
	if offset > size {
		offset = 0
	}

	// 差分読み取り
	if offset == size {
		return map[string]interface{}{
			"content": "",
			"offset":  size,
		}, nil
	}

	buf := make([]byte, size-offset)
	_, err = f.ReadAt(buf, offset)
	if err != nil {
		return nil, fmt.Errorf("ReadLogTail() read error: %+v", err)
	}
	return map[string]interface{}{
		"content": string(buf),
		"offset":  size,
	}, nil
}

// UpdateWindowTitles は開いているサブウィンドウのタイトルを現在の言語で更新する。
func (win *Window) UpdateWindowTitles() {
	if win.syslogWindow != nil {
		win.syslogWindow.SetTitle(settings.T("go.window.syslog"))
	}
	if win.previewWindow != nil {
		win.previewWindow.SetTitle(settings.T("go.window.preview"))
	}
	if win.overallHistoryWindow != nil {
		win.overallHistoryWindow.SetTitle(settings.T("go.window.overallHistory"))
	}
	if win.searchWindow != nil {
		win.searchWindow.SetTitle(settings.T("go.window.search"))
	}
	if win.agentWindow != nil {
		win.agentWindow.SetTitle(settings.T("go.window.agent"))
	}
	for _, w := range win.historyWindows {
		w.SetTitle(settings.T("go.window.history"))
	}
}

func (win *Window) Terminate() bool {

	//TODO ログに出力
	err := win.SavePosition()
	if err != nil {
	}

	// 閉じる時の自動保存はバインダーを閉じる前に行う。
	// CloseBinder() 後は app.current が nil になり保存できないため順序が重要。
	win.autoSaveOnClose()

	// Binder から頼んでいる途中なら止める（CLI と binder-mcp を残さない）
	if err := win.app.StopAgent(); err != nil {
		log.Warnf("StopAgent() error:\n%+v", err)
	}

	err = win.app.CloseBinder()
	if err != nil {
	}

	win.runtime.Quit()
	return false
}

// autoSaveOnClose は設定で「閉じる時に保存」が有効な場合、変更のある全エンティティを
// 同期コミットする。バインダー未オープン時・変更なし時は何もしない。
// アプリ内の終了ボタン（Terminate）と OS レベルのウィンドウクローズ（WindowClosing）の
// 両方から呼ばれる。二重に呼ばれても2回目は変更なしで no-op になる。
func (win *Window) autoSaveOnClose() {
	as := settings.GetAutoSave()
	// 確認モード時は静かな保存をしない。
	// アプリ内の閉じる操作はフロントのコミットモーダルで処理され、
	// OSクローズ（Alt+F4・シャットダウン等）はモーダルを出せないため何もせず閉じる。
	if as.ConfirmOnClose {
		return
	}
	if !as.OnClose {
		return
	}
	n, err := win.app.AutoSave()
	if err != nil {
		log.Warnf("AutoSave on close error:\n%+v", err)
		return
	}
	if n > 0 {
		log.Infof("AutoSave on close: %d files committed", n)
	}
}
