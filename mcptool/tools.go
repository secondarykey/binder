package mcptool

import (
	"binder"
	bjson "binder/api/json"
	"binder/db"
	"binder/fs"
	"binder/settings"

	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/xerrors"
)

// ツールの説明と結果は英語で書く（どの言語のモデルでも読みやすい。ユーザへの返事はモデルがユーザの言葉でする）。
// 結果はモデルが読みやすい文（アウトライン・行番号付きの本文）で返し、構造化した出力は付けない。

// indexId はツリーの根のノート。消せない・動かせない。
const indexId = "index"

// Register は m のツールを s に載せる。
func Register(s *mcp.Server, m *Manager) {

	ro := &mcp.ToolAnnotations{ReadOnlyHint: true}
	additive := &mcp.ToolAnnotations{DestructiveHint: boolPtr(false)}
	destructive := &mcp.ToolAnnotations{DestructiveHint: boolPtr(true)}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_binders",
		Description: "List the binders the user has opened in Binder (path and name). Use a path from here as the `binder` argument of the other tools.",
		Annotations: ro,
	}, m.listBinders)

	mcp.AddTool(s, &mcp.Tool{
		Name: "get_tree",
		Description: "Show the tree of a binder as an outline: type (note / diagram / asset), name, ID and flags. " +
			"`index` is the root note. Use the IDs with the other tools and in `{{...}}` functions in note text. " +
			"The templates (how published pages look) are listed after the tree when root_id is omitted.",
		Annotations: ro,
	}, m.getTree)

	mcp.AddTool(s, &mcp.Tool{
		Name: "read",
		Description: "Read a note (Markdown), a diagram (Mermaid), a text asset (such as CSS, JavaScript or plain text) or a template: its name, description, parent and text with line numbers (`N<TAB>line`; the number and tab are not part of the text). " +
			"For a note it also shows the templates the note uses; for an asset, its alias (file name) and MIME type. Binary assets (images and so on) cannot be read. " +
			"Use start_line / end_line for a part of a long text.",
		Annotations: ro,
	}, m.read)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "search",
		Description: "Search the text of the notes, diagrams, text assets and templates of a binder (case-insensitive, line by line).",
		Annotations: ro,
	}, m.search)

	mcp.AddTool(s, &mcp.Tool{
		Name: "functions",
		Description: "Show the functions and data you can use in `{{...}}` in note text and templates (arguments, fields of notes), " +
			"and the rules of templates. Read it before you write `{{...}}` other than the common ones, or change a template.",
		Annotations: ro,
	}, m.functions)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "history",
		Description: "Show the recent records (commits) of a binder: short hash, time and message.",
		Annotations: ro,
	}, m.history)

	mcp.AddTool(s, &mcp.Tool{
		Name: "create_note",
		Description: "Create a note under a parent (a note; default `index`) with a name and Markdown text. " +
			"position is the place among the parent's children, from 0; default is the last. It is private when the parent is. The text is left unrecorded until `record`. Returns the new ID.",
		Annotations: additive,
	}, m.createNote)

	mcp.AddTool(s, &mcp.Tool{
		Name: "create_diagram",
		Description: "Create a Mermaid diagram under a note with a name and Mermaid source (without ``` fences). " +
			"It is private when the parent is. To show it in a note, write `{{drawDiagram \"ID\"}}` in the note text. Returns the new ID.",
		Annotations: additive,
	}, m.createDiagram)

	mcp.AddTool(s, &mcp.Tool{
		Name: "replace_text",
		Description: "Replace a part of the text of a note, diagram, text asset or template. old_text must match exactly once (include enough surrounding text); " +
			"set replace_all to replace every match. Prefer this to write_text for small changes. Left unrecorded until `record`. " +
			"A template is not saved if its syntax is wrong.",
		Annotations: destructive,
	}, m.replaceText)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "write_text",
		Description: "Replace the whole text of a note, diagram, text asset or template. Left unrecorded until `record`. A template is not saved if its syntax is wrong.",
		Annotations: destructive,
	}, m.writeText)

	mcp.AddTool(s, &mcp.Tool{
		Name: "update_info",
		Description: "Change the name, description (detail) or private flag of a note, diagram or asset, or the name or description of a template. " +
			"For an asset, alias (its file name, also its path in the published site) can be changed too; notes refer to the asset by ID, so they keep working. Omitted fields are kept.",
		Annotations: destructive,
	}, m.updateInfo)

	mcp.AddTool(s, &mcp.Tool{
		Name: "move",
		Description: "Move a note or diagram under another parent note, or reorder it among its siblings. " +
			"position is the place among the new parent's children, from 0; default is the last.",
		Annotations: destructive,
	}, m.move)

	mcp.AddTool(s, &mcp.Tool{
		Name: "record",
		Description: "Record all unrecorded changes of a binder with a message that says what was done. " +
			"Call it once when the user's request is done. The user can review and undo it from History in Binder. " +
			"The message is shown as is in History; it is not a git commit message, so write plain sentences in the user's language " +
			"and do not add commit conventions (a type prefix such as \"docs:\", sign-off lines, trailers such as Co-Authored-By).",
		Annotations: additive,
	}, m.record)

	mcp.AddTool(s, &mcp.Tool{
		Name: "delete",
		Description: "Delete a note (without children), a diagram or an asset (without layers). Only when the user asked to delete it. " +
			"Before deleting a diagram or an asset, search for its ID: notes that use it ({{drawDiagram \"ID\"}}, {{assetsImage \"ID\"}}, {{embed \"ID\"}}) " +
			"fail to render after it is gone, so tell the user which notes use it. " +
			"It is recorded, so the user can restore it from History in Binder.",
		Annotations: destructive,
	}, m.delete)
}

