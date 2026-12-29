package editor

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/internal/diff"
	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DiffView makes the diff viewer of d: the new text's editor, with the
// old text's deleted lines between its lines in a unified view, or the
// two texts' editors side by side, scrolling together, in a split one.
// Its separators, the actions on a change, the gutter's button and the
// annotations are elements of their own, made as they come into view and
// removed as they leave it.
func DiffView(d *DiffState) ui.Element {
	c := ui.Current()
	if d.Old == nil {
		d.Old = NewBuffer("")
	}
	if d.New == nil {
		d.New = NewBuffer("")
	}
	d.watchTexts(c)
	// A viewer made again while it shows, by a Dynamic, whose cleanup
	// runs once the new one is made: it is this one's now.
	d.mounts++
	mount := d.mounts
	d.ensure()
	tx := l10n.In(c.Locale())
	d.endMark = "  " + tx.NoNewlineAtEnd()
	d.c = c
	d.elems = map[string]*elemNode{}
	// What the parts make as they come into view is made under it.
	d.owner = reactive.CurrentOwner()
	if diffMountHook != nil {
		diffMountHook(d)
	}
	d.sides[0] = diffSide{d: d, old: true, hide: d.sides[0].hide, blks: d.sides[0].blks, hideV: d.sides[0].hideV}
	d.sides[1] = diffSide{d: d, unified: d.Layout == DiffUnified, hide: d.sides[1].hide, blks: d.sides[1].blks, hideV: d.sides[1].hideV}
	root := ui.Box().Style(style.Overflow(style.Clip))
	d.root = root
	for i := range d.eds {
		d.eds[i].find.peer, d.eds[i].find.peerEd, d.eds[i].find.master = nil, nil, nil
		d.eds[i].beforeParts = nil
	}
	d.findMirrored = false
	d.pointerIn = false
	opts := func(i int) func() options {
		return func() options {
			o := d.sideOptions(i == 0)
			o.decor = &d.sides[i]
			if d.Indicators == DiffClassic {
				o.signs = true
			}
			if d.Layout != DiffUnified {
				o.sharedScroll = &d.scroll
				if d.FitContent {
					o.sharedScroll = nil
				}
				o.noScrollbar = i == 0
			}
			return o
		}
	}
	root.Children(func() {
		// The sides, what is over their lines, their bars, and the
		// divider's handle, from the bottom up: the handle draws the line
		// again over the separators, which span the sides, as the line
		// crosses them. The line comes between the sides, for Tab.
		if d.Layout == DiffUnified {
			// No editor of the old text, as there was in a split view
			// this one is made in place of.
			d.eds[0].detach()
			d.oldView.setBuffer(d.Old)
			d.oldView.sync(nil)
		} else {
			d.scroll.eds = []*editor{&d.eds[0], &d.eds[1]}
			d.eds[0].barsLater = true
			d.sideEls[0] = d.eds[0].mount(c, nil, d.Old, opts(0))
			d.bridge = d.mountBridge()
			d.divider = d.mountDivider()
		}
		d.eds[1].barsLater = true
		d.sideEls[1] = d.eds[1].mount(c, nil, d.New, opts(1))
		d.over = ui.Box().Placer(diffOver{d}).PassThrough(true)
		for i := range d.eds {
			if d.eds[i].c != nil {
				d.bars[i] = ui.Box().Placer(placedByEditor{}).PassThrough(true)
				d.eds[i].mountBarsIn(c, d.bars[i])
			}
		}
		if d.Layout != DiffUnified {
			d.grip = d.mountGrip()
		}
	})
	for i := range d.eds {
		ed := &d.eds[i]
		if ed.c == nil {
			continue
		}
		ed.beforePlace = func(w, h float32) { d.placing(ed, w, h) }
		old := i == 0
		ed.afterPlace = func() {
			d.placeParts()
			if !old {
				d.tellView()
			}
		}
		ed.beforeParts = d.syncFind
		ed.focusHook = func(on bool) {
			if on {
				d.oldActive = old
			}
		}
	}
	root.Placer(&diffPlacer{d})
	// A change of the window's theme only paints again, while the
	// separators are made with the theme's colors as the viewer is laid
	// out: it lays out again, which makes them anew (placeSeparators).
	ui.Watch(c.Theme, func(_, prev *ui.Theme) {
		if prev != nil && d.mounts == mount {
			d.update()
		}
	})
	// The wheel over what is over the lines, as a separator, scrolls the
	// diff.
	root.OnScroll(func(ev ui.ScrollEvent) bool {
		dx, dy := ev.Distance()
		if d.eds[1].c == nil {
			return false
		}
		// The side the pointer is over, which scrolls sideways as far as
		// its own lines run. A touch pan clears pointerIn, so also check
		// ev.X against the old side's width.
		if old := &d.eds[0]; old.c != nil && (old.pointerIn || d.width > 0 && ev.X < d.split.widths(d.width)[0]) {
			return old.onScroll(dx, dy)
		}
		return d.eds[1].onScroll(dx, dy)
	})
	// Hover anywhere over the viewer (either side, the divider, a separator
	// or a bar) keeps its shared scroll bars visible.
	root.OnHover(func(in bool) {
		if d.mounts != mount || d.pointerIn == in {
			return
		}
		d.pointerIn = in
		for i := range d.eds {
			d.eds[i].update()
		}
	})
	ui.OnCleanup(func() {
		if d.mounts != mount {
			return
		}
		if d.unwatch != nil {
			d.unwatch()
			d.unwatch = nil
		}
		d.pointerIn = false
		d.c, d.root = nil, ui.Element{}
		// The parts' owners go with the one they were made under.
		d.elems, d.owner = nil, nil
	})
	return root
}

