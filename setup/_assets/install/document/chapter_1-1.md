# Chapter 1-1: Writing Notes

The text of a note is Markdown. Headings, lists, tables and code blocks can be used as usual.

## Functions

Text between `{{"{{"}}` and `}}` is a function. Binder runs the functions first, then shows the result as Markdown.

| Function | What it does |
|---|---|
| `drawDiagram` | Draws a diagram |
| `link` | Makes a link to another note |
| `assetsImage` | Shows an image asset |
| `embed` | Puts in the text of another note or a text asset |

To write `{{"{{"}}` as plain text, write it as a string: `{{"{{"}}"{{"{{"}}"}}`.

## Templates

The text of a note is placed in its content template, and the content template is placed in its layout template. The default content template has only one line, which is where the note text goes:

```
{{"{{"}} .Marked }}
```
