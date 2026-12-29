package ui

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// A virtual container makes only the rows in its view, and a few beyond
// its edges (overscan): of a million rows, a few dozen are nodes. It lays
// them out itself (flagVirtual), as the engine's flex layout would lay out
// a column of them, but from where it is scrolled to rather than from its
// first row, and places them in its own box rather than in a content box
// that scrolls: its offset among millions of rows is a float64, which a
// float32 offset of the engine's could not tell apart by the DIP.
//
// It keeps its place by a row, its anchor, and how far the anchor's top
// is above its view's, rather than by an offset into its content: rows
// above may change height as they are measured, and rows may come and go,
// while those in view stay where they are. Scrolling moves the anchor and
// marks the container dirtyWindow, which neither lays out nor marks
// anything else: the layout pass then places the rows in view again,
// makes those coming into it and drops those leaving it. A row is made
// once while it shows, keyed: when the items change, the rows of the keys
// that stay are kept.

// virtualLayout is what lays out the children of a flagVirtual node.
type virtualLayout interface {
	// contentSize returns the size of what the container holds, known or
	// estimated, without measuring its rows.
	contentSize() (w, h float32)
	// layout places the rows in view in the node's box, as laid out,
	// making and dropping rows; full says the node itself laid out anew.
	layout(full bool)
	// reveal scrolls to show the part of the content at y, h high, in the
	// node's box.
	reveal(y, h float32)
	// bar returns where the view is in the content, how high the content
	// is, and how high the view, for the scroll bar.
	bar() (off, content, view float64)
}

// virtualRowHost is an optional interface implemented by virtual containers
// so assistive technology, pointer dispatch and key lookup query rows directly
// without per-row accessExt/moreExt allocations or boxing keys into engine.keys.
type virtualRowHost interface {
	rowPosition(id nodeID) (pos, size int)
	rowKey(id nodeID) any
	takesRowPointer(id nodeID) bool
	rowPointer(id nodeID, ev PointerEvent)
}

func (e *engine) virtualRowPointer(id nodeID) virtualRowHost {
	if p := e.n(id).parent; p != 0 && e.n(p).flags&flagVirtual != 0 {
		if px := e.ext[p]; px != nil {
			if h, ok := px.scroll.virt.(virtualRowHost); ok && h.takesRowPointer(id) {
				return h
			}
		}
	}
	return nil
}

// virtualOverscan is how many rows a virtual container makes beyond each
// edge of its view, for Tab to reach and assistive technology to read.
const virtualOverscan = 2

// virtualMaxRows bounds the rows a virtual container makes, against a
// view as high as all its rows, in a parent that does not bound it.
const virtualMaxRows = 4096

// vrow is a row a virtual container made.
type vrow[T any, K comparable] struct {
	v     *virtual[T, K]
	owner reactive.Owner
	// idx is the row's index for those reading it, made as one does.
	idx *reactive.Signal[int]
	// selSig and focSig are made lazily when a row calls ListRow.Selected
	// or ListRow.Focused, updated in place by the list's single choice watcher
	// instead of creating per-row Selector entries.
	selSig *reactive.Signal[bool]
	focSig *reactive.Signal[bool]
	key    K
	item   T
	i      int
	// of is how many rows there were as the row was placed (placed):
	// assistive technology reads it with its index.
	of   int
	node nodeID
	// pass is the layout that last placed it, made the generation of the
	// items it was made or kept from.
	pass, made uint32
	// at is where it was last placed in the view, as of the generation
	// seen, for MoveAnimation.
	at   float32
	seen uint32
	// moved is the layout that placed it first after the items changed,
	// and slid how far from its place it showed then; fresh is the layout
	// that placed it first, for MoveAnimation.
	moved, fresh uint32
	slid         float32
	// chosenState caches the last applied selection visual state on r.node
	// (0 unselected, 1 dim, 2 focus, 255 uninitialized).
	chosenState uint8
	// named is set once the row's RowLabel binding is made.
	named bool
}

func (r *vrow[T, K]) index() int {
	if r.idx == nil {
		r.idx = reactive.NewSignal(r.i)
	}
	return r.idx.Get()
}

func (r *vrow[T, K]) selected() bool {
	if r.v.peekSelected != nil {
		if r.selSig == nil {
			r.selSig = reactive.NewSignal(r.v.peekSelected(r.key)).OwnedWrite()
		}
		return r.selSig.Get()
	}
	if r.v.selected == nil {
		return false
	}
	return r.v.selected(r.key)
}

func (r *vrow[T, K]) focused() bool {
	if r.v.peekFocused != nil {
		if r.focSig == nil {
			r.focSig = reactive.NewSignal(r.v.peekFocused(r.key)).OwnedWrite()
		}
		return r.focSig.Get()
	}
	if r.v.focused == nil {
		return false
	}
	return r.v.focused(r.key)
}

func (r *vrow[T, K]) element() Element {
	return Element{c: r.v.c, id: r.node, gen: r.v.e.n(r.node).gen}
}

// virtual is a virtual container of rows of items of type T keyed by K.
type virtual[T any, K comparable] struct {
	e  *engine
	c  *Context
	id nodeID
	// owner is the component's, which the rows' owners are made under.
	owner *reactive.Owner
	// wasEmpty is whether it had no rows as the children given it
	// besides them were last laid out (arrangeListExtras).
	wasEmpty bool

	// n is how many rows there are, at returns the item of one and keyOf
	// its key; same reports whether two items show the same, nil when the
	// row of an item is made anew whenever the items change.
	n     int
	at    func(i int) T
	keyOf func(T) K
	same  func(a, b T) bool
	// gen counts the changes of the items.
	gen uint32
	// mount makes the content of a row in its node.
	mount func(r *vrow[T, K])
	// placed, when set, is told of a row's index, as it is made and when
	// it changes, for what assistive technology reads of it.
	placed func(r *vrow[T, K])
	// sized, when set, is told of the width of the view before the rows
	// are placed.
	sized func(w float32)
	// columns, when set, is told of the width of the view and of the room
	// between its columns before the rows are placed, as GridView fits
	// its columns to them.
	columns func(w, gap float32)
	// selected reports whether the row of a key is chosen, and focused
	// whether it is the one the keys are on, with the focus, following it.
	// peekSelected/peekFocused read them untracked when list-level choice
	// syncing owns row selection signals (zero per-row Selector churn).
	selected, focused         func(K) bool
	peekSelected, peekFocused func(K) bool
	// rowPtr handles row pointer events at the list level when set.
	rowPtr      func(r *vrow[T, K], ev PointerEvent)
	takesRowPtr func() bool
	// move, when set, glides rows to their places as the items change
	// (ListElement.MoveAnimation).
	move *Animation
	// rowStyle is the base style of a row's node, and role its role;
	// chosen are a list's or a grid's rows' or cells' styles, chosen or
	// not (bindChosen). The window keeps them (eachStyleID).
	rowStyle uint32
	chosen   chosenStyles
	role     AccessRole

	// fixed is every row's height, 0 for rows measured; hs holds the
	// heights measured. spaced, when set, is fixed at the default
	// Spacing, which fixed follows the theme's from (a Table's rows).
	fixed    float32
	spaced   float32
	hs       rowHeights
	overscan int

	// The place: the anchor row, of anchorKey when keyed, and how far its
	// top is above the view's.
	anchor int
	off    float64
	// upLeft is wheel-up travel the last walk could not measure past
	// the mount cap, applied again next layout.
	upLeft    float64
	anchorKey K
	keyed     bool
	// keepOffset keeps the anchor row's index, rather than its item, as
	// the items change (ListElement.KeepOffset).
	keepOffset bool
	// want is a row to show, at align (0 for as little scrolling as
	// shows it), -1 for none.
	want      int
	wantAlign style.Alignment
	// wantPart, when set, shows the part of row want from wantY down,
	// wantH high, rather than the row (reveal).
	wantPart     bool
	wantY, wantH float32
	// wantEnd says want is the last row, whichever it is as the rows are
	// placed: rows added after ScrollToEnd included.
	wantEnd bool
	// wantFrames counts re-aims of a capped walk: while estimates stood
	// in for measured rows, the want stays pending for the next layout.
	wantFrames int
	// walkCapped says a walk up in this layout estimated rows past the
	// cap of rows it makes (measuredHeight), and rewalk that one in the
	// layout before did: this one re-aims it.
	walkCapped, rewalk bool
	// stale says the items changed since the rows were placed, and
	// entering that the rows being placed are so, which come in with
	// their Enter (rowsEnter), unlike rows scrolled into view.
	stale, entering bool

	// follow keeps the end in view as rows come or grow while the view
	// shows it (FollowEnd); following says it shows it, as the last
	// layout left it, and userMoved that the user or the app scrolled
	// since. glide makes it glide there (FollowAnimation): lagFrom is how
	// far below their places the rows showed at glideAt (above them
	// below 0), going to 0 over glideFor, and ends the end as the last
	// layout left it. Each layout of a frame starts from the glide and
	// the end as the frame before left them (frameAt, the Was fields).
	// endsFrom is the first of the rows at the end followEnd measured.
	// atEndSig tells whether the view shows the end, made as one asks
	// (AtEnd), and atEndDue that it waits to hear of a change once the
	// frame laid out.
	follow, following, userMoved bool
	gliding, atEndDue            bool
	glide                        *Animation
	lagFrom                      float64
	glideAt                      time.Time
	glideFor                     time.Duration
	ends, endsWas                followMark[K]
	endsFrom                     int
	frameAt                      time.Time
	lagWas                       float64
	glideAtWas                   time.Time
	glideForWas                  time.Duration
	atEndSig                     *reactive.Signal[bool]
	// keep, when set, returns the rows made and kept whether they are in
	// view or not (Keep).
	keep func() []int
	// hold, when set, names a point of a row the view keeps where it is
	// as rows above it change height (HoldRow), and held is where the
	// last layout left it.
	hold func() (int, float32, bool)
	held *heldPoint[K]
	// header reports whether row i heads a section (Header): the header
	// of the section at the top stays there, stuck, while its rows
	// scroll under it, until the next header pushes it away.
	// stuckY is how far from the top of the view it sits: 0 while pinned,
	// or negative while the next header pushes it up.
	header func(i int) bool
	stuck  *vrow[T, K]
	stuckY float32
	// side is what scrolls sideways (sideScroll), made by RowWidth.
	side *sideScroll
	// laidRow, when set, is told of a row placed and laid out in the view,
	// as a table pins its frozen cells; dropped of a row that went.
	laidRow func(r *vrow[T, K])
	dropped func(r *vrow[T, K])
	// swept, when set, is told once a layout dropped the rows that went,
	// as GridView drops then the cells no row took.
	swept func()
	// end calls EndReached as the user's scrolling brings the rows in
	// view near the end.
	end *endReach
	// cursor, when set, returns the row the keys move from, which has
	// assistive technology's focus while the view has the keyboard's.
	cursor func() (int, bool)
	// choose, when set, chooses row i as assistive technology focusing
	// it does, and reports whether it did.
	choose func(i int) bool

	// whileShown, when set, reports whether row i is made only while it
	// shows inside the clips around the view, or nearly
	// (ListElement.MadeWhileShown); shownH holds such rows' heights by
	// key, as they were last made, for while they are not. cover, which
	// coverFor sets as the rows are placed, is the part of the view whose
	// such rows are made, from the top of its content.
	whileShown func(i int) bool
	shownH     map[K]float32
	shownSum   float64
	shownCount int
	coverFor   func(top float32)
	cover      [2]float64

	rows   map[K]*vrow[T, K]
	byNode map[nodeID]*vrow[T, K]
	order  []*vrow[T, K]
	pass  uint32
	// What the last layout found: the rows in view, the size of the view,
	// the gap between rows, the height of the content, and whether the
	// view shows the end.
	first, last int
	w, h, gap   float32
	content     float64
	atEnd       bool
	laid        bool
	// land is a ScrollTo's glide to row landRow, of landKey, at
	// landAlign: where the glide ends, the row lands as the heights then
	// known put it, following its item as the items change on the way.
	// aiming is true while glideTo is starting that track in glideTop's
	// coordinates.
	land      *track
	landRow   int
	landKey   K
	landAlign style.Alignment
	aiming    bool
}

