# Chapter 1-3: Ordering Notes

The order of notes in the tree is the order of the document.

## Lists of notes

These functions give lists of notes. Use them in templates or in note text.

| Function | What it gives |
|---|---|
| `childNotes` | The children of a note, in tree order or sorted by a column |
| `latestNotes` | The newest notes of the whole binder |
| `breadcrumb` | The notes from the top page to the current note |

The top page uses `latestNotes` to show the newest notes:

```
{{"{{"}}range latestNotes 5}}<li><a href="{{"{{"}}.Link}}">{{"{{"}}.Name}}</a></li>
{{"{{"}}end}}
```

When a page is published, only published notes are listed. Private notes are never listed.

## Previous and next

`prevNote` and `nextNote` give the note before and after the current one in tree order:

```
{{"{{"}}with prevNote}}<a href="{{"{{"}}.Link}}">Previous: {{"{{"}}.Name}}</a>{{"{{"}}end}}
{{"{{"}}with nextNote}}<a href="{{"{{"}}.Link}}">Next: {{"{{"}}.Name}}</a>{{"{{"}}end}}
```

The result on this page:

<p>
{{with prevNote}}<a href="{{.Link}}">Previous: {{.Name}}</a>{{end}}
{{with nextNote}}<a href="{{.Link}}">Next: {{.Name}}</a>{{end}}
</p>
