package main

// Binder と Binder Lite の `wails3 task local:install` をまとめて動かす。
//
//	go run ./_cmd/install.go                         # 2 つを並行に動かす
//	go run ./_cmd/install.go -seq                    # 1 つずつ（Binder → Lite）
//	go run ./_cmd/install.go -only lite              # 片方だけ
//	go run ./_cmd/install.go DEPLOY_DEST="D:/tmp"    # 残りの引数は両方の task へそのまま渡す
//
// リポジトリルートから動かす（version.go と同じ）。local:install は各アプリの
// Taskfile.local.yml（git 管理外）にあるので、置いていないアプリがあれば動かさずに止める。
// wails3 build の中で npm install が走り、ワークツリーの node_modules の Junction を壊すので、
// ワークツリーでは動かさない。

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type app struct {
	name string // 出力の頭に付ける名前・-only で選ぶ名前
	dir  string // Taskfile.yml のあるディレクトリ（リポジトリルートから）
}

var apps = []app{
	{"binder", "_cmd/binder"},
	{"lite", "_cmd/lite"},
}

const localTaskfile = "Taskfile.local.yml"

var (
	seq  bool
	only string
)

func main() {

	flag.BoolVar(&seq, "seq", false, "並行にせず 1 つずつ動かす（Binder → Lite）")
	flag.StringVar(&only, "only", "", "片方だけ動かす（binder / lite）")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: go run ./_cmd/install.go [-seq] [-only binder|lite] [KEY=VALUE ...]")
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

	// 動かす前に全部そろっているかを見る（片方だけ入って片方が古いまま、を避ける）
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

	start := time.Now()
	results := make([]error, len(targets))

	if seq || len(targets) == 1 {
		for i, a := range targets {
			results[i] = install(a, extra, len(targets) > 1)
		}
	} else {
		var wg sync.WaitGroup
		for i, a := range targets {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[i] = install(a, extra, true)
			}()
		}
		wg.Wait()
	}

	// 失敗があっても、もう片方は最後まで動かしてから結果を並べる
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
	return nil, fmt.Errorf("-only は binder か lite: %q", name)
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

// install は 1 つのアプリで wails3 task local:install を動かす。
// prefix が true なら、出力の各行の頭にアプリの名前を付ける（並行で動かすと混ざるため）
func install(a app, extra []string, prefix bool) error {

	args := append([]string{"task", "local:install"}, extra...)
	cmd := exec.Command("wails3", args...)
	cmd.Dir = a.dir
	cmd.Stdin = nil

	var out io.Writer = os.Stdout
	var errOut io.Writer = os.Stderr
	if prefix {
		pw := newPrefixWriter(os.Stdout, a.name)
		defer pw.Flush()
		out, errOut = pw, pw
	}
	cmd.Stdout = out
	cmd.Stderr = errOut

	fmt.Fprintf(out, "> wails3 %s  (in %s)\n", strings.Join(args, " "), a.dir)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("wails3 task local:install: %w", err)
	}
	return nil
}

// prefixWriter は、行ごとに "[name] " を付けて書く。複数の goroutine から 1 つの出力へ書くので、
// 1 行ずつまとめて書く（行の途中で混ざらない）
type prefixWriter struct {
	w    io.Writer
	head []byte
	buf  bytes.Buffer
}

var outMu sync.Mutex

func newPrefixWriter(w io.Writer, name string) *prefixWriter {
	return &prefixWriter{w: w, head: []byte(fmt.Sprintf("[%-6s] ", name))}
}

func (p *prefixWriter) Write(b []byte) (int, error) {
	p.buf.Write(b)
	for {
		line, err := p.buf.ReadBytes('\n')
		if err != nil {
			// 改行まで来ていない分は次に回す
			rest := append([]byte(nil), line...)
			p.buf.Reset()
			p.buf.Write(rest)
			return len(b), nil
		}
		p.writeLine(line)
	}
}

// Flush は、改行で終わっていない最後の行を書き出す
func (p *prefixWriter) Flush() {
	if p.buf.Len() == 0 {
		return
	}
	line := append(p.buf.Bytes(), '\n')
	p.buf.Reset()
	p.writeLine(line)
}

func (p *prefixWriter) writeLine(line []byte) {
	outMu.Lock()
	defer outMu.Unlock()
	w := bufio.NewWriter(p.w)
	w.Write(p.head)
	w.Write(line)
	w.Flush()
}