// newVirtual makes a virtual container in c, of no rows yet.
func newVirtual[T any, K comparable](c *Context, keyOf func(T) K, style style.Attr) (*virtual[T, K], Element) {
	el := c.add(kindBox).baseStyle(style)
	e := c.e
	v := &virtual[T, K]{
		e: e, c: c, id: el.id, owner: reactive.CurrentOwner(), keyOf: keyOf,
		rows: map[K]*vrow[T, K]{}, byNode: map[nodeID]*vrow[T, K]{}, want: -1, overscan: virtualOverscan, role: RoleListItem,
	}
	v.hs.def = float64(lineHeight(e) + 8)
	e.n(el.id).flags |= flagVirtual
	x := e.x(el.id)
	x.scrollOf().virt = v
	x.scrollOf().onScroll = v.scroll
	e.n(el.id).grp |= groupManaged
	disposeAll := func() {
		for _, r := range v.rows {
			r.owner.Dispose()
		}
	}
	reactive.OnCleanup(disposeAll)
	x.moreOf().gone = disposeAll
	return v, el
}

// rowPosition returns the 1-based position and set size of row node id for
// assistive technology without requiring an accessExt per row.
func (v *virtual[T, K]) rowPosition(id nodeID) (pos, size int) {
	if v.role == 0 {
		return 0, 0
	}
	if r := v.byNode[id]; r != nil && v.rows[r.key] == r {
		return r.i + 1, v.n
	}
	return 0, 0
}

// rowKey returns the key of mounted row node id on demand for inspector,
// automation and duplicate-key checks without boxing keys into engine.keys
// during scrolling.
func (v *virtual[T, K]) rowKey(id nodeID) any {
	if r := v.byNode[id]; r != nil && v.rows[r.key] == r {
		return r.key
	}
	return nil
}

func (v *virtual[T, K]) takesRowPointer(id nodeID) bool {
	if v.rowPtr == nil || v.takesRowPtr != nil && !v.takesRowPtr() {
		return false
	}
	return v.isRow(id)
}

func (v *virtual[T, K]) rowPointer(id nodeID, ev PointerEvent) {
	if v.rowPtr == nil {
		return
	}
	if r := v.byNode[id]; r != nil && v.rows[r.key] == r {
		v.rowPtr(r, ev)
	}
}

// activeNode returns the node of the row the keys move from, if made.
func (v *virtual[T, K]) activeNode() nodeID {
	if v.cursor == nil {
		return 0
	}
	i, ok := v.cursor()
	if !ok || i >= v.n {
		return 0
	}
	if r := v.rows[v.keyOf(v.at(i))]; r != nil && r.pass == v.pass {
		return r.node
	}
	return 0
}

// choosesRows reports whether focusing a row chooses it (focusRow).
func (v *virtual[T, K]) choosesRows() bool { return v.choose != nil }

// focusRow chooses the row of node id, as assistive technology focusing
// it does.
func (v *virtual[T, K]) focusRow(id nodeID) bool {
	if v.choose == nil {
		return false
	}
	for _, r := range v.rows {
		if r.node == id && r.pass == v.pass {
			return v.choose(r.i)
		}
	}
	return false
}

// setItems shows n rows, whose items at gives.
func (v *virtual[T, K]) setItems(n int) {
	v.count(n)
	v.e.mark(v.id, dirtyWindow|dirtyPaint|dirtyAccess)
}

// count makes it n rows, to be placed as they are next.
func (v *virtual[T, K]) count(n int) {
	v.n = n
	v.gen++
	v.stale = true
}

// total returns the height of the content.
func (v *virtual[T, K]) total() float64 {
	if v.n == 0 {
		return 0
	}
	if v.fixed > 0 {
		return float64(v.n)*float64(v.fixed+v.gap) - float64(v.gap)
	}
	v.hs.n = v.n
	return v.hs.top(v.n, float64(v.gap)) - float64(v.gap)
}

// top returns where row i starts in the content.
func (v *virtual[T, K]) top(i int) float64 {
	if v.fixed > 0 {
		return float64(i) * float64(v.fixed+v.gap)
	}
	return v.hs.top(i, float64(v.gap))
}

// height returns the height of row i, known or estimated.
func (v *virtual[T, K]) height(i int) float64 {
	if v.fixed > 0 {
		return float64(v.fixed)
	}
	return v.hs.height(i)
}

// rowAt returns the row at y in the content.
func (v *virtual[T, K]) rowAt(y float64) int {
	if v.n == 0 {
		return 0
	}
	if v.fixed > 0 {
		return max(0, min(int(y/float64(v.fixed+v.gap)), v.n-1))
	}
	return max(0, min(v.hs.rowAt(y, float64(v.gap)), v.n-1))
}

func (v *virtual[T, K]) contentSize() (float32, float32) {
	return 0, float32(v.total())
}

func (v *virtual[T, K]) bar() (float64, float64, float64) {
	return v.top(v.anchor) + v.off, v.total(), float64(v.h)
}

// pixelOffset returns where the view is in the content for lining its rows
// up with the device pixels: bar's offset without what it estimates of
// rows not measured, which changes as any row does, and would have rows
// that stay where they are take their pixels anew.
func (v *virtual[T, K]) pixelOffset() float64 {
	if v.fixed > 0 {
		return v.top(v.anchor) + v.off
	}
	return v.hs.topWith(v.anchor, float64(v.gap), 0) + v.off
}

// pinnedAt returns the header stuck at the top of the view and how far
// from the top of the view it sits (0 while pinned, negative while the
// next header pushes it up), or (0, 0) for none.
func (v *virtual[T, K]) pinnedAt() (nodeID, float32) {
	if v.stuck == nil || v.stuckY > 0 {
		return 0, 0
	}
	return v.stuck.node, v.stuckY
}

// moveTo puts the top of the view at y in the content.
func (v *virtual[T, K]) moveTo(y float64) {
	y = max(y, 0)
	v.anchor = v.rowAt(y)
	v.off = max(y-v.top(v.anchor), 0)
	v.keyed = false
}

// jumpTo puts the top of the view at y in the content, as the heights
// known put it, for a ScrollTo of the app at once: 0 shows the first
// row at the top, and y at the end or past it the last row at the
// bottom, as End does.
func (v *virtual[T, K]) jumpTo(y float64) {
	if v.n == 0 {
		return
	}
	if v.stale {
		v.sync()
	}
	// A want re-aimed past its first layout and the wheel's travel left
	// give way, as they do to show.
	v.takeOver()
	if off, _, _ := v.bar(); y == off && v.off >= 0 {
		return
	}
	if y > 0 && y >= v.total()-float64(v.h)-0.5 {
		v.want, v.wantAlign, v.wantPart = v.n-1, style.End, false
	} else {
		v.moveTo(y)
	}
	v.userMoved = true
	v.e.mark(v.id, dirtyWindow|dirtyPaint|dirtyAccess)
}

// rowPlace returns the row at the top of the view and how far into it
// the view starts, which a ScrollState keeps.
func (v *virtual[T, K]) rowPlace() (int, float64) { return v.anchor, v.off }

// setRowPlace shows row i at the top of the view, off DIPs into it.
func (v *virtual[T, K]) setRowPlace(i int, off float64) {
	v.anchor, v.off, v.keyed = max(i, 0), max(off, 0), false
	v.upLeft = 0
	v.dropRetained()
	v.e.stopWheel(v.id) // the app takes over from the wheel
	v.e.mark(v.id, dirtyWindow|dirtyPaint|dirtyAccess)
}

// scrollBy moves the view by dy, as far as the content goes as known.
func (v *virtual[T, K]) scrollBy(dy float64) bool {
	if dy > 0 && v.following && v.lagFrom > 0 {
		// Toward the end of a glide to it: as far nearer, following on.
		if lag := v.lag(v.e.now) - dy; lag > 0.5 {
			v.lagFrom, v.glideAt = lag, v.e.now
		} else {
			v.lagFrom = 0
		}
		v.frameAt = time.Time{}
		v.e.flashBars(v.id)
		v.e.mark(v.id, dirtyWindow|dirtyPaint|dirtyAccess)
		return true
	}
	v.off -= v.upLeft
	v.upLeft = 0
	if v.land == nil {
		v.dropRetained()
	}
	if v.n == 0 || dy == 0 || dy < 0 && v.anchor == 0 && v.off <= 0 || dy > 0 && v.atEnd {
		return false
	}
	if v.stale {
		// The items changed since the rows were placed, as older messages
		// load in the frame the wheel scrolls: the anchor finds its item
		// first, and the wheel moves from there.
		v.sync()
	}
	gap := float64(v.gap)
	if dy > float64(v.h)*4 || -dy > float64(v.h)*4 {
		// Far: from the offsets known and estimated. To the end as
		// estimated or past it, as End does, the last row shows at the
		// bottom, measured as the rows are placed.
		if to := v.top(v.anchor) + v.off + dy; dy > 0 && to >= v.total()-float64(v.h)-0.5 {
			v.want, v.wantAlign, v.wantPart, v.wantFrames = v.n-1, style.End, false, 0
		} else {
			v.moveTo(to)
		}
	} else {
		// Near: row by row from the anchor, so that rows measured since
		// they were estimated do not move the view.
		v.off += dy
		for v.anchor < v.n-1 && v.off >= v.height(v.anchor)+gap {
			v.off -= v.height(v.anchor) + gap
			v.anchor++
		}
		if v.anchor == 0 {
			v.off = max(v.off, 0)
		}
		// Up past the anchor, v.off is left below 0: the rows placed
		// next measure the rows above as they come to them, which may be
		// far from their estimate.
		v.keyed = false
	}
	v.userMoved = true
	v.e.flashBars(v.id)
	v.e.mark(v.id, dirtyWindow|dirtyPaint|dirtyAccess)
	return true
}

// scroll is the container's wheel: it scrolls, and reports whether it
// could, so that what is around it scrolls at its ends.
func (v *virtual[T, K]) scroll(dx, dy float32) bool {
	// The wheel, a finger or the keys take over from a ScrollTo on its
	// way, which scrolls it in frames through scrollFor, and from the
	// notches of a wheel on their way (wheelBy).
	v.e.stopScroll(v.id)
	v.e.stopWheel(v.id)
	v.dropRetained()
	if v.side != nil {
		if v.e.mods&Shift != 0 && dx == 0 {
			// Shift turns the wheel sideways.
			dx, dy = dy, 0
		}
		if dx != 0 && v.side.scrollBy(v, dx) {
			v.noteUser()
			return true
		}
	}
	if v.scrollBy(float64(dy)) {
		v.noteUser()
		return true
	}
	return false
}

