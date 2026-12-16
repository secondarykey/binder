# Chapter 2-2: Styling Diagrams

There are two ways to change how a diagram looks: the diagram style template and CSS.

## Diagram style templates

A diagram style template holds Mermaid settings. This binder has one, **Base Theme**:

```
{'theme':'base'}
```

Binder puts these settings in `%%{init:...}%%` at the start of each diagram that uses the template. Change the theme to `default`, `neutral`, `dark` or `forest` to change every diagram that uses it at once.

You can make more than one diagram style template and choose one for each diagram, for example a dark theme only for slides.

## CSS

Each drawn diagram is placed in an element with the `binderSVG` class. You can add your own class as the second argument:

```
{{"{{"}}drawDiagram "ID" "wide"}}
```

Then style it in the stylesheet:

```
.binderSVG { border: 1px solid #ccc; padding: 8px; }
.binderSVG.wide { width: 100%; }
```
