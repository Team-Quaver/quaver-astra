package ui

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"unsafe"

	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// The style table keeps one copy of each distinct style, telling apart
// styles that differ only in fields its hash leaves out.
func TestStyleTableIntern(t *testing.T) {
	tb := newStyleTable()
	if id := tb.styleID(); id != 0 {
		t.Fatalf("the empty style is id %d, not 0", id)
	}
	hover := style.Background(style.RGB(1, 2, 3))
	styles := []style.Attr{
		style.Width(10),
		style.Of(style.Width(10), style.Hover(hover)),
		style.Of(style.Width(10), style.Pose(style.Transform{SkewX: 10})), // fields the hash leaves out
		style.Of(style.Width(10), style.Pose(style.Transform{SkewX: 20})),
		style.Of(style.Width(10), style.Collapse(true)),
		style.Of(style.Width(10), style.Shadow(style.BoxShadow{})),
		style.Of(style.Width(10), GradientFill(LinearGradient{})),
	}
	ids := map[uint32]bool{}
	for _, s := range styles {
		id := tb.styleID(s)
		if ids[id] {
			t.Fatalf("%+v shares id %d with another style", s, id)
		}
		ids[id] = true
		if again := tb.styleID(s); again != id {
			t.Fatalf("%+v is id %d, then %d", s, id, again)
		}
		// Its padding zeroed (canon) and its states the table's
		// (canonStates), as interning makes them.
		r := resolved(s)
		r.canon()
		tb.canonStates(&r)
		if !tb.get(id).equal(&r) {
			t.Fatalf("id %d holds another style", id)
		}
	}
	if n := len(tb.list); n != len(styles)+1 {
		t.Fatalf("the table holds %d styles, not %d", n, len(styles)+1)
	}
	// Styles equal by == but not by their bytes take two ids, which
	// change nothing an element does.
	negZero := float32(math.Copysign(0, -1))
	a, b := tb.styleID(style.Width(10)), tb.styleID(style.Of(style.Gap(negZero), style.Width(10)))
	if d := styleDiff(tb.get(a), tb.get(b)); d != 0 {
		t.Fatalf("+0 and -0 gaps differ by %b", d)
	}
}

// Colors of Palette and of LightDark differ only in what they name, not
// in R, G, B and A: they hash apart, so that the table does not compare
// every themed style under one hash.
func TestStyleHashThemedColors(t *testing.T) {
	pair := style.LightDark(style.Hex("#123456"), style.Hex("#654321"))
	other := style.LightDark(style.Hex("#abcdef"), style.Hex("#fedcba"))
	colors := []style.Color{style.Palette.Text, style.Palette.TextMuted, style.Palette.Accent, pair, other}
	seen := map[uint64]style.Color{}
	for _, c := range colors {
		s := resolved(style.TextColor(c))
		h := s.hash()
		if was, ok := seen[h]; ok {
			t.Fatalf("%+v and %+v hash the same", was, c)
		}
		seen[h] = c
	}
}

// A sweep frees the styles nothing holds, and keeps the held and the
// pinned; a slot made again has a new id, which the old one never names.
func TestStyleTableSweep(t *testing.T) {
	tb := newStyleTable()
	held := tb.styleID(style.Of(style.Width(1), style.Hover(style.Opacity(0.5))))
	pinned := tb.pin(tb.styleID(style.Width(2)))
	gone := tb.styleID(style.Width(3))
	hovered := tb.resolve(held, uint16(stateHover), false)
	goneHovered := tb.resolve(tb.styleID(style.Of(style.Width(4), style.Hover(style.Width(5)))), uint16(stateHover), false)
	tb.sweep(func(keep func(uint32)) { keep(held); keep(hovered) })
	if len(tb.free) != 3 {
		t.Fatalf("%d slots freed, not 3 (Width 3 and 4, and 4 hovered)", len(tb.free))
	}
	if tb.get(held).Width != 1 || tb.get(pinned).Width != 2 || tb.get(hovered).Opacity != style.Frac(0.5) {
		t.Fatal("a held style was swept")
	}
	if !tb.get(gone).equal(&cstyle{}) || !tb.get(goneHovered).equal(&cstyle{}) {
		t.Fatal("a swept style was kept")
	}
	if again := tb.styleID(style.Of(style.Width(1), style.Hover(style.Opacity(0.5)))); again != held {
		t.Fatalf("a kept style is %d, not %d", again, held)
	}
	if r := tb.resolve(held, uint16(stateHover), false); r != hovered {
		t.Fatalf("a kept resolved style is %d, not %d", r, hovered)
	}
	if len(tb.resolved) != 1 {
		t.Fatalf("%d resolved styles kept, not 1", len(tb.resolved))
	}
	slots := len(tb.list)
	made := tb.styleID(style.Width(6))
	if made == gone || made == goneHovered || int(made&styleSlotMask) >= slots {
		t.Fatalf("a new style is %d: a swept id, or not a swept slot", made)
	}
	if tb.get(made).Width != 6 || tb.styleID(style.Width(6)) != made {
		t.Fatal("a style made in a swept slot is not found")
	}
	if len(tb.list) != slots {
		t.Fatalf("the table grew to %d slots, not reusing a swept one", len(tb.list))
	}
}