// notch returns how far a notch of the wheel of dx, dy scrolls the rows,
// as scroll would take it: sideways where they can go, else down, and
// 0, 0 where they cannot move, so that what is around them scrolls.
func (v *virtual[T, K]) notch(dx, dy float32) (float32, float32) {
	if v.side != nil {
		if v.e.mods&Shift != 0 && dx == 0 {
			// Shift turns the wheel sideways.
			dx, dy = dy, 0
		}
		if dx != 0 {
			w, rtl := v.sideView()
			sx := dx
			if rtl {
				sx = -sx
			}
			if to := max(min(v.side.sx+sx, v.side.room(w)), 0); to != v.side.sx {
				return dx, 0
			}
		}
	}
	switch {
	case dy == 0, v.n == 0:
		return 0, 0
	case dy > 0 && (!v.atEnd || v.following && v.lagFrom > 0), dy < 0 && (v.anchor > 0 || v.off > 0):
		return 0, dy
	}
	return 0, 0
}

// wheelAt returns where the rows are scrolled, sideways as the wheel
// turns (wheelBy) and down, for the notches of a wheel on their way.
func (v *virtual[T, K]) wheelAt() (float32, float32) {
	var x float32
	if v.side != nil {
		x = v.side.sx
		if _, rtl := v.sideView(); rtl {
			x = -x
		}
	}
	off, _, _ := v.bar()
	return x, float32(off)
}

// wheelEnd returns how far down the rows scroll, as far as the content
// is known, and half a DIP more, so that a glide there lands on the end
// as the rows are placed.
func (v *virtual[T, K]) wheelEnd() float32 {
	_, total, view := v.bar()
	return float32(total-view) + 0.5
}

// wheelBy scrolls the rows by dx, dy of the notches of a wheel on their
// way, as scroll does, and reports whether they moved.
func (v *virtual[T, K]) wheelBy(dx, dy float32) bool {
	v.dropRetained()
	moved := false
	if dx != 0 && v.side != nil {
		moved = v.side.scrollBy(v, dx)
	}
	if dy != 0 && v.scrollBy(float64(dy)) {
		moved = true
	}
	if moved {
		v.noteUser()
	}
	return moved
}

// scrollFor scrolls the rows dy down for a ScrollTo on its way, which is not
// the user's scrolling.
func (v *virtual[T, K]) scrollFor(dy float32) {
	v.scrollBy(float64(dy))
}

func (v *virtual[T, K]) reveal(y, h float32) {
	switch {
	case y < 0:
		v.scrollBy(float64(y))
	case y+h > v.h:
		v.scrollBy(float64(min(y+h-v.h, y)))
	}
}

// glideTop returns where row i starts in the content for a smooth ScrollTo:
// rows measured keep their height and the others take the typical height
// when EstimatedRowHeight set one, rather than the average of measured rows
// that a tall row such as a header skews.
func (v *virtual[T, K]) glideTop(i int) float64 {
	if v.fixed > 0 {
		return v.top(i)
	}
	v.hs.n = v.n
	return v.hs.topWith(i, float64(v.gap), v.hs.glideEstimate())
}

// glideHeight returns row i's height for a smooth ScrollTo, measured or
// typical as glideTop takes it.
func (v *virtual[T, K]) glideHeight(i int) float64 {
	if v.fixed > 0 {
		return v.height(i)
	}
	return v.hs.heightWith(i, v.hs.glideEstimate())
}

// glideTotal returns the total content height in glideTop's coordinates.
func (v *virtual[T, K]) glideTotal() float64 {
	if v.n == 0 {
		return 0
	}
	if v.fixed > 0 {
		return v.total()
	}
	return v.glideTop(v.n) - float64(v.gap)
}

// glideActive reports whether a smooth row ScrollTo owns the active scroll
// track, so its coordinates are glideTop's rather than bar's.
func (v *virtual[T, K]) glideActive() bool {
	if v.aiming {
		return true
	}
	if v.land == nil {
		return false
	}
	m := v.e.ext[v.id].more.motion
	return m != nil && m.tracks[propScroll] == v.land
}

// glideOffset is where the view is in the content, in glideTop's
// coordinates, while a smooth row ScrollTo is aiming or gliding in them.
func (v *virtual[T, K]) glideOffset() (float64, bool) {
	if !v.glideActive() {
		return 0, false
	}
	return v.glideTop(v.anchor) + v.off, true
}

// glideTo scrolls to row i at align, as show does, gliding there as a
// says: to where the heights known put it, the row landing where its own
// put it as the glide ends.
func (v *virtual[T, K]) glideTo(i int, align style.Alignment, a []Animation) {
	e := v.e
	if len(a) == 0 || e.reduceMotion || e.instant || !v.laid || i < 0 || i >= v.n {
		v.show(i, align)
		return
	}
	// Aim from the view's place in glideTop's coordinates, so aiming,
	// clamping, and each animated step share the same estimate of the rows
	// not measured.
	total, view := v.glideTotal(), float64(v.h)
	off := v.glideTop(v.anchor) + v.off
	h := v.glideHeight(i)
	top := v.glideTop(i) - off
	var delta float64
	switch align {
	case style.Start:
		delta = top
	case style.End:
		delta = top + h - view
	case style.Center:
		delta = top + h/2 - view/2
	default:
		switch {
		case top < 0:
			delta = top
		case top+h > view:
			delta = min(top+h-view, top)
		default:
			return
		}
	}
	if !v.glideActive() {
		// Do not reuse a scroll track that is in bar()'s coordinates.
		e.stopScroll(v.id)
	}
	y := max(0, min(off+delta, total-view))
	v.aiming = true
	e.scrollTo(v.id, 0, float32(y), a)
	v.aiming = false
	if m := e.ext[v.id].more.motion; m != nil && m.tracks[propScroll] != nil {
		v.land, v.landRow, v.landKey, v.landAlign = m.tracks[propScroll], i, v.keyOf(v.at(i)), align
	}
}

// landed shows the row a glide went to once it ends there, not when
// the wheel or another scroll stopped it on its way.
func (v *virtual[T, K]) landed() {
	if m := v.e.ext[v.id].more.motion; m != nil && m.tracks[propScroll] == v.land {
		return
	}
	if !v.land.moving && !v.land.pending && v.landRow < v.n {
		v.want, v.wantAlign, v.wantPart, v.wantFrames = v.landRow, v.landAlign, false, 0
	}
	v.land = nil
}

// show scrolls to row i at align when the rows are next placed: Start
// shows it at the top, End at the bottom, Center in the middle, and 0 as
// little scrolling as shows it.
func (v *virtual[T, K]) show(i int, align style.Alignment) {
	v.takeOver()
	v.want, v.wantAlign, v.wantPart, v.wantFrames, v.wantEnd = i, align, false, 0, false
	v.e.mark(v.id, dirtyWindow|dirtyPaint|dirtyAccess)
}

// takeOver stops the notches of a wheel and a ScrollTo on their way, as
// the app or the keys scroll at once, as setting scrollTop stops a smooth
// scroll.
func (v *virtual[T, K]) takeOver() {
	v.e.stopWheel(v.id)
	v.e.stopScroll(v.id)
	v.land = nil
	v.dropRetained()
	v.off -= v.upLeft
	v.upLeft = 0
}

// dropRetained drops a want kept past its first layout, as a capped walk
// up re-aims it (wantFrames): the user's or the app's scrolling takes
// over from the re-aims. A want not yet placed is the app's, which the
// next layout places as before.
func (v *virtual[T, K]) dropRetained() {
	if v.wantFrames > 0 {
		v.want, v.wantPart, v.wantFrames = -1, false, 0
	}
}

// row returns the row of index i, made if it is not, and kept in this
// layout; nil for a second row of a key, which shows nothing.
func (v *virtual[T, K]) row(i int) *vrow[T, K] {
	it := v.at(i)
	k := v.keyOf(it)
	r := v.rows[k]
	if r != nil && r.pass == v.pass && r.i != i {
		return nil // keys must be unique: the first wins
	}
	if r != nil && r.made != v.gen && (v.same == nil || !v.same(r.item, it)) {
		// Its item changed under its key: the row is made anew.
		v.drop(r)
		r = nil
	}
	// kept from items before: what placed tells may have changed with
	// them, as where a tree's item is among its siblings.
	kept := false
	if r == nil {
		r = v.make(i, k, it)
	} else {
		kept = r.made != v.gen
	}
	r.item, r.made = it, v.gen
	if r.i != i || r.of != v.n || kept && v.placed != nil {
		if r.i != i && r.idx != nil {
			r.idx.Set(i)
		}
		r.i, r.of = i, v.n
		if v.placed != nil {
			v.placed(r)
		}
	}
	r.pass = v.pass
	return r
}

// rowsEnter reports whether the rows made now come in with their Enter:
// rows of items that came, not rows scrolled into view.
func (v *virtual[T, K]) rowsEnter() bool { return v.entering }

// make makes the row of item it, index i.
func (v *virtual[T, K]) make(i int, k K, it T) *vrow[T, K] {
	e := v.e
	id := e.alloc(kindBox)
	e.n(id).grp |= groupBoundary
	// In the list before its style, which tells by its parent whether
	// it comes in (s.Enter).
	e.link(v.id, id, 0)
	e.setBase(id, v.rowStyle)
	r := &vrow[T, K]{v: v, key: k, item: it, i: i, of: v.n, node: id, made: v.gen}
	// Under the component's owner, for the depth that orders effects.
	reactive.InitRootUnder(&r.owner, v.owner)
	x := e.x(id)
	x.role = v.role
	v.byNode[id] = r
	v.mountIn(r, id)
	if v.placed != nil {
		v.placed(r)
	}
	e.mark(id, e.n(id).dirty)
	v.rows[k] = r
	return r
}

func (v *virtual[T, K]) mountIn(r *vrow[T, K], id nodeID) {
	ok := false
	rs := r.owner.EnterRun()
	is := v.c.enterIn(id, 0)
	defer func() {
		v.c.exitIn(is)
		r.owner.ExitRun(&rs, ok)
	}()
	v.mount(r)
	ok = true
}

// isRow reports whether c is one of the rows the list made, rather than
// a child given it besides.
func (v *virtual[T, K]) isRow(c nodeID) bool {
	r := v.byNode[c]
	return r != nil && v.rows[r.key] == r
}

// empty reports whether the list has no rows to show.
func (v *virtual[T, K]) empty() bool { return v.n == 0 && len(v.rows) == 0 }

func (v *virtual[T, K]) laidEmpty() bool       { return v.wasEmpty }
func (v *virtual[T, K]) setLaidEmpty(was bool) { v.wasEmpty = was }

// drop takes a row away, and disposes what it made.
func (v *virtual[T, K]) drop(r *vrow[T, K]) {
	e := v.e
	if v.rows[r.key] == r {
		delete(v.rows, r.key)
	}
	if v.byNode[r.node] == r {
		delete(v.byNode, r.node)
	}
	if e.n(r.node).gen == 0 || e.n(r.node).flags&flagRemoved != 0 {
		r.owner.Dispose()
		return
	}
	if v.dropped != nil {
		v.dropped(r)
	}
	e.detach(r.node)
	e.retire(r.node)
	r.owner.Dispose()
	e.mark(v.id, dirtyPaint|dirtyAccess)
}

// size returns the height row r takes at the view's width: part of it
// as the row collapses (s.Collapse).
func (v *virtual[T, K]) size(r *vrow[T, K]) float32 {
	h := v.full(r)
	if f := v.e.collapsed(r.node); f < 1 {
		h *= f
	}
	if v.fixed == 0 {
		v.hs.setE(r.i, h, v.gen, v.rowWidth())
	}
	if v.whileShown != nil && v.whileShown(r.i) {
		old, ok := v.shownH[r.key]
		if ok {
			v.shownSum -= float64(old)
		} else {
			v.shownCount++
		}
		v.shownH[r.key] = h
		v.shownSum += float64(h)
	}
	return h
}

