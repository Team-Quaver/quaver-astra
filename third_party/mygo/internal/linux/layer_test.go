//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestOverlayWindow makes a layer surface of a frameless window above
// others and out of the taskbar, and of no window with a frame, a parent or
// a role of its own.
func TestOverlayWindow(t *testing.T) {
	overlay := func() platform.WindowOptions {
		return platform.WindowOptions{AlwaysOnTop: true, SkipTaskbar: true, Frameless: true}
	}
	if o := overlay(); !overlayWindow(&o) {
		t.Error("a frameless always-on-top window out of the taskbar is no overlay")
	}
	for name, change := range map[string]func(*platform.WindowOptions){
		"not on top":     func(o *platform.WindowOptions) { o.AlwaysOnTop = false },
		"in the taskbar": func(o *platform.WindowOptions) { o.SkipTaskbar = false },
		"with a frame":   func(o *platform.WindowOptions) { o.Frameless = false },
		"a panel":        func(o *platform.WindowOptions) { o.Panel = true },
		"a flyout":       func(o *platform.WindowOptions) { o.Flyout = &platform.Flyout{} },
		"a child":        func(o *platform.WindowOptions) { o.Parent = &window{} },
	} {
		o := overlay()
		change(&o)
		if overlayWindow(&o) {
			t.Errorf("%s: an overlay", name)
		}
	}
}

// TestLayerMode asks for the keyboard of a layer surface alone as Show
// shows a panel, on demand for an overlay, and, as ShowInactive shows one,
// for none on KWin until the first press, which activates a surface on
// demand as it maps, but on demand elsewhere, where only a press on a
// surface already on demand gives it the keyboard.
func TestLayerMode(t *testing.T) {
	for _, c := range []struct {
		focusable, take, overlay, old, kwin bool
		mode                                int32
		waits                               bool
	}{
		{focusable: true, take: true, mode: keyboardExclusive},
		{focusable: true, take: true, kwin: true, mode: keyboardExclusive},
		{focusable: true, take: true, overlay: true, mode: keyboardOnDemand},
		{focusable: true, take: true, overlay: true, kwin: true, mode: keyboardOnDemand},
		{focusable: true, mode: keyboardOnDemand},
		{focusable: true, overlay: true, mode: keyboardOnDemand},
		{focusable: true, kwin: true, mode: keyboardNone, waits: true},
		{focusable: true, overlay: true, kwin: true, mode: keyboardNone, waits: true},
		// Before gtk-layer-shell 0.6: interactive or not.
		{focusable: true, take: true, old: true, mode: keyboardExclusive},
		{focusable: true, old: true, mode: keyboardNone, waits: true},
		{focusable: true, old: true, kwin: true, mode: keyboardNone, waits: true},
		{focusable: true, take: true, overlay: true, old: true, mode: keyboardNone},
		{focusable: true, overlay: true, old: true, mode: keyboardNone},
		// Non-focusable layer surfaces never request the keyboard.
		{focusable: false, take: true, mode: keyboardNone},
		{focusable: false, take: true, overlay: true, mode: keyboardNone},
		{focusable: false, take: true, kwin: true, mode: keyboardNone},
		{focusable: false, take: true, old: true, mode: keyboardNone},
		{focusable: false, overlay: true, kwin: true, mode: keyboardNone},
	} {
		mode, waits := layerMode(c.focusable, c.take, c.overlay, c.old, c.kwin)
		if mode != c.mode || waits != c.waits {
			t.Errorf("layerMode(focusable %v, take %v, overlay %v, old %v, kwin %v) = %d, %v, want %d, %v", c.focusable, c.take, c.overlay, c.old, c.kwin, mode, waits, c.mode, c.waits)
		}
	}
}

