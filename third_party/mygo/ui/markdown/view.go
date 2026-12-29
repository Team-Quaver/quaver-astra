// Package markdown shows Markdown in native UI: CommonMark with GitHub's
// extensions (tables, task lists, strikethrough, autolinks, alerts),
// footnotes and math, parsed by its own parser (package parser), themed
// with Theme, and, for a language model's replies, streamed: the
// half-written end shows what it most likely becomes, and new text comes
// in at an even pace, fading in.
//
//	markdown.View(readme, &app.md)
//	markdown.Stream(msg.Text, msg.Done, &app.md)
//
// A view is made of its blocks, each made once and keyed by where it
// starts in the source: as a reply grows by a token, only the block the
// token went into changes, and the blocks before it are neither made,
// shaped nor painted again.
package markdown

import (
	"hash/maphash"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unsafe"

	"github.com/egoist/mygo/internal/l10n"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// Options are how views show Markdown: their theme, what links and images
// do, how blocks show, and how text being written comes in. Keep one in
// the app's state and give it to every view of a kind, as the messages of
// a chat. A view reads them as it shows a block: change them before the
// views are made.
type Options struct {
	// Theme is the look: DefaultTheme of the window's theme when nil,
	// whose values those the theme leaves zero take.
	Theme *Theme
	// Extensions is the syntax read beyond CommonMark: Default when zero.
	Extensions parser.Extensions
	// PreserveLineBreaks shows a soft break within a paragraph as a line
	// break rather than a space, as CommonMark reads it: the lines a
	// chat's message was written in keep their own lines. The paragraphs
	// of lists and quotes show them alike, and the text copied keeps
	// them, the Markdown copied as hard breaks. The source is untouched.
	PreserveLineBreaks bool

	// OnLink receives the destination of a clicked link. Return true to
	// handle the click or suppress it. If OnLink is nil or returns false,
	// the view scrolls to #a-heading (or the block AnchorBlock finds),
	// opens http, https and mailto addresses in the browser, and ignores
	// other links. Footnote references always scroll without calling OnLink.
	OnLink func(url string) bool
	// LinkMenu, when set, makes the context menu of a link, given its
	// destination, as a chat's Copy Path and Reveal in Finder for a link
	// to a file: m.EditItems adds the text's Copy and Select All to it.
	// A link it leaves empty keeps the view's menu, as do links to
	// #a-heading and a link whose destination is still coming.
	LinkMenu func(m *ui.Menu, url string)
	// Menu adds items after the view's Copy as Markdown. It receives the
	// selected Markdown, or an empty string when nothing is selected.
	// With ShareSelection the surrounding container owns the menu and
	// Menu is not called.
	Menu func(m *ui.Menu, selection string)
	// Preview, when set, returns what shows while the pointer rests on a
	// link to dest, a mention's or a reference's included: a function
	// filling the tip, as ui.TooltipBase's does, or nil for the theme's
	// tip of the link's title or address alone. It runs as the tip shows,
	// so it shows what the app has at hand, fetching the rest in the
	// background. Without it, a link's tip says its title, or its address
	// where its text is not the address itself.
	Preview func(dest string) func(tip ui.Element)
	// LinkIcon, when set, makes an object at the start of a link's text,
	// from its destination and the size of the text around it in DIPs:
	// one on the baseline, inside the link, which stays on the line of
	// the link's first word and copies as nothing. When it returns false,
	// the link has none; a link still being written has none yet. It is
	// asked again whenever the paragraph changes: keep what it makes.
	LinkIcon func(dest string, size float32) (InlineObject, bool)
	// LinkColor, when set, colors the text of a link to dest, a
	// mention's, a reference's and code's included, in place of
	// Theme.Link when it returns true: a citation, or an aside, in a
	// muted color. A link still being written has none yet.
	LinkColor func(dest string) (Color, bool)
	// OnTask, when set, makes the check boxes of task list items controls
	// of the app's: a click on one, or Space or Enter while it has the
	// focus, calls it with the item's line in the view's source, from 1,
	// and the state asked for, the other one. The box keeps showing what
	// the source says, so the app writes the change into its Markdown,
	// which the view then shows. Without it, the boxes only show whether
	// their tasks are done.
	OnTask func(line int, checked bool)
	// Resolve, when set, makes mentions (@octocat) and references to
	// issues and pull requests (#123) links: it returns where one goes,
	// or false to leave it text. Without it, they show as text. It is
	// asked as their paragraph shows, and again as it changes.
	Resolve func(in parser.Inline) (dest string, ok bool)
	// CodeLink, when set, makes code within text a link where it returns
	// one: a chat links `src/app.go:12` to the file it names.
	CodeLink func(code string) (dest string, ok bool)
	// Anchor, when set, is the anchor the view scrolls to, with or
	// without its "#": the block AnchorBlock finds, the heading of that
	// slug, as Slug makes it, or an HTML anchor (<a id="…"> or
	// <a name="…">), brought to the top of the scroll containers around
	// the view, as a browser does. The view follows it, scrolling to it as
	// the document first shows it, as another document replaces it, and
	// as Anchor's value changes: a docs reader opens guide.md#install at
	// its heading. ViewElement.ScrollToAnchor scrolls to one at any time.
	Anchor func() string
	// AnchorBlock, when set, finds the block an anchor names, given the
	// view's document and the anchor without its "#", for Anchor,
	// ScrollToAnchor and the links to #an-anchor the view follows itself:
	// a notes app finds the paragraph that ends in ^block-id. It returns
	// the block's index, or -1 to look for the heading of that slug, as
	// without it. A row or a cell of a table scrolls the table into view.
	// The document is the view's: read it, never change it.
	AnchorBlock func(d *parser.Document, name string) int
	// LoadImage loads the image at url, on a goroutine of its own, for the
	// views to show; until it has, they show its description. Without
	// it, images show as their descriptions. FileImages loads files.
	LoadImage func(url string) (ui.ImageSource, error)

	// CodeBlock, when set, makes code blocks in place of DefaultCodeBlock,
	// which it can call to wrap it; Code makes the code blocks of the
	// languages it lists, as "mermaid", in place of either. They run once,
	// as the block shows: read the block's Code and Open in bindings, or
	// in a ui.Dynamic, to follow it as it is written. Read in the hook
	// itself they never change, which development builds report.
	CodeBlock func(b *CodeBlockView)
	Code      map[string]func(b *CodeBlockView)
	// WrapCode wraps the lines of code blocks rather than scrolling them
	// sideways.
	WrapCode bool
	// Math, when set, makes blocks of display math from their TeX, which
	// show as their TeX without it, and again as the TeX changes; math
	// within text shows as its TeX, unless InlineMath makes it.
	Math func(tex string)
	// InlineMath, when set, makes math within text an object of the
	// text, from its TeX and the size of the text around it in DIPs: one
	// on the baseline, which wraps with the words and copies as its
	// source, as $x_i$. When it returns false, the math shows as its
	// TeX. It is asked again whenever the paragraph changes, as for each
	// token of a paragraph streaming in: keep what it makes.
	InlineMath func(tex string, size float32) (InlineObject, bool)
	// HTML, when set, makes HTML blocks from their HTML, which show as
	// their HTML without it (except empty HTML anchor blocks such as
	// <a id="…"></a>, which stay hidden), and again as it changes; within
	// text, formatting tags (<b>, <i>, <code>, <br>, <mark>, <sub>, …),
	// <img>, <picture>/<source>, and HTML anchors (<a id="…">,
	// <a name="…">) apply, and other tags show as text.
	HTML func(html string)
	// Block, when set, is asked first for each block, given the view's
	// document and the block's index, and makes the block in its place
	// when it returns true; a block it leaves to the view shows as
	// without it. It is asked as the block shows and again as the block
	// changes, as a block streaming in does: what it made then goes. The
	// document is the view's: read it, never change it. It makes front
	// matter too (parser.ExtFrontmatter), which shows otherwise only with
	// EnableFrontmatter.
	Block func(d *parser.Document, i int) bool
	// frontmatter is set only by EnableFrontmatter, so that views that
	// don't use it don't link the collapsible block.
	frontmatter func(st *viewState, r *blockRow)

	// Reveal is how Stream shows text as it comes: DefaultReveal when nil.
	Reveal *Reveal
	// ShareSelection leaves the selection to a Selectable container around
	// the view, as one across a chat's messages, rather than giving the
	// view one of its own. Within another view, as a block its CodeBlock,
	// Code, Math or HTML makes, it shares that view's, whose Copy as
	// Markdown copies its text as the Markdown of its own source. A
	// container that is no view copies it as the view would with
	// CopyData, and as Markdown with CopyMarkdown.
	ShareSelection bool

	images sync.Map // url → *imageEntry
}

// InlineObject is math within text, as Options.InlineMath makes it, or a
// link's icon, as Options.LinkIcon does: a box Width wide, Height above
// the baseline and Depth below it, in DIPs, which Draw paints in r, its
// box in the window. Draw only paints: it may run more than once a frame.
type InlineObject struct {
	Width, Height, Depth float32
	Draw                 func(p *ui.Painter, r ui.Rect)
}

// ViewElement is a view View or Stream made.
type ViewElement struct {
	ui.Element
	revealed *ui.Signal[bool]
	st       *viewState
}

// Revealed reports whether the view shows all of its source, done fading
// in, as a signal: a chat shows a reply's time and actions once its reply
// is done and revealed, not as its last bytes arrive, while words still
// come in.
//
//	md := markdown.Stream(msg.Text, msg.Done, &app.md)
//	ui.Show(func() bool { return msg.Done.Get() && md.Revealed().Get() }, func() {
//		ui.Text(msg.Time)
//	})
//
// Text that shows at once (AtOnce, a View, an edit) is revealed as it
// comes; without a fade (Reveal.Fade negative) once its last unit shows.
// It turns false again when more text comes. Of a Stream, it tells only
// that the text that came so far shows: text held back for a sentence, a
// line or a paragraph to end keeps it false until the stream is done.
func (v *ViewElement) Revealed() ui.Reader[bool] { return v.revealed }

// ScrollToAnchor scrolls the scroll containers around the view to bring
// to their top the block Options.AnchorBlock finds for name, the heading
// of the slug name, or an HTML anchor (<a id="…"> or <a name="…">), with
// or without its "#", and reports whether the document has one. A target
// still to come, as of a document streaming in, is scrolled to as it
// shows.
func (v *ViewElement) ScrollToAnchor(name string) bool {
	return v.st.scrollToAnchor(name)
}

// View shows src, finished Markdown, as it reads: CommonMark and what
// Options.Extensions add. src may be a string, or a function, signal or
// memo of one, which the view follows, parsing again only what changed.
// Its text is selectable, across its blocks, copied as text, as HTML,
// which keeps its formatting where it is pasted (a rich text editor,
// mail, a word processor), and as Markdown (transfer.Markdown), or, with
// the context menu's Copy as Markdown (Shift+Cmd+C, Shift+Ctrl+C on Linux
// and Windows), as Markdown's text. o may be nil.
//
//	markdown.View(app.readme, &app.md)
func View[V ui.StringValue](src V, o *Options) *ViewElement {
	c := ui.Current()
	return build(c, stringReader(src), func() bool { return false }, o)
}

// Stream shows src, Markdown still being written until done is true, as
// a language model's reply: text appended to src is parsed alone, the end
// shows what its half-written syntax will most likely become (see
// Document.SetStreaming), and text comes in as Options.Reveal says,
// smoothly, fading in. Once done, it shows src as View does; what is
// still being revealed then still comes in.
//
//	markdown.Stream(msg.Text, msg.Done, &app.md)
func Stream[V ui.StringValue, D ui.BoolValue](src V, done D, o *Options) *ViewElement {
	c := ui.Current()
	d := boolReader(done)
	return build(c, stringReader(src), func() bool { return !d() }, o)
}

// stringReader returns a function reading a StringValue.
func stringReader[V ui.StringValue](v V) func() string {
	switch x := any(v).(type) {
	case func() string:
		return x
	case *ui.Signal[string]:
		return x.Get
	case *ui.Memo[string]:
		return x.Get
	case *ui.Async[string]:
		return x.Get
	}
	s := reflect.ValueOf(v).String()
	return func() string { return s }
}

// boolReader returns a function reading a BoolValue.
func boolReader[V ui.BoolValue](v V) func() bool {
	switch x := any(v).(type) {
	case func() bool:
		return x
	case *ui.Signal[bool]:
		return x.Get
	case *ui.Memo[bool]:
		return x.Get
	case *ui.Async[bool]:
		return x.Get
	}
	b := reflect.ValueOf(v).Bool()
	return func() bool { return b }
}

// viewState is what a view keeps.
type viewState struct {
	c   *ui.Context
	o   *Options
	doc *parser.Document
	ext parser.Extensions
	th  Theme
	// worn is what th took of the theme the view shows in (wear).
	worn worn
	// gen counts the documents the view showed: their blocks' rows are
	// not another's.
	gen    int
	reveal revealState
	sb     spanBuilder
	fade   func(src int) float32
	notes  map[string]int
	// noteReturn is the footnote row showing a return link, nil when none.
	// returnFrom remembers the specific reference that opened it, and
	// focusBack names a footnote whose return link should take focus and
	// scroll into view as it mounts.
	noteReturn *ui.Signal[*blockRow]
	returnFrom footnoteOrigin
	focusBack  *blockRow
	// root holds the rows of the document's blocks, and notes those of
	// its footnotes.
	root, footnotes *blockRow
	revealed        *ui.Signal[bool]
	// tick makes the view step its reveal again, ticking a timer that is
	// set.
	tick    *ui.Signal[int]
	ticking bool
	// stopTick cancels the timer ticking, as the view goes.
	stopTick func()
	// pass counts the syncs, which mark the rows they keep.
	pass int
	// tableAppend is true only while syncing a single appended suffix.
	tableAppend bool
	// Bytes before tableStable are fully opaque in both passes.
	tableStable int
	// elems notes, for copying, the block each text of the view shows,
	// by its element's ID.
	elems map[uint64]elemNote
	// nested are the views with ShareSelection made within this one's
	// blocks, whose text this one's selection holds, for copying it as
	// Markdown; cur is the row of the block being made, which a nested
	// view is noted in.
	nested []*nestedView
	cur    *blockRow
	// anchor is an anchor to scroll to once the document has it.
	anchor string
	// headings and syncHeadings follow the top-level headings once an app
	// asks for them, kept as functions so views that don't use Headings
	// link none of it.
	headings     func() []Heading
	syncHeadings func()
	// fmOpen says the block of front matter is open (EnableFrontmatter).
	fmOpen *ui.Signal[bool]
	// fmShown says Block made the front matter, which without
	// EnableFrontmatter is otherwise hidden: the block after it has room
	// above it only then.
	fmShown *ui.Signal[bool]
	// texts are the paragraphs, headings and cells the last update
	// showed, and synced counts the updates, for an effect to follow
	// what LinkColor, Resolve and CodeLink answer for them
	// (followResolvers).
	texts  []textRow
	synced *ui.Signal[int]
}

// textRow is the row of a paragraph, a heading or a cell, and its block.
type textRow struct {
	r *blockRow
	j int
}

// nestedView is a view sharing the selection of the view around it,
// made in the block of row.
type nestedView struct {
	st  *viewState
	row *blockRow
}

// footnoteOrigin remembers the particular reference that opened a footnote.
type footnoteOrigin struct {
	block    *blockRow
	row      *pieceRow
	refStart int
}

// building is the view whose blocks are being made, for the views within
// it that share its selection to note themselves in it. Elements are made
// on the main thread alone, as ui's contexts are.
var building *viewState

// making runs fn, which makes what block row r shows, noting the view as
// the one making its blocks, for views within it that share its
// selection.
func (st *viewState) making(r *blockRow, fn func()) {
	prev, cur := building, st.cur
	building, st.cur = st, r
	defer func() { building, st.cur = prev, cur }()
	fn()
}

func build(c *ui.Context, src func() string, streaming func() bool, o *Options) *ViewElement {
	if o == nil {
		o = &defaultOptions
	}
	st := &viewState{c: c, o: o, revealed: ui.NewSignal(false), tick: ui.NewSignal(0).OwnedWrite()}
	// Its colors are the palette's, which follow the window's theme; its
	// font and sizes are the theme's as the view is made, until wear.
	t := ui.Untrack(c.Theme)
	st.th, st.worn = resolve(o.Theme, DefaultTheme(t)), wornOf(t)
	ext := o.Extensions
	if ext == 0 {
		ext = parser.Default
	}
	st.doc, st.ext = parser.New(ext), ext
	st.root = newRow(blockKey{kind: parser.Root})
	st.footnotes = newRow(blockKey{kind: parser.Root})
	kidsSignal(st.root)
	kidsSignal(st.footnotes)
	th := &st.th
	look := func() style.Attr {
		return style.Of(style.FontSize(th.FontSize), style.LineHeight(th.LineHeight), style.TextColor(th.Text), style.Font(th.Font))
	}
	root := ui.Column().BaseStyle(look())
	ui.OnCleanup(func() {
		if st.ticking {
			st.stopTick()
		}
	})
	if o.ShareSelection {
		if outer := building; outer != nil && outer.cur != nil {
			n := &nestedView{st, outer.cur}
			outer.nested = append(outer.nested, n)
			ui.OnCleanup(func() {
				if i := slices.Index(outer.nested, n); i >= 0 {
					outer.nested = slices.Delete(outer.nested, i, i+1)
				}
			})
		} else {
			// A container's selection: CopyData copies it as the view does.
			shareSelection(st)
		}
	} else {
		// One selection across the view's blocks, copied as text, HTML
		// and Markdown, and as Markdown alone by the context menu's Copy
		// as Markdown and Shift+Cmd+C.
		copyMarkdown := func() {
			c.Clipboard().SetData(markdownData(st.copyMarkdown(root.SelectedTexts())))
		}
		root.OnKey(func(k ui.KeyEvent) bool {
			if k.Mods == ui.Cmd|ui.Shift && k.Key == ui.KeyC {
				copyMarkdown()
				return true
			}
			return false
		})
		root.ContextMenu(func(m *ui.Menu) {
			m.EditItems()
			m.Item(l10n.In(c.Locale()).CopyAsMarkdown()).OnClick(copyMarkdown)
			if o.Menu != nil {
				var selection string
				if parts := root.SelectedTexts(); len(parts) > 0 {
					selection = st.copyMarkdown(parts)
				}
				o.Menu(m, selection)
			}
		})
		root.Selectable().CopyData(st.copyData)
	}
	root.Children(func() {
		st.blocks(c, st.root)
		ui.Show(func() bool { return len(st.footnotes.kids.Get()) > 0 }, func() {
			ui.Column().Style(style.Dynamic(func() style.Attr {
				st.tick.Get() // as wear changes the size
				return style.Padding(th.em(1.2), 0, 0, 0)
			})).Children(func() {
				ui.Box().Style(style.Height(1), style.Background(th.Rule))
			})
			ui.For(st.footnotes.kids, rowKey, func(r *blockRow) { st.footnote(c, r) })
		})
		// Makes nothing: in a Dynamic, Context.Theme is that of the Themed
		// around the view as the window's changes too.
		ui.Dynamic(func() {
			if st.wear(c.Theme()) {
				root.BaseStyle(look())
			}
		})
	})
	st.followResolvers()
	// The text, whether it streams, and the reveal's ticks: each
	// changes what shows, which update sets, writing the rows' signals.
	ui.Watch(func() viewInput { return viewInput{src(), streaming(), st.tick.Get()} }, func(in, _ viewInput) {
		st.update(in.text, in.streaming)
	})
	if o.Anchor != nil {
		ui.Watch(o.Anchor, func(name, _ string) {
			if name != "" {
				st.scrollToAnchor(name)
			}
		})
	}
	return &ViewElement{Element: root, revealed: st.revealed, st: st}
}

// worn is what DefaultTheme takes of a window's theme: its colors are the
// palette's, which follow the theme by themselves.
type worn struct {
	font         string
	size, radius float32
}

func wornOf(t *ui.Theme) worn { return worn{t.Font, t.FontSize, t.Radius} }

// wear takes the font, the text size and the radius of t, the theme the
// view shows in, where Options.Theme sets none, and reports whether that
// changed the view's: its blocks are then made anew, at their new sizes.
func (st *viewState) wear(t *ui.Theme) bool {
	if w := wornOf(t); w != st.worn {
		st.worn = w
		th := resolve(st.o.Theme, DefaultTheme(t))
		if th.Font != st.th.Font || th.FontSize != st.th.FontSize || th.CodeBlockRadius != st.th.CodeBlockRadius {
			st.th = th
			st.gen++
			st.tick.Update(func(n int) int { return n + 1 })
			return true
		}
	}
	return false
}

var defaultOptions Options

// viewInput is what the view shows: its text, whether it streams, and the
// reveal's tick.
type viewInput struct {
	text      string
	streaming bool
	tick      int
}

// update shows text, being written while streaming: as much of it as the
// reveal shows by now.
func (st *viewState) update(text string, streaming bool) {
	now := st.c.Now()
	st.tableStable = len(st.doc.Source())
	if st.fade != nil && len(st.reveal.marks) != 0 {
		st.tableStable = st.reveal.marks[0].at
	}
	if st.reveal.last.IsZero() {
		// Text comes in from the next tick on, a unit per frame, not as
		// it arrives and at the frame after.
		st.reveal.last = now
	}
	// Whether text extends what showed, compared once here: step and
	// the document need the same verdict, and over a stream each
	// comparison scans the shown prefix.
	edited := st.reveal.shown > len(text) || !strings.HasPrefix(text, st.reveal.src[:st.reveal.shown])
	shown, revealing := st.reveal.step(now, text, streaming, st.o.Reveal, edited)
	wasStreaming := st.doc.Streaming()
	st.doc.SetStreaming(streaming || revealing)
	old := st.doc.Source()
	extended := !edited || strings.HasPrefix(text, old)
	if !extended {
		// An edit, not more of the text. One as a task checked keeps the
		// rows of the blocks where they were, and the elements and the
		// focus in them: they show what the blocks are now. A text with
		// nothing in common at its start is another document, whose
		// blocks' rows are new.
		if shown == 0 || text[0] != old[0] {
			st.gen++
		}
		if st.o.Anchor != nil {
			// The anchor, in the new document.
			st.anchor = ui.Untrack(st.o.Anchor)
		}
		st.doc.Set(text[:shown])
	} else {
		st.doc.Append(text[len(old):shown])
	}
	st.tableAppend = extended && shown > len(old) && wasStreaming == st.doc.Streaming()
	st.fade = st.reveal.fadeAt(now, st.c.Preferences().ReduceMotion, st.o.Reveal)
	if st.fade != nil {
		st.tableStable = min(st.tableStable, st.reveal.marks[0].at)
	}
	st.numberNotes()
	st.pass++
	st.texts = st.texts[:0]
	st.syncKids(st.root, 0, false, spanStyle{})
	st.syncFootnotes()
	if st.syncHeadings != nil && (!extended || shown != len(old) || wasStreaming != st.doc.Streaming()) {
		st.syncHeadings()
	}
	st.syncNoteReturn(!extended, !extended || shown != len(old) || wasStreaming != st.doc.Streaming())
	if st.synced != nil {
		st.synced.Set(st.pass)
	}
	if st.anchor != "" {
		st.scrollToAnchor(st.anchor)
	}
	st.revealed.Set(st.reveal.revealed())
	if !revealing && !st.reveal.fading() {
		// Idle: the next text to reveal starts a step of its own, not
		// one as long as the wait.
		st.reveal.last = time.Time{}
	} else if !st.ticking {
		st.ticking = true
		st.stopTick = st.c.After(16*time.Millisecond, func() {
			st.ticking = false
			st.tick.Update(func(n int) int { return n + 1 })
		})
	}
}

// blockKey names a block of the document by where it starts and what it
// is: a block that stays keeps its row, and one that becomes another
// thing, as a paragraph that a line of dashes makes a heading, has a new
// one.
type blockKey struct {
	gen, start int
	kind       parser.Kind
	level      int
	ordered    bool
	header     bool
	alert      parser.Alert
	images     bool
	// marker is an ordered list's delimiter, which its items' numbers
	// show.
	marker byte
	// align is how a table's cell aligns its text.
	align parser.Align
	// lang is a code block's language, which hooks of the options may
	// make another way.
	lang string
}

// blockRow is what shows a block: its elements follow its signals, which
// the view sets as the block changes.
type blockRow struct {
	key blockKey
	// i is the block's index in the document now, and pass the sync that
	// last saw it.
	i, pass int
	// look is the room above it and how far it faded in, which its box
	// shows. lookSig follows it for a box made while text streams in or
	// fades; a box made once the view settled shows it fixed.
	look    blockLook
	lookSig *ui.Signal[blockLook]
	// fixed says its elements show what it was as they were made: its
	// box's look and an item's marker, which a row made anew shows if
	// they change (setLook).
	fixed bool
	// The text of a paragraph, a heading or a cell: what it was made of,
	// its spans, and the pieces its RichText is made of; plain is its
	// text, as a cell's name.
	rev    uint32
	end    int
	base   spanStyle
	built  bool
	para   para
	pieces *ui.Signal[[]*pieceRow]
	plain  *ui.Signal[string]
	// The blocks inside it, and their rows by key, made for the blocks
	// that hold others.
	kids   *ui.Signal[[]*blockRow]
	kidMap map[blockKey]*blockRow
	// An item's marker and the name of its check box, which signals
	// follow but in a fixed item's; a table's row and cell's number,
	// and a footnote's.
	marker    itemMarker
	labelText string
	number    *ui.Signal[int]
	task      *ui.Signal[parser.Task]
	label     *ui.Signal[string]
	// taskRev and taskEnd key the label cache above: the revision
	// and end of the item's first paragraph when it was taken.
	taskRev uint32
	taskEnd int
	// A list's markers' width.
	width *ui.Signal[float32]
	// The text of HTML and math blocks.
	text *ui.Signal[string]
	code *codeState
	tab  *tableState
	imgs *ui.Signal[[]imageRef]
	// el is the element showing the block, once made, which anchors
	// scroll to; backEl is a footnote's return link while shown.
	el     ui.Element
	backEl ui.Element
	// ver changes as the block does, for Options.Block to be asked
	// again, and seen is what the block was as ver last changed.
	ver  *ui.Signal[int]
	seen blockSeen
}

// blockSeen is what tells that a block changed: the hash of its source
// too, as text may change for as much other text, and only a paragraph, a
// heading and a cell have a revision.
type blockSeen struct {
	end, next int
	rev       uint32
	src       uint64
}

var seenSeed = maphash.MakeSeed()

// blockLook is the room above a block, and how far it faded in: blocks
// but text fade as a whole. A negative top is room only while fmShown is
// true, above the block after front matter that Block alone may show.
type blockLook struct{ top, alpha float32 }

// itemMarker is what an item's marker shows: its number and check box.
type itemMarker struct {
	number int
	task   parser.Task
}

func newRow(k blockKey) *blockRow {
	return &blockRow{key: k, look: blockLook{alpha: 1}}
}

// kidsSignal returns the signal of r's rows, made as they are first
// shown or set.
func kidsSignal(r *blockRow) *ui.Signal[[]*blockRow] {
	if r.kids == nil {
		r.kids = ui.NewSignalFunc[[]*blockRow](nil, slices.Equal)
	}
	return r.kids
}

// kidRows returns r's rows.
func (r *blockRow) kidRows() []*blockRow {
	if r.kids == nil {
		return nil
	}
	return r.kids.Peek()
}

// settled reports whether the view shows its text as it will stay:
// nothing streams in or fades, so that what it makes now can be fixed.
func (st *viewState) settled() bool { return !st.doc.Streaming() && st.fade == nil }

// setLook gives row, among parent's, its look, and returns it, or a row
// made anew for its block if its box shows another look, fixed.
func (st *viewState) setLook(parent, row *blockRow, l blockLook) *blockRow {
	switch {
	case row.lookSig != nil:
		row.lookSig.Set(l)
	case row.fixed && l != row.look:
		row = st.renewRow(parent, row)
	}
	row.look = l
	return row
}

// renewRow replaces row, among parent's, by a new one for its block, for
// which the view makes elements anew: row's show what it was, fixed.
func (st *viewState) renewRow(parent, row *blockRow) *blockRow {
	n := newRow(row.key)
	n.i, n.pass = row.i, row.pass
	parent.kidMap[row.key] = n
	return n
}

func rowKey(r *blockRow) *blockRow { return r }

// keyOf returns the key of block i.
func (st *viewState) keyOf(i int) blockKey {
	b := st.doc.Block(i)
	k := blockKey{gen: st.gen, start: b.Start, kind: b.Kind, level: b.Level, ordered: b.Ordered, header: b.Header, alert: b.Alert}
	switch b.Kind {
	case parser.Paragraph:
		k.images = imagesOnly(st.doc.Inlines(i))
	case parser.List:
		if b.Ordered {
			k.marker = b.Marker
		}
	case parser.TableCell:
		// Its column is its place after its row.
		if a, c := st.doc.Block(st.doc.Block(b.Parent).Parent).Align, i-b.Parent-1; c < len(a) {
			k.align = a[c]
		}
	case parser.CodeBlock:
		k.lang = b.Language()
	}
	return k
}

// shows reports whether block j shows where it is: footnotes show at the
// end, an alert's marker and front matter not at all.
func (st *viewState) shows(j int) bool {
	b := st.doc.Block(j)
	switch {
	case b.Kind == parser.FootnoteDefinition:
		return false
	case b.Kind == parser.Frontmatter:
		// Shown only by EnableFrontmatter's block, or Block.
		return st.o.frontmatter != nil || st.o.Block != nil
	case b.Kind == parser.Paragraph && (st.doc.LineCount(j) == 0 ||
		strings.IndexByte(st.doc.Source()[b.Start:b.End], '<') >= 0 && isEmptyHTMLAnchorPara(st.doc.Inlines(j))):
		return false
	case b.Kind == parser.HTMLBlock && st.o.HTML == nil && isEmptyHTMLAnchorBlock(st.doc.Lines(j)):
		return false
	}
	return true
}

// syncKids makes the rows of the blocks inside block parent follow them;
// tight tells the items of a tight list.
func (st *viewState) syncKids(r *blockRow, parent int, tight bool, base spanStyle) {
	d := st.doc
	th := &st.th
	kids := st.kidsOf(r)
	first, fmHidden := true, false
	prevHeading := 0
	for j := parent + 1; j < d.Block(parent).Next; j = d.Block(j).Next {
		if !st.shows(j) {
			continue
		}
		b := d.Block(j)
		top := float32(0)
		if !first {
			top = th.em(th.BlockSpacing)
			if tight {
				top = th.em(th.ItemSpacing)
			}
			if prevHeading > 0 {
				top = th.em(th.Headings[prevHeading-1].Bottom)
			}
			if b.Kind == parser.Heading {
				top = max(top, th.em(th.Headings[b.Level-1].Top))
			}
		}
		if fmHidden {
			top, fmHidden = -top, false
		}
		row := st.setLook(r, st.rowOf(r, j), blockLook{top, st.alphaOf(j)})
		st.syncRow(row, j, tight, base)
		kids.add(row)
		prevHeading = 0
		if b.Kind == parser.Heading {
			prevHeading = b.Level
		}
		first = false
		if b.Kind == parser.Frontmatter && st.o.frontmatter == nil {
			// Shown only if Block makes it.
			fmHidden = true
			if st.fmShown == nil {
				st.fmShown = ui.NewSignal(false).OwnedWrite() // as its block is made
			}
		}
	}
	st.setKids(r, &kids)
}

// rowOf returns the row of block j in r's, made if it has none.
func (st *viewState) rowOf(r *blockRow, j int) *blockRow {
	k := st.keyOf(j)
	row := r.kidMap[k]
	if row == nil {
		if r.kidMap == nil {
			r.kidMap = map[blockKey]*blockRow{}
		}
		row = newRow(k)
		r.kidMap[k] = row
	}
	row.i, row.pass = j, st.pass
	return row
}

// kidList is the rows a sync gives a row, in order: the row's list as it
// is while they match it, so that a sync changing no row's place, as a
// streamed paragraph growing, makes no list.
type kidList struct {
	cur, out []*blockRow
	n        int
	changed  bool
}

// kidsOf starts the rows of r.
func (st *viewState) kidsOf(r *blockRow) kidList { return kidList{cur: r.kidRows()} }

// add adds row after those added.
func (k *kidList) add(row *blockRow) {
	if !k.changed {
		if k.n < len(k.cur) && k.cur[k.n] == row {
			k.n++
			return
		}
		k.out = make([]*blockRow, k.n, len(k.cur)+1)
		copy(k.out, k.cur[:k.n])
		k.changed = true
	}
	k.out = append(k.out, row)
	k.n++
}

// setKids makes kids r's rows, letting go of those it no longer has.
func (st *viewState) setKids(r *blockRow, kids *kidList) {
	for k, row := range r.kidMap {
		if row.pass != st.pass {
			delete(r.kidMap, k)
		}
	}
	publishKids(r, kids)
}

func publishKids(r *blockRow, kids *kidList) {
	switch {
	case kids.changed:
		kidsSignal(r).Set(kids.out)
	case kids.n < len(kids.cur):
		// Fewer, the first the same.
		r.kids.Set(slices.Clone(kids.cur[:kids.n]))
	}
}

// syncRow makes row follow block j.
func (st *viewState) syncRow(r *blockRow, j int, tight bool, base spanStyle) {
	d := st.doc
	th := &st.th
	b := d.Block(j)
	if st.o.Block != nil {
		// Asked again as the block changes.
		d.Inlines(j) // their revision
		now := blockSeen{b.End, b.Next, b.Revision(), maphash.String(seenSeed, d.Source()[b.Start:b.End])}
		if r.ver == nil {
			r.ver, r.seen = ui.NewSignal(0), now
		} else if now != r.seen {
			r.seen = now
			r.ver.Update(func(n int) int { return n + 1 })
		}
	}
	switch b.Kind {
	case parser.Paragraph:
		if r.key.images {
			st.syncImages(r, j)
			return
		}
		st.syncPara(r, j, base)
	case parser.Heading:
		h := th.Headings[b.Level-1]
		s := base
		s.weight, s.size, s.color = h.Weight, th.em(h.Size), h.Color
		st.syncPara(r, j, s)
	case parser.CodeBlock, parser.Frontmatter:
		st.syncCode(r, j)
	case parser.HTMLBlock, parser.MathBlock:
		if r.text == nil {
			r.text = ui.NewSignal("")
		}
		r.text.Set(strings.TrimRight(d.Lines(j), "\n"))
	case parser.Quote:
		s := base
		if b.Alert == parser.NoAlert {
			s.color = th.QuoteText
		}
		st.syncKids(r, j, false, s)
	case parser.List:
		st.syncList(r, j, base)
	case parser.Table:
		st.syncTable(r, j, base)
	case parser.FootnoteDefinition:
		st.syncKids(r, j, false, base)
	}
}

// alphaOf returns how far block j faded in: blocks but text fade as a
// whole.
func (st *viewState) alphaOf(j int) float32 {
	b := st.doc.Block(j)
	switch b.Kind {
	case parser.Paragraph, parser.Heading, parser.List, parser.Quote:
		return 1
	}
	if st.fade != nil {
		return st.fade(b.Start)
	}
	return 1
}

// syncPara makes the spans of the text of block j anew where it changed,
// and reports whether it did.
func (st *viewState) syncPara(r *blockRow, j int, base spanStyle) bool {
	d := st.doc
	b := d.Block(j)
	d.Inlines(j) // their revision
	if st.synced != nil {
		st.texts = append(st.texts, textRow{r, j})
	}
	fading := st.fade != nil && st.fade(max(b.End-1, b.Start)) < 1
	if r.built && r.rev == b.Revision() && r.end == b.End && r.base == base && !r.para.fading && !fading && !b.Healed() && r.para.lines == st.o.PreserveLineBreaks && st.sameResolved(j, &r.para) {
		return false
	}
	r.rev, r.end, r.base, r.built = b.Revision(), b.End, base, true
	sb := &st.sb
	sb.d, sb.th, sb.block = d, &st.th, j
	sb.fade = st.fade
	sb.notes = st.noteNumber
	sb.base = st.th.FontSize
	if base.size != 0 {
		sb.base = base.size
	}
	sb.linkColor = nil
	if st.o.LinkColor != nil {
		sb.linkColor = st.o.linkColor
	}
	sb.math, sb.linkIcon = st.o.InlineMath, st.o.LinkIcon
	sb.resolve, sb.resolvers = nil, st.o.resolvers()
	if sb.resolvers != 0 {
		sb.resolve = st.o.resolveInline
	}
	sb.lines = st.o.PreserveLineBreaks
	sb.build(&r.para, base)
	st.syncPieces(r)
	if r.plain != nil {
		r.plain.Set(spansText(r.para.spans))
	}
	return true
}

// pieceRow is what shows a piece of a paragraph (piece): a run of its
// words, a link, or an object. Its kind stays as long as it does; the
// rest follows the piece.
type pieceRow struct {
	kind uint8
	// cur are its words, which spans follows but in a fixed row.
	cur   []ui.Span
	spans *ui.Signal[[]ui.Span]
	// link is what a link does; tip follows what its tooltip says
	// (link.tip) but in a fixed row.
	link paraLink
	tip  *ui.Signal[string]
	// at and tail are where the piece starts in its paragraph's runes,
	// from the start and from the end, to match links across edits.
	at, tail int
	// block is the block row the piece is in.
	block *blockRow
	// obj is the object, sz its width, height and depth, which size
	// follows but in a fixed row, and el the element drawing it.
	obj  mathObject
	sz   [3]float32
	size *ui.Signal[[3]float32]
	el   ui.Element
	// fixed says its elements show what it was as they were made, as a
	// finished paragraph's do: one showing other words, tip or size is
	// made anew.
	fixed bool
}

// The kinds of pieceRow, as bits: words or an object, in a link or not,
// and an object that is a link's icon.
const (
	pieceLink uint8 = 1 << iota
	pieceObject
	pieceIcon
)

// kindOf returns the kind of the row showing pc of p.
func kindOf(p *para, pc piece) uint8 {
	var k uint8
	if pc.link != 0 {
		k |= pieceLink
	}
	if pc.obj != 0 {
		k |= pieceObject
		if o := &p.objects[pc.obj-1]; o.src == o.end {
			k |= pieceIcon
		}
	}
	return k
}

// syncPieces makes the rows of the pieces of r's paragraph follow them:
// those that stay their kind take what changed, so that a paragraph
// streaming in sets the words of its last piece alone, and links keep
// their rows as pieces around them change. A settled view's rows are
// fixed, without signals, and made anew as they change.
func (st *viewState) syncPieces(r *blockRow) {
	p := &r.para
	var cur []*pieceRow
	if r.pieces != nil {
		cur = r.pieces.Peek()
	}
	same := len(cur) == len(p.pieces)
	from := 0
	for k, pc := range p.pieces {
		if !same || !canReusePiece(cur[k], p, pc, from) {
			same = false
			break
		}
		from = pc.end
	}
	rows := cur
	if !same {
		fixed := st.settled()
		rows = make([]*pieceRow, len(p.pieces))
		if len(cur) == 0 {
			for k, pc := range p.pieces {
				rows[k] = newPieceRow(kindOf(p, pc), fixed)
			}
		} else {
			matchPieces(rows, cur, p, fixed)
		}
	}
	from = 0
	for k, pc := range p.pieces {
		row := rows[k]
		row.block = r
		row.at, row.tail = piecePos(p, from)
		if pc.link != 0 {
			row.link = p.links[pc.link-1]
			if row.tip != nil {
				row.tip.Set(row.link.tip)
			}
		}
		if pc.obj != 0 {
			row.obj = p.objects[pc.obj-1]
			row.sz = [3]float32{row.obj.w, row.obj.h, row.obj.depth}
			if row.size != nil {
				row.size.Set(row.sz)
			}
			// It may draw otherwise at the same size.
			row.el.Repaint()
		} else if spans := p.spans[from:pc.end]; !slices.EqualFunc(spans, row.cur, sameSpan) {
			row.cur = spans
			if row.spans != nil {
				row.spans.Set(spans)
			}
		}
		from = pc.end
	}
	if r.pieces == nil {
		r.pieces = ui.NewSignalFunc(rows, slices.Equal)
	} else if !same {
		r.pieces.Set(rows)
	}
}

// matchPieces fills rows from cur where existing pieces can be reused,
// matching link pieces by kind, target, text and position before plain
// pieces so a focused link keeps its row as pieces around it change.
func matchPieces(rows, cur []*pieceRow, p *para, fixed bool) {
	var usedBuf [16]bool
	used := usedBuf[:0]
	if len(cur) <= len(usedBuf) {
		used = usedBuf[:len(cur)]
	} else {
		used = make([]bool, len(cur))
	}
	type pieceSpan struct{ from, at, tail int }
	var spanBuf [16]pieceSpan
	spans := spanBuf[:0]
	if len(p.pieces) <= len(spanBuf) {
		spans = spanBuf[:len(p.pieces)]
	} else {
		spans = make([]pieceSpan, len(p.pieces))
	}
	hasNewLinks := false
	from := 0
	for k, pc := range p.pieces {
		at, tail := piecePos(p, from)
		spans[k] = pieceSpan{from, at, tail}
		if pc.link != 0 {
			hasNewLinks = true
		}
		from = pc.end
	}
	hasOldLinks := false
	if hasNewLinks {
		for _, old := range cur {
			if old.kind&pieceLink != 0 {
				hasOldLinks = true
				break
			}
		}
	}
	if hasNewLinks && hasOldLinks {
		// Match links in order of strength: same content at the same
		// start offset, then same end offset, then anywhere in order,
		// and finally same target with changed content (non-fixed).
		for pass := range 4 {
			for k, pc := range p.pieces {
				if pc.link == 0 || rows[k] != nil {
					continue
				}
				sp := spans[k]
				for i, old := range cur {
					if used[i] || !canReusePiece(old, p, pc, sp.from) {
						continue
					}
					if pass < 3 && !samePieceContent(old, p, pc, sp.from) {
						continue
					}
					if pass == 0 && old.at != sp.at {
						continue
					}
					if pass == 1 && old.tail != sp.tail {
						continue
					}
					rows[k] = old
					used[i] = true
					break
				}
			}
		}
	}
	for k, pc := range p.pieces {
		if rows[k] != nil {
			continue
		}
		if pc.link == 0 && k < len(cur) && !used[k] && canReusePiece(cur[k], p, pc, spans[k].from) {
			rows[k] = cur[k]
			used[k] = true
			continue
		}
		rows[k] = newPieceRow(kindOf(p, pc), fixed)
	}
}

func piecePos(p *para, from int) (at, tail int) {
	if from < len(p.marks) {
		at = p.marks[from].rune
	} else {
		at = p.runes
	}
	return at, p.runes - at
}

func canReusePiece(row *pieceRow, p *para, pc piece, from int) bool {
	if row.kind != kindOf(p, pc) {
		return false
	}
	if pc.link != 0 && !sameLinkTarget(row.link, p.links[pc.link-1]) {
		return false
	}
	return !row.fixed || row.shows(p, pc, from)
}

func sameLinkTarget(a, b paraLink) bool {
	return a.dest == b.dest && a.note == b.note
}

func samePieceContent(row *pieceRow, p *para, pc piece, from int) bool {
	if pc.obj != 0 {
		return true
	}
	return sameSpansText(row.cur, p.spans[from:pc.end])
}

func sameSpansText(a, b []ui.Span) bool {
	i, ai, j, bj := 0, 0, 0, 0
	for {
		for i < len(a) && ai == len(a[i].Text) {
			i++
			ai = 0
		}
		for j < len(b) && bj == len(b[j].Text) {
			j++
			bj = 0
		}
		if i == len(a) || j == len(b) {
			return i == len(a) && j == len(b)
		}
		n := min(len(a[i].Text)-ai, len(b[j].Text)-bj)
		if a[i].Text[ai:ai+n] != b[j].Text[bj:bj+n] {
			return false
		}
		ai += n
		bj += n
	}
}

// shows reports whether row, fixed, shows piece pc of p, from span from.
func (row *pieceRow) shows(p *para, pc piece, from int) bool {
	if pc.link != 0 && p.links[pc.link-1].tip != row.link.tip {
		return false
	}
	if pc.obj != 0 {
		o := &p.objects[pc.obj-1]
		return [3]float32{o.w, o.h, o.depth} == row.sz
	}
	return slices.EqualFunc(p.spans[from:pc.end], row.cur, sameSpan)
}

// newPieceRow returns a row for a piece of the kind, fixed or not.
func newPieceRow(kind uint8, fixed bool) *pieceRow {
	row := &pieceRow{kind: kind, fixed: fixed}
	if fixed {
		return row
	}
	if kind&pieceObject != 0 {
		row.size = ui.NewSignal([3]float32{})
	} else {
		row.spans = ui.NewSignalFunc[[]ui.Span](nil, nil)
	}
	if kind&pieceLink != 0 {
		row.tip = ui.NewSignal("")
	}
	return row
}

// sameSpan reports whether two spans look alike.
func sameSpan(a, b ui.Span) bool {
	return a.Text == b.Text && sameAttr(a.Style, b.Style) && a.Box == b.Box &&
		a.ObjectWidth == b.ObjectWidth && a.ObjectHeight == b.ObjectHeight && a.ObjectDescent == b.ObjectDescent
}

// sameAttr reports whether two constant span style attributes match,
// comparing style.Of bundles by their constituent attributes rather than
// bundle pointer identity.
func sameAttr(a, b style.Attr) bool {
	if a == b {
		return true
	}
	oa, ob := sa.OpOf(&a), sa.OpOf(&b)
	if oa != ob || oa == nil {
		return false
	}
	if oa.Kind == sa.KindBundle {
		_, _, pa := sa.Words(a)
		_, _, pb := sa.Words(b)
		ba, bb := (*sa.Bundle)(pa), (*sa.Bundle)(pb)
		return len(ba.Parts) == 0 && len(bb.Parts) == 0 && slices.EqualFunc(ba.Consts, bb.Consts, sameAttr)
	}
	if oa.Kind == sa.KindPlain && oa.Unit == sa.UFont {
		la, _, pa := sa.Words(a)
		lb, _, pb := sa.Words(b)
		return la == lb && unsafe.String((*byte)(pa), int(la)) == unsafe.String((*byte)(pb), int(lb))
	}
	return false
}

// openNote opens the footnote that reference row points to, revealing
// its return link and focusing it.
func (st *viewState) openNote(ref *pieceRow) {
	i, ok := st.doc.Footnote(ref.link.note)
	if !ok {
		return
	}
	fn := st.rowOfBlock(st.footnotes, i)
	if fn == nil {
		return
	}
	st.returnFrom = footnoteOrigin{block: ref.block, row: ref, refStart: ref.link.refStart}
	if st.noteReturn.Peek() == fn && fn.backEl.Valid() {
		fn.backEl.Focus(ui.FocusOptions{PreventScroll: true})
		fn.backEl.ScrollIntoView(ui.ScrollIntoViewOptions{})
		return
	}
	st.focusBack = fn
	st.noteReturn.Set(fn)
}

// returnToRef closes the footnote's return link, scrolls back to the
// reference that opened it, and restores keyboard focus to that reference.
func (st *viewState) returnToRef() {
	origin := st.returnFrom
	st.returnFrom = footnoteOrigin{}
	st.focusBack = nil
	var el ui.Element
	if origin.row != nil && origin.row.el.Valid() {
		el = origin.row.el
	} else if origin.block != nil && origin.block.pass == st.pass && origin.block.pieces != nil {
		for _, p := range origin.block.pieces.Peek() {
			if p.link.note != "" && p.link.refStart == origin.refStart && p.el.Valid() {
				el = p.el
				break
			}
		}
	}
	if el.Valid() {
		el.Focus(ui.FocusOptions{PreventScroll: true})
		el.ScrollIntoView(ui.ScrollIntoViewOptions{})
	}
	if st.noteReturn != nil {
		st.noteReturn.Set(nil)
	}
}

// clearNoteReturn drops the open footnote return link.
func (st *viewState) clearNoteReturn() {
	st.returnFrom = footnoteOrigin{}
	st.focusBack = nil
	if st.noteReturn != nil {
		st.noteReturn.Set(nil)
	}
}

// syncNoteReturn keeps the open footnote return link across incremental
// updates while its reference and definition survive, and clears it on a
// replacement document or when either disappears.
func (st *viewState) syncNoteReturn(docChanged, parsed bool) {
	if st.noteReturn == nil || st.noteReturn.Peek() == nil {
		return
	}
	if docChanged || st.noteReturn.Peek().pass != st.pass {
		st.clearNoteReturn()
		return
	}
	if !parsed {
		return
	}
	b := st.returnFrom.block
	if b == nil || b.pass != st.pass || b.i >= st.doc.Len() {
		st.clearNoteReturn()
		return
	}
	for _, in := range st.doc.Inlines(b.i) {
		if in.Kind == parser.FootnoteRef && in.Start == st.returnFrom.refStart {
			if note, ok := st.doc.Footnote(in.Text); ok {
				if fn := st.rowOfBlock(st.footnotes, note); fn != nil {
					st.noteReturn.Set(fn)
					return
				}
			}
			break
		}
	}
	st.clearNoteReturn()
}

// follow handles footnotes directly and gives OnLink first choice on
// all other links: a footnote reference opens its footnote, with a link
// back to the reference.
func (st *viewState) follow(row *pieceRow) {
	l := &row.link
	switch dest := l.dest; {
	case l.note != "":
		st.openNote(row)
	case st.o.OnLink != nil && st.o.OnLink(dest):
		return
	case strings.HasPrefix(dest, "#"):
		// To a heading, or the block AnchorBlock finds.
		st.scrollToAnchor(dest)
	case ui.SafeToOpen(dest):
		st.c.OpenURL(dest)
	}
}

// resolvers says which of Resolve and CodeLink are set, as bits.
func (o *Options) resolvers() uint8 {
	var r uint8
	if o.Resolve != nil {
		r |= 1
	}
	if o.CodeLink != nil {
		r |= 2
	}
	return r
}

// resolveInline asks where an inline goes: Resolve for a mention or a
// reference, CodeLink for code.
func (o *Options) resolveInline(in parser.Inline) (string, bool) {
	switch in.Kind {
	case parser.Mention, parser.Reference:
		if o.Resolve != nil {
			return o.Resolve(in)
		}
	case parser.Code:
		if o.CodeLink != nil {
			return o.CodeLink(in.Text)
		}
	}
	return "", false
}

// followResolvers makes the view follow what LinkColor, Resolve and CodeLink
// answer for the text it shows, as signals they read change: a paragraph
// whose links they color or make otherwise is made anew, as one whose
// source changed.
func (st *viewState) followResolvers() {
	if st.o.LinkColor == nil && st.o.resolvers() == 0 {
		return
	}
	st.synced = ui.NewSignal(st.pass)
	ui.Effect(func() {
		st.synced.Get()
		for _, t := range st.texts {
			if t.r.built && !st.sameResolved(t.j, &t.r.para) {
				ui.Untrack(func() struct{} {
					st.tick.Update(func(n int) int { return n + 1 })
					return struct{}{}
				})
				return
			}
		}
	})
}

// linkColor returns the color LinkColor gives a link to dest, or none.
func (o *Options) linkColor(dest string) Color {
	if c, ok := o.LinkColor(dest); ok && c.IsSet() && c.A > 0 {
		return c
	}
	return Color{}
}

// sameResolved reports whether the mentions, references and code of block
// i resolve where they did as p was built, and whether its links take the
// colors they did.
func (st *viewState) sameResolved(i int, p *para) bool {
	if (st.o.LinkColor != nil) != p.linkColor {
		return false
	}
	for _, l := range p.colored {
		if st.o.linkColor(l.dest) != l.color {
			return false
		}
	}
	if len(p.refs) == 0 {
		return true
	}
	if st.o.resolvers() != p.resolvers {
		return false
	}
	in := st.doc.Inlines(i)
	for k, x := range p.refs {
		dest, ok := st.o.resolveInline(in[x])
		if !ok {
			dest = ""
		}
		if dest != p.resolved[k] {
			return false
		}
	}
	return true
}

// blocks makes the blocks of r.
func (st *viewState) blocks(c *ui.Context, r *blockRow) {
	ui.For(kidsSignal(r), rowKey, func(r *blockRow) { st.block(c, r) })
}

// block makes the elements of a block: a box holding the room above it,
// fading as a whole where it does, and what it shows.
func (st *viewState) block(c *ui.Context, r *blockRow) {
	var box ui.Element
	if r.lookSig == nil && st.settled() && r.look.top >= 0 && r.look.alpha >= 1 {
		// It shows as it will stay; a change makes it anew (setLook).
		r.fixed = true
		box = ui.Column().Style(style.Padding(r.look.top, 0, 0, 0))
	} else {
		if r.lookSig == nil {
			r.lookSig = ui.NewSignal(r.look)
		}
		box = ui.Column().Style(style.Dynamic(func() style.Attr {
			l := r.lookSig.Get()
			top := l.top
			if top < 0 {
				top = 0
				if st.fmShown.Get() {
					top = -l.top
				}
			}
			s := style.Padding(top, 0, 0, 0)
			if l.alpha < 1 {
				s = style.Of(s, style.Opacity(l.alpha))
			}
			return s
		}))
	}
	r.el = box
	if st.o.Block == nil {
		box.Children(func() { st.making(r, func() { st.content(c, r) }) })
		return
	}
	box.Children(func() { st.blockHook(c, r) })
}

// blockHook makes block r through Options.Block, asked as the block shows
// and again as it changes, or as the view makes it where Block leaves it.
func (st *viewState) blockHook(c *ui.Context, r *blockRow) {
	// Written as the Dynamic makes the block, which tells whether Block
	// made it.
	claimed := ui.NewSignal(false).OwnedWrite()
	ui.Dynamic(func() {
		r.ver.Get()
		made := false
		st.making(r, func() {
			ui.Untrack(func() struct{} { made = st.o.Block(st.doc, r.i); return struct{}{} })
		})
		claimed.Set(made)
		if st.fmShown != nil && r.key.kind == parser.Frontmatter {
			st.fmShown.Set(made)
		}
	})
	// The view's own, made once while Block leaves the block to it.
	ui.Show(func() bool { return !claimed.Get() }, func() {
		st.making(r, func() { st.content(c, r) })
	})
}

// content makes what a block shows.
func (st *viewState) content(c *ui.Context, r *blockRow) {
	th := &st.th
	switch r.key.kind {
	case parser.Paragraph:
		if r.key.images {
			st.images(c, r)
			return
		}
		st.text(r, style.Attr{})
	case parser.Heading:
		h := th.Headings[r.key.level-1]
		s := style.Of(style.FontSize(th.em(h.Size)), style.FontWeight(h.Weight), style.TextColor(h.Color))
		// Assistive technology reads a heading of its level.
		heading := func() { st.text(r, s).Role(ui.RoleHeading).Level(r.key.level) }
		if !h.Rule {
			heading()
			return
		}
		ui.Column().Style(style.Gap(th.em(0.3))).Children(func() {
			heading()
			ui.Box().Style(style.Height(1), style.Background(th.Rule))
		})
	case parser.ThematicBreak:
		ui.Column().Style(style.Padding(th.em(0.25), 0)).Children(func() {
			ui.Box().Style(style.Height(1), style.Background(th.Rule))
		})
	case parser.CodeBlock:
		st.codeBlock(r)
	case parser.Frontmatter:
		if st.o.frontmatter != nil {
			st.o.frontmatter(st, r)
		}
	case parser.HTMLBlock:
		if st.o.HTML != nil {
			ui.Dynamic(func() { st.making(r, func() { st.o.HTML(r.text.Get()) }) })
			return
		}
		st.note(ui.Text(r.text).Style(style.Font(th.CodeFont), style.FontSize(th.em(th.CodeSize)), style.TextColor(th.Muted)), r, nil, 0)
	case parser.MathBlock:
		if st.o.Math != nil {
			ui.Dynamic(func() { st.making(r, func() { st.o.Math(r.text.Get()) }) })
			return
		}
		ui.Column().Style(style.Overflow(style.ScrollX), style.Align(style.Center)).Children(func() {
			st.note(ui.Text(r.text).Style(style.Font(th.CodeFont), style.FontSize(th.em(th.CodeSize)), style.TextColor(th.Muted), style.NoWrap(true)), r, nil, 0)
		})
	case parser.Quote:
		if r.key.alert != parser.NoAlert {
			st.alert(c, r)
			return
		}
		ui.Row().Style(style.Align(style.Stretch)).Children(func() {
			ui.Box().Style(style.Width(th.QuoteBarWidth), style.Background(th.QuoteBar), style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(0, 0, 0, th.em(0.85)), style.TextColor(th.QuoteText)).Children(func() {
				st.blocks(c, r)
			})
		})
	case parser.List:
		st.list(c, r)
	case parser.Table:
		st.table(r)
	}
}

func pieceRowKey(r *pieceRow) *pieceRow { return r }

// plainPiece returns the single plain-text piece of pieces, or nil when
// the paragraph has links, inline objects, or multiple pieces: plain
// paragraphs avoid a For's map and per-row group while paragraphs with
// links keep each piece's element across edits.
func plainPiece(pieces []*pieceRow) *pieceRow {
	if len(pieces) == 1 && pieces[0].kind == 0 {
		return pieces[0]
	}
	return nil
}

// text makes the text of a paragraph, a heading or a cell, in style s:
// a RichText of its pieces, words from data, links and objects. Each
// piece row keeps its own element while it stays in the paragraph, so a
// focused link keeps the keyboard as pieces around it change.
func (st *viewState) text(r *blockRow, s style.Attr) ui.Element {
	el := ui.RichText(func() {
		ui.DynamicOn(func() *pieceRow { return plainPiece(r.pieces.Get()) }, func(plain *pieceRow) {
			if plain != nil {
				st.piece(plain)
				return
			}
			ui.For(r.pieces, pieceRowKey, st.piece)
		})
	}).Style(s)
	st.note(el, r, nil, -1)
	return el
}

// piece makes the elements of a piece of a paragraph: its words, a run
// of the RichText, or its object, an element in the lines that draws
// itself at its size, standing on the baseline.
func (st *viewState) piece(row *pieceRow) {
	if row.kind&pieceObject == 0 {
		var el ui.Element
		if row.fixed {
			el = ui.Spans(row.cur)
		} else {
			el = ui.Spans(row.spans)
		}
		row.el = el
		if row.kind&pieceLink != 0 {
			if st.th.LinkUnderline {
				el.Style(style.Underline(true))
			}
			st.linkOf(el, row)
		}
		return
	}
	link := row.kind&pieceLink != 0
	look := func(sz [3]float32) style.Attr {
		s := style.Of(style.Width(sz[0]), style.Height(sz[1]+sz[2]), style.NoShrink(true))
		if sz[2] > 0 {
			// Its depth below the baseline, as it stands on its bottom.
			s = style.Of(s, style.BaselineShift(-sz[2]))
		}
		if link {
			s = style.Of(s, style.Cursor(style.CursorPointer))
		}
		return s
	}
	var el ui.Element
	if row.fixed {
		el = ui.Box().Style(look(row.sz))
	} else {
		el = ui.Box().Style(style.Dynamic(func() style.Attr { return look(row.size.Get()) }))
	}
	el.Draw(func(p *ui.Painter, b ui.Rect) {
		if d := row.obj.draw; d != nil {
			d(p, b)
		}
	})
	row.el = el
	if row.kind&pieceIcon != 0 {
		// It copies as nothing, and reads as nothing: the link's words
		// say where it goes.
		el.AccessHidden(true)
	}
	if link {
		// It clicks as its link.
		st.linkOf(el, row)
	}
}

// linkOf makes el, words or an object, a link that row says: what a
// click on it does, its tooltip, and its context menu.
func (st *viewState) linkOf(el ui.Element, row *pieceRow) {
	el.OnClick(func() { st.follow(row) })
	if pv := st.o.Preview; pv != nil {
		// A tip it leaves empty is the theme's, of its title or address.
		fill := func(tip ui.Element) {
			if row.link.live {
				if fill := pv(row.link.dest); fill != nil {
					fill(tip)
				}
			}
		}
		if row.fixed {
			ui.TooltipBase(el, row.link.tip, fill)
		} else {
			ui.TooltipBase(el, row.tip, fill)
		}
	} else if row.fixed {
		el.Tooltip(row.link.tip)
	} else {
		el.Tooltip(row.tip)
	}
	if menu := st.o.LinkMenu; menu != nil {
		el.ContextMenu(func(m *ui.Menu) {
			// Links to #a-heading and footnotes' keep the view's menu:
			// they have no destination of their own.
			if l := &row.link; l.note == "" && l.dest != "" && !strings.HasPrefix(l.dest, "#") {
				menu(m, l.dest)
			}
		})
	}
}

// alert makes a GitHub alert: a quote whose bar, icon and title take its
// kind's color, its text the color of text.
func (st *viewState) alert(c *ui.Context, r *blockRow) {
	th := &st.th
	a := r.key.alert
	color := th.Alerts[a-1]
	ui.Row().Style(style.Align(style.Stretch)).Children(func() {
		ui.Box().Style(style.Width(th.QuoteBarWidth), style.Background(color), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(0, 0, 0, th.em(0.85))).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(th.em(0.5)), style.TextColor(color),
				style.Padding(0, 0, th.em(th.ItemSpacing*2), 0)).Children(func() {
				if icon := alertIcon(a); icon != nil {
					ui.Icon(icon)
				}
				// Copied, it is the quote's marker, > [!TIP].
				st.note(ui.Text(a.String()).Style(style.FontWeight(th.StrongWeight)), r, nil, -1)
			})
			st.blocks(c, r)
		})
	})
}