// outOfCover reports whether row i, at y in the view (its top, or its
// bottom going up, dir -1), is one made only while it shows and is out of
// the part of the view whose such rows are made (cover), and the height
// it takes: as high as it was last made, or as the rows not measured.
func (v *virtual[T, K]) outOfCover(i int, y float64, dir int) (float64, bool) {
	if v.whileShown == nil || !v.whileShown(i) {
		return 0, false
	}
	k := v.keyOf(v.at(i))
	if r := v.rows[k]; r != nil && r.i == i && (r.pass == v.pass || v.holdsFocus(r)) {
		// Made in this layout, to be measured, it is placed; holding the
		// focus, it is kept.
		return 0, false
	}
	// Its height as last made, or as the rows like it made were, which
	// the heights the list forgets as the items change keep.
	h, set := v.height(i), true
	if known, ok := v.shownH[k]; ok {
		h = float64(known)
	} else if v.shownCount > 0 {
		h = v.shownSum / float64(v.shownCount)
	} else {
		set = false
	}
	if set && v.fixed == 0 {
		v.hs.set(i, float32(h))
	}
	top := y
	if dir < 0 {
		top = y - h
	}
	if top+h >= v.cover[0] && top <= v.cover[1] {
		return 0, false
	}
	return h, true
}

// full returns the height row r is laid out at: its height at the width
// put lays it out at, whatever its content's widths, which are not
// measured, as a row's text growing would lay it out at its widest and
// narrowest too.
func (v *virtual[T, K]) full(r *vrow[T, K]) float32 {
	if v.fixed > 0 {
		return v.fixed
	}
	return v.e.heightAt(r.node, v.rowWidth(), inf)
}

// put places row r at y in the view, h high.
func (v *virtual[T, K]) put(r *vrow[T, K], x0, y0 float32, y float64, h float32) {
	at := y0 + float32(y)
	if v.move != nil && v.e.motion != nil {
		switch {
		case r.seen == 0:
			// Made now: it may come in with the rows beside it (glideIn).
			r.moved, r.slid, r.fresh = 0, 0, v.pass
		case r.seen != v.gen:
			// The items changed: it glides from where it showed, through
			// the places this layout puts it at.
			r.moved, r.slid = v.pass, 0
		}
		if r.moved == v.pass && r.seen != 0 && r.at != at {
			d := r.at - at
			v.e.motion.slide(v.e, r.node, 0, d, *v.move)
			r.slid += d
		}
	}
	r.at, r.seen = at, v.gen
	v.e.place(r.node, x0, at)
	if f := v.e.collapsed(r.node); f < 1 {
		// Collapsing: laid out at its height, taking h of it.
		v.e.arrange(r.node, v.rowWidth(), v.full(r))
		v.e.collapseBox(r.node, false, h)
	} else {
		v.e.arrange(r.node, v.rowWidth(), h)
	}
	if v.laidRow != nil {
		v.laidRow(r)
	}
}

// glideIn gives the rows made as the items changed, beyond those that
// glide, the glide of the nearest of them: rows coming in above the view
// come down with the rows it showed, rather than show over them. Rows
// made between them show at their places, as the rows around open their
// gap. v.order holds the rows placed, in order.
func (v *virtual[T, K]) glideIn() {
	lo, hi := -1, -1
	for k, r := range v.order {
		if r.moved == v.pass {
			if lo < 0 {
				lo = k
			}
			hi = k
		}
	}
	if lo < 0 {
		return
	}
	for k, r := range v.order {
		var d float32
		switch {
		case r.fresh != v.pass:
			continue
		case k < lo:
			d = v.order[lo].slid
		case k > hi:
			d = v.order[hi].slid
		}
		if d != 0 {
			v.e.motion.slide(v.e, r.node, 0, d, *v.move)
			r.slid = d
		}
	}
}

// rowWidth returns how wide the rows are: the view's, or wider (RowWidth).
func (v *virtual[T, K]) rowWidth() float32 {
	if v.side != nil {
		return max(v.w, v.side.rowW)
	}
	return v.w
}

// holdsFocus reports whether the focus is in row r, or the pointer
// presses it (as a drag choosing rows does), which is then kept while it
// scrolls away.
func (v *virtual[T, K]) holdsFocus(r *vrow[T, K]) bool {
	e := v.e
	for _, at := range [2]nodeID{e.focused, e.pressed} {
		for id := at; id != 0; id = e.n(id).parent {
			if id == r.node {
				return true
			}
			if id == v.id {
				break
			}
		}
	}
	return false
}

// selectedRows returns the first and last rows of the selection of the
// texts around the container (Selectable) in its rows, which are kept
// while they scroll away: the selection holds only while all its texts
// are made (selScope.check). An end outside the rows takes in the rows
// made toward it, which it selects.
func (v *virtual[T, K]) selectedRows() (int, int, bool) {
	e := v.e
	for id := v.id; id != 0; id = e.n(id).parent {
		sc := e.ext[id].scoped()
		if sc == nil {
			continue
		}
		if sc.off || sc.anchor.id == 0 || v.n == 0 {
			break
		}
		a, b := v.rowOf(sc.anchor.id), v.rowOf(sc.caret.id)
		switch {
		case a < 0 && b < 0:
			return 0, 0, false
		case a < 0:
			a = v.toward(sc, sc.anchor.id, sc.caret.id)
		case b < 0:
			b = v.toward(sc, sc.caret.id, sc.anchor.id)
		}
		return min(a, b), max(a, b), true
	}
	return 0, 0, false
}

// toward returns the first row made, or the last, as the text out,
// outside the rows, comes before the text in, in one, in the selection
// sc, or after.
func (v *virtual[T, K]) toward(sc *selScope, out, in nodeID) int {
	before := sc.index(out) < sc.index(in)
	end := -1
	for _, r := range v.rows {
		if r.i < 0 || r.i >= v.n {
			continue
		}
		if end < 0 || before && r.i < end || !before && r.i > end {
			end = r.i
		}
	}
	return end
}

// rowOf returns the index of the row node id is in, -1 for none.
func (v *virtual[T, K]) rowOf(id nodeID) int {
	e := v.e
	if e.n(id).flags&flagRemoved != 0 {
		return -1
	}
	for ; id != 0 && e.n(id).parent != v.id; id = e.n(id).parent {
	}
	if id == 0 {
		return -1
	}
	for _, r := range v.rows {
		if r.node == id && r.i >= 0 && r.i < v.n {
			return r.i
		}
	}
	return -1
}

// sync follows a change of the items: the anchor stays on its item.
func (v *virtual[T, K]) sync() {
	v.stale = false
	// Where the view was, in the active scroll track's coordinates, for a
	// scroll on its way to go on from where the anchor goes.
	scrollAt := func() float64 {
		if off, ok := v.glideOffset(); ok {
			return off
		}
		return v.top(v.anchor) + v.off
	}
	was := scrollAt()
	moved := 0
	if v.keyed && !v.keepOffset && v.n > 0 {
		// Near where it was: rows came or went above, as older messages
		// load. Sorted far away, the view stays where it was.
		if i, ok := v.find(v.anchorKey, v.anchor, false); ok {
			moved = i - v.anchor
			v.anchor = i
		}
	}
	if v.fixed == 0 {
		// The heights known stay with the rows around the anchor, as
		// before 1.0: items that run again unchanged keep the offset
		// where it was. The rows placed are measured again.
		if moved != 0 {
			v.hs.resize(max(v.n, v.hs.n))
			v.hs.shift(moved)
		}
	}
	v.hs.resize(v.n)
	if len(v.shownH) > 2*v.n+64 {
		// The heights of rows whose items went.
		live := make(map[K]float32, v.n)
		v.shownSum, v.shownCount = 0, 0
		for i := range v.n {
			k := v.keyOf(v.at(i))
			if h, ok := v.shownH[k]; ok {
				live[k] = h
				v.shownSum += float64(h)
				v.shownCount++
			}
		}
		v.shownH = live
	}
	if v.land != nil {
		// A ScrollTo on its way lands on its item, wherever it went.
		if i, ok := v.find(v.landKey, v.landRow, true); ok {
			v.landRow = i
		}
	}
	if m := v.e.ext[v.id].more.motion; m != nil && m.tracks[propScroll] != nil {
		// A ScrollTo on its way goes on from where the anchor went with
		// its item, by as far as the rows that came or went above it, not
		// back to the offset it had.
		m.tracks[propScroll].shift(1, scrollAt()-was)
	}
	// A row holding the focus finds its item again, wherever it went; the
	// others are found by their keys as the rows in view are placed.
	for _, r := range v.rows {
		if r.i >= 0 && r.i < v.n && v.keyOf(v.at(r.i)) == r.key || !v.holdsFocus(r) {
			continue
		}
		if i, ok := v.find(r.key, r.i, true); ok {
			r.i = i
		} else {
			r.i = -1
		}
	}
}

// current returns the index of row r's item among the items as they are
// now, which may have changed since the rows were placed, as a click comes
// between the app's change and the next frame; false if it went.
func (v *virtual[T, K]) current(r *vrow[T, K]) (int, bool) {
	if r.i >= 0 && r.i < v.n && v.keyOf(v.at(r.i)) == r.key {
		return r.i, true
	}
	return v.find(r.key, r.i, true)
}

// find returns the index of the item of key k, looking near i first, and
// then among all with all.
func (v *virtual[T, K]) find(k K, i int, all bool) (int, bool) {
	return findKey(v.n, func(j int) K { return v.keyOf(v.at(j)) }, k, i, all)
}

// findKey returns the index among n of the item of key k, by keyAt,
// looking near i first, and then among all with all.
func findKey[K comparable](n int, keyAt func(int) K, k K, i int, all bool) (int, bool) {
	const near = 1000
	for d := 0; d <= near; d++ {
		if j := i + d; j >= 0 && j < n && keyAt(j) == k {
			return j, true
		}
		if j := i - d; d > 0 && j >= 0 && j < n && keyAt(j) == k {
			return j, true
		}
	}
	if all {
		for j := range n {
			if keyAt(j) == k {
				return j, true
			}
		}
	}
	return 0, false
}

