# インストールと初回起動

Binder は GitHub の Releases から、OS ごとの zip で配布しています。インストーラはありません。展開した場所からそのまま起動します。

| zip | 中身 |
|---|---|
| `binder-<版>_<OS>_<arch>.zip` | Binder と Binder Lite |
| `binder-mcp-<版>_<OS>_<arch>.zip` | binder-mcp（エージェントから使う MCP のサーバ。使う人だけ） |

zip は実行に要るライブラリを自動では入れません。OS ごとの節を見て、足りないものを入れてください。

## Windows

Windows 10 / 11 で動きます。画面の表示に WebView2 ランタイムを使います。Windows 11 には最初から入っています。Windows 10 で起動しないときは、[Microsoft の WebView2 のページ](https://developer.microsoft.com/microsoft-edge/webview2/)から「Evergreen Bootstrapper」を入れてください。

**初回起動の警告（SmartScreen）**

初めて起動すると「Windows によって PC が保護されました」と出ることがあります。発行元の署名が無いためで、ファイルは壊れていません。

1. 「詳細情報」を押す
2. 「実行」を押す

zip を展開する前に、zip のプロパティの「全般」の下にある「許可する」にチェックを入れて「OK」を押しておくと、この警告は出ません。PowerShell なら `Unblock-File .\binder-*.zip` でも同じです。

Windows 11 の「スマート アプリ コントロール」がオンのときは、署名の無いアプリは警告ではなくブロックされ、上の手順では起動できません。

## macOS

macOS 12 以降で動きます。配布しているのは Apple Silicon 専用（arm64）です。Intel の Mac では、ソースからビルドしてください（README.md の Build）。

**初回起動の警告（Gatekeeper）**

Developer ID の署名と Apple の公証が付いていない版は、そのまま起動すると「"binder" は壊れているため開けません。ゴミ箱に入れる必要があります。」と出ます。ダウンロードしたファイルに付く隔離属性（`com.apple.quarantine`）のためで、ファイルは壊れていません。

.app を「アプリケーション」フォルダに移してから、ターミナルで隔離属性を外してください。署名と公証の付いた版では要りません。

```sh
xattr -dr com.apple.quarantine /Applications/binder.app
xattr -dr com.apple.quarantine /Applications/binder-lite.app   # Binder Lite を使うとき
```

## Linux

x86_64 の Ubuntu 24.04 / Debian 13 以降で動きます（Ubuntu 24.04 でビルドしているため、それより古い glibc では起動しません）。

**要るパッケージ**

画面の表示に GTK 4 と WebKitGTK 6.0 を使います。

```sh
# Debian / Ubuntu
sudo apt install libgtk-4-1 libwebkitgtk-6.0-4
```

Fedora・RHEL 系は `gtk4` / `webkitgtk6.0`、Arch は `gtk4` / `webkitgtk-6.0` です。

---

# Install and first launch (English)

The release archives contain the built binaries only — no installer and no
package metadata — so shared libraries are never pulled in automatically.
`binder-<version>_<os>_<arch>.zip` holds Binder and Binder Lite;
`binder-mcp-<version>_<os>_<arch>.zip` holds the MCP server for agents.

**Windows** — Windows 10 / 11 with the WebView2 runtime (preinstalled on
Windows 11). If SmartScreen says "Windows protected your PC", choose
"More info", then "Run anyway".

**macOS** — macOS 12.0 or later, Apple silicon only. On an Intel Mac, build from
source. Releases without a Developer ID signature and notarization are reported
as "damaged"; the app is not. Move it to `/Applications` and remove the
quarantine attribute with the `xattr` commands above.

**Linux** — Ubuntu 24.04 / Debian 13 or later on x86_64, with the GTK 4 and
WebKitGTK 6.0 packages listed above.