// tellView runs OnView when the view moved since it last ran.
func (d *DiffState) tellView() {
	if d.OnView == nil {
		return
	}
	h := d.eds[1].view.heights.total()
	if d.Layout != DiffUnified {
		h = max(h, d.eds[0].view.heights.total())
	}
	v := [3]float64{d.ScrollY(), d.ViewportHeight(), h}
	if v == d.viewed {
		return
	}
	d.viewed = v
	d.OnView()
}

// diffMountHook, in tests, hears of the viewers mounted.
var diffMountHook func(d *DiffState)

// diffOver places what is over the lines again when what one of the parts
// holds changed, as an annotation's content: the viewer around them is not laid
// out for it, and the content would show only once something else had it so.
type diffOver struct{ d *DiffState }

func (diffOver) ContentSize() (float32, float32) { return 0, 0 }

// Place has each part laid out where placeParts put it: one with nothing
// changed in it is left as it is, so scrolling parts into view costs no more.
func (o diffOver) Place(w, h float32) {
	for _, n := range o.d.elems {
		if n.pass == o.d.partsPass {
			n.place(n.box.X, n.box.Y, n.box.W, n.box.H)
		}
	}
}

// diffPlacer places the sides of a diff viewer and what is over them.
type diffPlacer struct{ d *DiffState }

func (p *diffPlacer) ContentSize() (float32, float32) {
	d := p.d
	if !d.FitContent {
		return 0, 0
	}
	for i := range d.eds {
		d.eds[i].sync()
	}
	d.fit()
	h := d.eds[1].view.heights.total()
	if d.Layout != DiffUnified {
		h = max(h, d.eds[0].view.heights.total())
	}
	return 0, float32(h)
}

func (p *diffPlacer) Place(w, h float32) {
	d := p.d
	d.width, d.height = w, h
	if d.Layout == DiffUnified {
		d.sideEls[1].Place(0, 0, w, h)
		d.over.Place(0, 0, w, h)
		d.bars[1].Place(0, 0, w, h)
		d.placeParts()
		return
	}
	if w != d.split.width {
		d.split.width = w
	}
	d.split.gap = d.bridgeGap()
	d.shareWidth()
	ws := d.split.widths(w)
	gap := d.split.gapW()
	d.placingSizes = [2][2]float32{{ws[0], h}, {ws[1], h}}
	d.placingBoth = true
	defer func() { d.placingBoth = false }()
	d.sideEls[0].Place(0, 0, ws[0], h)
	// The line in the middle of the gap, over the bridge of connectors.
	d.bridge.Place(ws[0], 0, gap, h)
	d.divider.Place(ws[0]+(gap-1)/2, 0, 1, h)
	d.tellRange(ws[0])
	d.sideEls[1].Place(ws[0]+gap, 0, ws[1], h)
	d.over.Place(0, 0, w, h)
	d.bars[0].Place(0, 0, ws[0], h)
	d.bars[1].Place(ws[0]+gap, 0, ws[1], h)
	d.placeParts()
	// The handle last, over the separators that span the sides.
	// Its line (at (dividerGrip-1)/2 in it) in the middle of the gap.
	d.grip.Place(ws[0]+(gap-1)/2-(dividerGrip-1)/2, 0, dividerGrip, h)
}