// layout places the rows in view.
func (v *virtual[T, K]) layout(full bool) {
	e := v.e
	n := e.n(v.id)
	st := e.style(v.id)
	l, t, r, b := st.edges()
	// What goes on under the window's inset at the bottom is no part of the
	// view, whose end shows above it: rows fill it below the view's.
	w, h := max(n.w-l-r, 0), max(n.h-e.ext[v.id].scroll.under-t-b, 0)
	if w != v.w && v.sized != nil {
		v.sized(w)
	}
	gapX, gapY := st.gaps()
	if v.columns != nil {
		v.columns(w, gapX)
	}
	before := v.content
	v.w, v.h, v.gap = w, h, gapY
	if v.spaced > 0 {
		v.fixed = v.spaced * e.spacingOf(v.id)
	}
	saved := e.windowing
	e.windowing = v.id
	defer func() { e.windowing = saved }()
	// Cleared first: a nested virtual container whose measured height changes
	// during this layout marks v.id dirtyWindow for another round of the
	// frame's layout.
	e.n(v.id).dirty &^= dirtyWindow
	x0 := l
	if v.side != nil {
		x0 -= v.side.left(v.w, e.rtlAt(v.id))
	}
	v.pass++
	v.rewalk, v.walkCapped = v.walkCapped, false
	if v.stale {
		// Rows placed before: the rows made now are of items that came.
		v.entering = v.laid
		defer func() { v.entering = false }()
		v.sync()
	}
	if v.n == 0 {
		v.anchor, v.off = 0, 0
	} else {
		v.anchor = max(0, min(v.anchor, v.n-1))
	}
	if v.wantEnd {
		// The end as the items are now, which may have grown since.
		v.wantEnd = false
		if v.want >= 0 && !v.wantPart {
			v.want = v.n - 1
		}
	}
	// Scrolled up past the anchor: the rows above, measured as they come,
	// so that the rows in view move by as much as the wheel did.
	v.off -= v.upLeft
	v.upLeft = 0
	mounts := 0
	capped := false
	for v.off < 0 && v.anchor > 0 {
		if mounts >= virtualMaxRows {
			// Past the cap the walk stops and re-aims next layout:
			// estimates would misland the wheel travel.
			capped = true
			break
		}
		v.anchor--
		mounts++
		if row := v.row(v.anchor); row != nil {
			v.off += float64(v.size(row) + v.gap)
		} else {
			v.off += v.height(v.anchor) + float64(v.gap)
		}
	}
	if capped && v.off < 0 {
		v.upLeft = -v.off // re-aim next layout instead of discarding it
		v.e.schedule(0, func() { v.e.mark(v.id, dirtyWindow) })
	}
	v.off = max(v.off, 0)
	if v.held != nil {
		v.keepHeld()
	}
	// pinned says the view glides to its end, the bottom of the last row
	// showing at bottomAt.
	pinned, bottomAt := false, 0.0
	if v.follow {
		if lag := v.followEnd(st.Justify); lag != 0 {
			pinned = true
			C := v.total()
			bottomAt = followPlace(st.Justify, C, float64(h)) + lag + C
		}
	}
	if v.land != nil {
		v.landed()
	}
	if v.want >= 0 && v.want < v.n {
		if v.wantPart {
			capped = v.showPart(v.want, v.wantY, v.wantH, t)
		} else {
			capped = v.scrollTo(v.want, v.wantAlign, l, t)
		}
		if capped && v.wantFrames < v.n/virtualMaxRows+16 {
			// Estimates stood in for measured rows: re-aim next
			// layout while the frontier of measured rows grows
			// toward the target. The timer marks the list dirty at
			// the next frame, so the re-aim does not spend this
			// frame's mount budget again.
			v.wantFrames++
			v.e.schedule(0, func() { v.e.mark(v.id, dirtyWindow) })
		} else {
			v.want, v.wantPart, v.wantFrames = -1, false, 0
		}
	} else {
		v.want, v.wantPart, v.wantFrames = -1, false, 0
	}
	v.pass++
	if v.coverFor != nil {
		v.coverFor(t)
	}
	gap := float64(v.gap)
	H := float64(h)
	fill := H + float64(e.insets.Bottom)
	// Down from the anchor, to fill the view and the rows beyond it.
	var end int
	// lead is where Justify puts rows that do not fill the view.
	lead := 0.0
	for range 4 {
		if pinned {
			lead = v.placeFromEnd(x0, t, bottomAt)
			break
		}
		y := lead - v.off
		i := v.anchor
		below := 0
		// tail is how far above its place the last row gliding shows
		// (MoveAnimation): the rows below it, which come up with it,
		// are made to cover the view.
		tail := 0.0
		v.last = v.anchor
		for ; i < v.n && i-v.anchor < virtualMaxRows; i++ {
			if y >= H {
				if below >= v.overscan && y+tail >= fill {
					break
				}
				below++
			} else {
				v.last = i + 1
			}
			if h, out := v.outOfCover(i, y, 1); out {
				y += h + gap
				continue
			}
			row := v.row(i)
			if row == nil {
				continue
			}
			rh := v.size(row)
			v.put(row, x0, t, y, rh)
			if row.moved == v.pass {
				tail = min(float64(row.slid), 0)
			}
			y += float64(rh) + gap
		}
		end = i
		bottom := y - gap
		if end == v.n && below == 0 && bottom < H-0.01 && (v.anchor > 0 || v.off > 0) {
			// The end is above the bottom of the view: back to show it at
			// the bottom, measuring the rows above as they come.
			v.off -= H - bottom
			mounts := 0
			capped = false
			for v.off < 0 && v.anchor > 0 {
				v.anchor--
				h, est := v.measuredHeight(v.anchor, &mounts)
				capped = capped || est
				v.off += h + gap
			}
			if capped {
				v.e.schedule(0, func() { v.e.mark(v.id, dirtyWindow) })
			}
			v.off = max(v.off, 0)
			continue
		}
		if lead == 0 && end == v.n && below == 0 && v.anchor == 0 && v.off <= 0 && bottom < H-0.01 {
			// The rows fit: Justify puts them at the bottom, as a chat's
			// first messages, or in the middle.
			switch st.Justify {
			case style.End:
				lead = H - bottom
			case style.Center:
				lead = (H - bottom) / 2
			}
			if lead > 0 {
				continue
			}
		}
		v.atEnd = end == v.n && bottom <= H+0.01
		break
	}
	// Above the anchor, beyond the top of the view.
	y := -v.off
	if !pinned {
		v.first = v.anchor
	}
	for i := v.anchor - 1; i >= 0 && v.anchor-i <= v.overscan && !pinned; i-- {
		if h, out := v.outOfCover(i, y, -1); out {
			y -= h + gap
			continue
		}
		row := v.row(i)
		if row == nil {
			continue
		}
		rh := v.size(row)
		y -= float64(rh) + gap
		v.put(row, x0, t, y, rh)
	}
	v.stuck, v.stuckY = nil, 0
	if v.header != nil && v.n > 0 {
		v.stick(x0, t)
	}
	// The rows kept made out of view, where they would be: Keep's, and a
	// selection's.
	keepRow := func(i int) {
		if i < 0 || i >= v.n {
			return
		}
		if r := v.rows[v.keyOf(v.at(i))]; r != nil && r.pass == v.pass {
			return
		}
		if row := v.row(i); row != nil {
			rh := v.size(row)
			v.put(row, x0, t, lead+v.top(i)-v.top(v.anchor)-v.off, rh)
		}
	}
	if v.keep != nil {
		for _, i := range v.keep() {
			keepRow(i)
		}
	}
	if lo, hi, ok := v.selectedRows(); ok {
		for i := lo; i <= hi; i++ {
			keepRow(i)
		}
	}
	// The rows not placed go, but for one holding the focus, kept where it
	// would be.
	v.order = v.order[:0]
	for _, row := range v.rows {
		switch {
		case row.pass == v.pass:
		case row.i >= 0 && row.i < v.n && v.holdsFocus(row):
			row.pass = v.pass
			rh := v.size(row)
			v.put(row, x0, t, lead+v.top(row.i)-v.top(v.anchor)-v.off, rh)
		default:
			v.drop(row)
			continue
		}
		v.order = append(v.order, row)
	}
	if v.swept != nil {
		v.swept()
	}
	// In the order of their items, for Tab and assistive technology.
	slices.SortFunc(v.order, func(a, b *vrow[T, K]) int { return a.i - b.i })
	if v.move != nil && e.motion != nil {
		v.glideIn()
	}
	var next nodeID
	if v.stuck != nil {
		// The header stuck at the top paints over the rows scrolling
		// under it, and takes the pointer there: it goes last.
		if id := v.stuck.node; e.n(v.id).last != id {
			e.detach(id)
			e.relink(v.id, id, 0)
			e.mark(v.id, dirtyPaint|dirtyAccess)
		}
		next = v.stuck.node
	}
	for i := len(v.order) - 1; i >= 0; i-- {
		if v.order[i] == v.stuck {
			continue
		}
		id := v.order[i].node
		if e.n(id).next != next {
			e.detach(id)
			e.relink(v.id, id, next)
			e.mark(v.id, dirtyPaint|dirtyAccess)
		}
		next = id
	}
	if v.n > 0 {
		v.anchorKey, v.keyed = v.keyOf(v.at(v.anchor)), true
	}
	if v.hold != nil {
		v.noteHeld(t)
	}
	v.content = v.total()
	v.laid = true
	if v.follow && (v.userMoved || v.lagFrom == 0) {
		// Scrolled away from the end, it stops following it; back to it,
		// it follows again.
		v.following = v.atEnd
		if v.userMoved {
			v.lagFrom = 0
		}
	}
	v.userMoved = false
	if v.side != nil {
		v.side.follow(e, v.w, e.rtlAt(v.id))
	}
	if v.end != nil {
		v.end.check(e, v.first, v.last-1, v.n)
	}
	if v.atEndSig != nil && !v.atEndDue && v.atEndSig.Peek() != v.atEnd {
		// The view hears of it once the frame laid out, and lays out
		// what it changes in the same frame: not in the middle of laying
		// out, as the elements around stand half placed.
		v.atEndDue = true
		e.beforeLayout = append(e.beforeLayout, func() {
			v.atEndDue = false
			v.atEndSig.Set(v.atEnd)
		})
		e.wake()
	}
	n = e.n(v.id)
	if v.gliding {
		// Gliding to the end: the rows are placed again in the next
		// frame, which repainting the list asks for.
		v.gliding = false
		e.mark(v.id, dirtyWindow)
		e.again = append(e.again, movingRef{v.id, n.gen})
	}
	// A container as high as its rows lays out again when they change
	// height: measured within the room it had, as a flex container
	// measures it before it measures it at the height it gives it.
	if v.content != before && n.hpass != 0 {
		_, t, _, b := st.edges()
		// Only where its box may change: one taller than it was and is
		// both times, shrunk to the room it has, stays as it is. The
		// paddings around it round its height a hair below the one it was
		// measured at, which is not shrunk.
		const hair = 0.01
		want := float32(v.content) + t + b
		if _, fixed := st.Height.Resolve(inf); !fixed && want != n.hh && (want <= n.h+hair || n.hh <= n.h+hair) {
			e.mark(v.id, dirtyLayout)
		}
	}
}

