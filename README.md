# binder

[!CAUTION]
There is still only an experimental implementation
binder is markdown editor.

# Why?

I wanted to write technical texts in text format, so I wanted to create an editor that could be used exclusively for it.

# use

- wails(template react)
- go-git

- marked
- mermaid
- Temml (math in `tex` / `latex` / `math` code blocks)
- highlight.js (syntax highlighting in code blocks)

# Requirements

## Build

Common to every platform:

- Go 1.26+
- Node.js + npm
- Wails v3 CLI — `go install github.com/wailsapp/wails/v3/cmd/wails3@latest`
- Task — `go install github.com/go-task/task/v3/cmd/task@latest`

Wails v3 builds through cgo against the native webview of each OS, so a
platform toolchain and its development headers are also required.
`wails3 doctor` reports what is missing on your machine.

### Linux

Wails v3 uses the GTK4 + WebKitGTK 6.0 stack. On Debian / Ubuntu (the
combination the CI builds with):

```bash
sudo apt-get install -y \
  build-essential pkg-config \
  libgtk-4-dev \
  libwebkitgtk-6.0-dev \
  libayatana-appindicator3-dev \
  librsvg2-dev
```

`libwebkitgtk-6.0-dev` is packaged from Ubuntu 24.04 / Debian 13 onward.
On other distributions install the equivalent GTK 4 and WebKitGTK 6.0
development packages (`gtk4-devel` / `webkitgtk6.0-devel` on Fedora,
`gtk4` / `webkitgtk-6.0` on Arch).

### macOS

- macOS 12.0 or later
- Xcode Command Line Tools — `xcode-select --install`

Signing and notarizing a release additionally needs `xcrun notarytool`,
which ships with Xcode / the Command Line Tools.

### Windows

- The WebView2 runtime, preinstalled on Windows 11 and installable on
  Windows 10 from Microsoft's Evergreen distribution

# Install

Download the zip for your OS from the Releases page and run the binary from where
you extracted it. See [INSTALL.md](INSTALL.md) for the runtime dependencies of each
OS and the warnings shown on first launch (SmartScreen, Gatekeeper).

# Skills

`_docs/skills/` holds [Claude Code](https://claude.com/claude-code) skills. The ones
listed below are distributed with this repository for Binder users (the others there
are for developing Binder itself). **They operate on a binder — the data directory
Binder creates (the one holding `binder.json`, `notes/`, `diagrams/`, `db/*.csv`) —
not on this application's source code.** Copy or link the skill directory into your
skills directory (`~/.claude/skills/`), then open the binder as the working
directory and ask for the task.

Close the binder in Binder before you start. While Binder has a binder open it
writes to the same files, and editing from both sides corrupts them. Binder 0.17.4
and later mark an open binder (`.git/binder-open.lock`), and the skill stops when it
finds the mark.

For other agents, Binder can write an `AGENTS.md` into the binder that explains these
rules (Binder Settings → Files → Add from template). Binder never adds it on its own.

| Skill | What it does |
|---|---|
| [binder-organize](_docs/skills/binder-organize/) | Reorganizes the notes in a binder: merges scattered notes, splits long ones into chapters, restructures the tree, generates index notes, and draws Mermaid diagrams from the text. It writes the real files and the CSV database, then records the result. |