// placing lays the diff out around its side ed, which places its lines
// at w×h: the other side at its size, the blocks and gaps of both
// (prepare), and the scroll the sides share.
func (d *DiffState) placing(ed *editor, w, h float32) {
	scale := ed.scaleOr1()
	beforeVer, beforeComparing := d.model.version, d.model.comparing()
	d.ensure()
	d.split.gap = d.bridgeGap()
	if d.Layout == DiffUnified {
		d.oldView.setTheme(ed.theme)
		d.oldView.setBuffer(d.Old)
		d.oldView.sync(nil)
		d.oldView.sys = ed.view.sys
		d.oldView.setStyle(ed.view.font, ed.o.lineHeight, scale, ed.tabSize())
		d.oldView.setWrapIndent(ed.view.wrapIndentMode)
		d.oldView.setWrap(ed.view.wrap, ed.view.wrapWidth)
		d.oldView.setInvisibles(!d.NoInvisibleCharacters)
		d.prepare()
		ed.layout(w, h, scale)
		if k := d.takeKept(); k != nil && ed.reveal == revealNone {
			ed.setScroll(d.LineTop(DiffOld, k.line) - k.at)
		}
		if d.model.version != beforeVer || d.model.comparing() != beforeComparing {
			d.notifyChanges()
		}
		return
	}
	size := func(i int, e *editor) (float32, float32) {
		if e == ed {
			return w, h
		}
		if d.placingBoth {
			return d.placingSizes[i][0], d.placingSizes[i][1]
		}
		return e.r.W, e.r.H
	}
	for i := range d.eds {
		if e := &d.eds[i]; e != ed && e.c != nil && e.r.W > 0 {
			ew, eh := size(i, e)
			if ew > 0 {
				e.sync()
				e.layout(ew, eh, scale)
			}
		}
	}
	if d.Wrap && (d.eds[0].view.wrapWidth != d.eds[1].view.wrapWidth || d.model.ignoreWhitespace) {
		for i := range d.eds {
			d.eds[i].view.measureWraps(d.eds[i].anchorLine, 0)
		}
	}
	before := d.blocksV
	hideBefore := [2]int{d.sides[0].hideV, d.sides[1].hideV}
	d.prepare()
	if d.blocksV != before || hideBefore != [2]int{d.sides[0].hideV, d.sides[1].hideV} {
		for i := range d.eds {
			if e := &d.eds[i]; e.c != nil && (e == ed || e.r.W > 0) {
				ew, eh := size(i, e)
				if e == ed || ew > 0 {
					e.layout(ew, eh, scale)
				}
			}
		}
	}
	if !d.FitContent {
		y := d.scroll.y
		if k := d.takeKept(); k != nil {
			y = d.LineTop(DiffOld, k.line) - k.at
		}
		d.scroll.set(y)
		if ed.reveal != revealNone {
			ed.doReveal()
			d.scroll.set(ed.scrollY)
		}
	}
	if d.blocksV != before || d.model.version != beforeVer || d.model.comparing() != beforeComparing {
		// The other side's blocks or changes changed with this one's: it
		// places its lines and updates its scroll bar again.
		for i := range d.eds {
			if e := &d.eds[i]; e != ed {
				e.update()
			}
		}
	}
}

// takeKept returns the line to keep in place, once.
func (d *DiffState) takeKept() *keptLine {
	k := d.keep
	d.keep = nil
	return k
}

// shareWidth shares the split view's width between its sides, as the
// divider was dragged.
func (d *DiffState) shareWidth() {
	room := max(d.split.width-d.split.gapW(), 0)
	minSide := d.sideMin()
	fits := d.split.width > 0 && room >= 2*minSide
	share := min(d.SplitPercent, 100) / 100
	switch {
	case d.SplitPercent > 0 && fits:
		shown := max(minSide, min(share*room, room-minSide))
		d.split.grow = [2]float32{shown, room - shown}
	case d.SplitPercent > 0 && d.split.width == 0:
		d.split.grow = [2]float32{share, 1 - share}
	default:
		d.split.grow = [2]float32{1, 1}
	}
}

// tellRange tells assistive technology where the line between the sides
// is, at shown, and how far it moves: from the least width of the old
// side to the room less that of the new one, or nowhere where the view is
// too narrow for both.
func (d *DiffState) tellRange(shown float32) {
	room := max(d.split.width-d.split.gapW(), 0)
	minSide := d.sideMin()
	lo, hi := minSide, max(room-minSide, minSide)
	if room < 2*minSide {
		lo, hi = shown, shown
	}
	if r := [3]float32{lo, hi, shown}; r != d.told {
		d.told = r
		d.divider.Range(float64(lo), float64(hi), float64(shown)).Step(10)
	}
}

// sideMin returns the least width of a side of a split view: its gutter
// and diffMinColumns columns, and SideMin.
func (d *DiffState) sideMin() float32 {
	m := float32(40)
	if d.SideMin > m { // false for NaN, which max would keep
		m = d.SideMin
	}
	for i := range d.eds {
		ed := &d.eds[i]
		m = max(m, ed.textX+diffMinColumns*ed.view.charWidth+ed.trackWidth()+4)
	}
	return m
}

// diffMinColumns is how many columns of text a side of a split view
// keeps at least, besides its gutter, wherever the line between the
// sides is dragged.
const diffMinColumns = 12

