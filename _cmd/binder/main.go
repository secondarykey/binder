package main

import (
	"embed"
	"flag"
	"log/slog"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"binder"
	"binder/api"
	"binder/api/json"
	"binder/api/shared"
	"binder/log"
	"binder/settings"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed version
var ver string

// ビルドのときに -ldflags の -X で埋め込む（build/<OS>/Taskfile.yml が _cmd/build.go ldflags から受け取る）
var (
	// buildVersion は Dev・Local で使う版（リリース済みの版のままなら patch を 1 つ上げたもの）。空なら version の版
	buildVersion string
	// buildLabel は版の後ろに「+」で付ける印（Local）
	buildLabel string
	// buildCommit はビルドしたコミット。ログにだけ出す（Dev は今のソースなので埋め込まない）
	buildCommit string
)

var resetPosition bool
var safe bool
var debug bool

// wailsSearchEmitter は api.SearchEmitter を Wails イベントで実装する
type wailsSearchEmitter struct {
	app *application.App
}

func (e *wailsSearchEmitter) EmitResult(result binder.SearchResult) {
	e.app.Event.Emit("binder:search:result", result)
}

func (e *wailsSearchEmitter) EmitDone() {
	e.app.Event.Emit("binder:search:done")
}

// wailsPublishEmitter は api.PublishEmitter を Wails イベントで実装する
type wailsPublishEmitter struct {
	app *application.App
}

func (e *wailsPublishEmitter) EmitPublishProgress(p *json.PublishProgress) {
	e.app.Event.Emit("binder:publish:progress", p)
}

func init() {
	flag.BoolVar(&resetPosition, "reset-position", false, "Windows Position reset")
	flag.BoolVar(&safe, "safe", false, "Prevent files from opening automatically.")
	flag.BoolVar(&debug, "debug", false, "Launch DevTools")
}

func main() {

	flag.Parse()
	// 開発中はコンソールにも出す（配る exe は GUI なので標準エラー出力の行き先が無い）
	logs, err := log.Init(log.Options{Dir: log.DefaultDir(), Prefix: log.FilePrefix, Console: isDev, KeepDays: log.DefaultKeepDays, CompressDays: log.DefaultCompressDays})
	if err != nil {
		log.Warnf("ログファイルの初期化に失敗:\n%+v", err)
	}
	defer logs.Close()
	// -debug なら Debug、開発中は Info（Wails の起動のログから残す）
	if debug {
		log.SetLevel(log.LevelDebug)
	} else if isDev {
		log.SetLevel(log.LevelInfo)
	}

	// 拾われなかった panic をログと同じフォルダに残す（配る exe では標準エラー出力の行き先が無い）
	crash, previous, err := log.CatchCrash(log.DefaultDir())
	if err != nil {
		log.Warnf("異常終了の記録の準備に失敗（起動は続けます）:\n%+v", err)
	}
	defer crash.Close()
	for _, p := range previous {
		log.Warnf("異常終了の記録があります: %s", p)
	}

	v := strings.TrimSpace(ver)
	if buildVersion != "" {
		v = buildVersion
	}
	app := api.New(v)
	app.SetBuildLabel(buildLabel)
	if buildLabel != "" || buildCommit != "" {
		log.Notice("Binder Build", "label", buildLabel, "commit", buildCommit)
	}
	win := NewWindow(app)

	// 1. アプリケーション作成
	// wails3 に依存するサービスはWindowに設定する
	wailsApp := application.New(application.Options{
		Name: "Binder",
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
		// 構造化エラー（api.MessageError）を envelope の cause に載せる
		MarshalError: api.MarshalError,
	})

	// 開発モード（isDev は Wails の Env.Info().Debug と同じく production ビルドタグで決まる）
	app.SetDevMode(isDev)

	// 2. セットアップ（devMode 判定後に実行し、アプリバージョンアップ処理を含む）
	// 失敗しても起動は続ける（Setup はエラーのときも設定を返す）
	set, err := app.Setup()
	if err != nil {
		log.PrintStackTrace(err)
	}
	if set == nil {
		set = settings.Get()
	}

	// i18n 初期化（ウィンドウ作成前に実行）
	if err := settings.InitI18n(set.Language); err != nil {
		log.Warnf("settings.InitI18n() error:\n%+v", err)
	}

	// セーフモードまたは前回クラッシュ検出時は、今セッションの自動オープンをオフにする。
	// RunWithOpen 自体は setting.json に保存しない（次回以降の設定は保持する）。
	if safe || !set.Path.StartupOk {
		set.Path.RunWithOpen = false
	}

	// 起動中フラグを false に設定して保存（正常終了しなかった場合のクラッシュ検出用）。
	// アプリが正常終了したときに true に書き戻す。
	if err := settings.SaveStartupOk(false); err != nil {
		log.Warnf("SaveStartupOk(false) error:\n%+v", err)
	}

	// 3. ウィンドウ作成
	// InitialPosition のデフォルトは WindowCentered(0) なので、
	// 保存位置を使う場合は WindowXY を明示的に指定する必要がある。
	initialPos := application.WindowCentered
	if !set.IsDefault() && !resetPosition {
		initialPos = application.WindowXY
	}

	window := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:                  settings.T("go.window.main"),
		InitialPosition:        initialPos,
		X:                      set.Position.Left,
		Y:                      set.Position.Top,
		Width:                  set.Position.Width,
		Height:                 set.Position.Height,
		MinWidth:               480,
		MinHeight:              320,
		Frameless:              true,
		BackgroundColour:       application.NewRGBA(27, 38, 54, 255),
		URL:                    "/",
		OpenInspectorOnStartup: debug,
		EnableFileDrop:         true,
	})

	// 保存位置が画面外の場合（モニター変更等）は中央配置にフォールバック
	if initialPos == application.WindowXY {
		window.OnWindowEvent(events.Common.WindowRuntimeReady, func(event *application.WindowEvent) {
			if !isPositionOnScreen(wailsApp, set.Position.Left, set.Position.Top) {
				log.Debugf("saved position left=%d top=%d is off-screen, centering",
					set.Position.Left, set.Position.Top)
				window.Center()
			}
		})
	}

	// 4. Wails ランタイムを注入して起動処理を実行
	win.runtime = wailsApp
	win.window = window

	// 検索イベントエミッターを設定
	app.SearchEmitter = &wailsSearchEmitter{app: wailsApp}
	app.PublishEmitter = &wailsPublishEmitter{app: wailsApp}
	// バインダー切り替え時にウィンドウを閉じる
	app.WindowCloser = win

	// 言語変更時にウィンドウタイトルを更新
	settings.OnLanguageChange(func(code string) {
		window.SetTitle(settings.T("go.window.main"))
		win.UpdateWindowTitles()
	})

	// OS レベルのウィンドウクローズ（Alt+F4・タスクバー等）での自動保存。
	// アプリ内の終了ボタンは Window.Terminate() が autoSaveOnClose() を呼ぶため、
	// ここは Terminate を経由しない閉じ方をカバーする。win.autoSaveOnClose() は
	// バインダー未オープン時・変更なし時は何もしないので二重呼び出しも安全。
	window.OnWindowEvent(events.Common.WindowClosing, func(event *application.WindowEvent) {
		win.autoSaveOnClose()
		// Binder から頼んでいる途中なら止める（CLI と binder-mcp を残さない）
		if err := app.StopAgent(); err != nil {
			log.Warnf("StopAgent() error:\n%+v", err)
		}
	})

	// ウィンドウフォーカス取得時にフロントエンドへ通知（IME コンテキストリセット用）
	// events.Common.WindowFocus は Windows 実装では emit されない（WM_SETFOCUS は
	// events.Windows.WindowSetFocus を emit する）ため、正しいイベントを使う。
	window.OnWindowEvent(events.Windows.WindowSetFocus, func(event *application.WindowEvent) {
		wailsApp.Event.Emit("binder:window:focus")
	})

	// 外部ファイルドロップ: OS からのファイルドロップを Wails ネイティブイベントで処理する。
	// EnableFileDrop: true が前提。Wails runtime (window.ts) が drop を補足し、
	// Go 側の WindowFilesDropped イベントとして通知する。
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		ctx := event.Context()
		files := ctx.DroppedFiles()
		details := ctx.DropTargetDetails()

		if len(files) == 0 || details == nil {
			return
		}

		nodeId, hasId := details.Attributes["data-wails-node-id"]
		nodeType := details.Attributes["data-wails-node-type"]

		if !hasId || nodeId == "" {
			return
		}

		if nodeType != "note" {
			wailsApp.Event.Emit("binder:error", settings.T("go.error.assetsNoteOnly"))
			return
		}

		assets, err := app.ImportLocalFiles(nodeId, files)
		if err != nil {
			log.PrintStackTrace(err)
			wailsApp.Event.Emit("binder:error", err.Error())
		}
		if len(assets) == 0 {
			return
		}

		// エディタへのドロップ: 登録したアセットの参照をエディタに挿入させる
		if details.Attributes["data-wails-drop-kind"] == "editor" {
			wailsApp.Event.Emit("binder:filedrop:editor", map[string]any{
				"nodeId": nodeId,
				"assets": assets,
			})
		}
		wailsApp.Event.Emit("binder:filedrop:done")
	})

	// 5. 実行
	err = wailsApp.Run()
	if err != nil {
		log.Warnf("Run() error:\n%+v", err)
	}

	// OS のウィンドウクローズ（× ボタン・Alt+F4）は Terminate を通らず CloseBinder が呼ばれないため、
	// ここで閉じて「開いている」印（fs/openmark.go）を消す。ウィンドウはもう無いので閉じる対象から外す。
	// Terminate 経由なら既に閉じていて何もしない
	app.WindowCloser = nil
	if err := app.CloseBinder(); err != nil {
		log.Warnf("CloseBinder() error:\n%+v", err)
	}

	// wailsApp.Run() が正常リターンした = 正常終了。
	// 次回起動で自動オープンが動くよう StartupOk を true に戻す。
	// バインダーを開いた場合は LoadBinder() 内で既に true 保存済みだが、
	// バインダーを開かずに正常終了したセッションをここでカバーする。
	if err := settings.SaveStartupOk(true); err != nil {
		log.Warnf("SaveStartupOk(true) error:\n%+v", err)
	}
}

// isPositionOnScreen は指定座標がいずれかの画面の作業領域内にあるかを判定する。
// ウィンドウの左上隅がどの画面にも含まれない場合は false を返す。
func isPositionOnScreen(app *application.App, x, y int) bool {
	screens := app.Screen.GetAll()
	if len(screens) == 0 {
		return true
	}
	for _, s := range screens {
		wa := s.WorkArea
		if x >= wa.X && x < wa.X+wa.Width && y >= wa.Y && y < wa.Y+wa.Height {
			return true
		}
	}
	return false
}
