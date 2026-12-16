package mcptool

// Instructions は、MCP のサーバが最初にクライアント（モデル）へ渡す説明（initialize の instructions）。
// binder-organize スキルの手順書の代わり。長くせず、詳しいことはツールの説明に書く。
// 本文の関数は、ノートを書くのによく使うものだけ。ほかの関数・引数・テンプレートの決まりは functions ツール（functions.md）に書く。
const Instructions = `Binder is a Markdown editor for technical documents. A binder is a folder (with binder.json) that holds a tree of notes (Markdown), diagrams (Mermaid) and assets (images, files). The root note has the ID "index". Templates decide how the published pages look. These tools read and change a binder the same way the Binder app does, so you do not need to touch its files directly.

How to work:
- Find the binder with list_binders, then look at the tree with get_tree. Tools use IDs; names are for people.
- Read before you change (read, search). For small edits use replace_text; use write_text only to rewrite a whole text.
- When the user's request is done, call record once with a message that says what you did. Creating and moving are recorded right away; text changes stay unrecorded until record. The user reviews and undoes changes from History in Binder.
- A record message is shown as is in Binder's History; it is not a git commit message. Write plain sentences in the user's language, a short summary on the first line. Do not apply commit conventions: no type prefix (such as "docs:"), sign-off lines or trailers (such as Co-Authored-By).
- Delete only when the user asked. Do not publish; the user does that in Binder.
- If a tool says the binder is open in the Binder app, it can only be read: ask the user to close it in Binder to change it. Do not ask this before a tool says so.
- If you need something your tools cannot reach (such as the history of another folder, or a web page), do not ask for more tools or permissions. Say what you need and why, and ask the user to get it for you.

In note text you can use these functions (the ID must exist, or the note fails to render):
- {{drawDiagram "ID"}} draws a diagram (create it with create_diagram).
- {{assetsImage "ID"}} shows an image asset.
- {{link "ID"}} is a link to another note; {{url "ID"}} is only its URL.
- {{embed "ID"}} embeds the text of a text asset.
Write {{ in normal text as {{"{{"}}. For the other functions, their arguments, the data you can use, and the rules of templates, call functions. You do not need Binder's source code.

Templates are listed at the end of get_tree with IDs that start with "template:" (a template can have the same ID as a note, such as index). Give that ID to read, replace_text and write_text. A change to a template changes every page that uses it, so change templates only when the user asks. The same goes for text assets that pages load, such as CSS and JavaScript: read, replace_text and write_text work on text assets too.

Mark places you cannot finish yourself (a screenshot to add, a fact to check) with a line that contains "TODO:", for example:
> TODO: add a screenshot of the settings tab
The user finds them by searching for "TODO:" in Binder.`