// mountDivider makes the line between the sides of a split view, which
// the arrows move, and the handle over it the pointer drags, a few DIPs
// over either side.
func (d *DiffState) mountDivider() ui.Element {
	tx := l10n.In(d.c.Locale())
	const step = 10
	move := func(dx float32) {
		room := max(d.split.width-d.split.gapW(), 0)
		minSide := d.sideMin()
		if room < 2*minSide {
			return
		}
		ws := d.split.widths(d.split.width)
		v := max(minSide, min(ws[0]+dx, room-minSide))
		if v != ws[0] {
			d.SplitPercent = v * 100 / room
			d.root.Relayout()
		}
	}
	held := ui.NewSignal(false)
	bridged := ui.NewSignal(d.unaligned())
	var div ui.Element
	// The line is the divider's own mark of the focus too: a ring round a
	// one DIP line reads as two lines, so it takes none.
	div = ui.Box().Role(ui.RoleSplitter).Label(tx.Divider()).Focusable().FocusRing(false).
		Style(style.Dynamic(func() style.Attr {
			bg := style.Palette.Border
			if bridged.Get() {
				// The bridge of connectors is there instead.
				bg = style.Transparent
			}
			if held.Get() || div.FocusVisible() {
				bg = style.Palette.Accent
			}
			return style.Background(bg)
		})).
		OnKey(func(k ui.KeyEvent) bool {
			switch {
			case k.Key == ui.KeyLeft && k.Mods == 0:
				move(-step)
			case k.Key == ui.KeyRight && k.Mods == 0:
				move(step)
			default:
				return false
			}
			return true
		})
	d.held = held
	d.bridgeOn = bridged
	d.move = move
	return div
}

// mountGrip makes the handle the pointer drags the line between the sides
// by, a few DIPs over either side, above what is over them.
func (d *DiffState) mountGrip() ui.Element {
	var grab float32
	held, move, bridged := d.held, d.move, d.bridgeOn
	div := d.divider
	hovered := ui.NewSignal(false)
	grip := ui.Box().Style(style.Cursor(style.CursorResizeEW)).OnHover(hovered.Set)
	grip.Children(func() {
		// The line, over the separators spanning the sides, as the
		// divider is under them; with connectors, where the bridge is,
		// only while the pointer is over it or it is held.
		ui.Box().Style(style.Dynamic(func() style.Attr {
			bg := style.Palette.Border
			if bridged.Get() && !hovered.Get() {
				bg = style.Transparent
			}
			if held.Get() || div.FocusVisible() {
				bg = style.Palette.Accent
			}
			return style.Of(style.Position(style.Absolute), style.Left((dividerGrip-1)/2), style.Top(0), style.Bottom(0), style.Width(1), style.Background(bg))
		}))
	})
	// A finger drags it across, not what drags that way around it.
	return grip.DragAxis(style.Horizontal).OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			grab = ev.Window.X
			held.Set(true)
			div.Focus()
		case ui.PointerMove, ui.PointerRelease:
			if dx := ev.Window.X - grab; dx != 0 {
				grab = ev.Window.X
				move(dx)
			}
			if ev.Kind == ui.PointerRelease {
				held.Set(false)
			}
		default:
			held.Set(false)
		}
	})
}

// dividerGrip is how wide the handle over the line between the sides is.
const dividerGrip = 6

// placeParts places what a diff viewer shows over its lines: the
// separators of unchanged lines and of a patch's hunks, the annotations,
// the actions of the change under the pointer or the caret, and the
// gutter's button, making those coming into view and removing those
// leaving it.
func (d *DiffState) placeParts() {
	if d.c == nil || d.elems == nil {
		return
	}
	d.partsPass++
	ed := &d.eds[1]
	if ed.c == nil {
		return
	}
	newX := float32(0)
	if d.Layout != DiffUnified {
		newX = d.split.widths(d.width)[0] + d.split.gapW()
	}
	if d.unaligned() {
		// Each side has its separators at its own heights: the old side's
		// over its half, and the new side's over the other, as a bar with
		// no text.
		w := d.split.widths(d.width)
		if d.eds[0].c != nil {
			d.placeSeparators(&d.eds[0], 0, w[0], 0)
		}
		d.placeSeparators(ed, newX, max(w[1]-ed.trackWidth(), 0), 1)
	} else {
		d.placeSeparators(ed, 0, max(d.width-ed.trackWidth(), 0), -1)
	}
	d.placeBridge()
	if d.Layout != DiffUnified && d.eds[0].c != nil {
		d.placeAnnotations(&d.eds[0], 0, true)
	}
	d.placeAnnotations(ed, newX, false)
	d.placeHunkActions(ed, newX)
	if d.Layout != DiffUnified && d.eds[0].c != nil {
		d.placeLineActions(&d.eds[0], 0, DiffOld)
	}
	d.placeLineActions(ed, newX, DiffNew)
	if d.Layout != DiffUnified && d.eds[0].c != nil {
		d.placeGutterButton(&d.eds[0], 0, DiffOld)
	}
	d.placeGutterButton(ed, newX, DiffNew)
	for k, n := range d.elems {
		if n.pass != d.partsPass {
			n.drop()
			delete(d.elems, k)
			if d.pointerPart.key == k {
				d.pointerPart = overPart{}
			}
		}
	}
}

