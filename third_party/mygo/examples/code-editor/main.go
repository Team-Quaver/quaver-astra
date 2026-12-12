// Code editor shows MyGo's code editor and diff viewer: files of several
// languages to edit, with completions of the words of the file, hovers,
// diagnostics of TODO comments and the changes against the file as it
// was in the gutter; and the diff of those changes, side by side or
// unified, which edits the same buffer.
//
//	go run ./examples/code-editor
//
// In a Go file, complete funcdef or forrange with Tab to insert a snippet;
// Tab and Shift+Tab visit its fields, and Escape ends snippet editing. In
// README.md, Preview hides Markdown's marks off the caret's line.
package main

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"unicode"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// file is a file of the example: its text as it was, and the buffer and
// editor state editing it, kept as the view changes.
type file struct {
	name     string
	original *editor.Buffer
	editor   *editor.State
	diff     *editor.DiffState
	// modified follows whether the file has unsaved edits.
	modified *ui.Memo[bool]
}

type app struct {
	files    []*file
	selected *ui.Signal[string]
	page     *ui.Signal[int] // 0 the editor, 1 the diff
	layout   *ui.Signal[int] // the diff's: 0 split, 1 unified
	inline   *ui.Signal[string]
	wrap     *ui.Signal[bool]
	preview  *ui.Signal[bool] // Markdown's live preview
}

func newApp() *app {
	a := &app{
		selected: ui.NewSignal("server.go"),
		page:     ui.NewSignal(0),
		layout:   ui.NewSignal(0),
		inline:   ui.NewSignal("Words"),
		wrap:     ui.NewSignal(false),
		preview:  ui.NewSignal(false),
	}
	for _, s := range samples {
		a.files = append(a.files, newFile(s.name, s.text))
	}
	return a
}

func newFile(name, text string) *file {
	f := &file{name: name, original: editor.NewBuffer(text)}
	buf := editor.NewBuffer(text)
	lang := editor.LanguageForText(name, text)
	buf.SetLanguage(lang)
	f.original.SetLanguage(lang)
	f.editor = &editor.State{Buffer: buf, DiffBase: f.original, WrapGuides: []int{100}}
	f.diff = &editor.DiffState{Old: f.original, New: buf, Editable: true, HunkActions: true, LineSelection: true}
	return f
}

// current returns the file shown, following the choice.
func (a *app) current() *file {
	id := a.selected.Get()
	for _, f := range a.files {
		if f.name == id {
			return f
		}
	}
	return a.files[0]
}

var (
	page    = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))
	side    = s.Of(s.Width(200), s.NoShrink(true), s.Padding(12, 0), s.Background(s.Palette.Surface))
	content = s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill))
	toolbar = s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Padding(8, 12), s.Align(s.Center),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	grow     = s.Grow(1)
	muted    = s.TextColor(s.Palette.TextMuted)
	fill     = s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
	status   = s.Of(s.Direction(s.Horizontal), s.Gap(16), s.Padding(4, 12), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	small    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	centered = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6))
)

func (a *app) view() {
	for _, f := range a.files {
		f.modified = ui.NewMemo(func() bool {
			f.editor.Version()
			return f.editor.Buffer.Modified()
		})
	}
	// The options, on every file's editor and diff.
	ui.Effect(func() {
		wrap := a.wrap.Get()
		var inline editor.DiffInline
		switch a.inline.Get() {
		case "Characters":
			inline = editor.DiffInlineChar
		case "Off":
			inline = editor.DiffInlineNone
		default:
			inline = editor.DiffInlineWordAlt
		}
		ui.Untrack(func() struct{} {
			for _, f := range a.files {
				f.editor.SoftWrap = wrap
				f.editor.Refresh()
				f.diff.Wrap, f.diff.Inline = wrap, inline
				f.diff.Refresh()
			}
			return struct{}{}
		})
	})
	ui.Row().Style(page).Children(func() {
		ui.Column().Style(side).Children(func() {
			ui.Sidebar(a.selected, func() {
				// A file's item says when it has unsaved edits.
				ui.Dynamic(func() {
					for _, f := range a.files {
						label := f.name
						if f.modified.Get() {
							label += " •"
						}
						ui.SidebarItem(f.name, nil, label)
					}
				})
			}).Style(grow).Label("Files")
		})
		ui.Column().Style(content).Children(func() {
			ui.Row().Style(toolbar).Children(func() {
				ui.Segmented(a.page, "Editor", "Changes")
				ui.Show(func() bool { return a.page.Get() == 1 }, func() {
					ui.Segmented(a.layout, "Split", "Unified")
					ui.Select(a.inline, []string{"Words", "Characters", "Off"}).Label("Inline changes")
				})
				ui.Box().Style(grow)
				ui.Show(func() bool { return a.page.Get() == 0 && isMarkdown(a.current()) }, func() {
					ui.Text("Preview").Style(muted)
					ui.Switch(a.preview, "Live preview")
				})
				ui.Text("Wrap").Style(muted)
				ui.Switch(a.wrap, "Soft wrap")
			})
			// The file's page, made anew for another file or page.
			ui.Dynamic(func() {
				f, pg := a.current(), a.page.Get()
				ui.Untrack(func() struct{} {
					if pg == 0 {
						a.editorPage(f)
					} else {
						a.diffPage(f)
					}
					return struct{}{}
				})
			})
		})
	})
}