// syncList makes the rows of a list's items follow them.
func (st *viewState) syncList(r *blockRow, j int, base spanStyle) {
	d := st.doc
	th := &st.th
	b := d.Block(j)
	if r.width == nil && b.Ordered {
		// As wide as the last number: an unordered list's stays.
		r.width = ui.NewSignal(th.em(th.ListIndent))
	}
	items := st.kidsOf(r)
	n := b.Number
	for k := j + 1; k < b.Next; k = d.Block(k).Next {
		top := float32(0)
		if items.n > 0 {
			gap := th.BlockSpacing
			if b.Tight {
				gap = th.ItemSpacing
			}
			top = th.em(gap)
		}
		ib := d.Block(k)
		item := st.setLook(r, st.rowOf(r, k), blockLook{top, 1})
		if m := (itemMarker{n, ib.Task}); m != item.marker {
			if item.fixed {
				item = st.renewRow(r, item)
				item.look = blockLook{top, 1}
			}
			item.marker = m
			if item.number != nil {
				item.number.Set(n)
				item.task.Set(ib.Task)
			}
		}
		if ib.Task != parser.NoTask {
			// The label is its first paragraph's plain text, kept
			// until that paragraph changes, as syncPara keeps spans.
			rev, end := uint32(0), 0
			if k+1 < ib.Next && d.Block(k+1).Kind == parser.Paragraph {
				d.Inlines(k + 1)
				rev, end = d.Block(k+1).Revision(), d.Block(k+1).End
			}
			if rev != item.taskRev || end != item.taskEnd {
				item.taskRev, item.taskEnd = rev, end
				item.labelText = st.taskName(k)
				if item.label != nil {
					item.label.Set(item.labelText)
				}
			}
		}
		st.syncKids(item, k, b.Tight, base)
		items.add(item)
		n++
	}
	st.setKids(r, &items)
	if b.Ordered {
		last := b.Number + max(0, items.n-1)
		l := st.c.ShapeText(itoa(last)+string(b.Marker), style.Of(style.Font(th.Font), style.FontSize(th.FontSize)), 0)
		r.width.Set(max(th.em(th.ListIndent), l.Width+th.em(0.5)))
	}
}

