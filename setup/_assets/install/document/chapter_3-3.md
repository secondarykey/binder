# Chapter 3-3: Text Assets

`embed` puts the text of a text asset into a note. Use it to show a file that is also published as is, such as a sample configuration or source code.

```
{{"{{"}}embed "019e38a8-26ab-737e-892a-2607ca76b639"}}
```

The stylesheet of this binder, put in by the line above:

```
{{embed "019e38a8-26ab-737e-892a-2607ca76b639"}}
```

When the stylesheet changes, this page shows the new text too.

`embed` can also put in the text of another note. A note that embeds itself, even through other notes, gives an error.
