---
name: binder-version-up
description: >
  Binderのバージョン変更（バージョンアップ）手順を提供する。
  _cmd/build.go versionup による版上げ・ビルド情報の反映・コミット、バージョンの実体ファイル（_cmd/binder/version）、
  wails3 update build-assets の必須フラグ（-name / -binaryname を APP_NAME と一致させる）と nfpm.yaml homepage の巻き戻り、
  PR の release ラベルで動く CI（release.yml）との関係、macOS 署名・notarize の有無による配布物の違いを扱う。
  「バージョンを上げる」「バージョン変更」「リリース準備」「build-assets の再生成」といった作業では
  必ずこのSkillを参照すること。
---

# バージョン変更手順

```bash
go run ./_cmd/build.go version -all      # 今の版・タグの有無・上がる先
go run ./_cmd/build.go versionup         # v + 今の版のタグがあれば patch +1、無ければ今の版のまま反映
go run ./_cmd/build.go versionup minor   # 最後に出した版から数えて minor を上げる（major・1.2.3 も書ける）
```

`versionup` は次のファイルに版を反映し、変わったものだけを `chore: Binder X.Y.Z のビルド情報を反映する` でコミットする（作業中のほかの変更は巻き込まない）。

- 版の実体 `_cmd/binder/version` と、写しの `_cmd/lite/version`・`_cmd/mcp/version`（binder-mcp。開けるバインダーの判定に使う）。各 `main.go` が `//go:embed version` で読む
- Binder と Lite の `build/config.yml`・`frontend/package.json`・`frontend/package-lock.json`
- Binder と Lite の `wails3 update build-assets` が作り直すもの（`build/windows/info.json`・`build/darwin/Info.plist`・`build/linux/nfpm/nfpm.yaml` など）。
  一覧は `_cmd/build.go` の `buildInfoFiles`。アイコン（`icons.icns` / `icon.ico`）は版と関係が無いので入れていない

`minor`・`major` は最後に出した版（タグのある版）から数える。まだ出していない版がもうそこまで上がっていれば今の版のままなので、2 回動かしても 1 つしか上がらない（さらに上げたいなら版を書く）。
途中で失敗したら（`build-assets` の失敗・コミットのフックなど）、書き換えたビルド情報を元に戻して終わる。直してから同じ引数でやり直す。

ビルド情報のファイルに記録していない変更があると、始める前に止まる。`package-lock.json` がビルドで書き換わっただけなら `git checkout -- <パス>` で戻す。
版を上げずに反映だけしたいときは `sync`（コミットしない）、そろっているかを見るだけなら `check`。`versionup`・`sync`・`check` はワークツリーでも動く。

手で `version` ファイルだけを書き換えない（ほかのファイルが古いまま残り、CI の `check` で止まる）。

## リリースの流れ

1. 手元で `versionup` し、`main` への PR を作る
2. リリースするなら、PR に `release` のラベルを付ける。**PR の本文がリリースノートの先頭に入る**ので、利用者向けに書く
3. マージすると `.github/workflows/release.yml` が動く

| PR | CI がすること |
|---|---|
| 版が上がっていない | 何もしない（`release` のラベルがあればエラー） |
| 版が上がっている | `build.go check` のあと、マージコミットに `v` + 版のタグを打つ |
| 版が上がっていて `release` のラベルがある | タグのあと、3 OS で `build.go dist` を動かし、リリースの下書きを作る |

- CI は版を上げない。タグは CI が打つので、**手元では打たない**（同じ名前のタグが別のコミットを指してぶつかる）
- 打ってあるタグをあとからリリースするときは、Actions の画面で Release を選び、タグを指定して動かす（PR の本文は入らない）
- 下書きを見てから公開する

## `wails3 update build-assets` の落とし穴

`_cmd/build.go` が正しいフラグで呼ぶので、**直接は実行しない**。build.go の `apps` を変えるときのために、理由を残す。

### 1. `-binaryname` は Taskfile の `APP_NAME` と一致させる（最重要）

build.go では `apps` の `Name` が `-binaryname`、`Product` が `-name` になる。`-name` / `-binaryname` は config.yml から読まれず、省くと空で展開される。

`-binaryname` は生成物中の**実行ファイル名**を決める。各アプリの `Taskfile.yml` の
`APP_NAME`（binder = `binder` / lite = `binder-lite`）が実際にビルドされるバイナリ名なので、
ここがズレると以下が実体と食い違う:

- `build/darwin/Info.plist` / `Info.dev.plist` の `CFBundleExecutable`
- `build/linux/nfpm/nfpm.yaml` の `name` と `contents` の src/dst（バイナリ・アイコン・desktop）
- `build/linux/desktop` の `Exec` / `Icon` / `StartupWMClass`

macOS/Windows は case-insensitive なので大文字小文字のズレは**顕在化しにくいが、Linux の
nfpm パッケージングは実際に壊れる**（存在しない `./bin/Binder` を参照して失敗する）。
過去に `-binaryname "Binder"` が指定されていて長期間気づかれなかった実績がある（2026-07 修正済み）。

### 2. `nfpm.yaml` の `homepage` が巻き戻る