// taskName returns the name of the check box of item j: the text of its
// first paragraph.
func (st *viewState) taskName(j int) string {
	d := st.doc
	k := j + 1
	if k >= d.Block(j).Next || d.Block(k).Kind != parser.Paragraph {
		return ""
	}
	return parser.PlainText(d.Inlines(k))
}

// list makes a list.
func (st *viewState) list(c *ui.Context, r *blockRow) {
	depth := 0
	for p := st.doc.Block(r.i).Parent; p > 0; p = st.doc.Block(p).Parent {
		if st.doc.Block(p).Kind == parser.List {
			depth++
		}
	}
	ordered, marker := r.key.ordered, st.doc.Block(r.i).Marker
	ui.Column().Role(ui.RoleList).Children(func() {
		ui.For(kidsSignal(r), rowKey, func(item *blockRow) {
			if item.lookSig == nil && item.marker.task == parser.NoTask && st.settled() {
				// It shows as it will stay; a change makes it anew
				// (setLook), but a task's, which keeps its check box and
				// the focus in it.
				item.fixed = true
				item.el = ui.Row().Role(ui.RoleListItem).Style(style.Align(style.Start), style.Padding(item.look.top, 0, 0, 0))
			} else {
				if item.lookSig == nil {
					item.lookSig = ui.NewSignal(item.look)
					item.number, item.task, item.label = ui.NewSignal(item.marker.number), ui.NewSignal(item.marker.task), ui.NewSignal(item.labelText)
				}
				item.el = ui.Row().Role(ui.RoleListItem).Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Align(style.Start), style.Padding(item.lookSig.Get().top, 0, 0, 0))
				}))
			}
			item.el.Children(func() {
				st.marker(r, item, ordered, marker, depth)
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() { st.blocks(c, item) })
			})
		})
	})
}