func boolPtr(v bool) *bool { return &v }

func textResult(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

// --- 引数 ---

type binderArg struct {
	Binder string `json:"binder,omitempty" jsonschema:"path of the binder (the folder with binder.json). Can be omitted when binder-mcp was started with a default binder"`
}

type listBindersIn struct{}

type getTreeIn struct {
	binderArg
	RootId string `json:"root_id,omitempty" jsonschema:"show only this note and below. Default: the whole tree"`
	Depth  int    `json:"depth,omitempty" jsonschema:"how many levels to show below the root. 0 or omitted: all"`
}

type readIn struct {
	binderArg
	Id        string `json:"id" jsonschema:"ID of the note, diagram, text asset or template"`
	StartLine int    `json:"start_line,omitempty" jsonschema:"first line to show, from 1"`
	EndLine   int    `json:"end_line,omitempty" jsonschema:"last line to show"`
}

type searchIn struct {
	binderArg
	Query string `json:"query" jsonschema:"text to find"`
}

type historyIn struct {
	binderArg
	Limit int `json:"limit,omitempty" jsonschema:"how many records to show. Default 10"`
}

type createIn struct {
	binderArg
	ParentId string `json:"parent_id,omitempty" jsonschema:"ID of the parent note. Default: index"`
	Name     string `json:"name" jsonschema:"name shown in the tree"`
	Text     string `json:"text,omitempty" jsonschema:"Markdown text of a note, or Mermaid source of a diagram"`
	Detail   string `json:"detail,omitempty" jsonschema:"short description"`
	Position *int   `json:"position,omitempty" jsonschema:"place among the parent's children, from 0. Default: last"`
}

type replaceIn struct {
	binderArg
	Id         string `json:"id" jsonschema:"ID of the note, diagram, text asset or template"`
	OldText    string `json:"old_text" jsonschema:"exact text to replace"`
	NewText    string `json:"new_text" jsonschema:"text to put in its place (empty deletes old_text)"`
	ReplaceAll bool   `json:"replace_all,omitempty" jsonschema:"replace every match instead of exactly one"`
}

type writeIn struct {
	binderArg
	Id   string `json:"id" jsonschema:"ID of the note, diagram, text asset or template"`
	Text string `json:"text" jsonschema:"the whole new text"`
}

type updateInfoIn struct {
	binderArg
	Id      string  `json:"id" jsonschema:"ID of the note, diagram, asset or template"`
	Name    *string `json:"name,omitempty" jsonschema:"new name"`
	Detail  *string `json:"detail,omitempty" jsonschema:"new description"`
	Private *bool   `json:"private,omitempty" jsonschema:"true to keep it out of the published site"`
	Alias   *string `json:"alias,omitempty" jsonschema:"assets only: new file name (e.g. photo.webp), also its path in the published site"`
}

type moveIn struct {
	binderArg
	Id       string `json:"id" jsonschema:"ID of the note or diagram to move"`
	ParentId string `json:"parent_id,omitempty" jsonschema:"ID of the new parent note. Default: the current parent"`
	Position *int   `json:"position,omitempty" jsonschema:"place among the new parent's children, from 0. Default: last"`
}

type recordIn struct {
	binderArg
	Message string `json:"message" jsonschema:"what was done, in plain sentences for Binder's History (first line: a short summary). Not a git commit message: no type prefix, sign-off or trailers"`
}

type deleteIn struct {
	binderArg
	Id string `json:"id" jsonschema:"ID of the note, diagram or asset to delete"`
}

// --- 読む ---

func (m *Manager) listBinders(_ context.Context, _ *mcp.CallToolRequest, _ listBindersIn) (*mcp.CallToolResult, any, error) {
	var sb strings.Builder
	seen := map[string]bool{}
	add := func(dir, mark string) {
		if dir == "" || seen[pathKey(dir)] {
			return
		}
		seen[pathKey(dir)] = true
		name := "(not found)"
		if meta, err := fs.LoadMeta(dir); err == nil && meta != nil {
			name = meta.Name
		}
		fmt.Fprintf(&sb, "- %s: %s%s\n", name, dir, mark)
	}
	if m.opts.DefaultBinder != "" {
		add(m.opts.DefaultBinder, " (default)")
	}
	for _, h := range settings.GetHistories() {
		add(h, "")
	}
	if sb.Len() == 0 {
		return textResult("No binders. Ask the user for the path of the binder (the folder with binder.json)."), nil, nil
	}
	return textResult(sb.String()), nil, nil
}

func (m *Manager) getTree(_ context.Context, _ *mcp.CallToolRequest, in getTreeIn) (*mcp.CallToolResult, any, error) {
	var out string
	err := m.with(in.Binder, false, func(e *entry) error {
		tree, err := e.b.GetBinderTree()
		if err != nil {
			return err
		}
		roots := tree.Data
		if in.RootId != "" {
			leaf := findLeaf(tree.Data, in.RootId)
			if leaf == nil {
				return fmt.Errorf("no note with ID %s", in.RootId)
			}
			roots = []*bjson.Leaf{leaf}
		}
		var sb strings.Builder
		if e.readOnly {
			sb.WriteString("(read-only: the binder is open in Binder)\n")
		}
		writeOutline(&sb, roots, 0, in.Depth)
		if in.RootId == "" {
			if err := writeTemplates(&sb, e.b); err != nil {
				return err
			}
		}
		out = sb.String()
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult(out), nil, nil
}

func writeOutline(sb *strings.Builder, leaves []*bjson.Leaf, level, depth int) {
	for _, l := range sortedLeaves(leaves) {
		var flags []string
		if l.Private {
			flags = append(flags, "private")
		}
		if l.Type == "asset" && l.Mime != "" {
			flags = append(flags, l.Mime)
		}
		f := ""
		if len(flags) > 0 {
			f = " [" + strings.Join(flags, ", ") + "]"
		}
		fmt.Fprintf(sb, "%s- %s: %s (%s)%s\n", strings.Repeat("  ", level), l.Type, l.Name, l.Id, f)
		if depth == 0 || level+1 < depth {
			writeOutline(sb, l.Children, level+1, depth)
		} else if len(l.Children) > 0 {
			fmt.Fprintf(sb, "%s  - ... %d more\n", strings.Repeat("  ", level), len(l.Children))
		}
	}
}

// writeTemplates はテンプレートを種類ごとに並べる。テンプレートはツリー（structures）に載らないので、ツリーの後ろに足す。
// 各種類の先頭（seq が最小）が、新しく作るノート・図の既定。
func writeTemplates(sb *strings.Builder, b *binder.Binder) error {
	layouts, contents, diagrams, err := b.GetHTMLTemplates()
	if err != nil {
		return xerrors.Errorf("GetHTMLTemplates() error: %w", err)
	}
	if len(layouts)+len(contents)+len(diagrams) == 0 {
		return nil
	}
	sb.WriteString("\nTemplates (how published pages look; see `functions` before changing one):\n")
	for _, list := range [][]*bjson.Template{layouts, contents, diagrams} {
		for i, t := range list {
			f := ""
			if i == 0 {
				f = " [default]"
			}
			fmt.Fprintf(sb, "- template %s: %s (%s%s)%s\n", t.Typ, t.Name, templatePrefix, t.Id, f)
		}
	}
	return nil
}

func sortedLeaves(leaves []*bjson.Leaf) []*bjson.Leaf {
	rtn := append([]*bjson.Leaf(nil), leaves...)
	sort.SliceStable(rtn, func(i, j int) bool { return rtn[i].Seq < rtn[j].Seq })
	return rtn
}

func findLeaf(leaves []*bjson.Leaf, id string) *bjson.Leaf {
	for _, l := range leaves {
		if l.Id == id {
			return l
		}
		if f := findLeaf(l.Children, id); f != nil {
			return f
		}
	}
	return nil
}

func (m *Manager) read(_ context.Context, _ *mcp.CallToolRequest, in readIn) (*mcp.CallToolResult, any, error) {
	var out string
	err := m.with(in.Binder, false, func(e *entry) error {
		typ, id, err := typeOf(e.b, in.Id)
		if err != nil {
			return err
		}
		text, err := readText(e.b, typ, id)
		if err != nil {
			return err
		}
		var sb strings.Builder
		if err := writeHeader(&sb, e.b, typ, id); err != nil {
			return err
		}
		lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		from, to := 1, len(lines)
		if in.StartLine > 0 {
			from = in.StartLine
		}
		if in.EndLine > 0 && in.EndLine < to {
			to = in.EndLine
		}
		fmt.Fprintf(&sb, "lines: %d\n---\n", len(lines))
		for i := from; i <= to; i++ {
			fmt.Fprintf(&sb, "%d\t%s\n", i, lines[i-1])
		}
		out = sb.String()
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult(out), nil, nil
}

// writeHeader は read の本文の前に出す、名前・説明・親など。
func writeHeader(sb *strings.Builder, b *binder.Binder, typ, id string) error {
	if typ == "template" {
		t, err := b.GetTemplate(id)
		if err != nil {
			return xerrors.Errorf("GetTemplate(%s) error: %w", id, err)
		}
		fmt.Fprintf(sb, "type: template\nid: %s%s\ntemplate_type: %s\nname: %s\n", templatePrefix, t.Id, t.Typ, t.Name)
		if t.Detail != "" {
			fmt.Fprintf(sb, "detail: %s\n", t.Detail)
		}
		return nil
	}

	s, err := b.GetStructure(id)
	if err != nil {
		return err
	}
	fmt.Fprintf(sb, "type: %s\nname: %s\n", typ, s.Name)
	if s.Detail != "" {
		fmt.Fprintf(sb, "detail: %s\n", s.Detail)
	}
	fmt.Fprintf(sb, "parent: %s\n", s.ParentId)
	if s.Private {
		sb.WriteString("private: true\n")
	}

	// 使っているテンプレート（ページの見た目を直す頼みで、どれを直せばよいか分かるように）
	switch typ {
	case "note":
		n, err := b.GetNote(id)
		if err != nil {
			return xerrors.Errorf("GetNote(%s) error: %w", id, err)
		}
		writeTemplateRef(sb, b, "layout_template", n.LayoutTemplate)
		writeTemplateRef(sb, b, "content_template", n.ContentTemplate)
	case "diagram":
		d, err := b.GetDiagram(id)
		if err != nil {
			return xerrors.Errorf("GetDiagram(%s) error: %w", id, err)
		}
		writeTemplateRef(sb, b, "style_template", d.StyleTemplate)
	case "asset":
		// 公開先のパスと、何の中身か（CSS・JS など）が分かるように
		a, err := b.GetAsset(id)
		if err != nil {
			return xerrors.Errorf("GetAsset(%s) error: %w", id, err)
		}
		fmt.Fprintf(sb, "alias: %s\nmime: %s\n", a.Alias, a.Mime)
	}
	return nil
}

func writeTemplateRef(sb *strings.Builder, b *binder.Binder, label, id string) {
	if id == "" {
		return
	}
	name := "(not found)"
	if t, err := b.GetTemplate(id); err == nil {
		name = t.Name
	}
	fmt.Fprintf(sb, "%s: %s (%s%s)\n", label, name, templatePrefix, id)
}

func (m *Manager) search(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(in.Query) == "" {
		return nil, nil, errors.New("query is empty")
	}
	var sb strings.Builder
	count := 0
	err := m.with(in.Binder, false, func(e *entry) error {
		e.b.Search(ctx, in.Query, func(r binder.SearchResult) {
			count++
			id := r.Id
			if r.Typ == "template" {
				id = templatePrefix + id
			}
			fmt.Fprintf(&sb, "- %s: %s (%s)\n", r.Typ, r.Name, id)
			for _, mt := range r.Matches {
				fmt.Fprintf(&sb, "  %d\t%s\n", mt.Line, strings.TrimSpace(mt.Content))
			}
		})
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if count == 0 {
		return textResult("No match."), nil, nil
	}
	return textResult(sb.String()), nil, nil
}

func (m *Manager) history(_ context.Context, _ *mcp.CallToolRequest, in historyIn) (*mcp.CallToolResult, any, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 10
	}
	var sb strings.Builder
	err := m.with(in.Binder, false, func(e *entry) error {
		commits, _, err := e.b.GetOverallHistory(limit, 0)
		if err != nil {
			return err
		}
		for _, c := range commits {
			h := c.Hash
			if len(h) > 7 {
				h = h[:7]
			}
			fmt.Fprintf(&sb, "- %s %s %s\n", h, c.When.Format("2006-01-02 15:04"), strings.SplitN(strings.TrimSpace(c.Message), "\n", 2)[0])
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult(sb.String()), nil, nil
}

// --- 書く ---

func (m *Manager) createNote(_ context.Context, _ *mcp.CallToolRequest, in createIn) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, nil, errors.New("name is empty")
	}
	var id string
	err := m.with(in.Binder, true, func(e *entry) error {
		parent, err := parentNote(e.b, in.ParentId)
		if err != nil {
			return err
		}
		private, err := parentPrivate(e.b, parent)
		if err != nil {
			return err
		}
		n, err := e.b.EditNoteLast(&bjson.Note{ParentId: parent, Name: in.Name, Detail: in.Detail, Private: private}, "")
		if err != nil {
			return xerrors.Errorf("EditNote() error: %w", err)
		}
		id = n.Id
		if in.Text != "" {
			if err := e.b.SaveNote(id, []byte(in.Text)); err != nil {
				return xerrors.Errorf("SaveNote() error: %w", err)
			}
		}
		// 位置の指定が無ければ最後（EditNoteLast / EditDiagramLast で作ったまま）
		if in.Position != nil {
			return place(e.b, id, parent, *in.Position)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult(fmt.Sprintf("Created note %s (%s).", in.Name, id)), nil, nil
}

func (m *Manager) createDiagram(_ context.Context, _ *mcp.CallToolRequest, in createIn) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, nil, errors.New("name is empty")
	}
	var id string
	err := m.with(in.Binder, true, func(e *entry) error {
		parent, err := parentNote(e.b, in.ParentId)
		if err != nil {
			return err
		}
		private, err := parentPrivate(e.b, parent)
		if err != nil {
			return err
		}
		d, err := e.b.EditDiagramLast(&bjson.Diagram{ParentId: parent, Name: in.Name, Detail: in.Detail, Private: private})
		if err != nil {
			return xerrors.Errorf("EditDiagram() error: %w", err)
		}
		id = d.Id
		if in.Text != "" {
			if err := e.b.SaveDiagram(id, []byte(in.Text)); err != nil {
				return xerrors.Errorf("SaveDiagram() error: %w", err)
			}
		}
		// 位置の指定が無ければ最後（EditNoteLast / EditDiagramLast で作ったまま）
		if in.Position != nil {
			return place(e.b, id, parent, *in.Position)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult(fmt.Sprintf("Created diagram %s (%s). Write {{drawDiagram \"%s\"}} in a note to show it.", in.Name, id, id)), nil, nil
}

func (m *Manager) replaceText(_ context.Context, _ *mcp.CallToolRequest, in replaceIn) (*mcp.CallToolResult, any, error) {
	if in.OldText == "" {
		return nil, nil, errors.New("old_text is empty")
	}
	var n int
	err := m.with(in.Binder, true, func(e *entry) error {
		typ, id, err := typeOf(e.b, in.Id)
		if err != nil {
			return err
		}
		text, err := readText(e.b, typ, id)
		if err != nil {
			return err
		}
		replaced, count, err := replaceUnique(text, in.OldText, in.NewText, in.ReplaceAll)
		if err != nil {
			return err
		}
		n = count
		return writeText(e.b, typ, id, replaced)
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult(fmt.Sprintf("Replaced %d place(s).", n)), nil, nil
}

// replaceUnique は text の old を new に置き換える。all でなければ、ちょうど 1 か所に決まらないとエラー。
// 本文が CRLF で、old に LF しか無ければ、改行を CRLF に揃えてから探す。
func replaceUnique(text, old, new string, all bool) (string, int, error) {
	if strings.Contains(text, "\r\n") && !strings.Contains(old, "\r\n") && strings.Contains(old, "\n") {
		old = strings.ReplaceAll(old, "\n", "\r\n")
		new = strings.ReplaceAll(strings.ReplaceAll(new, "\r\n", "\n"), "\n", "\r\n")
	}
	count := strings.Count(text, old)
	switch {
	case count == 0:
		return "", 0, errors.New("old_text was not found. Read the text again and copy it exactly (without the line numbers)")
	case count > 1 && !all:
		return "", 0, fmt.Errorf("old_text matches %d places. Include more surrounding text so it matches once, or set replace_all", count)
	}
	if all {
		return strings.ReplaceAll(text, old, new), count, nil
	}
	return strings.Replace(text, old, new, 1), 1, nil
}

func (m *Manager) writeText(_ context.Context, _ *mcp.CallToolRequest, in writeIn) (*mcp.CallToolResult, any, error) {
	err := m.with(in.Binder, true, func(e *entry) error {
		typ, id, err := typeOf(e.b, in.Id)
		if err != nil {
			return err
		}
		return writeText(e.b, typ, id, in.Text)
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult("Written."), nil, nil
}

func (m *Manager) updateInfo(_ context.Context, _ *mcp.CallToolRequest, in updateInfoIn) (*mcp.CallToolResult, any, error) {
	if in.Name == nil && in.Detail == nil && in.Private == nil && in.Alias == nil {
		return nil, nil, errors.New("nothing to change: give name, detail, private or alias")
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, nil, errors.New("name is empty")
	}
	if in.Alias != nil && strings.TrimSpace(*in.Alias) == "" {
		return nil, nil, errors.New("alias is empty")
	}
	err := m.with(in.Binder, true, func(e *entry) error {
		typ, id, err := typeOf(e.b, in.Id)
		if err != nil {
			return err
		}
		if in.Alias != nil && typ != "asset" {
			return fmt.Errorf("%s is a %s; only an asset has an alias here", id, typ)
		}
		switch typ {
		case "note":
			n, err := e.b.GetNote(id)
			if err != nil {
				return err
			}
			if in.Name != nil {
				n.Name = *in.Name
			}
			if in.Detail != nil {
				n.Detail = *in.Detail
			}
			if in.Private != nil {
				n.Private = *in.Private
			}
			_, err = e.b.EditNote(n, "")
			return err
		case "diagram":
			d, err := e.b.GetDiagram(id)
			if err != nil {
				return err
			}
			if in.Name != nil {
				d.Name = *in.Name
			}
			if in.Detail != nil {
				d.Detail = *in.Detail
			}
			if in.Private != nil {
				d.Private = *in.Private
			}
			_, err = e.b.EditDiagram(d)
			return err
		case "asset":
			// 画面（アセットの情報ダイアログ）と同じく EditAsset で書く。中身は変えない
			a, err := e.b.GetAsset(id)
			if err != nil {
				return err
			}
			if in.Name != nil {
				a.Name = *in.Name
			}
			if in.Detail != nil {
				a.Detail = *in.Detail
			}
			if in.Private != nil {
				a.Private = *in.Private
			}
			if in.Alias != nil {
				a.Alias = strings.TrimSpace(*in.Alias)
			}
			_, err = e.b.EditAsset(a, "")
			if errors.Is(err, db.DuplicateAlias) {
				return fmt.Errorf("another asset already uses the alias %s. Choose another one", a.Alias)
			}
			return err
		case "template":
			if in.Private != nil {
				return errors.New("a template has no private flag")
			}
			t, err := e.b.GetTemplate(id)
			if err != nil {
				return err
			}
			if in.Name != nil {
				t.Name = *in.Name
			}
			if in.Detail != nil {
				t.Detail = *in.Detail
			}
			_, err = e.b.EditTemplate(t)
			return err
		}
		return fmt.Errorf("%s is a %s; only notes, diagrams, assets and templates can be changed", id, typ)
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult("Updated."), nil, nil
}

func (m *Manager) move(_ context.Context, _ *mcp.CallToolRequest, in moveIn) (*mcp.CallToolResult, any, error) {
	if in.Id == indexId {
		return nil, nil, errors.New("index is the root and cannot be moved")
	}
	err := m.with(in.Binder, true, func(e *entry) error {
		s, err := e.b.GetStructure(in.Id)
		if err != nil {
			return xerrors.Errorf("no note or diagram with ID %s: %w", in.Id, err)
		}
		parent := s.ParentId
		if in.ParentId != "" {
			if parent, err = parentNote(e.b, in.ParentId); err != nil {
				return err
			}
			// 自分の下へは動かせない
			tree, err := e.b.GetBinderTree()
			if err != nil {
				return err
			}
			if self := findLeaf(tree.Data, in.Id); self != nil && (in.Id == parent || findLeaf(self.Children, parent) != nil) {
				return errors.New("cannot move a note under itself or its descendants")
			}
		}
		pos := -1
		if in.Position != nil {
			pos = *in.Position
		}
		return place(e.b, in.Id, parent, pos)
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult("Moved."), nil, nil
}

func (m *Manager) record(_ context.Context, _ *mcp.CallToolRequest, in recordIn) (*mcp.CallToolResult, any, error) {
	msg := strings.TrimSpace(in.Message)
	if msg == "" {
		return nil, nil, errors.New("message is empty: say what was done")
	}
	var n int
	err := m.with(in.Binder, true, func(e *entry) error {
		var err error
		n, err = e.b.CommitModified(msg)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	if n == 0 {
		return textResult("Nothing to record (creating and moving are recorded when done)."), nil, nil
	}
	return textResult(fmt.Sprintf("Recorded %d file(s). The user can review or undo it from History in Binder.", n)), nil, nil
}

func (m *Manager) delete(_ context.Context, _ *mcp.CallToolRequest, in deleteIn) (*mcp.CallToolResult, any, error) {
	if in.Id == indexId {
		return nil, nil, errors.New("index is the root and cannot be deleted")
	}
	err := m.with(in.Binder, true, func(e *entry) error {
		typ, id, err := typeOf(e.b, in.Id)
		if err != nil {
			return err
		}
		switch typ {
		case "note":
			_, err = e.b.RemoveNote(id, false)
			if errors.Is(err, binder.ErrNoteHasChildren) {
				return errors.New("the note has children. Move or delete them first")
			}
			return err
		case "diagram":
			_, err = e.b.RemoveDiagram(id)
			return err
		case "asset":
			// 画面と同じく、レイヤーを持つアセットは消さない（子を持つノートと同じ）
			_, err = e.b.RemoveAsset(id)
			if errors.Is(err, binder.ErrAssetHasLayers) {
				return errors.New("the asset has layers. Delete them in Binder first")
			}
			return err
		}
		if typ == "template" {
			return errors.New("templates cannot be deleted with these tools. Ask the user to delete it in Binder")
		}
		return fmt.Errorf("%s is a %s; only notes, diagrams and assets can be deleted", id, typ)
	})
	if err != nil {
		return nil, nil, err
	}
	return textResult("Deleted."), nil, nil
}

// --- 共通 ---

// templatePrefix は、テンプレートの ID の頭に付けて渡す印。
// テンプレートはツリー（structures）に載らず、ID がノートと同じこともある（blog のプリセットはノートもテンプレートも index）。
// 印が無い ID はツリーを先に探すので、そのときはテンプレートを指せない。get_tree・read はテンプレートの ID を印付きで出す。
const templatePrefix = "template:"

// typeOf は ID の種類（note / diagram / asset / layer / template）と、印を外した ID を返す。
// template: で始まればテンプレートだけを探す。印が無ければツリーを探し、無ければテンプレートを探す。
func typeOf(b *binder.Binder, id string) (string, string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", "", errors.New("id is empty")
	}
	if tid, ok := strings.CutPrefix(id, templatePrefix); ok {
		if t, err := b.GetTemplate(tid); err == nil && t != nil {
			return "template", tid, nil
		}
		return "", "", fmt.Errorf("no template with ID %s (get_tree shows the IDs)", id)
	}
	s, err := b.GetStructure(id)
	if err == nil && s != nil {
		return s.Typ, id, nil
	}
	if t, err := b.GetTemplate(id); err == nil && t != nil {
		return "template", id, nil
	}
	return "", "", fmt.Errorf("no note, diagram or template with ID %s (get_tree shows the IDs)", id)
}

func readText(b *binder.Binder, typ, id string) (string, error) {
	var buf bytes.Buffer
	var err error
	switch typ {
	case "note":
		err = b.ReadNote(&buf, id)
	case "diagram":
		err = b.ReadDiagram(&buf, id)
	case "template":
		err = b.ReadTemplate(&buf, id)
	case "asset":
		return readAssetText(b, id)
	default:
		return "", fmt.Errorf("%s is a %s; only notes, diagrams, text assets and templates have text here", id, typ)
	}
	if err != nil {
		return "", xerrors.Errorf("read %s error: %w", id, err)
	}
	return buf.String(), nil
}

func writeText(b *binder.Binder, typ, id, text string) error {
	switch typ {
	case "note":
		return b.SaveNote(id, []byte(text))
	case "diagram":
		return b.SaveDiagram(id, []byte(text))
	case "template":
		// 壊れたテンプレートは、それを使うページがすべて描けなくなるので、保存する前に構文を確かめる
		t, err := b.GetTemplate(id)
		if err != nil {
			return xerrors.Errorf("GetTemplate(%s) error: %w", id, err)
		}
		if err := binder.CheckTemplate(bjson.TemplateType(t.Typ), text); err != nil {
			return fmt.Errorf("not saved: the template has a syntax error (`functions` shows the functions and rules): %v", err)
		}
		return b.SaveTemplate(id, []byte(text))
	case "asset":
		// 画面のテキストアセットの編集と同じく SaveAssetContent で書く（record まで未記録）。バイナリは断る
		if _, err := readAssetText(b, id); err != nil {
			return err
		}
		return b.SaveAssetContent(id, []byte(text))
	}
	return fmt.Errorf("%s is a %s; only notes, diagrams, text assets and templates can be written", id, typ)
}

// readAssetText はテキストのアセットの中身を返す。バイナリ（画像など）と、UTF-8 でない中身は断る
// （文字列として置き換えて書き戻すと壊れるため）。
func readAssetText(b *binder.Binder, id string) (string, error) {
	data, a, err := b.ReadAssetBytes(id)
	if err != nil {
		return "", xerrors.Errorf("ReadAssetBytes(%s) error: %w", id, err)
	}
	if a.Binary || !utf8.Valid(data) {
		return "", fmt.Errorf("%s is a binary asset (%s); only text assets can be read or written here", id, a.Mime)
	}
	return string(data), nil
}

// parentNote は親に指定された ID が note か確かめる。空なら index。
func parentNote(b *binder.Binder, id string) (string, error) {
	if strings.TrimSpace(id) == "" {
		return indexId, nil
	}
	typ, id, err := typeOf(b, id)
	if err != nil {
		return "", err
	}
	if typ != "note" {
		return "", fmt.Errorf("the parent %s is a %s; the parent must be a note", id, typ)
	}
	return id, nil
}

// parentPrivate は親のノートが非公開かを返す。画面（BinderTree）と同じく、新しく作るものは親の非公開を引き継ぐ。
func parentPrivate(b *binder.Binder, parent string) (bool, error) {
	n, err := b.GetNote(parent)
	if err != nil {
		return false, xerrors.Errorf("GetNote(%s) error: %w", parent, err)
	}
	return n.Private, nil
}

// place は id を parent の子の pos 番目（0 から。負なら最後）に置く。MoveNode は親の子をすべて並べて渡す。
func place(b *binder.Binder, id, parent string, pos int) error {
	tree, err := b.GetBinderTree()
	if err != nil {
		return err
	}
	var siblings []*bjson.Leaf
	if p := findLeaf(tree.Data, parent); p != nil {
		siblings = sortedLeaves(p.Children)
	}
	ids := make([]string, 0, len(siblings)+1)
	for _, s := range siblings {
		if s.Id != id {
			ids = append(ids, s.Id)
		}
	}
	if pos < 0 || pos > len(ids) {
		pos = len(ids)
	}
	ids = append(ids[:pos], append([]string{id}, ids[pos:]...)...)
	if err := b.MoveNode(parent, ids); err != nil {
		return xerrors.Errorf("MoveNode() error: %w", err)
	}
	return nil
}