実行のたびにテンプレートのハードコード値 `https://wails.io` に戻り、`config.yml` の
`info.homepage` からは反映されない。build.go が `homepage` の定数の値に直している。

### 3. Taskfile は上書きされない

`-dir build` 配下でも `build/Taskfile.yml` や `build/darwin/Taskfile.yml` は再生成対象外
（2026-07-28 実測、alpha2.117）。ビルド情報でないファイルが書き換わったときは、build.go が元に戻す。

## 次回リリース時の確認事項（2026-09-23 時点で未確認）

以下は変更後、まだリリースのビルドで通したことを確かめていない。次のリリースで
Release ワークフローの結果と配布物を確認し、問題なければこの節を削除する。

- **CI を PR のマージと `release` のラベルで動く形に変えた**（2026-12-22）。初めは `release` のラベルを付けずにマージし、
  タグだけ打たれることを見る。次に版を上げた PR にラベルを付け、zip が 6 つ付いた下書きができることを見る
- **macOS: `macos-15` → `macos-latest`（macOS 26 / Xcode 26.6）に変更**（#63）。
  確認用ワークフローでは Binder / Lite の `wails3 package`（ad-hoc 署名）まで通っている。
  未確認なのは、Developer ID 署名 + notarize（`darwin:sign:notarize`）を macOS 26 で通すことと、
  配布物が実機で起動し、アイコンが表示されること。
  失敗したら、まず `generate:icons` に `-iconcomposerinput` が戻っていないかを見る（Skill: `wails3` の pitfalls.md 11）
- **Linux: `ubuntu-24.04` に固定**。v0.16.4 のビルドは成功済み。配布物が要求する glibc が 2.39 以下であることは未確認
  （`objdump -T binder | grep -o 'GLIBC_[0-9.]*' | sort -uV | tail -1`）
- **Go バージョン: `.github/variables` の `GO_VERSION` を参照するよう変更**。v0.16.4 のビルドは成功済み
- **「開いている」印（`fs/openmark.go`）を 0.17.3 の次の版で出す前提**（2026-11-10 に追加）。
  印は v0.17.4 で出た。binder-organize の `scripts/OpenMarker.ps1` は `$BinderOpenMarkerMinApp = 0.17.4`（`binder.json` の `minAppVersion` がこれ以上なら印を信じる）で判定している。
  README の Skills 節の「Binder 0.17.4 and later」もこの版。
  macOS / Linux の `flock` は実機で未確認（バインダーを開いて `.git/binder-open.lock` ができ、閉じると消えること、
  2 つ目の Binder で同じバインダーを開くと断られること）。
  同じ版で入れた修復の通知・AGENTS.md の雛形と合わせて、マニュアルの「更新情報」とバインダー設定の「ファイル」の行（雛形から作れること）を直す
- **`MinRequiredAppVersion` を 0.10.2 → 0.17.4 に上げた**（2026-11-26。`_docs/ai-editing.md` の穴 2・`setup/convert/AGENTS.md`）。
  リリースノートに「この版で開いたバインダーは 0.17.3 以前の Binder では開けなくなります」と必ず書く。
  同じ版で、binder-organize が書いている間のロック（開こうとすると「binder-organize が編集しています」）と、
  開いたときの外部の変更の知らせ（「前に閉じたあと、ほかで N 件記録されています」）が入る。どちらも画面ではまだ見ていないので、リリース版で表示を確かめる
- **binder-mcp を別の zip で出す**（2026-11-29。`binder-mcp-<版>_<OS>_<arch>.zip` が 3 OS 分、本体の zip と並ぶ）。
  タグビルドではまだ通していない。macOS は `_cmd/mcp` の `sign:notarize`（codesign と notarytool を直接呼ぶ）で署名・notarize する。
  リリースに 6 つの zip が並ぶこと、macOS で落とした binder-mcp がターミナルから起動できること（`_docs/macos-signing.md` の「検証」）、
  Windows・Linux で `-h` が出ることを確かめる。リリースノートに binder-mcp の zip の説明（エージェントの設定に書く exe。`_docs/binder-mcp.md`）を書く

## リリース時の注意（Linux: ランナーの固定）

`release.yml` のビルド matrix は Linux を `ubuntu-24.04` に固定している（`ubuntu-latest` に戻さない）。
INSTALL.md の対応範囲（Ubuntu 24.04 / Debian 13 以降）と glibc を合わせるため。理由と確認方法は Skill: `wails3`（pitfalls.md 16）を参照。

## リリース時の注意（macOS）

macOS 版は Developer ID の Secrets が揃っている場合のみ署名 + notarize され、未設定なら ad-hoc 署名にフォールバックする。
ad-hoc のまま配布した成果物は実機で「壊れているため開けません」となり起動できないため、
`xattr` の回避手順を INSTALL.md に載せ、リリースノートからリンクしている。

詳細（必要な Secrets・証明書の準備・検証コマンド）は `_docs/macos-signing.md` を参照。

## 関連

- セマンティックバージョンの比較・操作はGoコードでは `internal.Version`（`internal/version.go`）を使用する。直接文字列比較は不可