// marker makes the marker of an item: a bullet, its number, or its check
// box.
func (st *viewState) marker(list, item *blockRow, ordered bool, marker byte, depth int) {
	th := &st.th
	var box ui.Element
	if ordered {
		box = ui.Row().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(list.width.Get()), style.NoShrink(true))
		}))
	} else {
		box = ui.Row().Style(style.Width(th.em(th.ListIndent)), style.NoShrink(true))
	}
	box.Unselectable()
	bullet := func() {
		bullets := [...]string{"•", "◦", "▪"}
		ui.Text(bullets[min(depth, 2)]).Style(style.TextColor(th.Muted), style.Width(th.em(th.ListIndent)-th.em(0.5)), style.TextAlign(style.Center))
	}
	number := func(n any) {
		ui.Textf("%d%c", n, marker).Style(style.Dynamic(func() style.Attr {
			return style.Of(style.TextColor(th.Muted), style.Width(list.width.Get()-th.em(0.4)), style.TextAlign(style.End))
		}))
	}
	if item.fixed {
		// Neither a task nor another number but as a row made anew.
		box.Children(func() {
			if ordered {
				number(item.marker.number)
			} else {
				bullet()
			}
		})
		return
	}
	box.Children(func() {
		// A task's check box is made once, as a control keeps the focus
		// while the source checks and unchecks it.
		ui.DynamicOn(func() bool { return item.task.Get() != parser.NoTask }, func(task bool) {
			switch {
			case task:
				st.checkBox(item)
			case ordered:
				number(item.number)
			default:
				bullet()
			}
		})
	})
}

