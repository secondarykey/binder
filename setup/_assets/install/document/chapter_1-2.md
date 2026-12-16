# Chapter 1-2: Linking Notes

Notes are linked by ID, not by file path, so links keep working when you rename or move a note.

## link

`link` makes a link to a note, diagram or asset. Without text, the link shows the name of the target.

```
{{"{{"}}link "019e389d-3c37-775d-a9bd-34623dd39f2a"}}
{{"{{"}}link "019e389d-3c37-775d-a9bd-34623dd39f2a" "Read about diagrams"}}
```

The result:

- {{link "019e389d-3c37-775d-a9bd-34623dd39f2a"}}
- {{link "019e389d-3c37-775d-a9bd-34623dd39f2a" "Read about diagrams"}}

## url

`url` gives only the URL. Use it in templates and in HTML attributes.

```
<a href="{{"{{"}}url "019e389d-3c37-775d-a9bd-34623dd39f2a"}}" class="button">Chapter 1</a>
```

In note text, use `link`. A Markdown link such as `[text]({{"{{"}}url "ID"}})` does not work.
