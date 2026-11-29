package main

// Binder・Binder Lite・binder-mcp の `wails3 task local:install` を続けて動かす（Binder → Lite → binder-mcp）。
//
//	go run ./_cmd/install.go                         # 全部
//	go run ./_cmd/install.go -only lite              # 1 つだけ（binder / lite / mcp）
//	go run ./_cmd/install.go DEPLOY_DEST="D:/tmp"    # 残りの引数はどの task へもそのまま渡す
//
// リポジトリルートから動かす（version.go と同じ）。local:install は各アプリの
// Taskfile.local.yml（git 管理外）にあるので、置いていないアプリがあれば動かさずに止める。
// binder-mcp は Wails のアプリではないが、_cmd/mcp/Taskfile.yml の build タスクを wails3 build が呼ぶので、
// Taskfile.local.yml は Binder・Lite と同じものでよい。
// wails3 build の中で npm install が走り、ワークツリーの node_modules の Junction を壊すので、
// ワークツリーでは動かさない。

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type app struct {
	name string // -only で選ぶ名前
	dir  string // Taskfile.yml のあるディレクトリ（リポジトリルートから）
}

var apps = []app{
	{"binder", "_cmd/binder"},
	{"lite", "_cmd/lite"},
	{"mcp", "_cmd/mcp"},
}

const localTaskfile = "Taskfile.local.yml"

var only string

func main() {

	flag.StringVar(&only, "only", "", "1 つだけ動かす（binder / lite / mcp）")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: go run ./_cmd/install.go [-only binder|lite|mcp] [KEY=VALUE ...]")
		flag.PrintDefaults()
	}
	flag.Parse()

	if err := run(flag.Args()); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(extra []string) error {

	targets, err := selectApps(only)
	if err != nil {
		return err
	}

	if err := checkRepoRoot(); err != nil {
		return err
	}
	if err := checkNotWorktree(); err != nil {
		return err
	}

	// 動かす前に全部そろっているかを見る（一部だけ入って残りが古いまま、を避ける）
	var missing []string
	for _, a := range targets {
		if _, err := os.Stat(filepath.Join(a.dir, localTaskfile)); err != nil {
			missing = append(missing, filepath.ToSlash(filepath.Join(a.dir, localTaskfile)))
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s がありません（local:install はここに書く。AGENTS.md「ローカルデプロイ」）", strings.Join(missing, ", "))
	}

	if _, err := exec.LookPath("wails3"); err != nil {
		return fmt.Errorf("wails3 が見つかりません: %w", err)
	}

	// 1 つが失敗しても、残りは動かしてから結果を並べる
	start := time.Now()
	results := make([]error, len(targets))
	for i, a := range targets {
		results[i] = install(a, extra)
	}

	fmt.Println()
	failed := 0
	for i, a := range targets {
		if results[i] != nil {
			failed++
			fmt.Printf("  %-6s NG  %v\n", a.name, results[i])
		} else {
			fmt.Printf("  %-6s OK\n", a.name)
		}
	}
	fmt.Printf("  (%s)\n", time.Since(start).Round(time.Second))

	if failed > 0 {
		return fmt.Errorf("%d 件失敗しました", failed)
	}
	return nil
}

func selectApps(name string) ([]app, error) {
	if name == "" {
		return apps, nil
	}
	for _, a := range apps {
		if a.name == name {
			return []app{a}, nil
		}
	}
	return nil, fmt.Errorf("-only は binder / lite / mcp のどれか: %q", name)
}

// checkRepoRoot は、リポジトリルートで動かしているかを見る（パスはルートからの相対で持っている）
func checkRepoRoot() error {
	for _, a := range apps {
		if _, err := os.Stat(filepath.Join(a.dir, "Taskfile.yml")); err != nil {
			return fmt.Errorf("リポジトリルートで動かしてください（%s/Taskfile.yml がありません）", a.dir)
		}
	}
	return nil
}

// checkNotWorktree は、git のワークツリー（メインでない作業ツリー）なら止める。
// ワークツリーでは git-dir（.git/worktrees/<名前>）と git-common-dir（.git）が違う
func checkNotWorktree() error {
	gitDir, err := gitPath("--git-dir")
	if err != nil {
		return err
	}
	commonDir, err := gitPath("--git-common-dir")
	if err != nil {
		return err
	}
	if !strings.EqualFold(gitDir, commonDir) {
		return fmt.Errorf("ワークツリーでは動かしません（wails3 build の npm install が node_modules の Junction を壊すため）。メインのリポジトリで動かしてください")
	}
	return nil
}

func gitPath(flag string) (string, error) {
	out, err := exec.Command("git", "rev-parse", "--path-format=absolute", flag).Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse %s: %w", flag, err)
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

// install は 1 つのアプリで wails3 task local:install を動かす
func install(a app, extra []string) error {

	args := append([]string{"task", "local:install"}, extra...)
	cmd := exec.Command("wails3", args...)
	cmd.Dir = a.dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	fmt.Printf("\n=== %s: wails3 %s  (in %s)\n", a.name, strings.Join(args, " "), a.dir)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("wails3 task local:install: %w", err)
	}
	return nil
}
