# Chapter 3-1: Images

An image asset is shown in a note with `assetsImage`:

```
{{"{{"}}assetsImage "ID"}}
```

It becomes an `<img>` element with the `binderAssets` class. A class can be added as the second argument:

```
{{"{{"}}assetsImage "ID" "photo"}}
```

```
.binderAssets.photo { max-width: 100%; border-radius: 4px; }
```

## In templates

`assets` gives only the URL of an asset. Use it in templates and attributes, for example for an icon:

```
<link rel="icon" href="{{"{{"}}assets "ID"}}">
```

> TODO: add an image asset and show it here
