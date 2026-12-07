// Notes is a notes app in native UI: notes in a sidebar, each edited as
// rich text (package ui/richtext), with a toolbar of its formats, the
// Format menu, links, Markdown shortcuts and export, and the notes saved
// as JSON in the user's configuration directory.
//
//	go run ./examples/notes
//
// It runs in browsers too, where it keeps the notes in memory:
//
//	go run ./cmd/mygo dev -web examples/notes
package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// note is a note: its text, saved, and the document the editor edits.
type note struct {
	ID      int           `json:"id"`
	Text    richtext.Text `json:"text"`
	Updated time.Time     `json:"updated"`
	doc     *richtext.Document
	// updated is Updated, for the view to follow.
	updated *ui.Signal[time.Time]
}

// document returns the note's document, made the first time.
func (n *note) document() *richtext.Document {
	if n.doc == nil {
		n.doc = richtext.NewDocument(n.Text)
	}
	return n.doc
}

// edited returns when the note was last edited, following it.
func (n *note) edited() time.Time {
	if n.updated == nil {
		n.updated = ui.NewSignal(n.Updated)
	}
	return n.updated.Get()
}

// title returns the first line of the note, or "New Note": a binding
// reading it follows the note's text.
func (n *note) title() string {
	s := n.document().Text().PlainText()
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if s = strings.TrimSpace(s); s == "" {
		return "New Note"
	}
	return s
}

// item is a note's item in the sidebar.
type item struct {
	id    int
	title string
}

type app struct {
	notes *ui.Signal[[]*note]
	// selected is the ID of the note shown.
	selected *ui.Signal[string]
	next     int
	// linkOpen shows the popover asking for a link's URL, linkURL.
	linkOpen *ui.Signal[bool]
	linkURL  *ui.Signal[string]
	path     string // where the notes are saved, "" in browsers
}

func newApp(notes []*note) *app {
	a := &app{
		notes:    ui.NewSignalFunc(notes, func(x, y []*note) bool { return false }),
		selected: ui.NewSignal(""),
		linkOpen: ui.NewSignal(false),
		linkURL:  ui.NewSignal(""),
	}
	for _, n := range notes {
		a.next = max(a.next, n.ID)
	}
	if len(notes) > 0 {
		a.selected.Set(strconv.Itoa(notes[0].ID))
	}
	return a
}

// current returns the note shown, following the choice.
func (a *app) current() *note {
	id := a.selected.Get()
	notes := a.notes.Peek()
	for _, n := range notes {
		if strconv.Itoa(n.ID) == id {
			return n
		}
	}
	if len(notes) == 0 {
		return a.add()
	}
	return notes[0]
}

// add adds an empty note at the top, and shows it.
func (a *app) add() *note {
	a.next++
	n := &note{ID: a.next, Updated: time.Now(), Text: richtext.TextOf(richtext.Paragraph{Style: richtext.ParagraphStyle{Heading: 1}})}
	n.document()
	a.notes.Set(append([]*note{n}, a.notes.Peek()...))
	a.selected.Set(strconv.Itoa(n.ID))
	return n
}

var (
	page    = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))
	side    = s.Of(s.Width(230), s.NoShrink(true), s.Padding(12, 0), s.Gap(8), s.Background(s.Palette.Surface))
	content = s.Of(s.Grow(1), s.MinWidth(0), s.Padding(12, 20), s.Gap(10))
	muted   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	tool    = s.Of(s.Padding(4, 9), s.MinWidth(30), s.NoShrink(true))
	toolOn  = s.Background(s.Palette.Accent.Alpha(0.18))
	divider = s.Of(s.Width(1), s.Height(20), s.Background(s.Palette.Border))
)

func (a *app) view() {
	ui.Shortcut(ui.Cmd, ui.KeyN, func() { a.add() })
	ui.Row().Style(page).Children(func() {
		ui.Column().Style(side).Children(func() {
			ui.Row().Style(s.Padding(0, 16)).Children(func() {
				ui.Text("Notes").Style(s.FontWeight(s.Bold), s.Grow(1))
				ui.Button("New").Label("New note").OnClick(func() { a.add() })
			})
			// The notes by their titles: a note whose title changes has
			// its item made anew, the others stay.
			items := ui.NewMemoFunc(func() []item {
				var out []item
				for _, n := range a.notes.Get() {
					out = append(out, item{n.ID, n.title()})
				}
				return out
			}, slices.Equal)
			ui.Sidebar(a.selected, func() {
				ui.For(items, func(it item) int { return it.id }, func(it item) {
					ui.SidebarItem(strconv.Itoa(it.id), nil, it.title)
				})
			}).Style(s.Grow(1)).Label("Notes")
		})
		// The note shown: its toolbar and editor, made anew for another.
		ui.Column().Style(content).Children(func() {
			ui.Dynamic(func() {
				n := a.current()
				ui.Untrack(func() struct{} { a.note(n); return struct{}{} })
			})
		})
	})
}

