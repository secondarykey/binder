// binder-mcp は、バインダーを MCP（Model Context Protocol）のサーバとしてエージェントに見せる exe
// （_docs/ai-editing.md の「MCP サーバにする場合」）。
//
// aibow・Claude Desktop・Claude Code などのエージェントが子プロセスとして起動し、標準入出力でつなぐ（stdio）。
// エージェントはスキルを読まずに、ツールを呼んでバインダーを読み書きする。ツールの中身は mcptool（ルート）。
//
//	binder-mcp [-binder <バインダーのパス>]
//
// -binder は既定のバインダー（ツールで binder を省いたときに使う）。無くても、ツールの引数で指定できる。
//
// 標準出力はプロトコル専用。ログはファイル（binder/log。Binder と同じフォルダ）にだけ書く。
package main

import (
	"binder/fs"
	"binder/log"
	"binder/mcptool"

	"context"
	_ "embed"
	"flag"
	"os"
	"os/signal"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// version はこの exe の版。Binder・Lite と同じ番号で、_cmd/build.go の versionup が一緒に書き換える
//
//go:embed version
var ver string

// ビルドのときに -ldflags の -X で埋め込む（Taskfile.yml が _cmd/build.go ldflags から受け取る）。
// 中身は _cmd/binder/main.go と同じ
var (
	buildVersion string // Local で使う版。空なら version の版
	buildLabel   string // 版の後ろに「+」で付ける印（Local）。エージェントに見せる版にだけ付ける
	buildCommit  string // ビルドしたコミット。ログにだけ出す
)

func main() {
	os.Exit(run())
}

func run() int {

	var defaultBinder string
	var debug bool
	flag.StringVar(&defaultBinder, "binder", "", "default binder (the folder with binder.json)")
	flag.BoolVar(&debug, "debug", false, "log at debug level")
	flag.Parse()

	// 標準出力はプロトコルが使うので、ログはファイルにだけ書く（Console は立てない）
	logs, err := log.Init(log.Options{Dir: log.DefaultDir(), Prefix: log.MCPFilePrefix, KeepDays: log.DefaultKeepDays, CompressDays: log.DefaultCompressDays})
	if err != nil {
		log.Warnf("ログファイルの初期化に失敗:\n%+v", err)
	}
	defer logs.Close()
	if debug {
		log.SetLevel(log.LevelDebug)
	}

	version := strings.TrimSpace(ver)
	if buildVersion != "" {
		version = buildVersion
	}
	// エージェントに見せる版（開けるバインダーの判定には印を付けない version を使う）
	shown := version
	if buildLabel != "" {
		shown += "+" + buildLabel
	}

	// これが開いている間に Binder で開こうとすると「binder-mcp が編集しています」と出る
	fs.SetOpenTool(mcptool.ToolName)

	m, err := mcptool.NewManager(mcptool.Options{AppVersion: version, DefaultBinder: defaultBinder})
	if err != nil {
		log.Warnf("binder-mcp: 始められません:\n%+v", err)
		return 1
	}
	// 終わるときに開いているバインダーを閉じる（記録されていない変更は記録する）
	defer m.Close()

	server := mcp.NewServer(&mcp.Implementation{Name: mcptool.ToolName, Version: shown}, &mcp.ServerOptions{
		Instructions: mcptool.Instructions,
	})
	mcptool.Register(server, m)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// 起動ごとに版とコミットを残す（普段のレベルでも出るよう Notice）
	log.Notice("binder-mcp: 始めます", "version", shown, "commit", buildCommit, "binder", defaultBinder)
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		log.Warnf("binder-mcp: 終わりました:\n%+v", err)
	}
	log.Info("binder-mcp: 終わります")
	return 0
}
