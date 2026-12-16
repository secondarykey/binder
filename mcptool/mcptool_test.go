package mcptool_test

import (
	"binder"
	"binder/api/json"
	"binder/entity"
	"binder/fs"
	"binder/mcptool"
	"binder/setup"
	"binder/test"

	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// MCP のクライアントからツールを呼んで、バインダーが Binder の画面と同じように読み書きされることを確かめる。

func TestMain(m *testing.M) {
	// アプリの設定（開いた履歴など）を普段のものと混ぜない（api のテストと同じ切り替え方）
	home, err := os.MkdirTemp("", "binder_mcptool_test")
	if err != nil {
		panic(err)
	}
	if runtime.GOOS == "windows" {
		os.Setenv("USERPROFILE", home)
	} else {
		os.Setenv("HOME", home)
	}
	test.Clean()
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

type session struct {
	t   *testing.T
	m   *mcptool.Manager
	cs  *mcp.ClientSession
	dir string
}

// newSession はバインダーを作って閉じ、それを既定のバインダーにした MCP のサーバとクライアントをつなぐ。
func newSession(t *testing.T, work string, idle time.Duration) *session {
	t.Helper()
	return newSessionWith(t, work, idle, nil)
}

// newSessionWith は newSession と同じ。閉じる前に prepare でバインダーに足せる（アセットなど、ツールでは作れないもの）。
func newSessionWith(t *testing.T, work string, idle time.Duration, prepare func(b *binder.Binder)) *session {
	t.Helper()
	return newSessionPreset(t, work, "", idle, prepare)
}

// newSessionPreset は newSessionWith と同じ。バインダーを preset（setup/_assets/install の名前。空なら simple）で作る。
func newSessionPreset(t *testing.T, work, preset string, idle time.Duration, prepare func(b *binder.Binder)) *session {
	t.Helper()
	if err := setup.Install(filepath.Join(test.Dir, work), test.LatestVersion, "simple", preset); err != nil {
		t.Fatalf("setup.Install error: %v", err)
	}
	b, err := binder.Load(filepath.Join(test.Dir, work))
	if err != nil {
		t.Fatalf("binder.Load() error: %v", err)
	}
	if prepare != nil {
		prepare(b)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(test.Dir, work)

	// exe（_cmd/mcp）が起動したときにすること。NewManager ではしない（アプリの中で動かすときは Options.Tool の持ち主で開く）
	fs.SetOpenTool(mcptool.ToolName)

	m, err := mcptool.NewManager(mcptool.Options{AppVersion: test.LatestVersion.String(), DefaultBinder: dir, Idle: idle})
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: mcptool.ToolName, Version: "test"}, &mcp.ServerOptions{Instructions: mcptool.Instructions})
	mcptool.Register(server, m)

	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &session{t: t, m: m, cs: cs, dir: dir}
	t.Cleanup(func() {
		cs.Close()
		ss.Wait()
		m.Close()
	})
	return s
}

// call はツールを呼び、結果の文と、ツールのエラーかを返す。
func (s *session) call(name string, args map[string]any) (string, bool) {
	s.t.Helper()
	res, err := s.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		s.t.Fatalf("CallTool(%s) error: %v", name, err)
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String(), res.IsError
}

func (s *session) ok(name string, args map[string]any) string {
	s.t.Helper()
	out, isErr := s.call(name, args)
	if isErr {
		s.t.Fatalf("%s(%v) failed: %s", name, args, out)
	}
	return out
}

func (s *session) fails(name string, args map[string]any, want string) {
	s.t.Helper()
	out, isErr := s.call(name, args)
	if !isErr || !strings.Contains(out, want) {
		s.t.Fatalf("%s(%v) = %q (error=%v), want an error with %q", name, args, out, isErr, want)
	}
}

var idRe = regexp.MustCompile(`\(([0-9a-f-]{36})\)`)

func createdId(t *testing.T, out string) string {
	t.Helper()
	m := idRe.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("ID が無い: %q", out)
	}
	return m[1]
}

