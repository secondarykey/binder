package main

import (
	"embed"
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"binder/api/lite"
	"binder/api/shared"
	"binder/log"
	"binder/settings"
	"binder/setup/defaults"

	"main/ipc"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed version
var ver string

// ビルドのときに -ldflags の -X で埋め込む（build/<OS>/Taskfile.yml が _cmd/build.go ldflags から受け取る）。
// 中身は _cmd/binder/main.go と同じ
var (
	buildVersion string // Dev・Local で使う版。空なら version の版
	buildLabel   string // 版の後ろに「+」で付ける印（Local）
	buildCommit  string // ビルドしたコミット。ログにだけ出す
)

var debug bool
var newWindow bool

func init() {
	flag.BoolVar(&debug, "debug", false, "Launch DevTools")
	flag.BoolVar(&newWindow, "new-window", false, "Skip single-instance check")
}

func main() {

	flag.Parse()
	// 開発中はコンソールにも出す（配る exe は GUI なので標準エラー出力の行き先が無い）
	logs, err := log.Init(log.Options{Dir: log.DefaultDir(), Prefix: log.LiteFilePrefix, Console: isDev, KeepDays: log.DefaultKeepDays, CompressDays: log.DefaultCompressDays})
	if err != nil {
		log.Warnf("ログファイルの初期化に失敗:\n%+v", err)
	}
	defer logs.Close()

	// ~/.binder/ ディレクトリとデフォルトリソースを配置
	if err := settings.EnsureDir(); err != nil {
		log.Warnf("EnsureDir() error:\n%+v", err)
	}
	if err := defaults.Update(); err != nil {
		log.Warnf("defaults.Update() error:\n%+v", err)
	}

	version := strings.TrimSpace(ver)
	if buildVersion != "" {
		version = buildVersion
	}
	// 起動ごとに 1 行は書く（ログファイルを開いたときに古いファイルの片付けが動くので、書かない起動では片付かない）
	log.Noticef("Binder Lite Version: %s", version)
	if buildLabel != "" || buildCommit != "" {
		log.Notice("Binder Lite Build", "label", buildLabel, "commit", buildCommit)
	}

	// 引数にファイルが指定されていれば絶対パスに変換
	var filePaths []string
	if args := flag.Args(); len(args) > 0 {
		filePaths = make([]string, 0, len(args))
		for _, arg := range args {
			absPath, err := filepath.Abs(arg)
			if err == nil {
				filePaths = append(filePaths, absPath)
			} else {
				filePaths = append(filePaths, arg)
			}
		}
	}

	// ファイル指定ありの場合: 既存プロセスがあればそちらで開いて終了
	if !newWindow && len(filePaths) > 0 && ipc.SendToExisting(filePaths) {
		os.Exit(0)
	}

	// 拾われなかった panic をログと同じフォルダに残す（配る exe では標準エラー出力の行き先が無い）。
	// 上の os.Exit では defer が回らず書き出し先が残るので、そのあとで準備する
	crash, previous, err := log.CatchCrash(log.DefaultDir())
	if err != nil {
		log.Warnf("異常終了の記録の準備に失敗（起動は続けます）:\n%+v", err)
	}
	defer crash.Close()
	for _, p := range previous {
		log.Warnf("異常終了の記録があります: %s", p)
	}

	// パイプサーバー起動: 他プロセスからのファイル受信を待機
	var wailsApp *application.App
	win := new(Window)
	ipc.ListenForFiles(func(files []string) {
		if wailsApp == nil {
			return
		}
		for _, f := range files {
			wailsApp.Event.Emit("lite:file:dropped", f)
		}
		// Focus は最小化していれば元に戻してから前面に出す。Restore は最大化も解除してしまうので呼ばない。
		// 前面に出せるのは、送ってきた Lite が許可を渡したとき（ipc.SendToExisting）
		if win.window != nil {
			win.window.Focus()
		}
	})

	// Lite の版は画面に出すだけ（比較に使わない）なので、印も付けて渡す
	shown := version
	if buildLabel != "" {
		shown += "+" + buildLabel
	}
	app := lite.New(shown)
	app.SetInitialFiles(filePaths)

	// i18n 初期化（ウィンドウ作成前に実行）
	liteLang := settings.GetLite().Language
	if err := settings.InitI18n(liteLang); err != nil {
		log.Warnf("settings.InitI18n() error:\n%+v", err)
	}

	win.app = app

	wailsApp = application.New(application.Options{
		Name: settings.T("go.window.lite"),
		// 渡さないと、配る exe では Wails 自身のログ（エラーを含む）が捨てられる
		Logger: slog.Default(),
		Services: []application.Service{
			application.NewService(app),
			application.NewService(win),
			application.NewService(shared.New()),
		},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
		},
	})

	set := settings.GetLite()

	window := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:                  settings.T("go.window.lite"),
		X:                      set.Position.Left,
		Y:                      set.Position.Top,
		Width:                  set.Position.Width,
		Height:                 set.Position.Height,
		MinWidth:               640,
		MinHeight:              400,
		Frameless:              true,
		BackgroundColour:       application.NewRGBA(27, 38, 54, 255),
		URL:                    "/",
		OpenInspectorOnStartup: debug,
		EnableFileDrop:         true,
	})

	// 位置がおかしい場合は中央に設定
	if set.Position.Left < 0 && set.Position.Top < 0 {
		window.Center()
	}

	win.runtime = wailsApp
	win.window = window

	// 言語変更時にウィンドウタイトルを更新
	settings.OnLanguageChange(func(code string) {
		window.SetTitle(settings.T("go.window.lite"))
	})

	// ウィンドウフォーカス: IME リセット用イベントをフロントエンドに通知
	// events.Common.WindowFocus は Windows 実装では emit されないため WindowSetFocus を使う
	window.OnWindowEvent(events.Windows.WindowSetFocus, func(event *application.WindowEvent) {
		wailsApp.Event.Emit("lite:window:focus")
	})

	// ファイルドロップ: ドロップされたファイルをフロントエンドに通知
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		ctx := event.Context()
		files := ctx.DroppedFiles()
		if len(files) == 0 {
			return
		}
		for _, file := range files {
			wailsApp.Event.Emit("lite:file:dropped", file)
		}
	})

	err = wailsApp.Run()
	if err != nil {
		log.Warnf("Run() error:\n%+v", err)
	}
}