// followEnd shows the end as the rows are placed, while the view
// follows it, and returns how far below their places the rows show,
// gliding there (glide): as much as the content that changed moved the
// rows that stay, they show where they were, and go on to their places.
// What changed is what is below the first of the rows at the end, which
// measures it: rows that came and rows that grew or shrank. Rows above
// it are above the view, and what changes there moves the content and
// that row alike, so it does not glide.
func (v *virtual[T, K]) followEnd(justify style.Alignment) float64 {
	if !v.following || v.userMoved || v.want >= 0 || v.n == 0 {
		v.ends.seen = false
		return 0
	}
	v.want, v.wantAlign, v.wantPart, v.wantFrames = v.n-1, style.End, false, 0
	if v.glide == nil {
		return 0
	}
	e := v.e
	if !e.now.Equal(v.frameAt) {
		v.frameAt, v.endsWas = e.now, v.ends
		v.lagWas, v.glideAtWas, v.glideForWas = v.lagFrom, v.glideAt, v.glideFor
	} else {
		v.lagFrom, v.glideAt, v.glideFor = v.lagWas, v.glideAtWas, v.glideForWas
	}
	if e.reduceMotion {
		v.lagFrom, v.ends.seen = 0, false
		return 0
	}
	// ref is the row to measure from: the first of the rows last at the
	// end, or the last of them where that one went (a log dropping its
	// oldest rows as more come), while the last is still there.
	p := v.endsWas
	ref, below, ok := 0, 0.0, false
	if p.seen {
		if ref, ok = v.find(p.key, p.row, false); ok {
			below = p.lastBelow
			if i, found := v.find(p.from, p.fromRow, false); found && i <= ref {
				ref, below = i, p.below
			}
		}
	}
	// The rows at the end, measured: as high as the view, and down to the
	// row the end was measured from. A pass of their own, so that a row
	// the last layout placed at another index is not taken for a second
	// row of its key. The next layout measures from the first of those as
	// high as the view alone (from), or the rows measured would grow with
	// each row that comes.
	v.pass++
	H, gap := float64(v.h), float64(v.gap)
	acc := 0.0
	v.endsFrom = v.n - 1
	from := v.n - 1
	for i := v.n - 1; i >= 0 && (acc < H || ok && i >= ref) && v.n-i <= virtualMaxRows; i-- {
		if acc < H {
			from = i
		}
		if r := v.row(i); r != nil {
			acc += float64(v.size(r)) + gap
		}
		v.endsFrom = i
	}
	C := v.total()
	hugs := math.Abs(H-C) < 0.5
	if p.seen && p.width == v.w {
		if !ok {
			// The last row went: the rows show at their places.
			v.lagFrom = 0
		} else {
			d := C - v.top(ref) - below
			if math.Abs(d) < 0.5 {
				d = 0
			}
			// A list as high as its content follows it, in this layout or
			// the next: the rows keep their places in it. Another moves
			// its rows itself as its height changes (a window resized, a
			// composer below grew), and the glide only takes what the
			// content moved them in the list as it is.
			dh, dc := H-p.height, C-p.height
			follows := p.hugs && (dh > 0.5 && dh <= dc+0.5 || dh < -0.5 && dh >= dc-0.5)
			was := H
			if follows {
				was = p.height
			}
			if m := followPlace(justify, C-d, was) - followPlace(justify, C, H); math.Abs(m) > 0.5 {
				v.lagFrom = max(min(v.lag(e.now)+m, H), -H)
				v.glideAt, v.glideFor = e.now, v.glide.length()
			}
			hugs = hugs || p.hugs && (d != 0 || follows)
		}
	}
	v.ends = followMark[K]{seen: true, key: v.keyOf(v.at(v.n - 1)), row: v.n - 1, from: v.keyOf(v.at(from)), fromRow: from, below: C - v.top(from), lastBelow: C - v.top(v.n-1), height: H, width: v.w, hugs: hugs}
	lag := v.lag(e.now)
	if math.Abs(lag) <= 0.5 {
		v.lagFrom = 0
		return 0
	}
	v.want, v.wantFrames = -1, 0
	v.gliding = true // the next frame glides on
	return lag
}

// followMark is the end of a list following it, as a layout left it: the
// key of the last row, at index row, the key of the first row at the end,
// at index fromRow, how high the content is from the top of that row
// down and from the last row's, how high the view is, how wide, and
// whether the list is as high as its content.
type followMark[K comparable] struct {
	seen      bool
	key       K
	row       int
	from      K
	fromRow   int
	below     float64
	lastBelow float64
	height    float64
	width     float32
	hugs      bool
}

// followPlace returns where the content of a list following its end
// starts below the top of a view of height H, when the content is C
// high: the end at the bottom of rows that overflow it, and where justify
// puts rows that fit it.
func followPlace(justify style.Alignment, C, H float64) float64 {
	switch {
	case C > H || justify == style.End:
		return H - C
	case justify == style.Center:
		return (H - C) / 2
	}
	return 0
}

// placeFromEnd places the rows up from the last, whose bottom shows at
// bottom in the view, as a list gliding to its end does, measuring them
// as it comes to them; it returns where the first row shows, when it
// starts below the top of the view.
func (v *virtual[T, K]) placeFromEnd(x0, t float32, bottom float64) float64 {
	H, gap := float64(v.h), float64(v.gap)
	y := bottom
	v.first, v.last = v.n-1, v.n
	v.anchor, v.off = v.n-1, 0
	at := 0.0
	above := 0
	for i := v.n - 1; i >= 0 && v.n-i <= virtualMaxRows; i-- {
		if y <= 0 {
			// Above the view: the overscan, and the rows followEnd
			// measured, which would be made again in the next frame.
			if above >= v.overscan && i < v.endsFrom {
				break
			}
			above++
		}
		row := v.row(i)
		if row == nil {
			continue
		}
		rh := float64(v.size(row))
		y -= rh
		v.put(row, x0, t, y, float32(rh))
		if y >= H {
			v.last = i
		}
		if y+rh > 0 || i == v.n-1 {
			v.first, v.anchor, at = i, i, y
		}
		y -= gap
	}
	v.atEnd = true
	v.off = max(-at, 0)
	return max(at, 0)
}

// lag returns how far below their places the rows show at now, gliding
// to them.
func (v *virtual[T, K]) lag(now time.Time) float64 {
	if v.lagFrom == 0 || v.glide == nil {
		return 0
	}
	t := now.Sub(v.glideAt)
	if t >= v.glideFor {
		return 0
	}
	return v.lagFrom * (1 - v.glide.progress(t))
}

// tabPinned returns the pinned header, which paints after the rows
// scrolling under it, and the row after it among the items, which Tab
// reaches after it (focusOrder): none, 0.
func (v *virtual[T, K]) tabPinned() (pinned, next nodeID) {
	if v.stuck == nil {
		return 0, 0
	}
	for _, r := range v.order {
		if r != v.stuck && r.i > v.stuck.i {
			return v.stuck.node, r.node
		}
	}
	return v.stuck.node, 0
}

// stick pins the header of the section at the top of the view there,
// pushed up by the next header as it comes: its row is made if it is not.
func (v *virtual[T, K]) stick(l, t float32) {
	const far = 1000
	h := -1
	for i := v.anchor; i >= 0 && v.anchor-i <= far; i-- {
		if v.header(i) {
			h = i
			break
		}
	}
	if h < 0 {
		return
	}
	r := v.row(h)
	if r == nil {
		return
	}
	rh := v.size(r)
	y := max(float32(v.top(h)-v.top(v.anchor)-v.off), 0)
	// The next header pushes it up as it comes to the top.
	for i := h + 1; i < v.n && i <= v.last+v.overscan; i++ {
		if !v.header(i) {
			continue
		}
		if next := v.rows[v.keyOf(v.at(i))]; next != nil && next.pass == v.pass {
			y = min(y, v.e.n(next.node).y-t-rh)
		}
		break
	}
	v.put(r, l, t, float64(y), rh)
	v.stuck, v.stuckY = r, y
}

// measuredHeight is row j's height for a walk upward: measured from
// its row, made if it is not while the walk has made fewer than
// virtualMaxRows, and estimated past that, from the heights known near
// it. Past the cap, a bulk of zero-height rows would otherwise make O(n)
// rows in one frame to learn heights the estimate already states. The
// bool reports an estimate stood in, which re-aims the walk in the next
// layout (rewalk): there the heights recorded under the current epoch
// (items generation and row width) count as measured, so that the rows
// measured go on from those of the layout before. A row that grew by a
// signal while it was not made keeps its recorded height in those
// re-aims, until the rows placed measure it again.
func (v *virtual[T, K]) measuredHeight(j int, mounts *int) (float64, bool) {
	if v.fixed > 0 {
		return float64(v.fixed), false
	}
	it := v.at(j)
	if r := v.rows[v.keyOf(it)]; r == nil || r.i != j || r.made != v.gen && (v.same == nil || !v.same(r.item, it)) {
		// row would make it.
		if v.rewalk {
			if h, ok := v.hs.knownHeight(j, v.gen, v.rowWidth()); ok {
				return h, false
			}
		}
		if *mounts >= virtualMaxRows {
			v.walkCapped = true
			return v.hs.localEstimate(j), true
		}
		*mounts++
	}
	if row := v.row(j); row != nil {
		return float64(v.size(row)), false
	}
	return 0, false
}

// showPart scrolls when the rows are next placed to show the part of row
// i from y down, h high, as little as shows it: a caret in a row taller
// than the view. It reports whether estimates stood in for measured rows.
func (v *virtual[T, K]) showPart(i int, y, h, t float32) bool {
	H := float64(v.h)
	gap := float64(v.gap)
	top := v.top(i) - v.top(v.anchor) - v.off
	if row := v.rows[v.keyOf(v.at(i))]; row != nil && row.pass != 0 && v.fixed == 0 {
		top = float64(v.e.n(row.node).y - t)
	}
	a, b := top+float64(y), top+float64(y+h)
	capped := false
	switch {
	case a < 0 && y >= 0:
		v.anchor, v.off = i, float64(y)
	case a < 0:
		// A part starting above the row's top: the rows above show down
		// to it, measured as they come.
		acc, j := float64(-y), i
		mounts := 0
		for acc > 0 && j > 0 {
			j--
			h, est := v.measuredHeight(j, &mounts)
			capped = capped || est
			acc -= h + gap
		}
		v.anchor, v.off = j, max(-acc, 0)
	case b > H:
		// Its bottom at the view's, the rows above measured as they come.
		acc := float64(y + h)
		j := i
		mounts := 0
		for acc < H && j > 0 {
			j--
			h, est := v.measuredHeight(j, &mounts)
			capped = capped || est
			acc += h + gap
		}
		v.anchor, v.off = j, max(acc-H, 0)
	default:
		return capped
	}
	v.keyed = false
	return capped
}

// scrollTo moves the anchor to show row i at align.
func (v *virtual[T, K]) scrollTo(i int, align style.Alignment, l, t float32) bool {
	H := float64(v.h)
	gap := float64(v.gap)
	// The height of row i and those above it, measured, up to past
	// what the view takes.
	mounts := 0
	capped := false
	measure := func(j int) float64 {
		h, est := v.measuredHeight(j, &mounts)
		capped = capped || est
		return h
	}
	// pad is the header of row i's section, pinned at the top of the view
	// while it shows the row (Header): the row shows below it.
	pad := 0.0
	if v.header != nil && !v.header(i) {
		for h := i - 1; h >= 0 && i-h <= 1000; h-- {
			if v.header(h) {
				pad = measure(h)
				break
			}
		}
	}
	if align == 0 {
		// As little as shows it.
		y := v.top(i) - v.top(v.anchor) - v.off
		if row := v.rows[v.keyOf(v.at(i))]; row != nil && row.pass != 0 && v.fixed == 0 {
			y = float64(v.e.n(row.node).y - t)
		}
		hi := measure(i)
		switch {
		case i < v.anchor || i == v.anchor && v.off > 0 || y < pad:
			align = style.Start
		case y+hi > H:
			align = style.End
		default:
			return capped
		}
	}
	switch align {
	case style.Start:
		// pad above it, the rows above measured as they come.
		acc, j := pad, i
		for acc > 0 && j > 0 {
			j--
			acc -= measure(j) + gap
		}
		v.anchor, v.off = j, max(-acc, 0)
	case style.End, style.Center:
		room := H
		if align == style.Center {
			room = (H + measure(i)) / 2
		}
		acc := measure(i)
		j := i
		for acc < room && j > 0 {
			j--
			acc += measure(j) + gap
		}
		v.anchor, v.off = j, max(acc-room, 0)
	}
	v.keyed = false
	return capped
}

