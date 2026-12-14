package main

// バインダーを新規作成のテンプレート（manifest.json とファイルの組）として書き出す。
// 画面で作り込んだバインダーを、組み込みのテンプレート（setup/_assets/install/<種類>/）や
// ユーザー定義のテンプレート（~/.binder/install/<名前>/）にする。
//
//	go run ./_cmd/preset/main.go -from <バインダー> -builtin blog        # 組み込みの blog を作り直す（中身を消してから書く）
//	go run ./_cmd/preset/main.go -from <バインダー> -to <出力先> -name "My Blog" -description "..."
//
// リポジトリルートから動かす。写せないもの（レイヤー・ルートファイル・プラグイン・binder.json の設定・
// 種類をまたいだ兄弟の順）は書き出さずに一覧にする。

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"binder/setup"
)

func main() {
	from := flag.String("from", "", "書き出すバインダーのディレクトリ")
	to := flag.String("to", "", "書き出し先のディレクトリ（空か無いこと。-clean で中身を消してから書く）")
	builtin := flag.String("builtin", "", "組み込みのテンプレートを作り直す（simple / document / blog）。-to と -clean の代わり")
	name := flag.String("name", "", "ユーザー定義のテンプレートの一覧に出す名前")
	description := flag.String("description", "", "ユーザー定義のテンプレートの一覧に出す説明")
	clean := flag.Bool("clean", false, "書き出し先の中身を消してから書く")
	flag.Parse()

	if err := run(*from, *to, *builtin, *name, *description, *clean); err != nil {
		fmt.Fprintf(os.Stderr, "error: %+v\n", err)
		os.Exit(1)
	}
}

func run(from, to, builtin, name, description string, clean bool) error {
	if from == "" {
		return fmt.Errorf("-from is required")
	}
	if builtin != "" {
		if to != "" {
			return fmt.Errorf("-builtin and -to cannot be used together")
		}
		switch builtin {
		case setup.InstallTypeSimple, setup.InstallTypeDocument, setup.InstallTypeBlog:
		default:
			// 組み込みを増やすときは setup の builtInPresets と InstallType の定数も足す
			return fmt.Errorf("-builtin must be simple, document or blog: %q", builtin)
		}
		to = filepath.Join("setup", "_assets", "install", builtin)
		if _, err := os.Stat(to); err != nil {
			return fmt.Errorf("%s not found: run from the repository root", to)
		}
		clean = true
	}
	if to == "" {
		return fmt.Errorf("-to or -builtin is required")
	}

	warnings, err := setup.ExportPreset(from, to, setup.ExportPresetOptions{
		Name:        name,
		Description: description,
		Clean:       clean,
	})
	if err != nil {
		return err
	}

	fmt.Printf("exported %s -> %s\n", from, to)
	if len(warnings) > 0 {
		fmt.Println("not exported:")
		for _, w := range warnings {
			fmt.Printf("  - %s\n", w)
		}
	}
	return nil
}