// headMessage は HEAD の記録のメッセージと、作業ツリーがきれいかを返す。
func headMessage(t *testing.T, dir string) (string, bool) {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	head, err := repo.Head()
	if err != nil {
		t.Fatal(err)
	}
	c, err := repo.CommitObject(head.Hash())
	if err != nil {
		t.Fatal(err)
	}
	w, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	st, err := w.Status()
	if err != nil {
		t.Fatal(err)
	}
	clean := true
	for p, fst := range st {
		if strings.HasPrefix(p, "notes/") || strings.HasPrefix(p, "diagrams/") || strings.HasPrefix(p, "assets/") || strings.HasPrefix(p, "db/") {
			if fst.Worktree != git.Unmodified || fst.Staging != git.Unmodified {
				clean = false
			}
		}
	}
	return c.Message, clean
}

// 作る → 読む → 一部を置き換える → 記録する。記録すると作業ツリーがきれいになり、履歴にメッセージが残る
func TestCreateReadReplaceRecord(t *testing.T) {
	s := newSession(t, "mcp_basic", time.Hour)

	tree := s.ok("get_tree", nil)
	if !strings.Contains(tree, "(index)") {
		t.Fatalf("get_tree に index が無い: %s", tree)
	}

	id := createdId(t, s.ok("create_note", map[string]any{"name": "設計メモ", "text": "# 設計\n\n最初の段落。\n同じ行。\n同じ行。\n"}))

	read := s.ok("read", map[string]any{"id": id})
	if !strings.Contains(read, "name: 設計メモ") || !strings.Contains(read, "3\t最初の段落。") || !strings.Contains(read, "parent: index") {
		t.Fatalf("read = %s", read)
	}

	s.ok("replace_text", map[string]any{"id": id, "old_text": "最初の段落。", "new_text": "書き換えた段落。"})
	// 2 か所に当たるものは断る。replace_all なら全部
	s.fails("replace_text", map[string]any{"id": id, "old_text": "同じ行。", "new_text": "x"}, "matches 2 places")
	s.fails("replace_text", map[string]any{"id": id, "old_text": "無い文", "new_text": "x"}, "not found")
	s.ok("replace_text", map[string]any{"id": id, "old_text": "同じ行。", "new_text": "直した行。", "replace_all": true})

	if read := s.ok("read", map[string]any{"id": id, "start_line": 3, "end_line": 4}); !strings.Contains(read, "3\t書き換えた段落。") || !strings.Contains(read, "4\t直した行。") || strings.Contains(read, "5\t") {
		t.Fatalf("read (3-4) = %s", read)
	}

	if out := s.ok("search", map[string]any{"query": "書き換えた"}); !strings.Contains(out, id) {
		t.Fatalf("search = %s", out)
	}

	s.ok("record", map[string]any{"message": "設計メモを書き直した"})
	msg, clean := headMessage(t, s.dir)
	if !strings.HasPrefix(msg, "設計メモを書き直した") || !clean {
		t.Fatalf("記録 = %q, clean = %v", msg, clean)
	}
	if out := s.ok("history", map[string]any{"limit": 3}); !strings.Contains(out, "設計メモを書き直した") {
		t.Fatalf("history = %s", out)
	}
	s.fails("record", map[string]any{"message": ""}, "message is empty")
}

