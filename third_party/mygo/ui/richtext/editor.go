package richtext

import (
	"slices"
	"time"

	"github.com/egoist/mygo/internal/l10n"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// EditorOptions configure an Editor.
type EditorOptions struct {
	// Label names the editor to assistive technology; "Rich text", in the
	// window's language, when empty.
	Label string
	// Placeholder shows while the text is empty.
	Placeholder string
	// Font is the family of the text, FontSize its size and LineHeight
	// the height of its lines in ems: what they leave zero takes the
	// window theme's font and size.
	Font       string
	FontSize   float32
	LineHeight float32
	// ReadOnly shows the text without letting the user change it: it is
	// selected and copied, and its links are clicked.
	ReadOnly bool
	// NoMarkdown turns off the Markdown shortcuts: "# " at the start of a
	// paragraph making a heading, **bold** making bold, and the others.
	NoMarkdown bool
	// OnChange runs after each edit the user makes in the editor, not
	// those the app makes through the document: the time to save it.
	OnChange func()
	// OnLink opens the URL of a link clicked, instead of the system's
	// browser.
	OnLink func(url string)
	// OnLinkCommand runs for ⌘K (Ctrl+K), as an app asks for the URL of a
	// link in a popover and sets it with Document.SetLink. Without it,
	// ⌘K links a selected URL to itself.
	OnLinkCommand func()
	// TagStyle styles the runs that carry a Tag, as an app shows mentions
	// or comments: their TextColor, Background, FontWeight, Italic,
	// Underline, Strikethrough and Radius (of the background).
	TagStyle func(tag string) style.Attr
	// Theme sets how the text looks: colors, code, headings, lists and
	// quotations. What it leaves zero, and all of it when nil, takes
	// DefaultTheme's.
	Theme *Theme
	// Menu builds the context menu in place of the editor's own.
	Menu func(m *ui.Menu)
	// OnCommand is asked about a command of the Edit and Format menus
	// ("paste", "copy", "bold"…) before the editor does it, as OnKey is
	// about a key: a Mac's menu bar takes ⌘V and sends "paste", which
	// OnKey never sees. true takes the command.
	OnCommand func(name string) bool
	// OnKey is asked about a key pressed in the editor before the editor
	// acts on it, as an app's popup over the text (a list of completions)
	// takes the arrows, Enter and Escape: true takes the key, and the
	// editor does nothing with it.
	OnKey func(key ui.Key, mods ui.Modifiers) bool
	// HideMarker is given the style of a paragraph of a list and reports
	// whether the editor leaves its marker (a bullet, a number or a
	// task's box) unpainted, as an app draws the markers of some lists
	// itself. The marker's room is kept, and a click on a task's box
	// still checks it.
	HideMarker func(style ParagraphStyle) bool
	// Spans is given the spans paragraph p (from 0), of style, is drawn
	// as, and returns them as they are to be drawn: split, colored or
	// spaced otherwise, their text the same, as an app colors a block of
	// code by its language, marks the words a spell checker found, or
	// spaces the letters. What a span's Style sets (Font, FontSize,
	// FontWeight, Italic, LetterSpacing, TextColor, Background,
	// Underline, Strikethrough) goes over the paragraph's look. It is
	// asked as a paragraph is laid out, again when the paragraph
	// changes, and for every paragraph when SpansVersion changes.
	Spans func(p int, style ParagraphStyle, spans []ui.Span) []ui.Span
	// SpansVersion, when set, is followed, as a signal's Get: when what
	// it returns changes, as when a spell checker finds more, the
	// paragraphs are laid out again, asking Spans.
	SpansVersion func() int
	// Space is given paragraph p (from 0) and returns the room in DIPs to
	// leave above it, more than the theme's, as a list opens a place
	// where an item dragged would go. Less than zero takes room away from
	// the theme's, down to none, as a rule sits closer to the text around
	// it than a line would. Above the first paragraph of a block of code,
	// room is a margin outside the block's background, and less than zero
	// takes away from its padding. It is asked as the paragraphs in view
	// are laid out, and the editor follows the signals it reads: as they
	// change, the paragraphs move.
	Space func(p int) float32
	// NoScrollbar draws no scroll bar of the editor's own, and a press
	// where it would be goes to the text: an app that makes the editor as
	// tall as its text, and scrolls it with a page around it, shows the
	// page's bar alone. The editor still scrolls to keep the caret in
	// view, and with the wheel.
	NoScrollbar bool
}

// rowKey is a row of the editor's list: a paragraph, by its id, shown as
// text or as an attachment's element.
type rowKey struct {
	id    uint64
	block bool
}

// editor is the state of an Editor: the text it shows, which follows its
// document, the layouts of the paragraphs it showed and moved through, an
// input method's composition, and what the pointer does.
type editor struct {
	doc  *Document
	opts EditorOptions
	c    *ui.Context
	ts   *text.System
	// pressTaken says the editor took the press under way, as its
	// pointer went down on the text (pressBlock).
	pressTaken bool
	list       *ui.ListElement[rowKey, rowKey]
	el         ui.Element
	// items are the list's rows, one a paragraph.
	items *ui.Signal[[]rowKey]

	look    look
	lookGen uint32
	theme   *ui.Theme
	// textGen is the text system's generation the text is laid out in.
	textGen uint64

	// text is the text shown, of the document's version; ids are its
	// paragraphs' ids in order, and where finds a paragraph by its id.
	text       Text
	version    uint64
	selVersion uint64
	ids        []uint64
	where      map[uint64]int
	// paras are the views of the paragraphs, those of the rows made in
	// rows, by id.
	paras map[uint64]*paraView
	rows  map[uint64]*paraView
	// width is the width the rows are laid out at.
	width float32

	// The selection, as the document has it, and the caret's edge where
	// two places are one offset; the x Up and Down keep.
	anchor, caret int
	affinity      text.Affinity
	desiredX      float32
	hasDesired    bool
	focused       bool
	reveal        bool
	// revealHeld keeps the caret where the list holds it rather than
	// revealing it, after an edit that set the selection.
	revealHeld bool
	// An input method's composition at the caret, its caret composeCaret
	// runes in, and composeSelected what it selects in it, in UTF-16
	// units; composeShown is it as the line shows it, its newlines spaces.
	// imeEdit says an input method's edit is under way, from its first
	// marked text to its commit, which imeStep says made a step of undo
	// that the rest of it joins: a selection it replaced (ime.go).
	compose         string
	composeShown    string
	composeCaret    int
	composeSelected ui.TextInputRange
	imeEdit         bool
	imeStep         bool

	// The pointer: a drag selecting by runes, words or paragraphs, from
	// where it started; a link pressed.
	dragging  bool
	dragUnit  int
	dragStart [2]int
	pressLink string
	pressAt   ui.Point

	numbers   map[int]int
	numbersOf Text
	// tables are the tables' columns worked out, and tableAt those of
	// the tables of tableText, by their rows.
	tables    []*tableSpan
	tableText Text
	tableAt   []tableRows
	natural   map[uint64]naturalCells

	// padY is the room above and below the text: padding and borders.
	padY float32
	// spansVer is SpansVersion's value the layouts were made with.
	spansVer int
	// rowsGen counts the rows made, for Space to be asked of new ones.
	rowsGen *ui.Signal[int]

	// The caret's blink: blinkOn says it shows, blinkCancel stops the
	// timer of the next turn, blinkSince is when it started blinking, for
	// blinkFor; active says the window is drawn active.
	blinkOn     bool
	blinkCancel func()
	blinkSince  time.Time
	active      ui.Reader[bool]

	// While a drag selecting holds the pointer past the editor's top or
	// bottom, the text scrolls: dragAt is where the pointer is, and
	// scrollCancel stops the timer of the next step.
	dragAt       ui.Point
	dragLast     time.Time
	scrollCancel func()

	// kept are the paragraphs whose attachments are built whether they
	// show or not (Attachment.KeepBuilt), by index, of keptOf.
	kept   []int
	keptOf Text

	// stats counts the paragraphs laid out and painted, for tests.
	stats struct{ laid, painted int }
}

// editorBorder is the width of an Editor's border.
const editorBorder = 1

// editorStyle is the look of an Editor, and baseEditorStyle that of an
// EditorBase.
var (
	baseEditorStyle = style.Of(style.Overflow(style.Scroll), style.Grow(1), style.Padding(0), style.Cursor(style.CursorText), style.MinHeight(40))
	editorStyle     = style.Of(baseEditorStyle,
		style.Background(style.Palette.Surface), style.BorderWidth(editorBorder), style.BorderColor(style.Palette.Border), style.Radius(6), sa.ThemeRadius(), style.MinHeight(120),
		style.Focused(style.BorderColor(style.Palette.Accent)))
	rowStyle = style.Of(style.Direction(style.Vertical), style.Align(style.Stretch), style.Padding(0))
)

// Editor returns an editor of doc's attributed text, as NSTextView edits
// attributed text: bold, italic, underline, strikethrough, code, fonts,
// sizes and colors, links, headings, lists, tasks, quotations, blocks of
// code, tables, alignment and attachments, with the shortcuts of word
// processors (⌘B, ⌘I, ⌘U, ⌘K, ⇧⌘7, ⇧⌘8, ⌘], …), undo of formats with the
// text, rich copy and paste, and input methods composing in the typing
// attributes:
//
//	doc := richtext.NewDocument(richtext.NewText("Hello"))
//	richtext.Editor(doc, richtext.EditorOptions{OnChange: func() { app.save(doc.Text()) }}).
//		Style(s.Grow(1))
//
// A toolbar formats the selection through doc (doc.ToggleBold,
// doc.SetHeading, …) and shows its formats with doc.Formatting, which a
// binding follows. Each paragraph is a row of a virtual list: only the
// paragraphs in view are laid out and painted, and typing in one lays
// out and paints that one alone, so a long document edits as a short one.
//
// It grows to the room its parent leaves, and scrolls.
func Editor(doc *Document, options ...EditorOptions) ui.Element {
	c := ui.Current()
	return build(c, doc, options, true)
}

// EditorBase returns an Editor without padding, background, border or
// corners, for an editor of the app's own look.
func EditorBase(doc *Document, options ...EditorOptions) ui.Element {
	c := ui.Current()
	return build(c, doc, options, false)
}

func build(c *ui.Context, doc *Document, options []EditorOptions, styled bool) ui.Element {
	if doc == nil {
		panic("richtext: Editor requires a non-nil Document")
	}
	ed := &editor{doc: doc, c: c, ts: c.TextSystem(), paras: map[uint64]*paraView{}, rows: map[uint64]*paraView{},
		affinity: text.Downstream}
	if len(options) > 0 {
		ed.opts = options[0]
	}
	ui.Untrack(ed.setLook) // and again as paragraphs are measured
	doc.lock()
	doc.unlock()
	ed.text, ed.version, ed.selVersion = doc.text, doc.version, doc.selVersion
	ed.anchor, ed.caret = doc.anchor, doc.caret
	ed.items = ui.NewSignalFunc(ed.rowKeys(), func(a, b []rowKey) bool { return false }).OwnedWrite() // synced as the document changes
	ed.list = ui.List(ed.items, func(k rowKey) rowKey { return k }, ed.mount).
		EstimatedRowHeight(ed.look.size * 1.4).RowStyle(rowStyle).Keep(ed.keptRows).
		HoldRow(ed.heldLine).
		// The elements of blocks are made as they come into what the
		// scroll containers around an editor as tall as its text show,
		// not all of them.
		MadeWhileShown(func(k rowKey) bool { return k.block }).
		OnWidth(func(w float32) {
			// The rows' width, before they are made: a block's element is
			// made for it.
			if w > 0 {
				ed.width = w
			}
		})
	el := ed.list.Element
	ed.el = el
	st := baseEditorStyle
	if styled {
		st = editorStyle
		th := &ed.look.Theme
		st = style.Of(st, style.Padding(th.Padding[1], th.Padding[0]))
		ed.padY = 2*th.Padding[1] + 2*editorBorder
	}
	el.BaseStyle(st)
	if ed.opts.Label != "" {
		el.Label(ed.opts.Label)
	} else {
		el.Label(func() string { return l10n.In(c.Locale()).RichText() })
	}
	el.Role(ui.RoleTextField).Multiline(true).AccessText(ed.access)
	// A read-only editor is a client too, which input methods leave
	// (ReadOnly), for the Edit menu's Copy and Select All.
	el.TextInputClient(ed)
	if ed.opts.NoScrollbar {
		el.Scrollbars(false)
	}
	ed.active = c.WindowActive()
	el.Focusable().OnKey(ed.key).OnPointer(ed.pointer).OnFocus(func(on bool) {
		ed.focused = on
		if !on {
			ed.stopDrag()
			ed.endCompose()
		}
		ed.restartBlink()
		ed.refresh()
	})
	if ed.opts.Menu != nil {
		el.ContextMenu(ed.opts.Menu)
	} else {
		el.ContextMenu(ed.menu)
	}
	el.OnMenuPress(ed.menuPress)
	if madeEditor != nil {
		madeEditor(ed)
	}
	doc.shown = ed
	ui.OnCleanup(func() {
		if doc.shown == ed {
			doc.shown = nil
		}
	})
	// The editor follows its document.
	ui.Effect(func() {
		doc.track()
		ui.Untrack(func() struct{} { ed.sync(); return struct{}{} })
	})
	// The caret blinks while the window is drawn active, and shows only
	// then: its paragraph paints again as that changes, which the
	// window's look may not repaint (a theme with no InactiveAccent).
	ui.Watch(ed.active.Get, func(bool, bool) {
		ed.restartBlink()
		ed.refresh()
	})
	ui.OnCleanup(func() {
		ed.stopBlink()
		ed.stopDrag()
	})
	if ed.opts.SpansVersion != nil {
		ed.spansVer = ui.Untrack(ed.opts.SpansVersion)
		ui.Watch(ed.opts.SpansVersion, func(v, _ int) {
			ed.spansVer = v
			ed.refresh()
		})
	}
	if ed.opts.Space != nil {
		// The room asked of the rows made, read in a binding: as what
		// Space reads changes, the rows lay out again.
		ed.rowsGen = ui.NewSignal(0).OwnedWrite() // counted as rows mount
		ui.Effect(func() {
			ed.rowsGen.Get()
			doc.track()
			for id := range ed.rows {
				if i, ok := ed.index(id); ok {
					ed.opts.Space(i)
				}
			}
			ui.Untrack(func() struct{} { ed.refresh(); return struct{}{} })
		})
	}
	return el
}

// heldLine returns the caret's paragraph and the top of the caret's line
// in its row, which the list keeps still as paragraphs above it change
// height while the editor has the focus.
func (ed *editor) heldLine() (int, float32, bool) {
	if !ed.focused || ed.text.Len() < ed.caret {
		return 0, 0, false
	}
	i := ed.caretPara()
	pv := ed.rows[seqAt(ed.text.seq(), i).id]
	if pv == nil || pv.block || pv.t == nil {
		return i, 0, true
	}
	_, y, _ := ed.caretIn(i, pv)
	return i, pv.above + y, true
}

// setLook sets how the text looks, from the editor's options, the
// window's theme and the text system's fonts, and reports whether it
// changed.
func (ed *editor) setLook() bool {
	t := ed.c.Theme()
	textGen := ed.ts.Generation()
	if t == ed.theme && textGen == ed.textGen && ed.lookGen != 0 {
		return false
	}
	fonts := textGen != ed.textGen
	ed.theme, ed.textGen = t, textGen
	family, size := ed.opts.Font, ed.opts.FontSize
	if family == "" {
		family = t.Font
	}
	if size <= 0 {
		size = t.FontSize
	}
	if size <= 0 {
		size = 14
	}
	def := defaultTheme()
	th := resolve(ed.opts.Theme, &def)
	lk := look{Theme: th, family: family, size: size, lineH: ed.opts.LineHeight, indent: size * th.Indent, tags: ed.opts.TagStyle}
	if !fonts && ed.lookGen != 0 && lk.family == ed.look.family && lk.size == ed.look.size {
		return false
	}
	ed.look = lk
	ed.lookGen++
	return true
}

// keptRows returns the paragraphs whose attachments are made whether
// they show or not (Attachment.KeepBuilt): the text is walked as it
// changes, and only when it has blocks.
func (ed *editor) keptRows() []int {
	t := ed.text
	if t.blocks == 0 {
		return nil
	}
	if ed.keptOf.Same(t) {
		return ed.kept
	}
	ed.keptOf, ed.kept = t, ed.kept[:0]
	seqEach(t.seq(), 0, func(i int, p *richPara) bool {
		if at := blockAttachment(p); at != nil && at.KeepBuilt {
			ed.kept = append(ed.kept, i)
		}
		return true
	})
	return ed.kept
}

// madeEditor is told of each editor made, in tests.
var madeEditor func(ed *editor)

// rowKeys returns the rows of the text shown.
func (ed *editor) rowKeys() []rowKey {
	t := ed.text
	n := t.ParagraphCount()
	keys := make([]rowKey, 0, n)
	ed.ids = ed.ids[:0]
	seqEach(t.seq(), 0, func(_ int, p *richPara) bool {
		keys = append(keys, rowKey{id: p.id, block: blockAttachment(p) != nil})
		ed.ids = append(ed.ids, p.id)
		return true
	})
	ed.where = nil
	return keys
}

// index returns the index of the paragraph of id in the text shown.
func (ed *editor) index(id uint64) (int, bool) {
	if ed.where == nil {
		ed.where = make(map[uint64]int, len(ed.ids))
		for i, x := range ed.ids {
			ed.where[x] = i
		}
	}
	i, ok := ed.where[id]
	return i, ok
}

// mount makes the row of a paragraph, as it comes into view.
func (ed *editor) mount(k rowKey, r ui.ListRow) {
	el := r.Element()
	pv := ed.paras[k.id]
	if pv == nil {
		pv = &paraView{id: k.id, shown: paintKey{caret: -1}}
		ed.paras[k.id] = pv
	}
	pv.el = el
	ed.rows[k.id] = pv
	if ed.rowsGen != nil {
		ed.rowsGen.Update(func(n int) int { return n + 1 })
	}
	ui.OnCleanup(func() {
		if ed.rows[k.id] == pv {
			delete(ed.rows, k.id)
			delete(ed.paras, k.id)
		}
		pv.el = ui.Element{}
	})
	if k.block {
		if i, ok := ed.index(k.id); ok {
			if at := blockAttachment(seqAt(ed.text.seq(), i)); at != nil {
				pv.block = true
				pv.blockEl = at.Element(ed.width)
			}
		}
		// A press in the element brings the caret to the block, and the
		// element takes it as it would.
		el.OnPressInside(func() { ed.pressBlock(k.id) })

		el.Draw(func(p *ui.Painter, r ui.Rect) { ed.drawBlock(k.id, p, r) })
		return
	}
	el.Measure(func(maxW, maxH float32) (float32, float32) { return ed.measure(k.id, maxW) })
	el.Draw(func(p *ui.Painter, r ui.Rect) { ed.draw(k.id, p, r) })
}

// measure lays paragraph id out at width, and returns its size.
func (ed *editor) measure(id uint64, width float32) (float32, float32) {
	if ed.setLook() {
		ed.paras = map[uint64]*paraView{}
		for id, pv := range ed.rows {
			ed.paras[id] = pv
			pv.t = nil
		}
	}
	if width < 1e29 {
		ed.width = width
	}
	i, ok := ed.index(id)
	if !ok {
		return width, 0
	}
	pv := ed.view(i, width)
	return width, pv.h
}

// drawBlock paints the selection over a paragraph that shows an
// attachment's element.
func (ed *editor) drawBlock(id uint64, p *ui.Painter, r ui.Rect) {
	i, ok := ed.index(id)
	if !ok {
		return
	}
	pv := ed.paras[id]
	if pv != nil {
		pv.shown = ed.paintKeyOf(i, pv)
		if pv.shown.selA < pv.shown.selB {
			p.Fill(r, ed.look.Selection, 6)
		}
	}
}

// sync gets the editor in step with its document: the rows of the
// paragraphs that came or went, the layouts of those that changed, and
// what the selection paints.
func (ed *editor) sync() {
	d := ed.doc
	d.lock()
	defer d.unlock()
	seenVersion := ed.version
	if d.version != ed.version {
		old := ed.text
		c, _, ok := d.since(ed.version)
		ed.text, ed.version = d.text, d.version
		oldRows := ed.items.Peek()
		same := ok && old.ParagraphCount() == ed.text.ParagraphCount() && len(oldRows) == ed.text.ParagraphCount()
		if same {
			// The paragraphs the change touched keep their ids, and their
			// rows: only those laid out anew.
			pa, pz := ed.text.paraAt(c.start), ed.text.paraAt(c.newEnd)
			seqEach(ed.text.seq(), pa, func(i int, p *richPara) bool {
				oldRow := oldRows[i]
				if oldRow.id != p.id || (blockAttachment(p) != nil) != ed.isBlock(oldRow) {
					same = false
				}
				return same && i < pz
			})
		}
		if !same {
			// The element of a block with the focus going, as one that
			// deleted its paragraph, the focus goes back to the text.
			var held uint64
			for id, pv := range ed.rows {
				if pv.block && pv.blockEl.Valid() && ui.Untrack(pv.blockEl.FocusWithin) {
					held = id
				}
			}
			ed.items.Set(ed.rowKeys())
			if held != 0 {
				if i, ok := ed.index(held); !ok || blockAttachment(seqAt(ed.text.seq(), i)) == nil {
					ed.el.Focus()
				}
			}
		}
		if ed.compose != "" && ed.caret > ed.text.Len() {
			ed.dropCompose()
		}
	}
	n := ed.text.Len()
	anchor, caret := max(0, min(d.anchor, n)), max(0, min(d.caret, n))
	if anchor != ed.anchor || caret != ed.caret || d.version != seenVersion {
		// Typing and moves show the caret a whole blink.
		ed.restartBlink()
	}
	ed.anchor, ed.caret = anchor, caret
	if d.selVersion != ed.selVersion {
		// The app set the selection.
		ed.selVersion = d.selVersion
		ed.affinity = text.Downstream
		ed.hasDesired = false
		ed.dropCompose()
		ed.reveal = true
		// With an edit, as undo's, the list holds the caret's line as the
		// text changes around it.
		ed.revealHeld = d.version != seenVersion
	}
	ed.refresh()
}

// caretHeld reports whether the list holds the caret's line, in
// paragraph i, where the last frame showed it: the editor has the
// keyboard, and the line showed in view.
func (ed *editor) caretHeld(i int) bool {
	if !ed.focused {
		return false
	}
	pv := ed.rows[seqAt(ed.text.seq(), i).id]
	if pv == nil || !pv.el.Valid() || pv.t == nil || pv.block {
		return false
	}
	b, eb := pv.el.LayoutBounds(), ed.el.LayoutBounds()
	_, y, h := ed.caretIn(i, pv)
	top := b.Y + pv.above + y
	return top >= eb.Y && top+h <= eb.Y+eb.H
}

// isBlock reports whether the old row shows an element. A mounted row
// reports what it actually built; an unmounted row has only its saved key.
func (ed *editor) isBlock(k rowKey) bool {
	if pv := ed.rows[k.id]; pv != nil {
		return pv.block
	}
	return k.block
}

// refresh lays out anew the rows whose paragraphs changed, paints those
// whose selection, caret or focus did, and scrolls the caret into view
// when asked.
func (ed *editor) refresh() {
	for id, pv := range ed.rows {
		if pv.t == nil && !pv.block || !pv.el.Valid() {
			continue
		}
		i, ok := ed.index(id)
		if !ok {
			continue
		}
		para := seqAt(ed.text.seq(), i)
		if !pv.block && ed.keyOf(i, para, pv.key.width) != pv.key {
			pv.el.Relayout()
			continue
		}
		if ed.paintKeyOf(i, pv) != pv.shown {
			pv.el.Repaint()
		}
	}
	if ed.reveal && ed.width > 0 {
		ed.reveal = false
		i := ed.caretPara()
		pv := ed.view(i, ed.width)
		held := ed.revealHeld && ed.caretHeld(i)
		ed.revealHeld = false
		if held {
			// The list keeps the caret's line where it is (HoldRow), as
			// an undo putting it back where it was: revealing it would
			// let go of it.
		} else if pv.block {
			ed.list.Reveal(i, 0, max(pv.h, 1))
		} else {
			_, cy, ch := ed.caretIn(i, pv)
			ed.list.Reveal(i, pv.above+cy, max(ch, 1))
		}
	}
	// Views kept for the keys, of paragraphs out of view, go now and then.
	if len(ed.paras) > 2*len(ed.rows)+64 {
		for id, pv := range ed.paras {
			if ed.rows[id] != pv {
				delete(ed.paras, id)
			}
		}
	}
}

// selection returns the selection, from its start to its end.
func (ed *editor) selection() (int, int) {
	return min(ed.anchor, ed.caret), max(ed.anchor, ed.caret)
}

// caretPara returns the paragraph of the caret.
func (ed *editor) caretPara() int { return ed.text.paraAt(ed.caret) }

// composing returns the composition's start and length in paragraph i,
// or -1.
func (ed *editor) composing(i int) (int, int) {
	if ed.compose == "" || ed.caretPara() != i {
		return -1, 0
	}
	return ed.caret - ed.text.paraStart(i), len([]rune(ed.compose))
}

// display returns where rune local of paragraph i is among the runes it
// shows, the composition in them.
func (ed *editor) display(i, local int) int {
	if cl, n := ed.composing(i); cl >= 0 && local > cl {
		return local + n
	}
	return local
}

// undisplay returns the rune of paragraph i shown at display rune d.
func (ed *editor) undisplay(i, d int) int {
	cl, n := ed.composing(i)
	switch {
	case cl < 0 || d <= cl:
		return d
	case d < cl+n:
		return cl
	}
	return d - n
}

// displayLen returns how many runes paragraph i shows.
func (ed *editor) displayLen(i int, pv *paraView) int {
	n := seqAt(ed.text.seq(), i).n
	if cl, cn := ed.composing(i); cl >= 0 {
		n += cn
	}
	return n
}

// caretIn returns where the caret is in paragraph i's text: in what is
// composed, at the composition's caret.
func (ed *editor) caretIn(i int, pv *paraView) (x, y, h float32) {
	local := ed.caret - ed.text.paraStart(i)
	d := ed.display(i, local)
	if cl, _ := ed.composing(i); cl >= 0 {
		d = cl + ed.composeCaret
	}
	x, y, h = pv.t.caretAt(text.CaretPosition{Index: d, Affinity: ed.affinity})
	if h <= 0 {
		_, _, h = ed.ts.Metrics(ed.look.paraStyle(pv.key.style))
	}
	return x, y, h
}

// caretRect returns the caret's box in the window, as last laid out.
func (ed *editor) caretRect() ui.Rect {
	i := ed.caretPara()
	id := seqAt(ed.text.seq(), i).id
	pv := ed.rows[id]
	if pv == nil || !pv.el.Valid() || pv.t == nil {
		b := ed.el.LayoutBounds()
		return ui.Rect{X: b.X, Y: b.Y, W: 1, H: ed.look.size}
	}
	b := pv.el.LayoutBounds()
	if pv.block {
		return ui.Rect{X: b.X, Y: b.Y, W: 1, H: b.H}
	}
	x, y, h := ed.caretIn(i, pv)
	return ui.Rect{X: b.X + pv.left + x, Y: b.Y + pv.above + y, W: 1, H: h}
}

// hit returns the place in the text at p, in the window.
func (ed *editor) hit(p ui.Point) (int, text.Affinity) {
	i, d, aff, ok := ed.hitShown(p)
	if !ok {
		return 0, text.Downstream
	}
	return ed.text.paraStart(i) + ed.undisplay(i, d), aff
}

// hitShown returns the paragraph at p, in the window, and the place in
// the runes it shows there, the composition's among them: a block shows
// one, its attachment.
func (ed *editor) hitShown(p ui.Point) (int, int, text.Affinity, bool) {
	var best *paraView
	var bestB ui.Rect
	var above, below *paraView
	var aboveB, belowB ui.Rect
	for _, pv := range ed.rows {
		if !pv.el.Valid() {
			continue
		}
		b := pv.el.LayoutBounds()
		switch {
		case p.Y >= b.Y && p.Y < b.Y+b.H:
			best, bestB = pv, b
		case p.Y < b.Y && (below == nil || b.Y < belowB.Y):
			below, belowB = pv, b
		case p.Y >= b.Y+b.H && (above == nil || b.Y > aboveB.Y):
			above, aboveB = pv, b
		}
	}
	y := p.Y
	switch {
	case best != nil:
	case above != nil && below != nil:
		best, bestB = below, belowB
		y = belowB.Y
	case above != nil:
		best, bestB = above, aboveB
		y = aboveB.Y + aboveB.H - 1
	case below != nil:
		best, bestB = below, belowB
		y = belowB.Y
	default:
		return 0, 0, text.Downstream, false
	}
	i, ok := ed.index(best.id)
	if !ok {
		return 0, 0, text.Downstream, false
	}
	if best.block {
		if p.X < bestB.X+bestB.W/2 {
			return i, 0, text.Downstream, true
		}
		return i, seqAt(ed.text.seq(), i).n, text.Downstream, true
	}
	if best.t == nil {
		ed.view(i, bestB.W)
	}
	pos := best.t.positionAt(p.X-bestB.X-best.left, y-bestB.Y-best.above)
	return i, pos.Index, pos.Affinity, true
}

// setSel selects from anchor to caret, as the user did: the document
// takes it, forgetting the typing attributes set at the caret.
func (ed *editor) setSel(anchor, caret int, affinity text.Affinity) {
	ed.selectRange(anchor, caret, affinity, true)
}

// selectRange selects from anchor to caret as setSel does, scrolling the
// caret into view when reveal is set.
func (ed *editor) selectRange(anchor, caret int, affinity text.Affinity, reveal bool) {
	d := ed.doc
	n := ed.text.Len()
	anchor, caret = max(0, min(anchor, n)), max(0, min(caret, n))
	d.lock()
	if d.anchor != anchor || d.caret != caret {
		d.anchor, d.caret = anchor, caret
		d.typing = nil
		d.coalesce = false
	}
	d.unlock()
	ed.anchor, ed.caret, ed.affinity = anchor, caret, affinity
	ed.reveal = ed.reveal || reveal
	ed.restartBlink()
	ed.refresh()
}

// moveTo puts the caret at i, extending the selection or not.
func (ed *editor) moveTo(i int, affinity text.Affinity, extend bool) {
	anchor := i
	if extend {
		anchor = ed.anchor
	}
	ed.setSel(anchor, i, affinity)
}

// ParagraphBox is where a paragraph's lines are in an editor.
type ParagraphBox struct {
	// Index is the paragraph's, from 0, and Start the rune it starts at.
	Index, Start int
	// Top and Height are those of its lines, in DIPs from the top of the
	// editor's element, scrolled: the room above and below the paragraph
	// (a heading's margins, the spacing between paragraphs) is left out,
	// so that a mark at Top lines up with its first line.
	Top, Height float32
}

// VisibleParagraphs returns the paragraphs in view in the editor showing
// the document, those partly in view included, where its last frame laid
// them out, in order: an app lines up a gutter beside the editor
// with them. It returns nil before an editor showed the document.
func (d *Document) VisibleParagraphs() []ParagraphBox {
	ed := d.shown
	if ed == nil {
		return nil
	}
	ed.sync()
	eb := ed.el.LayoutBounds()
	var out []ParagraphBox
	for _, pv := range ed.rows {
		i, ok := ed.index(pv.id)
		if !ok || !pv.el.Valid() || pv.t == nil && !pv.block {
			continue
		}
		b := pv.el.LayoutBounds()
		if b.Y+b.H <= eb.Y || b.Y >= eb.Y+eb.H {
			continue // beyond the edges of the view
		}
		out = append(out, ParagraphBox{Index: i, Start: ed.text.paraStart(i), Top: b.Y - eb.Y + pv.above, Height: max(b.H-pv.above-pv.below, 0)})
	}
	slices.SortFunc(out, func(a, b ParagraphBox) int { return a.Index - b.Index })
	return out
}

// CaretRect returns the caret of the editor showing the document, where
// its last frame laid it out, focused or not: a line as high as the
// caret's, in DIPs from the top left of the editor's element. Place a
// popup at its bottom, as completions under what is typed after a "/" or
// an "@". ok is false before an editor showed the document, and while the
// caret is out of view.
func (d *Document) CaretRect() (r ui.Rect, ok bool) {
	ed := d.shown
	if ed == nil {
		return ui.Rect{}, false
	}
	ed.sync()
	i := ed.caretPara()
	if pv := ed.rows[seqAt(ed.text.seq(), i).id]; pv == nil || !pv.el.Valid() || pv.t == nil && !pv.block {
		return ui.Rect{}, false
	}
	c := ed.caretRect()
	eb := ed.el.LayoutBounds()
	c.X, c.Y = c.X-eb.X, c.Y-eb.Y
	return c, c.Y+c.H > 0 && c.Y < eb.H
}

// ScrollToParagraph scrolls the editor showing the document to paragraph
// i (from 0) at align: style.Start at the top, style.End at the bottom,
// style.Center in the middle, and 0 as little as shows it. It leaves the
// caret where it is.
func (d *Document) ScrollToParagraph(i int, align style.Alignment) {
	ed := d.shown
	if ed == nil {
		return
	}
	ed.sync()
	i = max(0, min(i, ed.text.ParagraphCount()-1))
	H := ed.el.LayoutBounds().H - ed.padY
	if ed.width <= 0 || H <= 0 {
		ed.list.ScrollTo(i, align)
		return
	}
	// Its lines, not the room around them, line up with the view: the
	// part of its row they take, or one as high as the view placed
	// around them.
	pv := ed.view(i, ed.width)
	lines := max(pv.h-pv.above-pv.below, 0)
	switch align {
	case style.Start:
		ed.list.Reveal(i, pv.above, H)
	case style.Center:
		ed.list.Reveal(i, pv.above+lines/2-H/2, H)
	case style.End:
		ed.list.Reveal(i, pv.above+lines-H, H)
	default:
		// What is taller than the view shows from its start.
		ed.list.Reveal(i, pv.above, max(min(lines, H), 1))
	}
}
