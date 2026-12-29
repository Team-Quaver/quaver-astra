package ui

import (
	"reflect"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

func cstylePtrData() uintptr {
	var maxEnd uintptr
	var walk func(t reflect.Type, base uintptr)
	walk = func(t reflect.Type, base uintptr) {
		switch t.Kind() {
		case reflect.Pointer, reflect.UnsafePointer, reflect.Map, reflect.Chan, reflect.Func:
			if end := base + t.Size(); end > maxEnd {
				maxEnd = end
			}
		case reflect.String, reflect.Slice:
			if end := base + unsafe.Sizeof(uintptr(0)); end > maxEnd {
				maxEnd = end
			}
		case reflect.Interface:
			if end := base + t.Size(); end > maxEnd {
				maxEnd = end
			}
		case reflect.Struct:
			for i := range t.NumField() {
				f := t.Field(i)
				walk(f.Type, base+f.Offset)
			}
		case reflect.Array:
			for i := range t.Len() {
				walk(t.Elem(), base+uintptr(i)*t.Elem().Size())
			}
		}
	}
	walk(reflect.TypeFor[cstyle](), 0)
	return maxEnd
}

func TestCstylePtrdataAndLayMetaSize(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("size assertions target 64-bit platforms")
	}
	if got := unsafe.Sizeof(layMeta{}); got != 64 {
		t.Errorf("sizeof(layMeta) = %d, want 64", got)
	}
	if got := unsafe.Sizeof(cstyle{}); got != 856 {
		t.Errorf("sizeof(cstyle) = %d, want 856", got)
	}
	if got := cstylePtrData(); got != 240 {
		t.Errorf("ptrdata(cstyle) = %d, want 240", got)
	}
}

// TestPingSlotGenWrapNoLeak verifies that long-running single-layer Dynamic and
// layered BindEval animations stay bounded in styleTable.list across multiple
// styleGenMask generation wraps without leaking slots or aliasing stale pair or
// resolved-state cache entries.
func TestPingSlotGenWrapNoLeak(t *testing.T) {
	const frames = 2*(styleGenMask+1) + 128

	t.Run("dynamic_single_layer", func(t *testing.T) {
		frame := NewSignal(0)
		var box, hoverBox Element
		tt := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				box = Box().Style(style.Dynamic(func() style.Attr {
					f := frame.Get()
					w := float32(24)
					if f > styleGenMask*2+10 {
						// After generation wraps, mutate a layout unit (Width)
						// to verify no stale paint-only entry from t.pairs aliases.
						w = float32(30 + f%10)
					}
					return style.Of(
						style.Position(style.Absolute),
						style.Left(float32(10+f%50)),
						style.Top(float32(20+f%40)),
						style.Width(w), style.Height(24),
						style.Background(style.RGB(uint8(f%255), 80, 120)),
					)
				}))
				hoverBox = Box().Style(style.Dynamic(func() style.Attr {
					f := frame.Get()
					return style.Of(
						style.Position(style.Absolute),
						style.Left(100), style.Top(100),
						style.Width(40), style.Height(20),
						style.Background(style.RGB(uint8(f%255), 10, 10)),
						style.Hover(style.Background(style.RGB(10, uint8((f+50)%255), 10))),
					)
				}))
			})
		}, 300, 300)
		defer tt.Close()
		tt.e.insp = nil // enable ping-pong slots (as in production windows)

		for i := 1; i <= 4; i++ {
			frame.Set(i)
			tt.Frame()
		}
		// Populate t.resolved for hoverBox before generation wraps, then unhover.
		hb := hoverBox.LayoutBounds()
		tt.MoveTo(Point{hb.X + 5, hb.Y + 5})
		tt.Frame()
		if got := tt.e.style(hoverBox.node()).Background; got != style.RGB(10, 54, 10) {
			t.Fatalf("before gen wrap hover bg = %v, want (10,54,10)", got)
		}
		tt.MoveTo(Point{0, 0})
		tt.Frame()

		baseSlots := len(tt.e.styles.list)
		baseSweeps := tt.e.styles.sweeps

		for i := 5; i <= frames; i++ {
			frame.Set(i)
			tt.Frame()
		}
		if got := len(tt.e.styles.list); got != baseSlots {
			t.Fatalf("styleTable.list leaked over %d frames: got %d slots, want %d", frames, got, baseSlots)
		}
		if tt.e.styles.sweeps != baseSweeps {
			t.Fatalf("unexpected sweeps during ping-pong animation: got %d, want %d", tt.e.styles.sweeps, baseSweeps)
		}
		wantW := float32(30 + frames%10)
		if got := box.LayoutBounds().W; got != wantW {
			t.Fatalf("after gen wrap, box width = %v, want %v", got, wantW)
		}
		if got := tt.e.style(box.node()).Background; got != style.RGB(uint8(frames%255), 80, 120) {
			t.Fatalf("after gen wrap, box bg = %v", got)
		}
		// Hover hoverBox after gen wrap to confirm t.resolved did not serve stale state.
		tt.MoveTo(Point{hb.X + 5, hb.Y + 5})
		tt.Frame()
		wantHover := style.RGB(10, uint8((frames+50)%255), 10)
		if got := tt.e.style(hoverBox.node()).Background; got != wantHover {
			t.Fatalf("after gen wrap hover bg = %v, want %v", got, wantHover)
		}
	})

	t.Run("layered_bind_eval", func(t *testing.T) {
		frame := NewSignal(0)
		var box Element
		tt := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				box = Box().Style(
					style.Position(style.Absolute),
					style.Width(24), style.Height(24),
					style.Left(func() float32 { return float32(8 + frame.Get()%40) }),
					style.Top(func() float32 { return float32(12 + frame.Get()%30) }),
					style.Background(func() style.Color { return style.RGB(uint8(frame.Get()%255), 90, 140) }),
				)
			})
		}, 300, 300)
		defer tt.Close()
		tt.e.insp = nil

		for i := 1; i <= 4; i++ {
			frame.Set(i)
			tt.Frame()
		}
		baseSlots := len(tt.e.styles.list)
		baseSweeps := tt.e.styles.sweeps

		for i := 5; i <= frames; i++ {
			frame.Set(i)
			tt.Frame()
		}
		if got := len(tt.e.styles.list); got != baseSlots {
			t.Fatalf("layered styleTable.list leaked over %d frames: got %d slots, want %d", frames, got, baseSlots)
		}
		if tt.e.styles.sweeps != baseSweeps {
			t.Fatalf("unexpected sweeps during layered ping-pong: got %d, want %d", tt.e.styles.sweeps, baseSweeps)
		}
		if got := box.LayoutBounds().X; got != float32(8+frames%40) {
			t.Fatalf("after gen wrap, layered box X = %v, want %v", got, float32(8+frames%40))
		}
		if got := tt.e.style(box.node()).Background; got != style.RGB(uint8(frames%255), 90, 140) {
			t.Fatalf("after gen wrap, layered box bg = %v", got)
		}
	})
}