// 図を作ってノートに差し込む。図の本文も replace_text で直せる
func TestDiagram(t *testing.T) {
	s := newSession(t, "mcp_diagram", time.Hour)
	note := createdId(t, s.ok("create_note", map[string]any{"name": "流れ", "text": "本文\n"}))
	out := s.ok("create_diagram", map[string]any{"parent_id": note, "name": "処理の流れ", "text": "flowchart LR\n  A --> B\n"})
	dia := createdId(t, out)
	if !strings.Contains(out, `{{drawDiagram "`+dia+`"}}`) {
		t.Fatalf("create_diagram = %s", out)
	}
	s.ok("replace_text", map[string]any{"id": note, "old_text": "本文\n", "new_text": "本文\n\n{{drawDiagram \"" + dia + "\"}}\n"})
	s.ok("replace_text", map[string]any{"id": dia, "old_text": "A --> B", "new_text": "A --> C"})
	if read := s.ok("read", map[string]any{"id": dia}); !strings.Contains(read, "type: diagram") || !strings.Contains(read, "A --> C") {
		t.Fatalf("read diagram = %s", read)
	}
	// 図の下にはノートを作れない
	s.fails("create_note", map[string]any{"parent_id": dia, "name": "x"}, "must be a note")
}

// 新しく作るノート・図は、画面と同じく親の非公開を引き継ぐ
func TestCreateInheritsPrivate(t *testing.T) {
	s := newSession(t, "mcp_private", time.Hour)
	priv := createdId(t, s.ok("create_note", map[string]any{"name": "非公開の親"}))
	s.ok("update_info", map[string]any{"id": priv, "private": true})
	pub := createdId(t, s.ok("create_note", map[string]any{"name": "公開の親"}))

	note := createdId(t, s.ok("create_note", map[string]any{"name": "子", "parent_id": priv}))
	dia := createdId(t, s.ok("create_diagram", map[string]any{"name": "図", "parent_id": priv, "text": "flowchart LR\n  A --> B\n"}))
	pubNote := createdId(t, s.ok("create_note", map[string]any{"name": "公開の子", "parent_id": pub}))
	pubDia := createdId(t, s.ok("create_diagram", map[string]any{"name": "公開の図", "parent_id": pub, "text": "flowchart LR\n  A --> B\n"}))

	tree := s.ok("get_tree", nil)
	line := func(id string) string {
		for l := range strings.SplitSeq(tree, "\n") {
			if strings.Contains(l, "("+id+")") {
				return l
			}
		}
		t.Fatalf("%s が木に無い:\n%s", id, tree)
		return ""
	}
	for _, id := range []string{note, dia} {
		if l := line(id); !strings.Contains(l, "private") {
			t.Errorf("非公開の親の下に作ったのに非公開でない: %s", l)
		}
	}
	for _, id := range []string{pubNote, pubDia} {
		if l := line(id); strings.Contains(l, "private") {
			t.Errorf("公開の親の下に作ったのに非公開: %s", l)
		}
	}
}

// 位置を指定して作る・並べ替える・ほかの親へ動かす。自分の下へは動かせない
func TestMove(t *testing.T) {
	s := newSession(t, "mcp_move", time.Hour)
	a := createdId(t, s.ok("create_note", map[string]any{"name": "A"}))
	b := createdId(t, s.ok("create_note", map[string]any{"name": "B"}))
	c := createdId(t, s.ok("create_note", map[string]any{"name": "C", "position": 0}))

	order := func(tree string, ids ...string) {
		t.Helper()
		last := -1
		for _, id := range ids {
			i := strings.Index(tree, id)
			if i < 0 || i < last {
				t.Fatalf("並びが違う %v:\n%s", ids, tree)
			}
			last = i
		}
	}
	order(s.ok("get_tree", nil), c, a, b)

	s.ok("move", map[string]any{"id": b, "position": 0})
	order(s.ok("get_tree", nil), b, c, a)

	s.ok("move", map[string]any{"id": a, "parent_id": b})
	sub := s.ok("get_tree", map[string]any{"root_id": b})
	if !strings.Contains(sub, "  - note: A ("+a+")") {
		t.Fatalf("A が B の下に無い:\n%s", sub)
	}
	s.fails("move", map[string]any{"id": b, "parent_id": a}, "under itself")
	s.fails("move", map[string]any{"id": "index", "parent_id": a}, "cannot be moved")

	// 深さを 1 にすると、子は数だけ出る
	if top := s.ok("get_tree", map[string]any{"depth": 1}); strings.Contains(top, "note: B") {
		t.Fatalf("depth 1 で孫まで出ている:\n%s", top)
	}
}

