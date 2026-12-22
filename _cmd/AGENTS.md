# _cmd

`_cmd/` の中身（各ディレクトリ・スクリプトが何か）は `_cmd/README.md` に一覧がある。足したり消したりしたらそこも直す。

## モジュールの分け方

`_cmd/build.go` は 1 ファイル完結のスクリプト（`//go:build ignore`）。`go run ./_cmd/build.go <サブコマンド>` とファイルを指定して動かす
（`_cmd` をパッケージとして `go build` / `go vet .` はできない。`go vet ./_cmd/build.go` は通る）。`_cmd`・`_cmd/gen`・`_cmd/preset`・`_cmd/binder`・`_cmd/lite`・`_cmd/mcp` は
それぞれ別モジュール（`module main` + `replace binder`）で、ルートの `go test ./...` の対象には入らない。
`_cmd/gen`・`_cmd/preset` はルートから `go run ./_cmd/<名前>/main.go` とファイルを指定して動かす（`go run ./_cmd/<名前>` は別モジュールなので通らない）。
ルートの go.mod で依存を上げたら、`_cmd/gen`・`_cmd/preset` でも `go mod tidy` を掛けて揃える
（`build.go` は標準ライブラリだけを使う。依存を足さない）。

## テスト

```bash
# ファイルダイアログの結果を揃える部分（_cmd は別モジュールなのでルートの go test ./... に入らない）
cd _cmd/binder && go test ./dialog
cd _cmd/lite && go test ./dialog

# Lite の起動中のプロセスへファイルを渡す部分（Windows の名前付きパイプ）
cd _cmd/lite && go test ./ipc
```

`_cmd` の各モジュールは名前が `main` なので、`package main` に置いたテストはビルドできない（`cannot import "main"`）。
テストしたい部分は `dialog` / `ipc` のようにサブパッケージへ分ける。

## ファイルダイアログの結果

ファイルダイアログ（`Dialog.OpenFile()` / `SaveFile()`）の結果は、必ず `dialog.Path`（`_cmd/binder/dialog` / `_cmd/lite/dialog`。同じものが 2 つある）を通す。
Wails v3.0.0 では Windows だけ、取り消すと `cancelled by user` のエラーが返る。`dialog.Path` はこれだけを空文字にし、ほかのエラーはそのまま返す
（「結果が空ならエラーを捨てる」と書くと、ダイアログが開けなかったような本当のエラーまで黙って消える）。Wails を上げたら、Windows で 1 回取り消して確かめる。

## OS ごとのビルド依存

Wails v3 は cgo で各OSのネイティブWebViewをリンクする。
`wails3 doctor` で不足を確認できる。ユーザ向けの記載は、ビルドは README.md、実行時は INSTALL.md にある。

| OS | ビルドに必要なもの |
|---|---|
| Linux | `build-essential` `pkg-config` `libgtk-4-dev` `libwebkitgtk-6.0-dev` `libayatana-appindicator3-dev` `librsvg2-dev`（Ubuntu 24.04 / Debian 13以降。CIと同じ構成 → `.github/workflows/release.yml`） |
| macOS | macOS 12.0+ と Xcode Command Line Tools（`xcode-select --install`）。署名・notarize には `xcrun notarytool` |
| Windows | WebView2 ランタイム（Windows 11 はプリインストール） |

実行時（配布物を動かすだけ）に必要なものは別。Linux は `libgtk-4-1` `libwebkitgtk-6.0-4`、
macOS は 12.0+、Windows は WebView2 ランタイム。
**リリースzip（`build.go dist`）は `wails3 build` の素のバイナリを固めているだけで deb/rpm ではないため、
`_cmd/binder/build/linux/nfpm/nfpm.yaml` の `depends` は配布物に効かない**（実行時依存の告知先は INSTALL.md のみ）。