// choice is what a collection's user chooses among its items, by key:
// one (Select) or several (SelectMany), and the item the keys move from.
// It is the rows' of a List or a Table, the items' of a GridView.
type choice[K comparable] struct {
	e *engine
	// owner is the collection's element, whose OnChange runs as the user
	// changes what is chosen; dirty says a change waits for it (notify).
	owner nodeID
	dirty bool
	// count returns how many items there are, key the key of one, and gen
	// the generation of the items, which changes as they do.
	count func() int
	key   func(i int) K
	gen   func() uint32
	// label returns the text of an item, for typing its first letters;
	// nil for none. noTypeAhead leaves letters to the text they type, as
	// a table typing into its cells does (TypeToEdit).
	label       func(i int) string
	noTypeAhead bool
	// skip reports items that cannot be chosen, as section headers (List.Header).
	skip func(i int) bool
	// show scrolls to item i; activate does what Enter or a double click
	// does to it, when set.
	show     func(i int)
	activate func(i int)
	// step returns where key moves from item i, n for nowhere, -1 when the
	// key does not move.
	step func(i int, k Key) int

	// sel is the item chosen, or where the keys move from, given by the
	// app or the choice's own; set the items chosen with SelectMany.
	sel    *reactive.Signal[K]
	appSel bool
	set    *reactive.Set[K]
	// selector tells each row whether it is chosen, waking two when the
	// choice moves.
	selector *reactive.Selector[K]
	// at is where sel's key was last found, ok whether it is among the
	// items.
	at    int
	atKey K
	ok    bool
	// missed is the key last looked for and not among the items of
	// generation missGen, as an app's key for none chosen: it is not
	// looked for again until the key or the items change.
	missed  K
	missGen uint32
	miss    bool
	// pivot is the item Shift chooses from, of key pivotKey, which it
	// follows; span how far it last chose.
	pivot, span int
	pivotKey    K
	pivoted     bool
	// rangeSet holds the exact contiguous selection of the last plain extension.
	rangeSet             *reactive.Set[K]
	rangeRevision        uint64
	rangeGen             uint32
	rangePivot, rangeEnd int
	rangeTracked         bool
	// keepOnMenu leaves the items chosen as they are for a right-click
	// (MenuKeepsSelection).
	keepOnMenu bool
	// typed is what was typed to choose an item, as of when.
	typed   string
	typedAt int64
	// What tells a row whether the keys are on it while the collection
	// has the keyboard focus (ListRow.Focused), made as a row first asks:
	// hasFocus whether it has the focus, focusSig the same, keyRow which
	// row the keys are on, and led whether they are on one yet, as they
	// are not before they first move in a collection choosing several
	// without a row the app gave. They belong to scope, the collection's
	// owner, not to the row that asked.
	scope    *reactive.Owner
	hasFocus bool
	focusSig *reactive.Signal[bool]
	keyRow   *reactive.Selector[K]
	led      *reactive.Signal[bool]
	// onLead, when set, runs when lead updates the cursor row (for list-level
	// focus-ring syncing without per-row Selector allocations).
	onLead func()
}

// peekChosen reports whether the item of key k is chosen, without subscribing.
func (ch *choice[K]) peekChosen(k K) bool {
	if ch.set != nil {
		return ch.set.PeekHas(k)
	}
	if ch.sel != nil {
		return ch.sel.Peek() == k
	}
	return false
}

// peekFocused reports whether the keys are on the item of key k while the
// collection has the keyboard focus, without subscribing.
func (ch *choice[K]) peekFocused(k K) bool {
	if ch.sel == nil || !ch.hasFocus {
		return false
	}
	if !ch.appSel && !ch.ok {
		return false
	}
	return ch.sel.Peek() == k
}

// focusIn tells the choice whether its collection has the keyboard focus.
func (ch *choice[K]) focusIn(on bool) {
	ch.hasFocus = on
	if ch.focusSig != nil {
		ch.focusSig.Set(on)
	}
}

// focused reports whether the keys are on the item of key k while the
// collection has the keyboard focus, following it.
func (ch *choice[K]) focused(k K) bool {
	if ch.sel == nil {
		return false
	}
	if ch.keyRow == nil {
		ch.scope.Within(func() {
			ch.keyRow = reactive.NewSelector[K](ch.sel)
			if ch.led == nil {
				ch.led = reactive.NewSignal(ch.ok)
			}
			if ch.focusSig == nil {
				ch.focusSig = reactive.NewSignal(ch.hasFocus)
			}
		})
	}
	if !ch.keyRow.Is(k) || !ch.appSel && !ch.led.Get() {
		return false
	}
	return ch.focusSig.Get()
}

// chosen reports whether the item of key k is chosen, following it.
func (ch *choice[K]) chosen(k K) bool {
	if ch.set != nil {
		return ch.set.Has(k)
	}
	if ch.selector == nil && ch.sel != nil && ch.scope != nil {
		ch.scope.Within(func() {
			ch.selector = reactive.NewSelector[K](ch.sel)
		})
	}
	if ch.selector != nil {
		return ch.selector.Is(k)
	}
	return false
}

// cursor returns the index of the item the keys move from.
func (ch *choice[K]) cursor() (int, bool) {
	if ch.sel == nil {
		return 0, false
	}
	n := ch.count()
	k := ch.sel.Peek()
	if ch.ok && k == ch.atKey && ch.at < n && ch.key(ch.at) == k {
		return ch.at, true
	}
	if !ch.appSel && !ch.ok {
		return 0, false
	}
	if ch.miss && k == ch.missed && ch.gen != nil && ch.gen() == ch.missGen {
		ch.ok = false
		return ch.at, false
	}
	// Look for it, near where it was first.
	from := max(0, min(ch.at, n-1))
	ch.ok = false
	for d := range n {
		if j := from + d; j < n && ch.key(j) == k {
			ch.at, ch.atKey, ch.ok = j, k, true
			break
		}
		if j := from - d; d > 0 && j >= 0 && ch.key(j) == k {
			ch.at, ch.atKey, ch.ok = j, k, true
			break
		}
		if from+d >= n && from-d < 0 {
			break
		}
	}
	ch.miss = !ch.ok && ch.gen != nil
	if ch.miss {
		ch.missed, ch.missGen = k, ch.gen()
	}
	return ch.at, ch.ok
}

// lead makes item i the one the keys move from, and with pivot the one
// Shift chooses from, and shows it.
func (ch *choice[K]) lead(i int, pivot bool) {
	k := ch.key(i)
	ch.at, ch.atKey, ch.ok = i, k, true
	if ch.led != nil {
		ch.led.Set(true)
	}
	if ch.sel != nil {
		if ch.set == nil && ch.sel.Peek() != k {
			// The choice, not only where the keys move from.
			ch.dirty = true
		}
		ch.sel.Set(k)
	}
	if ch.onLead != nil {
		ch.onLead()
	}
	if pivot {
		ch.setPivot(i)
	}
	if ch.show != nil {
		ch.show(i)
	}
	ch.notify()
}

// notify runs the collection's OnChange once the user changed what is
// chosen.
func (ch *choice[K]) notify() {
	if ch.dirty {
		ch.dirty = false
		ch.e.userChanged(ch.owner)
	}
}

// setPivot makes item i the one Shift chooses from.
func (ch *choice[K]) setPivot(i int) {
	ch.pivot, ch.pivotKey, ch.pivoted, ch.span = i, ch.key(i), true, 0
	ch.rangeSet = nil
}

// pivotAt returns where the item Shift chooses from is now, looking for
// its key near where it was when the items changed, or -1 when it is no
// longer there.
func (ch *choice[K]) pivotAt() int {
	n, p := ch.count(), ch.pivot
	if !ch.pivoted || p < 0 || p < n && ch.key(p) == ch.pivotKey {
		return p
	}
	if n == 0 {
		ch.pivot = -1
		return -1
	}
	from := min(p, n-1)
	for d := 0; from-d >= 0 || from+d < n; d++ {
		if j := from + d; j < n && ch.key(j) == ch.pivotKey {
			ch.pivot = j
			return j
		}
		if j := from - d; d > 0 && j >= 0 && ch.key(j) == ch.pivotKey {
			ch.pivot = j
			return j
		}
	}
	ch.pivot = -1
	return -1
}

// choose makes item i the choice, alone.
func (ch *choice[K]) choose(i int) {
	if s := ch.set; s != nil {
		k := ch.key(i)
		if s.PeekLen() != 1 || !s.PeekHas(k) {
			reactive.Batch(func() {
				s.Clear()
				s.Add(k)
			})
			ch.dirty = true
		}
	}
	ch.lead(i, true)
}

// toggle adds item i to the choice or takes it out.
func (ch *choice[K]) toggle(i int) {
	ch.set.Toggle(ch.key(i))
	ch.dirty = true
	ch.lead(i, true)
}

// follow returns what gives the indexes, in order, that the items now at
// rows have as it is called, the app having changed the items since:
// those gone have none.
func (ch *choice[K]) follow(rows []int) func() []int {
	keys := make(map[K]bool, len(rows))
	for _, i := range rows {
		keys[ch.key(i)] = true
	}
	return func() []int {
		var now []int
		for i := range ch.count() {
			if keys[ch.key(i)] {
				now = append(now, i)
			}
		}
		return now
	}
}

func (ch *choice[K]) skipped(i int) bool { return ch.skip != nil && ch.skip(i) }

// extend chooses the items from the pivot to i, as Shift does: on macOS
// in place of those it last chose, elsewhere in place of all others
// unless keep.
func (ch *choice[K]) extend(i int, keep bool) {
	n, s := ch.count(), ch.set
	p := ch.pivotAt()
	if p < 0 || p >= n {
		ch.choose(i)
		return
	}
	lo, hi := min(p, i), max(p, i)
	trackRange := !macKeys && !keep && ch.rangeTracked
	reactive.Batch(func() {
		if trackRange {
			gen := ch.gen()
			if p == ch.rangePivot && ch.rangeSet == s && ch.rangeGen == gen && ch.rangeRevision == reactive.SetRevision(s) {
				ch.updateRangeEdges(p, ch.rangeEnd, i)
				ch.rangeRevision, ch.rangeEnd = reactive.SetRevision(s), i
				return
			}
			ch.rangeGen = gen
		}
		ch.rangeSet = nil
		switch {
		case macKeys:
			last := max(0, min(p+ch.span, n-1))
			for j := min(p, last); j <= max(p, last); j++ {
				if (j < lo || j > hi) && s.Set(ch.key(j), false) {
					ch.dirty = true
				}
			}
		case !keep:
			in := 0
			for j := lo; j <= hi; j++ {
				if !ch.skipped(j) && s.PeekHas(ch.key(j)) {
					in++
				}
			}
			if s.PeekLen() > in {
				s.Clear()
				ch.dirty = true
			}
		}
		for j := lo; j <= hi; j++ {
			if !ch.skipped(j) && s.Set(ch.key(j), true) {
				ch.dirty = true
			}
		}
		if trackRange && s.PeekLen() == hi-lo+1 {
			ch.rangeSet, ch.rangeRevision = s, reactive.SetRevision(s)
			ch.rangePivot, ch.rangeEnd = p, i
		}
	})
	ch.span = i - p
	ch.lead(i, false)
}

// updateRangeEdges changes only the rows that crossed the old range's edges.
// Both ranges contain their common pivot.
func (ch *choice[K]) updateRangeEdges(pivot, previous, next int) {
	oldLo, oldHi := min(pivot, previous), max(pivot, previous)
	lo, hi := min(pivot, next), max(pivot, next)
	set := func(from, to int, in bool) {
		for j := from; j < to; j++ {
			if !ch.skipped(j) && ch.set.Set(ch.key(j), in) {
				ch.dirty = true
			}
		}
	}
	set(oldLo, lo, false)
	set(hi+1, oldHi+1, false)
	set(lo, oldLo, true)
	set(oldHi+1, hi+1, true)
}