// note shows note n: its toolbar, its editor and its words.
func (a *app) note(n *note) {
	doc := n.document()
	a.toolbar(doc)
	richtext.Editor(doc, richtext.EditorOptions{
		Label:         "Note",
		Placeholder:   "Title",
		OnLinkCommand: func() { a.openLink(doc) },
		OnChange: func() {
			n.Text, n.Updated = doc.Text(), time.Now()
			n.edited()
			n.updated.Set(n.Updated)
			a.save()
		},
	}).Style(s.Grow(1))
	ui.Text(func() string {
		words := len(strings.FieldsFunc(doc.Text().PlainText(), unicode.IsSpace))
		return strconv.Itoa(words) + " words · edited " + n.edited().Format("Jan 2, 15:04")
	}).Style(muted)
}

// toolbar formats the selection of doc, showing its formats.
func (a *app) toolbar(doc *richtext.Document) {
	c := ui.Current()
	f := ui.NewMemoFunc(doc.Formatting, func(x, y richtext.Formatting) bool { return x == y })
	button := func(label, tip string, on func(f richtext.Formatting) bool, run func(), look s.Attr) ui.Element {
		return ui.Button(label).Tooltip(tip).OnClick(run).Style(s.Dynamic(func() s.Attr {
			sv := s.Of(tool, look)
			if on(f.Get()) {
				sv = s.Of(sv, toolOn)
			}
			return sv
		}))
	}
	ui.Row().Style(s.Gap(4)).Children(func() {
		// The paragraph's style, as the selection's is and as chosen.
		names := map[int]string{0: "Body", 1: "Title", 2: "Heading", 3: "Subheading"}
		levels := map[string]int{"Body": 0, "Title": 1, "Heading": 2, "Subheading": 3}
		style := ui.NewSignal("")
		ui.Watch(func() string {
			fm := f.Get()
			if fm.ParagraphsMixed {
				return ""
			}
			return names[fm.Paragraph.Heading]
		}, func(s, _ string) { style.Set(s) })
		ui.Watch(style.Get, func(s, _ string) {
			if level, ok := levels[s]; ok && f.Peek().Paragraph.Heading != level {
				doc.SetHeading(level)
			}
		})
		ui.Select(style, []string{"Title", "Heading", "Subheading", "Body"}).Style(s.Width(120), s.NoShrink(true)).Label("Paragraph style")
		ui.Box().Style(divider)
		button("B", "Bold (⌘B)", func(f richtext.Formatting) bool { return f.Bold == richtext.FormatOn }, doc.ToggleBold, s.FontWeight(s.Bold))
		button("I", "Italic (⌘I)", func(f richtext.Formatting) bool { return f.Italic == richtext.FormatOn }, doc.ToggleItalic, s.Italic(true))
		button("U", "Underline (⌘U)", func(f richtext.Formatting) bool { return f.Underline == richtext.FormatOn }, doc.ToggleUnderline, s.Underline(true))
		button("S", "Strikethrough (⇧⌘X)", func(f richtext.Formatting) bool { return f.Strikethrough == richtext.FormatOn }, doc.ToggleStrikethrough, s.Strikethrough(true))
		button("</>", "Code (⌘E)", func(f richtext.Formatting) bool { return f.Code == richtext.FormatOn }, doc.ToggleCode, s.Attr{})
		link := button("Link", "Link (⌘K)", func(f richtext.Formatting) bool { return f.Link != "" }, func() { a.openLink(doc) }, s.Attr{})
		ui.Popover(link, a.linkOpen, func(panel ui.Element) {
			ui.Row().Style(s.Gap(6)).Children(func() {
				set := func() {
					doc.SetLink(strings.TrimSpace(a.linkURL.Peek()))
					a.linkOpen.Set(false)
				}
				ui.TextInput(a.linkURL).Placeholder("https://").OnSubmit(set).Label("URL").Style(s.Width(260)).Focus()
				ui.PrimaryButton("Link").OnClick(set)
				ui.Show(func() bool { return f.Get().Link != "" }, func() {
					ui.Button("Remove").OnClick(func() {
						doc.SetLink("")
						a.linkOpen.Set(false)
					})
				})
			})
		})
		ui.Box().Style(divider)
		list := func(kind richtext.ListKind) func(f richtext.Formatting) bool {
			return func(f richtext.Formatting) bool { return f.Paragraph.List == kind }
		}
		button("•", "Bulleted list (⇧⌘8)", list(richtext.Bullets), func() { doc.ToggleList(richtext.Bullets) }, s.Attr{})
		button("1.", "Numbered list (⇧⌘7)", list(richtext.Numbers), func() { doc.ToggleList(richtext.Numbers) }, s.Attr{})
		button("☐", "Checklist (⇧⌘L)", list(richtext.Tasks), func() { doc.ToggleList(richtext.Tasks) }, s.Attr{})
		button("❝", "Quote", func(f richtext.Formatting) bool { return f.Paragraph.Quote }, doc.ToggleQuote, s.Attr{})
		button("{}", "Code block", func(f richtext.Formatting) bool { return f.Paragraph.CodeBlock }, doc.ToggleCodeBlock, s.Attr{})
		ui.Box().Style(divider)
		ui.Button("Markdown").Tooltip("Copy as Markdown").Style(tool).OnClick(func() { c.Clipboard().SetText(doc.Text().Markdown()) })
	})
}