// 名前・説明・非公開を変える。消すのは子の無いものだけ、index は消せない
func TestUpdateInfoAndDelete(t *testing.T) {
	s := newSession(t, "mcp_update", time.Hour)
	p := createdId(t, s.ok("create_note", map[string]any{"name": "親"}))
	ch := createdId(t, s.ok("create_note", map[string]any{"name": "子", "parent_id": p}))

	s.ok("update_info", map[string]any{"id": ch, "name": "新しい子", "detail": "説明", "private": true})
	read := s.ok("read", map[string]any{"id": ch})
	if !strings.Contains(read, "name: 新しい子") || !strings.Contains(read, "detail: 説明") || !strings.Contains(read, "private: true") {
		t.Fatalf("read = %s", read)
	}
	s.fails("update_info", map[string]any{"id": ch}, "nothing to change")

	s.fails("delete", map[string]any{"id": p}, "has children")
	s.fails("delete", map[string]any{"id": "index"}, "cannot be deleted")
	s.ok("delete", map[string]any{"id": ch})
	s.ok("delete", map[string]any{"id": p})
	if tree := s.ok("get_tree", nil); strings.Contains(tree, p) {
		t.Fatalf("消えていない:\n%s", tree)
	}
	s.fails("read", map[string]any{"id": p}, "no note, diagram or template")
}

// アセットも消せる。レイヤーを持つアセットは消さない。消すと記録され、ツリーから消える
func TestDeleteAsset(t *testing.T) {
	var plain, layered string
	s := newSessionWith(t, "mcp_delete_asset", time.Hour, func(b *binder.Binder) {
		a, err := b.AddTextAsset("index", false)
		if err != nil {
			t.Fatal(err)
		}
		plain = a.Id
		a2, err := b.AddTextAsset("index", false)
		if err != nil {
			t.Fatal(err)
		}
		layered = a2.Id
		if _, err := b.EditLayer(&entity.Layer{ParentId: layered, Name: "L"}); err != nil {
			t.Fatal(err)
		}
	})

	s.fails("delete", map[string]any{"id": layered}, "has layers")
	s.ok("delete", map[string]any{"id": plain})
	if tree := s.ok("get_tree", nil); strings.Contains(tree, plain) || !strings.Contains(tree, layered) {
		t.Fatalf("消し方が違う:\n%s", tree)
	}
	if msg, clean := headMessage(t, s.dir); !strings.Contains(msg, "Remove Asset") || !clean {
		t.Fatalf("記録 = %q, clean = %v", msg, clean)
	}
}

