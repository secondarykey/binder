package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

const (
	versionFile     = "./_cmd/binder/version"
	liteVersionFile = "./_cmd/lite/version"
	mcpVersionFile  = "./_cmd/mcp/version"
	configYml       = "./_cmd/binder/build/config.yml"
	liteConfigYml   = "./_cmd/lite/build/config.yml"
	configRg        = `version:\s*"([0-9]+\.[0-9]+\.[0-9]+)"`
	configFmt       = `  version: "%v"`
	packJsn         = "./_cmd/binder/frontend/package.json"
	litePackJsn     = "./_cmd/lite/frontend/package.json"
	packRg          = `"version":\s*"([0-9]+\.[0-9]+\.[0-9]+)"`
	packFmt         = `  "version": "%v",`
)

const inqury = `
Now Version: %s

  Enter   -> Patch Version
  1:Patch -> %s
  2:Minor -> %s
  3:Major -> %s 
  Other   -> Cancel

Please select the upgrade version(1-3)[1]:`

type ver struct {
	major int
	minor int
	patch int
}

func parseVer(v string) *ver {

	var rtn ver
	rtn.major = -1
	rtn.minor = -1
	rtn.patch = -1

	vals := strings.Split(v, ".")
	if len(vals) == 3 {
		rtn.major = parseInt(vals[0])
		rtn.minor = parseInt(vals[1])
		rtn.patch = parseInt(vals[2])
	}

	return &rtn
}

func parseInt(v string) int {
	val, err := strconv.Atoi(v)
	if err != nil {
		return -1
	}
	return val
}

func (v ver) addMajor() *ver {
	var rtn ver
	rtn.major = v.major + 1
	rtn.minor = 0
	rtn.patch = 0
	return &rtn
}

func (v ver) addMinor() *ver {
	var rtn ver
	rtn.major = v.major
	rtn.minor = v.minor + 1
	rtn.patch = 0
	return &rtn
}

func (v ver) addPatch() *ver {
	var rtn ver
	rtn.major = v.major
	rtn.minor = v.minor
	rtn.patch = v.patch + 1
	return &rtn
}

func (v ver) String() string {
	return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch)
}

func (v *ver) isError() bool {
	if v == nil {
		return true
	}
	if v.major == -1 {
		return true
	}
	return false
}

var (
	bump     bool
	auto     bool
	printVer bool
)

func main() {

	flag.BoolVar(&bump, "bump", false, "対話的にバージョンを選択して更新")
	flag.BoolVar(&auto, "auto", false, "v+現在のバージョンのタグがあれば patch を 1 つ上げる（無ければ何もしない）")
	flag.BoolVar(&printVer, "print", false, "現在のバージョンを表示")
	flag.Parse()

	if printVer {
		v, err := parseVersion()
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %+v", err)
			os.Exit(1)
		}
		fmt.Println(v)
		return
	}

	args := flag.Args()

	err := run(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "run() error: %+v", err)
		os.Exit(1)
	}

	fmt.Println("Success")
}

func run(args []string) error {

	now, err := parseVersion()
	if err != nil {
		return err
	}

	if auto {
		return autoBump(now)
	}

	// 引数なし・フラグなし: version ファイルのバージョンで他ファイルを同期
	if len(args) == 0 && !bump {
		fmt.Println("Version:", now)
		return write(now)
	}

	var rtn *ver

	if bump {
		// -bump: 対話的にバージョンを選択
		rtn = inquryVersion(now)
	} else {
		// 引数指定: 指定バージョンを設定
		rtn = parseVer(args[0])
	}

	if rtn.isError() {
		return fmt.Errorf("input version error")
	}

	return setVersion(rtn)
}