// TestLayerBlurMode drops an active layer surface to keyboardNone and waits
// to restore keyboardOnDemand on non-KWin compositors (so both exclusive and
// click-focused on-demand surfaces release focus and stay single-click
// focusable), drops to keyboardNone waiting for the next press on KWin and
// older gtk-layer-shell, and leaves non-focusable surfaces keyboardNone.
func TestLayerBlurMode(t *testing.T) {
	for _, c := range []struct {
		focusable, active, overlay, old, kwin bool
		mode                                  int32
		waits, restore                        bool
	}{
		// Non-KWin, modern gtk4-layer-shell:
		{focusable: true, active: true, mode: keyboardNone, restore: true},
		{focusable: true, active: true, overlay: true, mode: keyboardNone, restore: true},
		{focusable: true, active: false, mode: keyboardOnDemand},
		{focusable: true, active: false, overlay: true, mode: keyboardOnDemand},
		// KWin: drop to keyboardNone and wait for the next press (which
		// switches to keyboardOnDemand, activating the surface immediately).
		{focusable: true, active: true, kwin: true, mode: keyboardNone, waits: true},
		{focusable: true, active: false, kwin: true, mode: keyboardNone, waits: true},
		{focusable: true, active: true, overlay: true, kwin: true, mode: keyboardNone, waits: true},
		{focusable: true, active: false, overlay: true, kwin: true, mode: keyboardNone, waits: true},
		// Before gtk-layer-shell 0.6: panels drop interactivity and wait
		// for the next press; overlays stay non-interactive.
		{focusable: true, active: true, old: true, mode: keyboardNone, waits: true},
		{focusable: true, active: false, old: true, mode: keyboardNone, waits: true},
		{focusable: true, active: true, old: true, kwin: true, mode: keyboardNone, waits: true},
		{focusable: true, active: true, overlay: true, old: true, mode: keyboardNone},
		{focusable: true, active: false, overlay: true, old: true, mode: keyboardNone},
		// Non-focusable surfaces never take keyboard focus.
		{focusable: false, active: true, mode: keyboardNone},
		{focusable: false, active: false, mode: keyboardNone},
		{focusable: false, active: true, kwin: true, mode: keyboardNone},
		{focusable: false, active: true, old: true, mode: keyboardNone},
		{focusable: false, active: true, overlay: true, mode: keyboardNone},
	} {
		mode, waits, restore := layerBlurMode(c.focusable, c.active, c.overlay, c.old, c.kwin)
		if mode != c.mode || waits != c.waits || restore != c.restore {
			t.Errorf("layerBlurMode(focusable %v, active %v, overlay %v, old %v, kwin %v) = (%d, %v, %v), want (%d, %v, %v)",
				c.focusable, c.active, c.overlay, c.old, c.kwin, mode, waits, restore, c.mode, c.waits, c.restore)
		}
	}
}