// A style a binding changes on every frame, as a dragged width, keeps
// the window's style table bounded.
func TestStyleTableBounded(t *testing.T) {
	w := NewSignal(float32(0))
	tt := NewTester(func() {
		Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(w.Get()), style.Height(10), style.Hover(style.Opacity(0.5)))
		}))
	}, 400, 300)
	tt.Frame()
	for i := range 3 * styleSweepAt {
		w.Set(float32(i) / 4)
		tt.Frame()
	}
	if n, most := len(tt.e.styles.list), 2*styleSweepAt+64; n > most {
		t.Fatalf("the style table holds %d styles, more than %d", n, most)
	}
}

// Equal styles have one id however they were made: a literal, merged,
// copied, set field by field, with garbage between their fields, or with
// the same text in strings at other addresses.
func TestStyleTableInternEqual(t *testing.T) {
	tb := newStyleTable()
	hover := style.Underline(true)
	want := style.Of(style.Gap(8), style.Padding(4, 8), style.Radius(6), style.Background(style.Palette.Surface),
		style.Width(style.Fill), style.Font("Inter"), style.Opacity(0.5), style.Hover(hover))
	id := tb.styleID(want)
	wantS := resolved(want)
	tb.canonStates(&wantS) // its states are the table's, as interning makes them
	merged := style.Of(style.Gap(8), style.Padding(4, 8), style.Font("Inter"), style.Radius(6), style.Background(style.Palette.Surface),
		style.Width(style.Fill), style.Opacity(0.5), style.Hover(hover))
	copied := wantS
	var fields cstyle
	fields.Width = style.Fill
	fields.Gap = 8
	fields.Padding = style.Pad(4, 8)
	fields.Radius = 6
	fields.Background = style.Palette.Surface
	fields.Opacity = style.Frac(0.5)
	fields.Font = strings.Clone("Inter")
	fields.Hover = wantS.Hover
	fields.set = wantS.set // what the attributes mark set
	garbage := wantS
	w := garbage.words()
	for _, p := range styleLayout.pads {
		w[p.i] |= ^p.keep // what a copy made field by field may leave
	}
	for _, s := range []cstyle{resolved(merged), copied, fields, garbage} {
		if got := tb.intern(s); got != id {
			t.Fatalf("%+v is id %d, not %d", s, got, id)
		}
	}
	// And through the table's merges, which it keeps by the two merged.
	a, b := tb.styleID(style.Of(style.Gap(8), style.Padding(4, 8), style.Font("Inter"))), tb.styleID(style.Of(style.Radius(6),
		style.Background(style.Palette.Surface), style.Width(style.Fill), style.Opacity(0.5), style.Hover(hover)))
	for range 2 {
		if got := tb.merged(a, b); got != id {
			t.Fatalf("merged, the style is id %d, not %d", got, id)
		}
	}
	if s := *tb.get(id); !s.equal(&wantS) {
		t.Fatalf("id %d holds %+v", id, s)
	}
}

// Styles that differ in any field, exported or not, have ids of their
// own, from each other and from the empty style.
func TestStyleTableInternDifferent(t *testing.T) {
	tb := newStyleTable()
	ids := map[uint32]string{tb.styleID(): "the empty style"}
	ty := reflect.TypeFor[cstyle]()
	for i := range ty.NumField() {
		f := ty.Field(i)
		for _, s := range styleVariants(f) {
			id := tb.intern(s)
			if other, ok := ids[id]; ok {
				t.Fatalf("a style setting %s is id %d, as %s", f.Name, id, other)
			}
			ids[id] = f.Name
			if again := tb.intern(s); again != id {
				t.Fatalf("a style setting %s is id %d, then %d", f.Name, id, again)
			}
		}
	}
}

// styleVariants returns styles that set the field f of Style, each
// differently.
func styleVariants(f reflect.StructField) []cstyle {
	var out []cstyle
	set := func(v any) {
		var s cstyle
		reflect.NewAt(f.Type, unsafe.Add(unsafe.Pointer(&s), f.Offset)).Elem().Set(reflect.ValueOf(v))
		out = append(out, s)
	}
	switch f.Type {
	case reflect.TypeFor[*cstyle]():
		set(&cstyle{})
		set(&cstyle{})
	case reflect.TypeFor[Gradient]():
		set(Gradient(LinearGradient{}))
		set(Gradient(RadialGradient{}))
	case reflect.TypeFor[TransitionValue]():
		set(TransitionValue(&Transition{}))
	case reflect.TypeFor[*[]style.BoxShadow]():
		set(&[]style.BoxShadow{})
	case reflect.TypeFor[style.TrackList]():
		set(style.Tracks(style.Fr(1)))
		set(style.Tracks(style.Fr(2)))
	case reflect.TypeFor[string]():
		set("a")
		set("b")
		set("ab")
	default:
		// Each byte of the field, set alone, but for padding.
		for b := range f.Type.Size() {
			if stylePadding(f.Offset + b) {
				continue
			}
			var s cstyle
			*(*byte)(unsafe.Add(unsafe.Pointer(&s), f.Offset+b)) = 1
			out = append(out, s)
		}
	}
	return out
}