func (a *app) editorPage(f *file) {
	st := f.editor
	st.OnCompletion = func(r editor.CompletionRequest) {
		st.ShowCompletions(r.Offset-len(r.Prefix), wordsOf(st.Buffer, r.Prefix))
	}
	st.OnHover = func(r editor.HoverRequest) {
		word, start, end := wordAt(st.Buffer, r.Offset)
		if word == "" {
			return
		}
		n := strings.Count(st.Buffer.String(), word)
		st.ShowHover(start, end, fmt.Sprintf("%s: %d occurrence%s in %s", word, n, map[bool]string{true: "", false: "s"}[n == 1], f.name), nil)
	}
	// The TODO comments as warnings, as the text changes.
	ui.Effect(func() {
		v := st.Version()
		ui.Untrack(func() struct{} { st.SetDiagnostics(v, todos(st.Buffer)); return struct{}{} })
	})
	// Markdown as it reads, but on the lines with a caret.
	ui.Effect(func() {
		on := a.preview.Get() && isMarkdown(f)
		if on {
			st.Version()
			st.Selections()
		}
		ui.Untrack(func() struct{} {
			if on {
				rs, blocks := livePreview(st)
				st.SetReplacements(rs)
				st.SetBlocks(blocks)
				st.SetLineStyles(headingStyles(st.Buffer))
			} else {
				st.SetReplacements(nil)
				st.SetBlocks(nil)
				st.SetLineStyles(nil)
			}
			return struct{}{}
		})
	})
	editor.View(st).Style(fill).Focus()
	// The status bar, following the carets and the edits.
	ui.Row().Style(status).Children(func() {
		ui.Text(func() string {
			pos := st.CursorPos()
			s := fmt.Sprintf("Ln %d, Col %d", pos.Line+1, pos.Col+1)
			if n := len(st.Selections()); n > 1 {
				s += fmt.Sprintf(" · %d selections", n)
			}
			return s
		}).Style(small)
		ui.Text(func() string {
			added, deleted := f.diff.Stats()
			return fmt.Sprintf("+%d −%d", added, deleted)
		}).Style(small)
		ui.Box().Style(grow)
		ui.Text(func() string {
			st.Version()
			lang := "Plain Text"
			if l := st.Buffer.Language(); l != nil {
				lang = l.Name
			}
			return fmt.Sprintf("%d lines · %s", st.Buffer.LineCount(), lang)
		}).Style(small)
	})
}

func isMarkdown(f *file) bool {
	l := f.editor.Buffer.Language()
	return l != nil && l.Name == "Markdown"
}

func (a *app) diffPage(f *file) {
	d := f.diff
	ui.Show(func() bool { return len(d.Hunks()) == 0 && !d.Comparing() }, func() {
		ui.Column().Style(centered).Children(func() {
			ui.Text("No changes").Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text("Edit " + f.name + " to see its changes here.").Style(muted)
		})
	}, func() {
		// Split or unified, made anew as the layout changes.
		ui.Dynamic(func() {
			layout := editor.DiffLayout(a.layout.Get())
			ui.Untrack(func() struct{} {
				d.Layout = layout
				editor.DiffView(d).Style(fill)
				return struct{}{}
			})
		})
	})
}

// wordsOf completes prefix with the words of the buffer, as editors do
// without a language server.
func wordsOf(b *editor.Buffer, prefix string) []editor.Completion {
	seen := map[string]bool{}
	var out []editor.Completion
	words := strings.FieldsFunc(b.String(), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' })
	for _, w := range words {
		if len(w) < 3 || seen[w] || w == prefix {
			continue
		}
		seen[w] = true
		out = append(out, editor.Completion{Label: w, Kind: editor.CompletionText, Detail: "word"})
	}
	if l := b.Language(); l != nil {
		for _, k := range []string{"func", "return", "import", "package", "const", "struct", "interface", "range"} {
			if !seen[k] {
				out = append(out, editor.Completion{Label: k, Kind: editor.CompletionKeyword, Detail: "keyword"})
			}
		}
	}
	if l := b.Language(); l != nil && l.Name == "Go" {
		out = append(out, goSnippets...)
	}
	slices.SortFunc(out, func(x, y editor.Completion) int { return strings.Compare(x.Label, y.Label) })
	return out
}

// Templates are parsed once and shared by completions, not per frame.
var goSnippets = []editor.Completion{
	exampleSnippet("funcdef", "func ${1:name}(${2:args}) ${3:error} {\n\t$0\n}"),
	exampleSnippet("forrange", "for ${1:index}, ${2:value} := range ${3:items} {\n\t$0\n}"),
}

func exampleSnippet(label, source string) editor.Completion {
	s, err := editor.ParseSnippet(source)
	if err != nil {
		panic(err)
	}
	return editor.Completion{Label: label, Kind: editor.CompletionSnippet, Detail: "snippet · Tab visits fields", Snippet: s}
}

func wordAt(b *editor.Buffer, off int) (string, int, int) {
	p := b.Pos(off)
	line := b.Line(p.Line)
	isWord := func(r byte) bool {
		return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
	}
	a, z := p.Col, p.Col
	for a > 0 && isWord(line[a-1]) {
		a--
	}
	for z < len(line) && isWord(line[z]) {
		z++
	}
	start := off - (p.Col - a)
	return line[a:z], start, start + z - a
}

// todos marks the TODO comments as warnings.
func todos(b *editor.Buffer) []editor.Diagnostic {
	var out []editor.Diagnostic
	for i := range b.LineCount() {
		line := b.Line(i)
		if at := strings.Index(line, "TODO"); at >= 0 {
			start := b.Offset(editor.Pos{Line: i, Col: at})
			out = append(out, editor.Diagnostic{Start: start, End: start + len(line) - at, Severity: editor.SeverityWarning,
				Message: strings.TrimSpace(line[at:]), Source: "todo"})
		}
	}
	return out
}

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleAppMenu}, {Role: mygo.RoleEditMenu}, {Role: mygo.RoleWindowMenu}}))
		mygo.NewWindow(mygo.WindowOptions{Title: "Code editor", Width: 1200, Height: 800, Content: ui.View(a.view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