func TestLayerBlurFlow(t *testing.T) {
	savedMode := gtkLayerSetKeyboardMode
	savedInter := gtkLayerSetKeyboardInteractivity
	savedMapped := gtkWidgetGetMapped
	savedActive := gtkWindowIsActive
	savedVisible := gtkWidgetSetVisible
	t.Cleanup(func() {
		gtkLayerSetKeyboardMode = savedMode
		gtkLayerSetKeyboardInteractivity = savedInter
		gtkWidgetGetMapped = savedMapped
		gtkWindowIsActive = savedActive
		gtkWidgetSetVisible = savedVisible
	})

	var modes []int32
	var mapped, active bool
	gtkLayerSetKeyboardMode = func(_ ptr, mode int32) { modes = append(modes, mode) }
	gtkLayerSetKeyboardInteractivity = nil
	gtkWidgetGetMapped = func(_ ptr) bool { return mapped }
	gtkWindowIsActive = func(_ ptr) bool { return active }
	gtkWidgetSetVisible = func(_ ptr, v bool) { mapped = v }

	t.Run("non-KWin active panel blurs to none then restores on-demand on leave", func(t *testing.T) {
		modes = nil
		mapped, active = true, true
		w := &window{
			b:     &Backend{},
			win:   1,
			layer: true,
			opts:  &platform.WindowOptions{Focusable: true, Panel: true},
		}

		// First blur while active (from exclusive): drops to none, waits for leave.
		w.Blur()
		if len(modes) != 1 || modes[0] != keyboardNone || !w.layerRestore || w.layerWaits {
			t.Fatalf("after blur1: modes=%v layerRestore=%v layerWaits=%v", modes, w.layerRestore, w.layerWaits)
		}
		// Compositor sends keyboard leave -> cbActive calls layerBlurred.
		active = false
		w.layerBlurred()
		if len(modes) != 2 || modes[1] != keyboardOnDemand || w.layerRestore {
			t.Fatalf("after leave1: modes=%v layerRestore=%v", modes, w.layerRestore)
		}

		// User clicks panel: compositor focuses it while still keyboardOnDemand.
		// Second blur must still drop to none and restore on-demand on leave.
		active = true
		w.Blur()
		if len(modes) != 3 || modes[2] != keyboardNone || !w.layerRestore {
			t.Fatalf("after blur2: modes=%v layerRestore=%v", modes, w.layerRestore)
		}
		active = false
		w.layerBlurred()
		if len(modes) != 4 || modes[3] != keyboardOnDemand || w.layerRestore {
			t.Fatalf("after leave2: modes=%v layerRestore=%v", modes, w.layerRestore)
		}
	})

	t.Run("non-KWin Focus or Hide cancels pending restore", func(t *testing.T) {
		modes = nil
		mapped, active = true, true
		w := &window{
			b:     &Backend{},
			win:   2,
			layer: true,
			opts:  &platform.WindowOptions{Focusable: true, Panel: true},
		}

		w.Blur()
		w.layerKeyboard(true) // Focus/Show before keyboard leave arrives
		if w.layerRestore || len(modes) != 2 || modes[1] != keyboardExclusive {
			t.Fatalf("after focus: modes=%v layerRestore=%v", modes, w.layerRestore)
		}
		// Stale keyboard leave must not overwrite keyboardExclusive.
		w.layerBlurred()
		if len(modes) != 2 {
			t.Fatalf("stale leave changed mode: modes=%v", modes)
		}

		// Hide clears layerRestore too.
		w.Blur()
		if !w.layerRestore {
			t.Fatal("expected layerRestore after blur")
		}
		w.Hide()
		if w.layerRestore {
			t.Fatal("Hide left layerRestore set")
		}
		w.layerBlurred()
		if len(modes) != 3 {
			t.Fatalf("leave after Hide changed mode: modes=%v", modes)
		}
	})

	t.Run("KWin blurs to none and restores on-demand on press", func(t *testing.T) {
		modes = nil
		mapped, active = true, true
		w := &window{
			b:     &Backend{onKWin: true},
			win:   3,
			layer: true,
			opts:  &platform.WindowOptions{Focusable: true, Panel: true},
		}

		w.Blur()
		if len(modes) != 1 || modes[0] != keyboardNone || !w.layerWaits || w.layerRestore {
			t.Fatalf("after KWin blur: modes=%v layerWaits=%v layerRestore=%v", modes, w.layerWaits, w.layerRestore)
		}
		// Keyboard leave must not switch KWin to on-demand (KWin activates on it).
		active = false
		w.layerBlurred()
		if len(modes) != 1 || !w.layerWaits {
			t.Fatalf("after KWin leave: modes=%v layerWaits=%v", modes, w.layerWaits)
		}
		// Press restores on-demand so KWin activates the surface on the click.
		w.layerPressed()
		if len(modes) != 2 || modes[1] != keyboardOnDemand || w.layerWaits {
			t.Fatalf("after KWin press: modes=%v layerWaits=%v", modes, w.layerWaits)
		}
	})

	t.Run("DisableFocus and non-layer windows ignore Blur", func(t *testing.T) {
		modes = nil
		mapped, active = true, true
		noFocus := &window{
			b:     &Backend{},
			win:   4,
			layer: true,
			opts:  &platform.WindowOptions{Focusable: false, Panel: true},
		}
		noFocus.Blur()
		if len(modes) != 0 || noFocus.layerWaits || noFocus.layerRestore {
			t.Fatalf("DisableFocus Blur modified layer mode: modes=%v waits=%v restore=%v", modes, noFocus.layerWaits, noFocus.layerRestore)
		}

		normal := &window{
			b:     &Backend{},
			win:   5,
			layer: false,
			opts:  &platform.WindowOptions{Focusable: true},
		}
		normal.Blur()
		if len(modes) != 0 {
			t.Fatalf("non-layer Blur modified layer mode: modes=%v", modes)
		}
	})

	t.Run("old gtk-layer-shell drops interactivity and restores panel on press", func(t *testing.T) {
		var inter []bool
		gtkLayerSetKeyboardMode = nil
		gtkLayerSetKeyboardInteractivity = func(_ ptr, v bool) { inter = append(inter, v) }
		mapped, active = true, true

		panel := &window{
			b:     &Backend{},
			win:   6,
			layer: true,
			opts:  &platform.WindowOptions{Focusable: true, Panel: true},
		}
		panel.Blur()
		if len(inter) != 1 || inter[0] || !panel.layerWaits || panel.layerRestore {
			t.Fatalf("old panel blur: inter=%v waits=%v restore=%v", inter, panel.layerWaits, panel.layerRestore)
		}
		panel.layerPressed()
		if len(inter) != 2 || !inter[1] || panel.layerWaits {
			t.Fatalf("old panel press: inter=%v waits=%v", inter, panel.layerWaits)
		}

		inter = nil
		overlay := &window{
			b:       &Backend{},
			win:     7,
			layer:   true,
			overlay: true,
			opts:    &platform.WindowOptions{Focusable: true},
		}
		overlay.Blur()
		if len(inter) != 1 || inter[0] || overlay.layerWaits || overlay.layerRestore {
			t.Fatalf("old overlay blur: inter=%v waits=%v restore=%v", inter, overlay.layerWaits, overlay.layerRestore)
		}
	})
}