// checkBox makes the check box of a task, which Options.OnTask makes a
// control: it shows the state the source gives it.
func (st *viewState) checkBox(item *blockRow) {
	th := &st.th
	size := th.em(0.95)
	lineH := th.FontSize * th.LineHeight
	checked := func() bool { return item.task.Get() == parser.Checked }
	// The box itself sits below the room that centers it on the line.
	ui.Column().Style(style.Padding(max(0, (lineH-size)/2-1), 0, 0, 0), style.NoShrink(true)).Children(func() {
		cb := ui.Box().Style(style.Dynamic(func() style.Attr {
			s := style.Of(style.Width(size), style.Height(size), style.Radius(max(3, size/5)), style.NoShrink(true))
			if checked() {
				s = style.Of(s, style.Background(th.Checkbox))
			} else {
				s = style.Of(s, style.BorderWidth(1.5), style.BorderColor(th.Muted))
			}
			return s
		})).Role(ui.RoleCheckBox).Checked(checked).Label(item.label)
		cb.Draw(func(p *ui.Painter, r ui.Rect) {
			if item.task.Peek() != parser.Checked {
				return
			}
			var path ui.Path
			path.MoveTo(r.X+r.W*0.25, r.Y+r.H*0.52)
			path.LineTo(r.X+r.W*0.43, r.Y+r.H*0.7)
			path.LineTo(r.X+r.W*0.76, r.Y+r.H*0.32)
			p.StrokePath(&path, max(1.5, r.W/9), style.RGB(255, 255, 255))
		})
		ui.Watch(checked, func(bool, bool) { cb.Repaint() })
		if onTask := st.o.OnTask; onTask != nil {
			// A control, which asks the app for the other state: the
			// source decides what it shows.
			cb.Focusable().OnClick(func() { onTask(lineAt(st.doc.Source(), item.key.start), item.task.Peek() != parser.Checked) })
		} else {
			cb.ReadOnly(true)
		}
	})
}