// overPart is a part of the viewer the pointer is over, and the change
// (hunk, line -1) or the line of a side it shows for.
type overPart struct {
	key  string
	hunk int
	side DiffSide
	line int
}

// hold has the part keep what it shows for while the pointer is over it.
func (d *DiffState) hold(e ui.Element, part overPart) {
	e.OnHover(func(in bool) {
		switch {
		case in:
			d.pointerPart = part
		case d.pointerPart.key == part.key:
			d.pointerPart = overPart{}
		default:
			return
		}
		d.update()
	})
}

// elem returns the element of key, made with fill if it is not.
func (d *DiffState) elem(key string, fill func(e ui.Element)) *elemNode {
	n := d.elems[key]
	if n == nil {
		n = newElemNode(d.owner, func() (el ui.Element) {
			d.over.Children(func() {
				el = ui.Box()
				// What fill makes goes into the element.
				el.Children(func() { fill(el) })
			})
			return el
		})
		d.elems[key] = n
	}
	n.pass = d.partsPass
	return n
}

// placeSeparators places the separators in view of ed, from x, width wide:
// across the viewer, or over the side side of an unaligned split view, -1
// for neither.
func (d *DiffState) placeSeparators(ed *editor, x, width float32, side int) {
	render := d.RenderSeparator
	if render == nil {
		render = DefaultSeparator
	}
	ct := ed.theme
	h := &ed.view.heights
	if len(h.blocks) == 0 || h.n == 0 {
		return
	}
	y0, y1 := ed.viewRange()
	ed.eachBlock(h.lineAt(y0), min(h.lineAt(y1), h.n-1), func(b *block, top float64) {
		s := &DiffSeparator{d: d, Step: d.expansionLines(), theme: ct, font: ed.view.font, Blank: side == 1}
		if d.Layout != DiffUnified && side < 0 {
			s.oldWidth = d.split.widths(d.width)[0]
		}
		var key string
		switch b.kind {
		case blockSeparator:
			g := d.gapList[b.hunk]
			s.Lines, s.First, s.Last, s.a = b.to-b.from, g.before, g.after, g.a
			key = fmt.Sprint("separator ", g.a, " ", s.Lines, " ", s.First, s.Last)
		case blockHeader:
			s.Header = b.id
			// Made again as the line between the sides moves, which cuts
			// its text.
			key = fmt.Sprint("header ", b.hunk, " ", s.Header, " ", s.oldWidth)
		default:
			return
		}
		// Made again as the theme changes, whose colors it is built
		// with.
		key += fmt.Sprint(" look ", ed.lookGen)
		if side >= 0 {
			key = fmt.Sprint(key, " side ", side)
		}
		n := d.elem(key, func(e ui.Element) {
			e.Style(style.Cursor(style.CursorDefault)).OnPress(func(bool) {})
			switch {
			case s.Blank:
				// Read once, as the old side's half.
				e.Role(ui.RoleNone)
			case s.Lines > 0:
				// The element retains its accessible text between placements.
				tx := l10n.In(d.c.Locale())
				g := d.gapList[b.hunk]
				oldFrom, newFrom := g.hideA+1, g.hideB+1
				var desc string
				if oldFrom == newFrom {
					desc = tx.UnmodifiedLineNumbers(newFrom, newFrom+g.hidden-1)
				} else {
					desc = tx.UnmodifiedLineNumbersOldNew(oldFrom, oldFrom+g.hidden-1, newFrom, newFrom+g.hidden-1)
				}
				e.Role(ui.RoleGroup).Label(tx.UnmodifiedLines(s.Lines))
				if desc != "" {
					e.Description(desc)
				}
			default:
				e.Role(ui.RoleGroup).Label(s.Header)
			}
			render(e, s)
		})
		y := float32(math.Round((top-ed.scrollY)*float64(ed.scaleOr1()))) / ed.scaleOr1()
		n.place(x, y, width, b.height)
	})
}

