# Chapter 3-2: Stylesheets

A stylesheet is a text asset with CSS. The layout template loads it with `assets`:

```
<link rel="stylesheet" href="{{"{{"}}assets "019e38a8-26ab-737e-892a-2607ca76b639"}}">
```

## The layout template

The layout template is the whole HTML page. This binder's layout loads the stylesheet, shows the name of the binder, puts the page in `<main>`, and lists the children of the page under it:

```
<head>
  <title>{{"{{"}} .Home.Name }}</title>
  <link rel="stylesheet" href="{{"{{"}}assets "019e38a8-26ab-737e-892a-2607ca76b639"}}">
</head>
<body>
  <h1>{{"{{"}} .Home.Name }}</h1>
  <main>
    {{"{{"}} template "Content" . }}
  </main>
  <ul>
    {{"{{"}} range childrenNotes 10 }}
      <li><a href="{{"{{"}}.Link}}">{{"{{"}} .Name }}</a></li>
    {{"{{"}} end }}
  </ul>
</body>
```

A change to the stylesheet or the layout changes every page that uses it.