// lineAt returns the line of src that byte off is on, from 1. Lines end
// with \n, \r\n or \r, as CommonMark's do.
func lineAt(src string, off int) int {
	s := src[:off]
	n := 1 + strings.Count(s, "\n")
	if strings.IndexByte(s, '\r') >= 0 {
		n += strings.Count(s, "\r") - strings.Count(s, "\r\n")
		if s[len(s)-1] == '\r' && off < len(src) && src[off] == '\n' {
			n-- // off is within the line's end
		}
	}
	return n
}

// numberNotes numbers the footnotes by the order of their definitions.
func (st *viewState) numberNotes() {
	clear(st.notes)
	n := 0
	for i := 1; i < st.doc.Len(); i++ {
		if b := st.doc.Block(i); b.Kind == parser.FootnoteDefinition {
			if st.notes == nil {
				st.notes = map[string]int{}
			}
			key := parser.NormalizeLabel(b.Label())
			if _, ok := st.notes[key]; !ok {
				n++
				st.notes[key] = n
			}
		}
	}
}

func (st *viewState) noteNumber(label string) int { return st.notes[parser.NormalizeLabel(label)] }

// syncFootnotes makes the rows of the footnotes follow their
// definitions, in order: a label defined again shows its first.
func (st *viewState) syncFootnotes() {
	d := st.doc
	r := st.footnotes
	rows := st.kidsOf(r)
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Kind != parser.FootnoteDefinition {
			continue
		}
		if first, _ := d.Footnote(b.Label()); first != i {
			continue
		}
		if st.noteReturn == nil {
			st.noteReturn = ui.NewSignal[*blockRow](nil)
		}
		row := st.rowOf(r, i)
		if row.number == nil {
			row.number = ui.NewSignal(0)
		}
		row.number.Set(st.notes[parser.NormalizeLabel(b.Label())])
		st.syncKids(row, i, false, spanStyle{color: st.th.Muted, size: st.th.em(0.875)})
		rows.add(row)
	}
	st.setKids(r, &rows)
}

