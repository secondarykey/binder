# Functions and data in {{...}}

Note text and templates are Go templates. Binder runs `{{...}}` first, then shows the result.

- Note text: Go text/template. Its output is read as Markdown.
- layout and content templates: Go html/template. Its output is HTML. Text such as `.Name` and `.Detail` is escaped.
- Write arguments after the function name with spaces between them. Put strings and IDs in double quotes. Do not use commas or parentheses: `{{drawDiagram "ID" "wide"}}`, not `{{drawDiagram("ID", "wide")}}`.
- `[...]` below marks an argument that can be left out. You can only leave out the last ones: to give the third, give the first two too.
- If an ID does not exist, a red ERROR appears in the page. Find IDs with get_tree.
- To write `{{` as plain text, write `{{"{{"}}`.

## Templates

Templates decide how published pages look. get_tree lists them after the tree. Their IDs start with `template:` (such as `template:index`), because a template can have the same ID as a note. Give the ID with `template:` to the tools. read and search work on them, and so do replace_text and write_text. Each note uses one layout template and one content template. read shows a note's `layout_template` and `content_template`. A change to a template changes every page that uses it.

| Type | What it is | Rules |
|---|---|---|
| layout | The whole HTML page, from `<!doctype html>` to `</html>`. | Put `{{ template "Content" . }}` where the content template goes. |
| content | The part around the note text. | Write `{{ .Marked }}` where the note text goes. |
| diagram | Mermaid settings for a diagram, such as `{'theme':'base'}`. Binder puts it in `%%{init:...}%%` at the start of the diagram. | Not a Go template: no `{{...}}`. |

- Do not write `{{ define "..." }}` or the closing `{{ end }}` around a whole template. Binder adds them.
- CSS is a text asset that the layout loads with `<link rel="stylesheet" href="{{assets "ID"}}">`. These tools cannot change assets. If a change needs new CSS, put it in a `<style>` element in the layout, or tell the user what to change.
- Binder checks the syntax of layout and content templates before it saves them. A template that does not parse is not saved.

## Data

| Expression | Value |
|---|---|
| `.Home.Name` / `.Home.Detail` | Name and description of the binder |
| `.Home.Link` | Relative path to the top of the site, such as `./` or `../` |
| `.Note` / `.This` | The current note (the same thing). It has the fields in "Note fields" below. |
| `.Marked` | The note text as HTML. Use it only in content templates. |

### Note fields

These are the fields of `.Note`, and of the notes that `childNotes`, `latestNotes`, `breadcrumb`, `prevNote` and `nextNote` return.

| Field | Value |
|---|---|
| `.Id` | Note ID |
| `.Name` | Name |
| `.Detail` | Description |
| `.Link` | URL of the note's page, relative to the current page |
| `.Image` | URL of the note's meta image (for OGP) |
| `.Publish` / `.Created` / `.Updated` | Times as RFC 3339 strings. Format them with `formatDate`. |

## Functions

### Diagrams, images, assets

- `{{drawDiagram "ID" ["class"]}}`: draws a diagram. The class is added to `binderSVG`.
- `{{drawLayer "ID" ["class"]}}`: draws a layer, which is an image with shapes on it.
- `{{assetsImage "ID" ["class"]}}`: an `<img>` element for an image asset. The class is added to `binderAssets`.
- `{{assets "ID"}}`: the URL of an asset, for `href`, `src`, CSS links, and so on.
- `{{embed "ID"}}`: puts in the text of another note or of a text asset. Binder runs the `{{...}}` in that text too. A note that embeds itself, even through other notes, gives an error.

### Links

- `{{link "ID" ["text"]}}`: an `<a>` element that links to a note, diagram, layer or asset. Without text, the link shows the name. In note text, use `link`. A Markdown link such as `[text]({{url "ID"}})` does not work.
- `{{url "ID"}}`: only the URL, by the same rules as `link`. Use it in templates and in attributes.
- `{{fullURL ["ID or path"]}}`: an absolute URL, for `og:url` and `og:image`. Without an argument, it gives the current page. An ID gives that entry. Any other string is a path relative to the current page, such as `.This.Image`. The base is the site URL in the binder settings. If Binder cannot find a base, it gives a relative URL.

### Lists of notes

- `{{childNotes [count] ["noteID"] ["order"]}}`: the child notes of the note with that ID, or of the current note when the ID is left out or is `""`. A count of -1, or no count, gives all of them. By default they are in the order of the tree (a new note is put at the top of its siblings). An order is `"column"` or `"column desc"` (or `asc`); the column is one of `seq` (the tree), `name`, `publish_date`, `republish_date`, `updated_date` and `created_date`. Notes with the same value keep the tree order. The ID and the order can each be left out, and their order does not matter: `childNotes 5 "publish_date desc"`. When a page is published, only published notes are listed. Private notes and the 404 page are never listed.
- `{{childrenNotes ...}}`: the same as `childNotes`.
- `{{latestNotes count}}`: the newest notes of the whole binder.
- `{{breadcrumb}}`: the notes from `index` to the current note, in that order.
- `{{prevNote ["noteID"] ["order"]}}` / `{{nextNote ["noteID"] ["order"]}}`: the note before or after the current one, in the order of the tree. A parent comes before its children, and children are in tree order. With an ID, only that note and the notes below it count. An order is written as for `childNotes` and sorts the children of each parent; it does not follow the order given to `childNotes`, so give both the same order to make "next" match the list. Both arguments can be left out, and their order does not matter. Each gives nil when there is none, so put it in `with`.

```
{{range childNotes}}
<a href="{{.Link}}">{{.Name}}</a> {{formatDate .Publish "2006-01-02"}}
{{end}}
{{with nextNote}}<a href="{{.Link}}">Next: {{.Name}}</a>{{end}}
```

### Text and dates

- `{{formatDate .Publish "2006-01-02 15:04"}}`: formats an RFC 3339 time. The second argument is a Go time layout.
- `{{localeDate .Publish}}`: a `<script>` that shows the time in the reader's locale.
- `{{lf2br .Detail}}`: line breaks become `<br/>`.
- `{{lf2sp .Detail}}`: line breaks become spaces.
- `{{lf2comma .Detail}}`: line breaks become commas.
- `{{replace .Detail "old" "new"}}`: replaces every "old" with "new".
- `{{lit "text"}}`: puts the text in as HTML, without escaping.
- `{{litURL "text"}}`: puts the text in as a URL, without escaping.
- `{{safe "text"}}`: gives back the same string. It does not turn off escaping. Use `lit` for that.