// openLink asks for the URL of a link over the selection.
func (a *app) openLink(doc *richtext.Document) {
	a.linkURL.Set(doc.Formatting().Link)
	a.linkOpen.Set(true)
}

// load reads the saved notes, or makes the first.
func load() *app {
	var notes []*note
	path := ""
	if dir, err := os.UserConfigDir(); err == nil {
		path = filepath.Join(dir, "MyGo Notes", "notes.json")
		if b, err := os.ReadFile(path); err == nil {
			json.Unmarshal(b, &notes)
		}
	}
	if len(notes) == 0 {
		notes = []*note{{ID: 1, Updated: time.Now(), Text: welcome()}}
	}
	a := newApp(notes)
	a.path = path
	return a
}

// save writes the notes, where the app has a place for them.
func (a *app) save() {
	if a.path == "" {
		return
	}
	notes := a.notes.Peek()
	for _, n := range notes {
		if n.doc != nil {
			n.Text = n.doc.Text()
		}
	}
	b, err := json.MarshalIndent(notes, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(a.path), 0o755); err == nil {
		os.WriteFile(a.path, b, 0o644)
	}
}

// welcome is the first note.
func welcome() richtext.Text {
	code := richtext.Attributes{Code: true}
	return richtext.TextOf(
		richtext.Paragraph{Style: richtext.ParagraphStyle{Heading: 1}, Runs: []richtext.Run{{Text: "Welcome to Notes"}}},
		richtext.Paragraph{Runs: []richtext.Run{{Text: "Write with "}, {Text: "bold", Attributes: richtext.Attributes{Weight: 700}},
			{Text: ", "}, {Text: "italic", Attributes: richtext.Attributes{Italic: true}}, {Text: ", "},
			{Text: "links", Attributes: richtext.Attributes{Link: "https://github.com/egoist/mygo"}}, {Text: " and lists, from the toolbar, the Format menu or the keyboard."}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{Heading: 2}, Runs: []richtext.Run{{Text: "Try"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Tasks, Checked: true}, Runs: []richtext.Run{{Text: "Open this note"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Tasks}, Runs: []richtext.Run{{Text: "Type "}, {Text: "- ", Attributes: code}, {Text: " to start a list, "}, {Text: "# ", Attributes: code}, {Text: " for a heading"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Tasks}, Runs: []richtext.Run{{Text: "Copy the note as Markdown"}}},
		richtext.Paragraph{Runs: []richtext.Run{{Text: "Attachments sit in the line, as "},
			{Text: string(richtext.ObjectReplacement), Attributes: richtext.Attributes{Attachment: fileChip("itinerary.pdf")}},
			{Text: " does."}}},
	)
}

// fileChip returns an attachment drawn as a chip with a file's name.
func fileChip(name string) *richtext.Attachment {
	l := ui.ShapeText(name, s.FontSize(12), 0)
	return &richtext.Attachment{Name: name, Width: l.Width + 28, Height: 20, Draw: func(p *ui.Painter, r ui.Rect) {
		accent := s.Palette.Accent
		p.Fill(r, accent.Alpha(0.12), r.H/2)
		p.Fill(ui.Rect{X: r.X + 8, Y: r.Y + 6, W: 7, H: 8}, accent, 1.5)
		p.Text(l, r.X+20, r.Y+(r.H-l.Height)/2, accent)
	}}
}

func main() {
	a := load()
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Role: mygo.RoleFileMenu},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleFormatMenu},
			{Role: mygo.RoleWindowMenu},
		}))
		mygo.NewWindow(mygo.WindowOptions{
			Title:    "Notes",
			Width:    900,
			Height:   640,
			MinWidth: 560, MinHeight: 400,
			StateKey: "notes",
			Content:  ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