// placeAnnotations places the annotations in view of a side, under their
// lines, after one another on a line.
func (d *DiffState) placeAnnotations(ed *editor, x float32, old bool) {
	if d.RenderAnnotation == nil || len(d.Annotations) == 0 {
		return
	}
	s := &d.sides[1]
	if old {
		s = &d.sides[0]
	}
	h := &ed.view.heights
	v := &ed.view
	if h.n == 0 {
		return
	}
	y0, y1 := ed.viewRange()
	first, last := h.lineAt(y0), h.lineAt(y1)
	side := DiffNew
	if old {
		side = DiffOld
	}
	stacked := map[[2]int]float64{}
	for _, a := range d.Annotations {
		var top float64
		var at [2]int
		line := a.Line
		if s.unified && a.Side == DiffOld {
			if nl, ok := d.model.newLineOf(a.Line); ok {
				line = nl
			} else {
				line = -1
			}
		}
		switch {
		case a.Side == side || s.unified && a.Side == DiffOld && line >= 0:
			if line < first || line > last || line >= h.n {
				continue
			}
			g := h.geometry(line)
			if g.hidden {
				continue
			}
			top = g.below
			_, below := h.blocksOf(line)
			for _, b := range below {
				if b.kind == blockAnnotation {
					break
				}
				top += float64(b.height)
			}
			at = [2]int{0, line}
		case s.unified && a.Side == DiffOld:
			found := false
			for line := first; line <= last && line < h.n && !found; line++ {
				above, below := h.blocksOf(line)
				g := h.geometry(line)
				for _, blks := range [][]block{above, below} {
					bt := g.top
					if len(blks) > 0 && blks[0].below {
						bt = g.below
					}
					for _, b := range blks {
						if b.kind == blockDeleted && a.Line >= b.from && a.Line < b.to {
							rows := float64(float32(d.oldView.heights.wraps.rows(a.Line)) * v.lineHeight)
							top, found = bt+d.deletedTops[b.hunk][a.Line-b.from]+rows, true
							break
						}
						bt += float64(b.height)
					}
					if found {
						break
					}
				}
			}
			if !found {
				continue
			}
			at = [2]int{1, a.Line}
		default:
			continue
		}
		top += stacked[at]
		n := stacked[at]
		stacked[at] += float64(a.Height)
		a := a
		key := fmt.Sprint("annotation ", a.Side, " ", a.Line, " ", a.Key, " ", n, " ", old)
		if a.Key != nil {
			// A key names the annotation while it is mounted, not the line
			// it happens to be on. Keep the element, and what it holds, as
			// the annotation moves; a key given twice keys the second by its
			// line, as one without a key.
			keyed := fmt.Sprint("annotation keyed ", a.Side, " ", a.Key)
			if n := d.elems[keyed]; n == nil || n.pass != d.partsPass {
				key = keyed
			}
		}
		el := d.elem(key, func(e ui.Element) {
			e.OnPress(func(bool) {})
			// RenderAnnotation runs when this element is mounted. A keyed
			// element is not mounted again when only its line changes, so a
			// is that mount's annotation; content following the annotation's
			// current data reads it by Key.
			e.Children(func() { d.RenderAnnotation(a) })
		})
		el.place(x+ed.gutterW, float32(top-ed.scrollY), max(ed.r.W-ed.gutterW-ed.trackWidth(), 0), a.Height)
	}
}

// placeHunkActions places Revert and Keep on the change under the
// pointer, or the caret's.
func (d *DiffState) placeHunkActions(ed *editor, x float32) {
	if !d.HunkActions {
		return
	}
	v := &ed.view
	h := &v.heights
	if h.n == 0 {
		return
	}
	y0, y1 := ed.viewRange()
	first, last := h.lineAt(y0), h.lineAt(y1)
	active := d.activeHunk()
	if active < 0 || active >= len(d.model.hunks) {
		return
	}
	hk := d.model.hunks[active]
	line := hk.B0
	if line > last+1 || hk.B1 < first && hk.B0 < first {
		return
	}
	var top float64
	if d.Layout == DiffUnified && hk.A1 > hk.A0 {
		if line >= v.text.LineCount() {
			line = v.text.LineCount() - 1
			top = h.geometry(line).below
		} else {
			top = h.geometry(line).top
			above, _ := h.blocksOf(line)
			for _, b := range above {
				if b.kind == blockDeleted {
					break
				}
				top += float64(b.height)
			}
		}
	} else {
		line = min(line, v.text.LineCount()-1)
		top = h.geometry(line).rows
	}
	if top < y0-float64(v.lineHeight) || top > y1 {
		return
	}
	render := d.RenderHunkActions
	if render == nil {
		render = DefaultHunkActions
	}
	hunk := DiffHunk{hk.A0, hk.A1, hk.B0, hk.B1}
	key := fmt.Sprint("hunk actions ", active, " ", hunk)
	n := d.elem(key, func(e ui.Element) {
		// Span the full row height so moving the pointer from the change
		// to actions placed on the row above or below crosses no gap.
		e.Style(style.Direction(style.Horizontal), style.Align(style.Start), style.Padding(2, 0, 0, 0), style.Cursor(style.CursorDefault)).OnPress(func(bool) {})
		d.hold(e, overPart{key: key, hunk: active, line: -1})
		bar := ui.Box().Style(style.Direction(style.Horizontal))
		bar.Children(func() { render(bar, &DiffHunkActions{Index: active, Hunk: hunk, d: d}) })
	})
	bw, bh := n.el.MeasureWithin(ed.r.W, v.lineHeight+2)
	left := ed.r.W - ed.trackWidth() - 6 - bw
	top = d.clearOfText(ed, hk, top, left, max(bh-2, 0))
	n.place(x+left, float32(top-ed.scrollY), bw, max(bh, v.lineHeight))
}