// TestLayerResize stops the edges of a layer surface that the pointer
// resizes at the work area's, as window managers stop a toplevel's, keeps
// the opposite edges where they were, shrinks no edge that was past the
// work area's already, and lets the window's minimum size win.
func TestLayerResize(t *testing.T) {
	area := platform.Rect{X: 0, Y: 0, Width: 1920, Height: 1036}
	free := func(width, height int32) (int32, int32) { return width, height }
	least := func(width, height int32) (int32, int32) { return max(width, 100), max(height, 100) }
	start := platform.Rect{X: 200, Y: 200, Width: 400, Height: 300}
	const (
		northWest, north, east, south, southEast = 0, 1, 4, 6, 7
	)
	for _, c := range []struct {
		name      string
		start     platform.Rect
		edge      int32
		dx, dy    int
		area      platform.Rect
		constrain func(int32, int32) (int32, int32)
		want      platform.Rect
	}{
		{"inside", start, southEast, 50, 60, area, free, platform.Rect{X: 200, Y: 200, Width: 450, Height: 360}},
		{"bottom edge past the work area", start, south, 0, 879, area, free, platform.Rect{X: 200, Y: 200, Width: 400, Height: 836}},
		{"top-left corner past the screen's", start, northWest, -205, -205, area, free, platform.Rect{X: 0, Y: 0, Width: 600, Height: 500}},
		{"right edge past the work area", start, east, 2000, 0, area, free, platform.Rect{X: 200, Y: 200, Width: 1720, Height: 300}},
		{"another output", platform.Rect{X: 2120, Y: 200, Width: 400, Height: 300}, east, 2000, 0, platform.Rect{X: 1920, Width: 1280, Height: 1024}, free, platform.Rect{X: 2120, Y: 200, Width: 1080, Height: 300}},
		{"past the edge already", platform.Rect{X: 200, Y: 900, Width: 400, Height: 300}, south, 0, 50, area, free, platform.Rect{X: 200, Y: 900, Width: 400, Height: 300}},
		{"shrinking past the edge", platform.Rect{X: 200, Y: 900, Width: 400, Height: 300}, south, 0, -50, area, free, platform.Rect{X: 200, Y: 900, Width: 400, Height: 250}},
		{"minimum size", start, north, 0, 500, area, least, platform.Rect{X: 200, Y: 400, Width: 400, Height: 100}},
		{"no work area", start, south, 0, 2000, platform.Rect{}, free, platform.Rect{X: 200, Y: 200, Width: 400, Height: 2300}},
	} {
		if got := layerResize(c.start, c.edge, c.dx, c.dy, c.area, c.constrain); got != c.want {
			t.Errorf("%s: layerResize = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestClampPointToRects(t *testing.T) {
	single := []platform.Rect{{X: 0, Y: 0, Width: 1280, Height: 720}}
	dual := []platform.Rect{
		{X: 0, Y: 0, Width: 1920, Height: 1080},
		{X: 1920, Y: 0, Width: 1280, Height: 720},
	}
	for _, tc := range []struct {
		name         string
		x, y         float64
		rects        []platform.Rect
		wantX, wantY float64
	}{
		{"inside single", 580, 166, single, 580, 166},
		{"past left edge", -350, 166, single, 0, 166},
		{"past bottom right", 1500, 900, single, 1280, 720},
		{"across dual seam", 2000, 200, dual, 2000, 200},
		{"below shorter right monitor", 2500, 900, dual, 2500, 720},
		{"empty rects", -100, -50, nil, -100, -50},
		{"zero-size rects", -100, -50, []platform.Rect{{Width: 0, Height: 0}}, -100, -50},
	} {
		gotX, gotY := clampPointToRects(tc.x, tc.y, tc.rects)
		if gotX != tc.wantX || gotY != tc.wantY {
			t.Errorf("%s: clampPointToRects(%v, %v) = (%v, %v), want (%v, %v)",
				tc.name, tc.x, tc.y, gotX, gotY, tc.wantX, tc.wantY)
		}
	}
}

// TestLayerMoveRelative verifies dragging and edge-resizing a layer surface
// with zwp_relative_pointer_v1 deltas (including Sway's initial-origin
// wl_pointer.motion coordinates, screen-edge clamping, fractional deltas, and
// the surface-local fallback without relative motion).
func TestLayerMoveRelative(t *testing.T) {
	free := func(w, h int32) (int32, int32) { return w, h }
	mon := []platform.Rect{{X: 0, Y: 0, Width: 1280, Height: 720}}
	start := platform.Rect{X: 480, Y: 140, Width: 360, Height: 260}

	t.Run("rightward drag matches cumulative relative motion", func(t *testing.T) {
		// Press at local (100, 26); threshold crossed at +4+10 = +14 -> x=494.
		m := &layerMove{
			edge:     -1,
			start:    start,
			monitors: mon,
			pressX:   float64(start.X) + 100,
			pressY:   float64(start.Y) + 26,
			cursorX:  float64(start.X) + 114,
			cursorY:  float64(start.Y) + 26,
		}
		now := m.bounds(14, 0, free)
		if now.X != 494 {
			t.Fatalf("after threshold: X = %d, want 494", now.X)
		}
		steps := []struct {
			relDX     float64
			swayLocal float64
			wantX     int
		}{
			{21, 135, 515},
			{33, 168, 548},
			{28, 196, 576},
		}
		for _, st := range steps {
			now = m.advanceRelative(st.relDX, 0, free)
			if now.X != st.wantX {
				t.Errorf("after relDX=%v: X = %d, want %d", st.relDX, now.X, st.wantX)
			}
			// Subsequent Sway wl_pointer.motion with initial-origin local coords must be ignored.
			if got, ok := m.advanceLocal(now, 100, 26, st.swayLocal, 26, free); ok || got != now {
				t.Errorf("advanceLocal after relative motion returned (%v, %v), want (%v, false)", got, ok, now)
			}
		}
	})

	t.Run("leftward drag matches cumulative relative motion", func(t *testing.T) {
		m := &layerMove{
			edge:     -1,
			start:    start,
			monitors: mon,
			pressX:   float64(start.X) + 100,
			pressY:   float64(start.Y) + 26,
			cursorX:  float64(start.X) + 86, // -14
			cursorY:  float64(start.Y) + 26,
		}
		now := m.bounds(-14, 0, free)
		if now.X != 466 {
			t.Fatalf("after threshold: X = %d, want 466", now.X)
		}
		for _, tc := range []struct {
			dx    float64
			wantX int
		}{{-21, 445}, {-33, 412}, {-28, 384}} {
			now = m.advanceRelative(tc.dx, 0, free)
			if now.X != tc.wantX {
				t.Errorf("after dx=%v: X = %d, want %d", tc.dx, now.X, tc.wantX)
			}
		}
	})

	t.Run("screen edge clamping prevents drift", func(t *testing.T) {
		m := &layerMove{
			edge:     -1,
			start:    start,
			monitors: mon,
			pressX:   float64(start.X) + 100, // 580
			pressY:   float64(start.Y) + 26,
			cursorX:  float64(start.X) + 100,
			cursorY:  float64(start.Y) + 26,
		}
		if r := m.advanceRelative(-10, 0, free); r.X != 470 {
			t.Fatalf("after -10: X = %d, want 470", r.X)
		}
		// Pushing -800 hits left monitor edge x=0 (cursor clamped from -230 to 0 -> panel at -100).
		if r := m.advanceRelative(-800, 0, free); r.X != -100 {
			t.Fatalf("at left edge: X = %d, want -100", r.X)
		}
		// Pushing further left while clamped must not drift panel further off-screen.
		if r := m.advanceRelative(-200, 0, free); r.X != -100 {
			t.Fatalf("pushing at edge: X = %d, want -100", r.X)
		}
		// Moving back right +50 immediately tracks cursor from x=0 to x=50.
		if r := m.advanceRelative(50, 0, free); r.X != -50 {
			t.Fatalf("leaving edge +50: X = %d, want -50", r.X)
		}
	})

	t.Run("fractional relative deltas accumulate without drift", func(t *testing.T) {
		m := &layerMove{
			edge:     -1,
			start:    start,
			monitors: mon,
			pressX:   float64(start.X) + 100,
			pressY:   float64(start.Y) + 26,
			cursorX:  float64(start.X) + 100,
			cursorY:  float64(start.Y) + 26,
		}
		var r platform.Rect
		for range 5 {
			r = m.advanceRelative(0.4, 0, free)
		}
		if r.X != 482 {
			t.Errorf("5 * 0.4 px: X = %d, want 482", r.X)
		}
	})

	t.Run("west edge resize does not double count", func(t *testing.T) {
		const west = 3
		m := &layerMove{
			edge:     west,
			start:    start,
			area:     mon[0],
			monitors: mon,
			pressX:   float64(start.X) + 2,
			pressY:   float64(start.Y) + 60,
			cursorX:  float64(start.X) + 2,
			cursorY:  float64(start.Y) + 60,
		}
		for _, tc := range []struct {
			dx    float64
			wantX int
			wantW int
		}{
			{-10, 470, 370},
			{-20, 450, 390},
			{-30, 420, 420},
		} {
			r := m.advanceRelative(tc.dx, 0, free)
			if r.X != tc.wantX || r.Width != tc.wantW {
				t.Errorf("after dx=%v: got X=%d W=%d, want X=%d W=%d", tc.dx, r.X, r.Width, tc.wantX, tc.wantW)
			}
		}
	})

	t.Run("fallback without relative motion for surface-rebasing compositors", func(t *testing.T) {
		m := &layerMove{
			edge:     -1,
			start:    start,
			monitors: mon,
			pressX:   float64(start.X) + 100,
			pressY:   float64(start.Y) + 26,
			cursorX:  float64(start.X) + 114,
			cursorY:  float64(start.Y) + 26,
		}
		now := m.bounds(14, 0, free) // X = 494
		// On Hyprland/KWin/labwc, after set_margin(494), moving pointer +21 (to global 615)
		// reports surface-local x = 615 - 494 = 121.
		got, ok := m.advanceLocal(now, 100, 26, 121, 26, free)
		if !ok || got.X != 515 {
			t.Errorf("fallback step 1: got (%v, %v), want X=515, true", got, ok)
		}
		now = got
		// Next +33 (global 648) -> surface-local x = 648 - 515 = 133.
		got, ok = m.advanceLocal(now, 100, 26, 133, 26, free)
		if !ok || got.X != 548 {
			t.Errorf("fallback step 2: got (%v, %v), want X=548, true", got, ok)
		}
	})
}