// TestDiffToDirtyMatchesStyleDiff mechanically checks that diffToDirty
// produces the exact same dirty bits as styleDiff for every non-state unit
// when both styles have the same set mask.
func TestDiffToDirtyMatchesStyleDiff(t *testing.T) {
	ty := reflect.TypeFor[cstyle]()
	for u := range uint(sa.NUnits) {
		if sa.IsState(u) {
			continue
		}
		un := sa.Units[u]
		var a, b cstyle
		sa.Mark(a.p(), u)
		sa.Mark(b.p(), u)
		switch un.Kind {
		case sa.UnitBytes:
			// Mutate the exact unit bytes directly so sub-units (Edges sides,
			// Transform components) always mutate their own offset.
			dst := unsafe.Slice((*byte)(unsafe.Add(b.p(), uintptr(un.Off))), un.Size)
			dst[0] = 1
			if un.Size >= 4 {
				// Valid non-NaN float32 (1.0000001) whose low byte is also 1 (true for bool/Flags).
				v := uint32(0x3f800001)
				*(*[4]byte)(unsafe.Add(b.p(), uintptr(un.Off))) = *(*[4]byte)(unsafe.Pointer(&v))
			}
		default:
			mutated := false
			for i := range ty.NumField() {
				f := ty.Field(i)
				if uintptr(un.Off) >= f.Offset && uintptr(un.Off) < f.Offset+f.Type.Size() {
					v := reflect.NewAt(f.Type, unsafe.Add(b.p(), f.Offset)).Elem()
					mutated = poke(v, f.Name)
					break
				}
			}
			if !mutated {
				t.Fatalf("could not poke unit %d (%s)", u, sa.UnitNames[u])
			}
		}
		diff := sa.DiffSetUnits(a.p(), b.p())
		if diff == ([sa.MaskWords]uint64{}) {
			t.Fatalf("poked unit %d (%s) produced empty DiffSetUnits", u, sa.UnitNames[u])
		}
		want := styleDiff(&a, &b)
		got := diffToDirty(diff)
		if got != want {
			t.Errorf("unit %d (%s): diffToDirty=%#x, styleDiff=%#x", u, sa.UnitNames[u], got, want)
		}
	}
}

func TestZeroClosureUIBindings(t *testing.T) {
	var elText, elTip, elBtn Element
	show := NewSignal(true)
	txt := NewSignal("hello")
	flag := NewSignal(false)

	tt := NewTester(func() {
		Column().Children(func() {
			elText = Text(txt)
			elTip = Box().Tooltip("static tip")
			elBtn = Button("ok").Label(txt).Disabled(flag).Hidden(flag).Checked(flag).Invalid(flag)
			Show(show, func() {
				Text("shown branch")
			})
		})
	}, 300, 300)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("shown branch") {
		t.Fatalf("expected shown branch, got %v", tt.Texts())
	}

	// Static Tooltip allocates 0 times.
	if allocs := testing.AllocsPerRun(50, func() { elTip.Tooltip("static tip") }); allocs != 0 {
		t.Fatalf("static Element.Tooltip allocated %v times, want 0", allocs)
	}

	// Warm up both states (intern disabled/checked resolved styles once).
	for i := range 4 {
		reactive.Batch(func() {
			if i%2 == 0 {
				txt.Set("world")
			} else {
				txt.Set("hello")
			}
			flag.Set(i%2 == 0)
		})
	}
	// Reactive bindings allocate 0 on steady-state updates (without closure churn).
	toggle := false
	allocs := testing.AllocsPerRun(50, func() {
		toggle = !toggle
		reactive.Batch(func() {
			if toggle {
				txt.Set("world")
			} else {
				txt.Set("hello")
			}
			flag.Set(toggle)
		})
	})
	if allocs != 0 {
		t.Fatalf("steady-state Text/Label/Disabled/Hidden/Checked/Invalid allocated %v times, want 0", allocs)
	}
	show.Set(false)
	tt.Frame()
	if tt.HasText("shown branch") {
		t.Fatalf("Show(false) kept branch text: %v", tt.Texts())
	}
	_ = elText
	_ = elBtn
}