// maxActionRows is how many rows below a change's first one its actions
// go at most to keep off its text.
const maxActionRows = 12

// clearOfText returns the top of the row nearest the change's first one,
// at top, where its actions, from left of ed's box on and height high,
// cover no text: in the change, or on the row above or below it, which the
// pointer reaches without leaving the two. It is top when there is none.
func (d *DiffState) clearOfText(ed *editor, hk diff.Hunk, top float64, left, height float32) float64 {
	h := &ed.view.heights
	lh := float64(ed.view.lineHeight)
	bottom := top
	if n := min(hk.B1, ed.view.text.LineCount(), h.n); n > hk.B0 {
		bottom = h.geometry(n - 1).below
	} else if d.Layout == DiffUnified && hk.A1 > hk.A0 {
		_, bottom = d.deletedLineRows(hk.A1-1, d.shownLines(ed.view.text, false))
	}
	y0, y1 := ed.viewRange()
	clear := func(y float64) bool {
		return y >= 0 && !d.textUnder(ed, y+2, y+2+float64(height), left)
	}
	shows := func(y float64) bool {
		return y >= y0 && y+2+float64(height) <= y1
	}
	if clear(top) {
		return top
	}
	for i := 1; i <= maxActionRows && top+float64(i)*lh < bottom-0.5; i++ {
		if y := top + float64(i)*lh; shows(y) && clear(y) {
			return y
		}
	}
	for _, y := range [2]float64{top - lh, bottom} {
		if shows(y) && clear(y) {
			return y
		}
	}
	return top
}

// textUnder reports whether text of ed, or a block showing something,
// reaches past left of its box between y0 and y1 of the content. The room
// a line has above and below its letters does not count.
func (d *DiffState) textUnder(ed *editor, y0, y1 float64, left float32) bool {
	h := &ed.view.heights
	if h.n == 0 {
		return false
	}
	slack := min(float64(ed.view.lineHeight)/4, max(0, (y1-y0)/4))
	y0, y1 = y0+slack, y1-slack
	reaches := func(l *lineLayout, top float64, rowHeight float32) bool {
		if rowHeight <= 0 {
			return false
		}
		for i := max(0, int((y0-top)/float64(rowHeight))); i < len(l.rows); i++ {
			if top+float64(i)*float64(rowHeight) >= y1 {
				break
			}
			r := &l.rows[i]
			if r.to > r.from && ed.textX-ed.scrollX+r.indent+r.width > left {
				return true
			}
		}
		return false
	}
	under := false
	first, last := h.lineAt(y0), min(h.lineAt(y1), h.n-1)
	ed.eachBlock(first, last, func(b *block, top float64) {
		if under || b.kind == blockSpacer || top >= y1 || top+float64(b.height) <= y0 {
			return
		}
		if b.kind != blockDeleted || b.hunk >= len(d.deletedTops) || b.to > d.Old.LineCount() {
			under = true
			return
		}
		tops := d.deletedTops[b.hunk]
		for line := d.deletedLineAt(b, y0-top); line < b.to && line-b.from < len(tops) && !under; line++ {
			at := top + tops[line-b.from]
			if at >= y1 {
				break
			}
			l := d.oldView.line(line)
			rowsEnd := at + float64(len(l.rows))*float64(ed.view.lineHeight)
			if nextIdx := line - b.from + 1; nextIdx < len(tops) && top+tops[nextIdx] > rowsEnd+0.5 && rowsEnd < y1 && top+tops[nextIdx] > y0 {
				under = true
				break
			}
			under = reaches(l, at, ed.view.lineHeight)
		}
	})
	for line := first; line <= last && !under; line++ {
		if g := h.geometry(line); !g.hidden && line < ed.view.text.LineCount() && g.rows < y1 && g.below > y0 {
			under = reaches(ed.view.line(line), g.rows, h.rowHeight(line))
		}
	}
	return under
}