// アセットの名前・説明・非公開・alias を変えられる。その場で記録する。
// alias がほかのアセットと重なれば、何も書かずに断る
func TestUpdateAssetInfo(t *testing.T) {
	var asset, other string
	s := newSessionWith(t, "mcp_update_asset", time.Hour, func(b *binder.Binder) {
		a, err := b.AddTextAsset("index", false)
		if err != nil {
			t.Fatal(err)
		}
		asset = a.Id
		a2, err := b.AddTextAsset("index", false)
		if err != nil {
			t.Fatal(err)
		}
		other = a2.Id
	})

	s.ok("update_info", map[string]any{"id": asset, "name": "新しい名前", "detail": "説明", "private": true, "alias": "renamed.txt"})
	if msg, clean := headMessage(t, s.dir); !strings.Contains(msg, "Updated Asset") || !clean {
		t.Fatalf("記録 = %q, clean = %v", msg, clean)
	}
	if tree := s.ok("get_tree", nil); !strings.Contains(tree, "新しい名前") {
		t.Fatalf("名前が変わっていない:\n%s", tree)
	}

	s.fails("update_info", map[string]any{"id": other, "alias": "renamed.txt"}, "already uses the alias renamed.txt")
	if _, clean := headMessage(t, s.dir); !clean {
		t.Fatal("断ったのに書きかけが残った")
	}
	s.fails("update_info", map[string]any{"id": other, "alias": " "}, "alias is empty")
	s.fails("update_info", map[string]any{"id": "index", "alias": "x.txt"}, "only an asset has an alias")

	s.m.Close()
	b, err := binder.Load(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	a, err := b.GetAsset(asset)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "新しい名前" || a.Detail != "説明" || !a.Private || a.Alias != "renamed.txt" || a.Mime != "text/plain" {
		t.Fatalf("asset = %+v", a)
	}
}

// テキストのアセット（CSS など）は read・replace_text・write_text で読み書きでき、record まで未記録。
// バイナリのアセットは読みも書きもせずに断る
func TestTextAsset(t *testing.T) {
	var css, bin string
	s := newSessionWith(t, "mcp_text_asset", time.Hour, func(b *binder.Binder) {
		a, err := b.DropAsset(&json.Asset{ParentId: "index"}, "style.css",
			base64.StdEncoding.EncodeToString([]byte("body {\n  color: red;\n}\n")))
		if err != nil {
			t.Fatal(err)
		}
		css = a.Id
		a2, err := b.DropAsset(&json.Asset{ParentId: "index"}, "data.bin",
			base64.StdEncoding.EncodeToString([]byte{0x00, 0x01, 0xff, 0xfe, 0x00, 0x10}))
		if err != nil {
			t.Fatal(err)
		}
		if !a2.Binary {
			t.Fatalf("data.bin がバイナリにならない: %+v", a2)
		}
		bin = a2.Id
	})

	read := s.ok("read", map[string]any{"id": css})
	if !strings.Contains(read, "type: asset") || !strings.Contains(read, "alias: style.css") || !strings.Contains(read, "mime: text/css") ||
		!strings.Contains(read, "2\t  color: red;") {
		t.Fatalf("read = %s", read)
	}

	s.ok("replace_text", map[string]any{"id": css, "old_text": "color: red;", "new_text": "color: blue;"})
	if _, clean := headMessage(t, s.dir); clean {
		t.Fatal("record の前に記録された")
	}
	if read := s.ok("read", map[string]any{"id": css}); !strings.Contains(read, "2\t  color: blue;") {
		t.Fatalf("read = %s", read)
	}
	s.ok("write_text", map[string]any{"id": css, "text": "h1 { margin: 0; }\n"})
	s.ok("record", map[string]any{"message": "CSS を直した"})
	if msg, clean := headMessage(t, s.dir); !strings.HasPrefix(msg, "CSS を直した") || !clean {
		t.Fatalf("記録 = %q, clean = %v", msg, clean)
	}

	s.fails("read", map[string]any{"id": bin}, "binary asset")
	s.fails("write_text", map[string]any{"id": bin, "text": "x"}, "binary asset")
	s.fails("replace_text", map[string]any{"id": bin, "old_text": "x", "new_text": "y"}, "binary asset")

	s.m.Close()
	b, err := binder.Load(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	data, _, err := b.ReadAssetBytes(css)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "h1 { margin: 0; }\n" {
		t.Fatalf("css = %q", data)
	}
	data, _, err = b.ReadAssetBytes(bin)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 6 || data[2] != 0xff {
		t.Fatalf("バイナリが書き換わった: %v", data)
	}
}

// record をせずに終わっても、閉じるときに残りを記録する。
// MCP は binder-last.json を書かないので、次に Binder で開くと MCP での記録が「ほかでの記録」として知らされる
func TestLeftoversAndExternalReport(t *testing.T) {
	s := newSession(t, "mcp_leftover", time.Hour)
	before, err := fs.ReadLastClose(s.dir)
	if err != nil || before == nil {
		t.Fatalf("binder-last.json = %v, %v", before, err)
	}

	id := createdId(t, s.ok("create_note", map[string]any{"name": "メモ", "text": "本文\n"}))
	s.ok("write_text", map[string]any{"id": id, "text": "書き直した本文\n"})

	// 開いている間は、印にツールの名前が入っている（Binder で開くと「binder-mcp が編集しています」）
	info, err := fs.ReadOpenInfo(s.dir)
	if err != nil || info == nil || info.Tool != mcptool.ToolName {
		t.Fatalf("binder-open.json = %+v, %v", info, err)
	}

	s.m.Close()
	msg, clean := headMessage(t, s.dir)
	if !strings.HasPrefix(msg, "binder-mcp: changes left unrecorded") || !clean {
		t.Fatalf("閉じるときの記録 = %q, clean = %v", msg, clean)
	}
	after, _ := fs.ReadLastClose(s.dir)
	if after == nil || after.Head != before.Head {
		t.Fatalf("binder-last.json が書き換わった: %+v -> %+v", before, after)
	}

	b, err := binder.Load(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	rep := b.TakeExternalReport()
	if rep == nil || rep.Commits == nil || rep.Commits.Count < 2 {
		t.Fatalf("Binder で開いたときの知らせ = %+v, want MCP の記録（作成と残りの記録）", rep)
	}
}

// 書けるように開いてから閉じるまでの記録は、1 つの作業（Binder-Work）にまとまる。履歴ではその前へ戻せる
func TestWork(t *testing.T) {
	s := newSession(t, "mcp_work", time.Hour)
	before, err := fs.ReadLastClose(s.dir)
	if err != nil || before == nil {
		t.Fatalf("binder-last.json = %v, %v", before, err)
	}

	id := createdId(t, s.ok("create_note", map[string]any{"name": "メモ", "text": "本文\n"}))
	s.ok("write_text", map[string]any{"id": id, "text": "書き直した本文\n"})
	s.ok("record", map[string]any{"message": "メモを書いた"})
	s.ok("write_text", map[string]any{"id": id, "text": "もう一度\n"})
	s.m.Close()

	b, err := binder.Load(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	rows, _, err := b.GetOverallHistoryRows(10, 0)
	if err != nil {
		t.Fatal(err)
	}
	w := rows[0]
	// 作成・record・閉じるときの残りの記録
	if w.Work == "" || len(w.Commits) != 3 || w.Base != before.Head {
		t.Fatalf("rows[0] = work %q, %d commits, base %s (want %s)", w.Work, len(w.Commits), w.Base, before.Head)
	}
	if m := w.Commits[1].Message; !strings.HasPrefix(m, "メモを書いた") || strings.Contains(m, fs.WorkTrailer) {
		t.Fatalf("record のメッセージ = %q（trailer が外れていない）", w.Commits[1].Message)
	}
	// 作業の前の記録は作業に入らない
	if len(rows) < 2 || rows[1].Work != "" {
		t.Fatalf("rows[1] = %+v", rows[1])
	}
}

// しばらく呼ばれなければ閉じる（閉じると Binder で開ける）
func TestIdleClose(t *testing.T) {
	s := newSession(t, "mcp_idle", 1500*time.Millisecond)
	s.ok("get_tree", nil)
	if info, _ := fs.ReadOpenInfo(s.dir); info == nil {
		t.Fatal("開いていない")
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if info, _ := fs.ReadOpenInfo(s.dir); info == nil {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("使っていないのに閉じない")
}

// バインダーでないところ・既定が無いときに binder を省く、は断る
func TestBinderArg(t *testing.T) {
	s := newSession(t, "mcp_arg", time.Hour)
	s.fails("get_tree", map[string]any{"binder": t.TempDir()}, "is not a binder")
	// 引用符ごと渡されても外して読む（相対パスとしてカレントフォルダに足さない）
	s.ok("get_tree", map[string]any{"binder": `"` + s.dir + `"`})
	s.ok("get_tree", map[string]any{"binder": ` '` + s.dir + `' `})
	if out := s.ok("list_binders", nil); !strings.Contains(out, s.dir) || !strings.Contains(out, "(default)") {
		t.Fatalf("list_binders = %s", out)
	}

	m, err := mcptool.NewManager(mcptool.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	server := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "x"}, nil)
	mcptool.Register(server, m)
	ct, st := mcp.NewInMemoryTransports()
	ss, err := server.Connect(context.Background(), st, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "c"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { cs.Close(); ss.Wait() }()
	s2 := &session{t: t, m: m, cs: cs}
	s2.fails("get_tree", nil, "binder is required")
}

// 移行が要る（古い）バインダーは開かない（移行は Binder の画面でする）
func TestNeedsMigration(t *testing.T) {
	s := newSession(t, "mcp_old", time.Hour)
	p := filepath.Join(s.dir, fs.BinderMetaFile)
	buf, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	old := regexp.MustCompile(`"version":\s*"[^"]*"`).ReplaceAll(buf, []byte(`"version": "0.9.0"`))
	if err := os.WriteFile(p, old, 0644); err != nil {
		t.Fatal(err)
	}
	s.fails("get_tree", nil, "needs migration")
}

// functions は {{...}} で使える関数をすべて説明している（関数を足して説明を書き忘れると落ちる）
func TestFunctions(t *testing.T) {
	s := newSession(t, "mcp_functions", time.Hour)
	out := s.ok("functions", nil)
	for _, name := range binder.TemplateFuncNames() {
		if !strings.Contains(out, "{{"+name) {
			t.Errorf("functions に %s の説明が無い", name)
		}
	}
	if !strings.Contains(mcptool.Instructions, "call functions") {
		t.Errorf("instructions が functions を案内していない")
	}
}

var templateRe = regexp.MustCompile(`- template (layout|content|diagram): .+ \(([^)]+)\)`)

// テンプレートを get_tree で見つけ、読み、直して記録する。構文の誤りは保存しない。消すのは断る
func TestTemplate(t *testing.T) {
	s := newSession(t, "mcp_template", time.Hour)

	tree := s.ok("get_tree", nil)
	ids := map[string]string{}
	for _, m := range templateRe.FindAllStringSubmatch(tree, -1) {
		if ids[m[1]] == "" {
			ids[m[1]] = m[2]
		}
	}
	layout, content := ids["layout"], ids["content"]
	if layout == "" || content == "" || ids["diagram"] == "" {
		t.Fatalf("get_tree にテンプレートが無い:\n%s", tree)
	}
	// 根を指定したときは出さない
	if sub := s.ok("get_tree", map[string]any{"root_id": "index"}); strings.Contains(sub, "- template ") {
		t.Fatalf("root_id を指定してもテンプレートが出ている:\n%s", sub)
	}

	// ノートは使っているテンプレートを見せる
	if read := s.ok("read", map[string]any{"id": "index"}); !strings.Contains(read, "layout_template: ") || !strings.Contains(read, "("+layout+")") {
		t.Fatalf("read(index) = %s", read)
	}

	read := s.ok("read", map[string]any{"id": layout})
	if !strings.Contains(read, "type: template") || !strings.Contains(read, "template_type: layout") || !strings.Contains(read, `{{ template "Content" . }}`) {
		t.Fatalf("read(layout) = %s", read)
	}
	s.ok("search", map[string]any{"query": "template \"Content\""})

	// 知らない関数・閉じていない {{ は保存しない
	file := filepath.Join(s.dir, fs.TemplateFile(strings.TrimPrefix(layout, "template:")))
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	s.fails("replace_text", map[string]any{"id": layout, "old_text": "<body>", "new_text": "<body>{{ noSuchFunc }}"}, "syntax error")
	s.fails("write_text", map[string]any{"id": content, "text": "{{ .Marked "}, "syntax error")
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Fatalf("構文の誤りで書き換わった:\n%s", after)
	}

	s.ok("replace_text", map[string]any{"id": layout, "old_text": "<body>", "new_text": "<body>\n<nav>{{ range breadcrumb }}<a href=\"{{ .Link }}\">{{ .Name }}</a>{{ end }}</nav>"})
	if after, _ := os.ReadFile(file); !strings.Contains(string(after), "range breadcrumb") {
		t.Fatalf("書き換わっていない:\n%s", after)
	}

	s.ok("update_info", map[string]any{"id": layout, "name": "新しいレイアウト", "detail": "パンくずを足した"})
	if read := s.ok("read", map[string]any{"id": layout}); !strings.Contains(read, "name: 新しいレイアウト") || !strings.Contains(read, "detail: パンくずを足した") {
		t.Fatalf("read = %s", read)
	}
	s.fails("update_info", map[string]any{"id": layout, "private": true}, "no private flag")
	s.fails("delete", map[string]any{"id": layout}, "cannot be deleted")

	s.ok("record", map[string]any{"message": "レイアウトにパンくずを足した"})
	msg, _ := headMessage(t, s.dir)
	if !strings.HasPrefix(msg, "レイアウトにパンくずを足した") || !strings.Contains(msg, "Template:") {
		t.Fatalf("記録のメッセージ = %q", msg)
	}
	repo, err := git.PlainOpen(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	w, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	st, err := w.Status()
	if err != nil {
		t.Fatal(err)
	}
	for p, fst := range st {
		if strings.HasPrefix(p, "templates/") && (fst.Worktree != git.Unmodified || fst.Staging != git.Unmodified) {
			t.Fatalf("記録されていない: %s", p)
		}
	}
}

// ノートとテンプレートの ID が同じ（blog のプリセットはどちらも index）でも、template: を付ければテンプレートを指せる。
// 付けなければ今までどおりノート
func TestTemplateSameIdAsNote(t *testing.T) {
	s := newSessionPreset(t, "mcp_template_index", "blog", time.Hour, nil)

	tree := s.ok("get_tree", nil)
	if !strings.Contains(tree, "- template content: Index (template:index)") {
		t.Fatalf("get_tree にテンプレートの index が無い:\n%s", tree)
	}
	if read := s.ok("read", map[string]any{"id": "index"}); !strings.Contains(read, "type: note") || !strings.Contains(read, "content_template: Index (template:index)") {
		t.Fatalf("read(index) = %s", read)
	}
	read := s.ok("read", map[string]any{"id": "template:index"})
	if !strings.Contains(read, "type: template") || !strings.Contains(read, "id: template:index") || !strings.Contains(read, "childNotes 4") {
		t.Fatalf("read(template:index) = %s", read)
	}
	if out := s.ok("search", map[string]any{"query": "childNotes 4"}); !strings.Contains(out, "(template:index)") {
		t.Fatalf("search = %s", out)
	}

	s.ok("replace_text", map[string]any{"id": "template:index", "old_text": "childNotes 4", "new_text": "childNotes 6"})
	data, err := os.ReadFile(filepath.Join(s.dir, fs.TemplateFile("index")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "childNotes 6") {
		t.Fatalf("テンプレートが書き換わっていない:\n%s", data)
	}
	// ノートの本文は変わっていない
	if read := s.ok("read", map[string]any{"id": "index"}); strings.Contains(read, "childNotes 6") {
		t.Fatalf("ノートが書き換わった: %s", read)
	}
	s.ok("update_info", map[string]any{"id": "template:index", "detail": "トップページ"})
	s.fails("read", map[string]any{"id": "template:nothing"}, "no template with ID template:nothing")
	s.fails("delete", map[string]any{"id": "template:index"}, "cannot be deleted")
}
