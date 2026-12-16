# Chapter 2-1: Writing Diagrams

Diagrams in Binder are written in Mermaid, a text format for charts. Create a diagram under a note, write its source, and draw it in the note with `drawDiagram`.

{{drawDiagram "01a27bda-925a-743b-99ca-75b91eef5446"}}

The source of the diagram above:

```
flowchart LR
    Write[Write notes] --> Draw[Draw diagrams]
    Draw --> Preview[Preview]
    Preview --> Publish[Publish]
    Preview -.-> Write
```

And the line in this note that draws it:

```
{{"{{"}}drawDiagram "01a27bda-925a-743b-99ca-75b91eef5446"}}
```

## Kinds of diagrams

Mermaid has many kinds of diagrams, for example:

- `flowchart`: steps and decisions
- `sequenceDiagram`: messages between systems, as in {{link "019e389d-3c37-775d-a9bd-34623dd39f2a"}}
- `classDiagram`: classes and their relations
- `erDiagram`: tables of a database

Because a diagram is text, a change to it can be reviewed in History like any other change.