// The table's shortcuts, the styles it interned last and the merges it
// made, name no style a sweep freed.
func TestStyleTableSweepShortcuts(t *testing.T) {
	tb := newStyleTable()
	a, b := tb.styleID(style.Width(1)), tb.styleID(style.Height(2))
	m := tb.merged(a, b)
	gone := tb.styleID(style.Gap(3))
	tb.sweep(func(keep func(uint32)) { keep(a); keep(b) })
	if again := tb.styleID(style.Gap(3)); again == gone || tb.get(again).Gap != 3 {
		t.Fatalf("a swept style interned again is id %d (was %d), holding %+v", again, gone, *tb.get(again))
	}
	if again := tb.merged(a, b); again == m || !tb.get(again).equal(ptr(resolved(style.Width(1), style.Height(2)))) {
		t.Fatalf("a swept merge made again is id %d (was %d), holding %+v", again, m, *tb.get(again))
	}
	if tb.styleID(style.Width(1)) != a || tb.styleID(style.Height(2)) != b {
		t.Fatal("a kept style has another id")
	}
}

// stylePadding reports whether the byte of a Style at off is padding
// between fields.
func stylePadding(off uintptr) bool {
	for _, p := range styleLayout.pads {
		if uintptr(p.i) == off/styleWord {
			return p.keep>>(off%styleWord*8)&0xff == 0
		}
	}
	return false
}

// ptr returns a pointer to a copy of v.
func ptr[T any](v T) *T { return &v }

// TestComposeOverNothing: an app's style over no style of an element's
// own, at the default spacing, is the app's, as composeStyle takes it
// without merging: properties, states, Enter and Exit.
func TestComposeOverNothing(t *testing.T) {
	tt := NewTester(func() { Box() }, 100, 100)
	e := tt.e
	for _, a := range []style.Attr{
		style.Width(10),
		style.Of(style.Width(10), style.Padding(4, 8), style.Grow(1), style.Hover(style.Background(style.RGB(1, 2, 3)))),
		style.Of(style.Position(style.Absolute), style.Left(3), style.Right(4), style.Pressed(style.Opacity(0.5))),
		style.Of(style.Font("Inter"), style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0))),
		style.Of(style.Shadow(style.BoxShadow{Y: 2, Blur: 8}), style.Radius(6), style.MinWidth(40), style.NoShrink(true)),
	} {
		app := e.styles.styleID(a)
		if got := e.compose(0, app, 1, 0); got != app {
			t.Errorf("%s over nothing is style %d, not the app's %d", describeAttr(a), got, app)
		}
	}
}

// TestTextDiffRange checks that the units textDiff compares lie where
// styleDiff compares their bytes first, from Font to Hover.
func TestTextDiffRange(t *testing.T) {
	typ := reflect.TypeFor[cstyle]()
	for _, name := range []string{"Font", "FontSize", "FontWeight", "Italic", "LineHeight", "LetterSpacing",
		"TextAlign", "MaxLines", "NoWrap", "SingleLine", "FixedLineHeight", "FontFeatures", "TabSize",
		"Balance", "Pretty", "BreakAll", "Ellipsis", "BaselineShift", "TextColor", "Underline", "Strikethrough",
		"WavyUnderline", "DottedUnderline", "DecorationColor", "DecorationThickness", "UnderlineOffset",
		"TextBackground", "TextStroke", "TextShadow", "SelectionColor", "CaretColor", "PlaceholderColor", "CaretWidth"} {
		f, ok := typ.FieldByName(name)
		if !ok {
			t.Fatalf("no field %s", name)
		}
		if f.Offset < sa.OffFont || f.Offset+f.Type.Size() > sa.OffHover {
			t.Errorf("%s at %d..%d, outside %d..%d", name, f.Offset, f.Offset+f.Type.Size(), sa.OffFont, sa.OffHover)
		}
	}
	a, b := resolved(style.TextColor(style.RGB(1, 2, 3))), resolved(style.TextColor(style.RGB(1, 2, 4)))
	if d := styleDiff(&a, &b); d&dirtyPaint == 0 || d&dirtyInherit == 0 {
		t.Errorf("a text color changed: %b, want paint and inherit", d)
	}
}