// placeLineActions places what RenderLineActions makes at the right edge
// of the rows of the app's LineActions of the side ed shows, whose box
// starts at x. A unified view shows the old side's too: an unchanged line
// on the new line it is kept as, a deleted one in its block.
func (d *DiffState) placeLineActions(ed *editor, x float32, side DiffSide) {
	if d.RenderLineActions == nil || len(d.LineActions) == 0 {
		return
	}
	v := &ed.view
	h := &v.heights
	if h.n == 0 {
		return
	}
	unified := side == DiffNew && d.sides[1].unified
	newLines := 0
	if unified {
		newLines = d.shownLines(v.text, false)
	}
	y0, y1 := ed.viewRange()
	first, last := h.lineAt(y0), h.lineAt(y1)
	for _, a := range d.LineActions {
		line := a.Line
		var top float64
		switch {
		case a.Side == side:
		case unified && a.Side == DiffOld:
			nl, ok := d.model.newLineOf(a.Line)
			switch {
			case ok:
				line = nl
			case a.Line < d.Old.LineCount():
				top, _ = d.deletedLineRows(a.Line, newLines)
				line = -1
			default:
				continue
			}
		default:
			continue
		}
		if line >= 0 {
			if line < first || line > last || line >= v.text.LineCount() {
				continue
			}
			g := h.geometry(line)
			if g.hidden {
				continue
			}
			top = g.rows
		}
		if top < y0-float64(v.lineHeight) || top > y1 {
			continue
		}
		key := fmt.Sprint("line actions ", a.Side, " ", a.Line, " ", a.Key)
		n := d.elem(key, func(e ui.Element) {
			e.Style(style.Direction(style.Horizontal), style.Cursor(style.CursorDefault)).OnPress(func(bool) {})
			d.RenderLineActions(e, a)
		})
		bw, bh := n.el.MeasureWithin(ed.r.W, 1e30)
		n.place(x+ed.r.W-ed.trackWidth()-6-bw, float32(top-ed.scrollY)+2, bw, bh)
	}
}

// placeGutterButton places the gutter's button on the line under the
// pointer, of the side ed shows, whose box starts at x.
func (d *DiffState) placeGutterButton(ed *editor, x float32, side DiffSide) {
	s := &d.sides[1]
	if side == DiffOld {
		s = &d.sides[0]
	}
	v := &ed.view
	if d.OnGutterButton == nil || s.empty() {
		return
	}
	// The line under the pointer, or the one whose button it is over.
	hl := ed.hoverLine
	if o := d.pointerPart; o.key != "" && o.line >= 0 {
		if o.side != side {
			return
		}
		hl = o.line
	} else if !ed.pointerIn || ed.pointer.X >= ed.gutterW+40 {
		return
	}
	if hl < 0 || hl >= v.text.LineCount() {
		return
	}
	g := v.heights.geometry(hl)
	if g.hidden {
		return
	}
	line := DiffLineRange{Side: side, Start: hl, End: hl}
	render := d.RenderGutterButton
	if render == nil {
		render = DefaultGutterButton
	}
	key := fmt.Sprint("gutter button ", side, " ", hl)
	n := d.elem(key, func(e ui.Element) {
		d.hold(e, overPart{key: key, side: side, line: hl})
		e.Style(style.Cursor(style.CursorPointer)).OnClick(func() { d.OnGutterButton(line) })
		render(e, line)
	})
	n.place(x+2, float32(g.rows-ed.scrollY)+2, 16, v.lineHeight-4)
}

// followBuffers has the viewer show Old and New as they are now, when
// the app set other buffers in their place after it was made (Refresh).
func (d *DiffState) followBuffers() {
	if d.c == nil {
		return
	}
	if d.Old == nil {
		d.Old = NewBuffer("")
	}
	if d.New == nil {
		d.New = NewBuffer("")
	}
	if d.watched != [2]*Buffer{d.Old, d.New} {
		d.watchTexts(d.c)
	}
	if ed := &d.eds[0]; ed.c != nil {
		ed.setBuffer(d.Old)
	}
	if ed := &d.eds[1]; ed.c != nil {
		ed.setBuffer(d.New)
	}
}

// watchTexts follows the edits of both texts, as an edit of either changes
// what both sides show, and a unified view has no editor of the old one. A
// large comparison runs off the main thread for a window showing them,
// which draws again once it is done.
func (d *DiffState) watchTexts(c *ui.Context) {
	if d.unwatch != nil {
		d.unwatch()
	}
	follow := func(bool) {
		c.Post(func() {
			if d.c != nil {
				d.update()
			}
		})
	}
	d.watched = [2]*Buffer{d.Old, d.New}
	unwatchOld, unwatchNew := d.Old.watch(follow), d.New.watch(follow)
	d.unwatch = func() {
		unwatchOld()
		unwatchNew()
	}
}

// update has the viewer show its state in the next frame: its sides
// place their lines again, and it what is over them.
func (d *DiffState) update() {
	d.followBuffers()
	if d.c != nil {
		d.ensure()
	}
	for i := range d.eds {
		d.eds[i].update()
	}
	if d.c != nil && d.root.Valid() {
		d.root.Relayout()
	}
	d.notifyChanges()
}

// Refresh shows the DiffState's options as they are now, after fields
// changed: the viewer reads them as it is made, and as its methods are
// called.
func (d *DiffState) Refresh() { d.update() }