// all chooses every item.
func (ch *choice[K]) all() {
	n := ch.count()
	keys := make([]K, 0, n)
	same := true
	for j := range n {
		if ch.skipped(j) {
			continue
		}
		k := ch.key(j)
		keys = append(keys, k)
		same = same && ch.set.PeekHas(k)
	}
	same = same && ch.set.PeekLen() == len(keys)
	ch.set.Replace(keys...)
	ch.dirty = ch.dirty || !same
	ch.notify()
}

// menuPress chooses item i, alone, as a right-click opening a context
// menu on it does when several may be chosen and it is not among them,
// for the menu to act on it: Finder's and Explorer's way. Choosing one
// (Select alone), a right-click chooses nothing.
func (ch *choice[K]) menuPress(i int) {
	if ch.set == nil || ch.keepOnMenu || i < 0 || i >= ch.count() || ch.set.PeekHas(ch.key(i)) {
		return
	}
	ch.choose(i)
}

// click chooses item i as a click with mods does.
func (ch *choice[K]) click(i int, mods Modifiers) {
	switch {
	case ch.sel == nil && ch.set == nil:
	case ch.set == nil:
		ch.choose(i)
	case mods&Shift != 0:
		ch.extend(i, mods&Cmd != 0)
	case mods&Cmd != 0:
		ch.toggle(i)
	default:
		ch.choose(i)
	}
}

// key moves the choice with the keys, and reports whether it took k.
func (ch *choice[K]) keyDown(k KeyEvent) bool {
	if ch.sel == nil && ch.set == nil && ch.activate == nil {
		return false
	}
	n := ch.count()
	if n == 0 {
		return false
	}
	multi := ch.set != nil
	cur, in := ch.cursor()
	switch {
	case k.Key == KeyEnter && k.Mods == 0:
		if in && ch.activate != nil {
			ch.activate(cur)
			return true
		}
		return false
	case k.Key == KeyA && k.Mods == Cmd && multi:
		ch.all()
		return true
	case k.Key == KeySpace && k.Mods == Ctrl && multi && !macKeys:
		if in {
			ch.toggle(cur)
		}
		return true
	}
	if ch.sel == nil {
		return false
	}
	const (
		move = iota + 1
		extend
		cursor
	)
	how := 0
	switch {
	case k.Mods == 0:
		how = move
	case k.Mods == Shift && multi:
		how = extend
	case k.Mods == Ctrl && multi && !macKeys:
		how = cursor
	}
	if how != 0 {
		from := cur
		if !in {
			from = -1
		}
		// Right to left, a grid's next item is to the left.
		to := ch.step(from, ch.e.lineKey(ch.e.focused, k.Key))
		if to == -1 {
			if how == move {
				return ch.typeAhead(k, cur, in)
			}
			return false
		}
		switch {
		case to < 0 || to >= n:
			// Nowhere further: the choice shows again, if it scrolled away.
			if in && ch.show != nil {
				ch.show(cur)
			}
		case how == move:
			ch.choose(to)
		case how == extend:
			ch.extend(to, false)
		default:
			ch.lead(to, false)
		}
		return true
	}
	return ch.typeAhead(k, cur, in)
}

// typeAhead chooses the item whose label starts with the letters typed.
func (ch *choice[K]) typeAhead(k KeyEvent, cur int, in bool) bool {
	r := keyRune(k.Key)
	if k.Key == KeySpace {
		r = ' '
	}
	if ch.label == nil || ch.noTypeAhead || r == 0 || k.Mods&^Shift != 0 || ch.e.shortcutTakes(k) {
		return false
	}
	now := ch.e.clock().UnixMilli()
	if now-ch.typedAt > 1000 {
		ch.typed = ""
	}
	// A space goes on what was typed, but starts nothing.
	if r == ' ' && ch.typed == "" {
		return false
	}
	ch.typedAt = now
	ch.typed += string(r)
	if j := ch.find(ch.typed, cur, in); j >= 0 {
		ch.choose(j)
	}
	return true
}

// find returns the item whose label starts with text, from the one the
// keys move from on, or -1: the same letter again goes to the next item
// starting with it.
func (ch *choice[K]) find(text string, cur int, in bool) int {
	n := ch.count()
	from := 0
	if in {
		from = cur
	}
	if allSame(text) {
		text = text[:1]
		if in {
			from = cur + 1
		}
	}
	for d := range n {
		i := (from + d) % n
		if ch.skipped(i) {
			continue
		}
		if l := ch.label(i); len(l) >= len(text) && equalFold(l[:len(text)], text) {
			return i
		}
	}
	return -1
}

func allSame(s string) bool {
	for i := 1; i < len(s); i++ {
		if s[i] != s[0] {
			return false
		}
	}
	return true
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range len(a) {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// stepList is how the keys move through the rows of a list: page says
// where a page from row i is.
func stepList(n func() int, page func(i, d int) int) func(i int, k Key) int {
	return func(i int, k Key) int {
		count := n()
		switch k {
		case KeyDown:
			if i < 0 {
				return 0
			}
			return i + 1
		case KeyUp:
			if i < 0 {
				return 0
			}
			return i - 1
		case KeyHome:
			return 0
		case KeyEnd:
			return count - 1
		case KeyPageDown, KeyPageUp:
			if macKeys {
				return -1
			}
			d := 1
			if k == KeyPageUp {
				d = -1
			}
			if i < 0 {
				return 0
			}
			return page(i, d)
		}
		return -1
	}
}

// page returns the row a page from row i (down for d 1, up for -1): the
// last row in view, or a page further from there.
func (v *virtual[T, K]) page(i, d int) int {
	if v.n == 0 {
		return 0
	}
	first, h := v.first, v.pageHeight()
	if pin := float64(v.h) - h; pin > 0 {
		// The first below the pinned header, half a DIP in for rounding.
		first = v.rowAt(v.top(v.anchor) + v.off + pin + 0.5)
		for first < v.last-1 && v.header(first) {
			first++
		}
	}
	switch {
	case d > 0 && i >= v.first && i < v.last-1:
		return v.last - 1
	case d < 0 && i > first && i < v.last:
		return first
	}
	if d > 0 {
		// Past a row taller than that, too.
		return max(v.rowAt(v.top(i)+h), min(i+1, v.n-1))
	}
	return v.rowAt(max(0, v.top(i)-h))
}

// pageHeight is how much of the view a page moves by: what the header
// pinned at its top (Header) leaves of it, unless that is less than half.
func (v *virtual[T, K]) pageHeight() float64 {
	h := float64(v.h)
	if v.stuck != nil && v.stuck.i < v.n {
		if pin := v.height(v.stuck.i); pin < h/2 {
			h -= pin
		}
	}
	return h
}

// pageKeys scrolls a list a page, as Page Up and Page Down do on macOS,
// where they leave the choice where it is.
func (v *virtual[T, K]) pageKeys(k KeyEvent) bool {
	if !macKeys || k.Mods != 0 {
		return false
	}
	switch k.Key {
	case KeyPageDown:
		v.scrollBy(v.pageHeight())
	case KeyPageUp:
		v.scrollBy(-v.pageHeight())
	default:
		return false
	}
	v.noteUser()
	return true
}

// chosenStyles are the styles of a row or cell: not chosen, chosen in a
// collection without the focus, and chosen in one with it.
type chosenStyles [3]uint32

// eachStyleID passes keep the ids of the styles the view keeps for rows
// it makes later, which no element may hold meanwhile.
func (v *virtual[T, K]) eachStyleID(t *styleTable) {
	t.keep(&v.rowStyle)
	for i := range v.chosen {
		t.keep(&v.chosen[i])
	}
}

type chosenBind[K comparable] struct {
	eff    reactive.RunnerEffect
	e      *engine
	chosen func(K) bool
	focus  *Signal[bool]
	styles *chosenStyles
	k      K
	id     nodeID
	last   uint8
}

func (b *chosenBind[K]) RunEffect() {
	var s uint8
	if b.chosen(b.k) {
		if b.focus.Get() {
			s = 2
		} else {
			s = 1
		}
	}
	if s == b.last {
		return
	}
	u := reactive.EnterUntrack()
	defer reactive.ExitUntrack(u)
	e, id := b.e, b.id
	if e.n(id).flags&flagRemoved != 0 {
		return
	}
	e.setBase(id, b.styles[s])
	e.setState(id, stateChecked, s > 0)
	x := e.x(id)
	x.states |= accessSelectable
	if s > 0 {
		x.states |= accessSelected
	} else {
		x.states &^= accessSelected
	}
	e.mark(id, dirtyAccess)
	b.last = s
}

// bindChosen shows on node id whether the item of key k is chosen, in
// the accent while the collection has the focus and in gray otherwise:
// one binding, which reads the focus only while the item is chosen.
func bindChosen[K comparable](e *engine, id nodeID, k K, chosen func(K) bool, focus *Signal[bool], styles *chosenStyles) {
	b := &chosenBind[K]{e: e, id: id, k: k, chosen: chosen, focus: focus, styles: styles, last: 255}
	reactive.InitRunnerEffect(&b.eff, b)
}

// rowOfNode returns the mounted row containing target, or nil.
func (v *virtual[T, K]) rowOfNode(target nodeID) *vrow[T, K] {
	e := v.e
	for c := target; c != 0; c = e.n(c).parent {
		if e.n(c).parent == v.id {
			if r := v.byNode[c]; r != nil && v.rows[r.key] == r {
				return r
			}
			return nil
		}
	}
	return nil
}

// heldPoint is where a layout left the point a list holds (HoldRow): y
// DIPs below the top of the view, in the row of key, the view's anchor
// then of anchorKey, off above it.
type heldPoint[K comparable] struct {
	key, anchorKey K
	y, off         float64
}

// noteHeld notes where the point held is, as laid out, if it is in view.
func (v *virtual[T, K]) noteHeld(t float32) {
	v.held = nil
	i, y, ok := v.hold()
	if !ok || i < 0 || i >= v.n {
		return
	}
	k := v.keyOf(v.at(i))
	r := v.rows[k]
	if r == nil || r.i != i || r.pass != v.pass {
		return
	}
	at := float64(r.at-t) + float64(y)
	if at < 0 || at >= float64(v.h) {
		return
	}
	v.held = &heldPoint[K]{key: k, anchorKey: v.anchorKey, y: at, off: v.off}
}

// keepHeld puts the view's anchor where the point held stays where the
// last layout left it, with the rows above it as they now measure: unless
// the view scrolled since, the point is another's, or the view is at the
// top, which stays.
func (v *virtual[T, K]) keepHeld() {
	h := v.held
	if v.n == 0 || v.anchor == 0 && v.off <= 0 || v.off != h.off || v.keyOf(v.at(v.anchor)) != h.anchorKey {
		return
	}
	i, _, ok := v.hold()
	if !ok || i < 0 || i >= v.n || v.keyOf(v.at(i)) != h.key {
		return
	}
	row := v.row(i)
	if row == nil {
		return
	}
	v.size(row)
	_, y, _ := v.hold()
	gap := float64(v.gap)
	v.anchor, v.off = i, float64(y)-h.y
	mounts := 0
	capped := false
	for v.off < 0 && v.anchor > 0 {
		v.anchor--
		h, est := v.measuredHeight(v.anchor, &mounts)
		capped = capped || est
		v.off += h + gap
	}
	if capped {
		v.e.schedule(0, func() { v.e.mark(v.id, dirtyWindow) })
	}
	v.off = max(v.off, 0)
}