// autoBump は、v+現在のバージョンのタグがある（= リリース済みなのに version を上げていない）とき、
// patch を 1 つ上げる。タグが無ければ何もしない。
// 判定は versionup.yml（CI）と同じ。手元で上げた版は、CI がそのままの番号でリリースする。
func autoBump(now *ver) error {

	if now.isError() {
		return fmt.Errorf("version file error")
	}

	tag := "v" + now.String()
	if !tagExists(tag) {
		fmt.Printf("Version: %s (tag %s not found. no bump)\n", now, tag)
		return nil
	}

	next := now.addPatch()
	// 上げた先のタグもすでにあるなら、version ファイルが古いタグに追いついていない。
	// 進めると古いコミットを指すタグと同じ版ができるので止める
	if nextTag := "v" + next.String(); tagExists(nextTag) {
		return fmt.Errorf("tag %s already exists. version file (%s) is behind the tags. fix it by hand", nextTag, now)
	}

	fmt.Printf("Bump: %s -> %s (tag %s exists)\n", now, next, tag)
	return setVersion(next)
}

// tagExists は、ローカルにタグがあるかを返す
func tagExists(tag string) bool {
	return exec.Command("git", "rev-parse", "-q", "--verify", "refs/tags/"+tag).Run() == nil
}

// setVersion は version ファイル（Binder・Lite）を書き換え、他ファイルへ同期する
func setVersion(rtn *ver) error {

	fmt.Println("Version:", rtn)

	// version ファイルに書き込み
	if err := os.WriteFile(versionFile, []byte(rtn.String()), 0644); err != nil {
		return err
	}
	fmt.Println("Write:", versionFile)

	// lite の version ファイルも同期
	if err := os.WriteFile(liteVersionFile, []byte(rtn.String()), 0644); err != nil {
		return err
	}
	fmt.Println("Write:", liteVersionFile)

	// binder-mcp の version ファイルも同期（開けるバインダーの判定に使う）
	if err := os.WriteFile(mcpVersionFile, []byte(rtn.String()), 0644); err != nil {
		return err
	}
	fmt.Println("Write:", mcpVersionFile)

	return write(rtn)
}

func inquryVersion(now *ver) *ver {

	major := now.addMajor()
	minor := now.addMinor()
	patch := now.addPatch()

	fmt.Fprintf(os.Stdout, inqury,
		now.String(), patch.String(), minor.String(), major.String())

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Scan()

	str := scanner.Text()

	var rtn *ver
	if str == "" || str == "1" {
		rtn = patch
	} else if str == "2" {
		rtn = minor
	} else if str == "3" {
		rtn = major
	}
	return rtn
}

func parseVersion() (*ver, error) {

	data, err := os.ReadFile(versionFile)
	if err != nil {
		return nil, err
	}

	v := parseVer(strings.TrimSpace(string(data)))
	return v, nil
}

type op struct {
	input  string
	output string
	v      *ver
	rgs    []*rgSet
}

type rgSet struct {
	xp     string
	format string
	rg     *regexp.Regexp
}

func write(v *ver) error {

	// 各ファイルを更新
	ops := []*op{
		{configYml, "", v, []*rgSet{{configRg, configFmt, nil}}},
		{packJsn, "", v, []*rgSet{{packRg, packFmt, nil}}},
		{liteConfigYml, "", v, []*rgSet{{configRg, configFmt, nil}}},
		{litePackJsn, "", v, []*rgSet{{packRg, packFmt, nil}}},
	}

	for _, o := range ops {
		err := writeFile(o)
		if err != nil {
			return err
		}
	}

	for _, o := range ops {
		os.Rename(o.output, o.input)
		fmt.Println("Rename:", o.input)
	}

	return nil
}

func writeFile(o *op) error {

	for _, set := range o.rgs {
		rg := regexp.MustCompile(set.xp)
		set.rg = rg
	}

	in, err := os.Open(o.input)
	if err != nil {
		return err
	}
	defer in.Close()

	output := o.input + "_tmp"
	o.output = output

	fmt.Println("Write temp:", output)

	out, err := os.Create(output)
	if err != nil {
		return err
	}
	defer out.Close()

	scanner := bufio.NewScanner(in)

	for scanner.Scan() {

		line := scanner.Text()

		for _, set := range o.rgs {
			match := set.rg.FindStringSubmatch(line)
			if len(match) > 1 {
				line = fmt.Sprintf(set.format, o.v)
				break
			}
		}

		fmt.Fprintln(out, line)
	}

	if err := scanner.Err(); err != nil {
		return err
	}

	return nil
}
