package main

// buildinfo.go はビルドのときに exe へ埋め込む値を、go build の -ldflags に渡す -X の並びとして出す。
// 各アプリの build/<OS>/Taskfile.yml（binder-mcp は Taskfile.yml）が呼ぶ。ファイルは何も書き換えない。
//
//	go run ./_cmd/buildinfo.go -next                 # Dev: 次の版だけ
//	go run ./_cmd/buildinfo.go -next -label Local -commit  # local:install / local:deploy
//	go run ./_cmd/buildinfo.go -commit               # CI のリリース: コミットだけ
//
// 受け取る側（各アプリの main.go）の変数:
//
//	main.buildVersion  表示・判定に使う版。空なら version ファイルの版
//	main.buildLabel    版の後ろに「+」で付ける印（Local）
//	main.buildCommit   ビルドしたコミット（ログにだけ出す）
//
// タグはここ（ビルドのとき）でだけ見る。実行中の exe はリポジトリの外で動くので見に行かない。

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const buildVersionFile = "./_cmd/binder/version"

func main() {

	var next, commit bool
	var label string
	flag.BoolVar(&next, "next", false, "v+version のタグがある（= リリース済み）なら patch を 1 つ上げた版を埋め込む")
	flag.StringVar(&label, "label", "", "版の後ろに付ける印（Local など）")
	flag.BoolVar(&commit, "commit", false, "ビルドしたコミットを埋め込む")
	flag.Parse()

	var flags []string

	if next {
		v, err := nextVersion()
		if err != nil {
			fmt.Fprintf(os.Stderr, "buildinfo: %v\n", err)
			os.Exit(1)
		}
		flags = append(flags, "-X main.buildVersion="+v)
	}
	if label != "" {
		flags = append(flags, "-X main.buildLabel="+label)
	}
	if commit {
		// git が無い・リポジトリの外では埋め込まない（ビルドは止めない）
		if c := commitID(); c != "" {
			flags = append(flags, "-X main.buildCommit="+c)
		}
	}

	fmt.Print(strings.Join(flags, " "))
}

// nextVersion は、v+version のタグがあれば patch を 1 つ上げた版、無ければ version の版を返す。
// 判定は version.go -auto と同じ（あちらは version ファイルを書き換え、こちらは書き換えない）
func nextVersion() (string, error) {

	buf, err := os.ReadFile(buildVersionFile)
	if err != nil {
		return "", err
	}
	now := strings.TrimSpace(string(buf))

	vals := strings.Split(now, ".")
	if len(vals) != 3 {
		return "", fmt.Errorf("version format error: %q", now)
	}
	patch, err := strconv.Atoi(vals[2])
	if err != nil {
		return "", fmt.Errorf("patch version not numeric: %q", now)
	}

	if !gitOK("rev-parse", "-q", "--verify", "refs/tags/v"+now) {
		return now, nil
	}
	return fmt.Sprintf("%s.%s.%d", vals[0], vals[1], patch+1), nil
}

// commitID は HEAD の短いハッシュを返す。記録していない変更（追跡しているファイル）があれば -dirty を付ける
func commitID() string {

	out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return ""
	}
	id := strings.TrimSpace(string(out))

	st, err := exec.Command("git", "status", "--porcelain", "--untracked-files=no").Output()
	if err == nil && len(strings.TrimSpace(string(st))) > 0 {
		id += "-dirty"
	}
	return id
}

func gitOK(args ...string) bool {
	return exec.Command("git", args...).Run() == nil
}
