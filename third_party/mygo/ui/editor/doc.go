// Package editor is a code editor and a diff viewer for MyGo's native UI,
// on package ui.
//
// View shows a code editor of a Buffer, as Zed's: syntax highlighting,
// several carets and selections, soft wraps, folding, finding and
// replacing, completions with editable snippets, hovers, diagnostics and
// inlay hints from the
// app or a language server, ranges shown as something else
// (SetReplacements), elements between lines (SetBlocks), and the commands
// and key bindings of code editors:
//
//	st := &editor.State{Buffer: editor.NewBuffer(src)}
//	st.Buffer.SetLanguage(editor.LanguageFor("main.go"))
//	// In the view:
//	editor.View(st).Style(s.Width(s.Fill), s.Height(s.Fill))
//
// The editor is retained, as the rest of package ui: it makes the
// elements of the lines in view as they come into it, and lays out and
// paints again only the lines whose look changed. It reads the State's
// fields as it is made and as methods that change it are called; after
// setting fields, call Refresh. A binding reading State.Version,
// CursorPos or Selections, or a DiffState's Hunks or Stats, follows
// them, as a status bar does; one reading ScrollY, ScrollX, MaxScrollX or
// VisibleLines follows scrolling and resizes, and only those.
//
// DiffView shows the changes between two buffers, as Pierre's diffs:
// side by side or unified, with the words changed highlighted, unchanged
// lines collapsed, annotations under lines, and the new side editable.
//
// A Language, package ui/syntax's, highlights its text with a Tokenizer,
// a line at a time, or with a Highlighter of its own (HighlighterFunc),
// as a parser's: the editor gives it the
// edits of the text and asks it for the tokens of the lines it shows,
// and uses what it knows of the text's structure (SyntaxSelector,
// Folder, BracketMatcher, Indenter) for selections, folds, brackets and
// indentation.
//
// Editors lay out and paint only the lines in view: a buffer of a million
// lines scrolls and edits as one of ten.
package editor