// footnote makes a footnote: its number (and return link when opened
// from a reference), then its blocks.
func (st *viewState) footnote(c *ui.Context, r *blockRow) {
	th := &st.th
	r.el = ui.Row().Style(style.Align(style.Start), style.Padding(th.em(0.25), 0, 0, 0)).Children(func() {
		ui.Column().Style(style.Width(th.em(1.6)), style.NoShrink(true)).Unselectable().Children(func() {
			ui.Textf("%d.", r.number).Style(style.TextColor(th.Muted), style.FontSize(th.em(0.875)))
			ui.Show(func() bool { return st.noteReturn != nil && st.noteReturn.Get() == r }, func() {
				label := l10n.In(c.Locale()).FootnoteBack()
				link := ui.Link("↩", "").Label(label).Tooltip(label).
					Style(style.TextColor(th.Link), style.FontSize(th.em(0.875))).
					Unselectable().
					OnClick(func() { st.returnToRef() })
				r.backEl = link
				ui.OnCleanup(func() {
					if r.backEl == link {
						r.backEl = ui.Element{}
					}
				})
				if st.focusBack == r {
					st.focusBack = nil
					link.Focus(ui.FocusOptions{PreventScroll: true})
					link.ScrollIntoView(ui.ScrollIntoViewOptions{})
				}
			})
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.TextColor(th.Muted), style.FontSize(th.em(0.875))).Children(func() {
			st.blocks(c, r)
		})
	})
}

// scrollToAnchor scrolls to the block of anchor name, and reports
// whether the document has it; one it has not yet is scrolled to as it
// shows.
func (st *viewState) scrollToAnchor(name string) bool {
	name = strings.TrimPrefix(name, "#")
	i := st.anchorNamed(name)
	if i < 0 {
		st.anchor = name
		return false
	}
	st.anchor = ""
	st.scrollToBlock(i)
	return true
}

// anchorNamed returns the block to scroll to for the anchor name: the one
// Options.AnchorBlock finds, else the heading of that anchor, else an HTML
// anchor (<a id="…"> or <a name="…">), or -1.
func (st *viewState) anchorNamed(name string) int {
	d := st.doc
	if find := st.o.AnchorBlock; find != nil {
		if i := find(d, name); i > 0 && i < d.Len() {
			return st.anchorBlockTarget(i)
		}
	}
	if i := st.headingNamed(name); i >= 0 {
		return i
	}
	if i := st.htmlAnchorNamed(name); i > 0 && i < d.Len() {
		return st.anchorBlockTarget(i)
	}
	return -1
}

// anchorBlockTarget normalizes a block index for scrolling: a table shows
// its rows and cells itself.
func (st *viewState) anchorBlockTarget(i int) int {
	d := st.doc
	for k := d.Block(i).Kind; k == parser.TableRow || k == parser.TableCell; k = d.Block(i).Kind {
		i = d.Block(i).Parent
	}
	return i
}

// scrollToBlock scrolls the containers around the view to show block i:
// as the frame lays it out, when it has just been made.
func (st *viewState) scrollToBlock(i int) {
	r := st.rowOfBlock(st.root, i)
	if r == nil {
		r = st.rowOfBlock(st.footnotes, i)
	}
	if r == nil {
		return
	}
	if !r.el.Valid() {
		// Its row is made as the batch ends.
		st.c.After(0, func() {
			if r.el.Valid() {
				r.el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Start})
			}
		})
		return
	}
	r.el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Start})
}

// rowOfBlock returns the row showing block i among r's, nil for none.
func (st *viewState) rowOfBlock(r *blockRow, i int) *blockRow {
	for _, k := range r.kidRows() {
		if k.pass != st.pass {
			continue
		}
		if k.i == i {
			return k
		}
		if k.i < i && i < st.doc.Block(k.i).Next {
			return st.rowOfBlock(k, i)
		}
	}
	return nil
}

// Slug returns the anchor of a heading of text, as GitHub makes it: in
// lower case, spaces as hyphens, without punctuation.
func Slug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(text)) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}
