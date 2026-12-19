//go:build js

package web

import (
	"errors"
	"image"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"syscall/js"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestKeyOf(t *testing.T) {
	for _, tc := range []struct {
		key, code string
		want      platform.Key
	}{
		{"a", "KeyA", platform.KeyA},
		{"A", "KeyA", platform.KeyA},
		// Letters follow the layout: the key typing a z on a German
		// keyboard is Z, where QWERTY has Y.
		{"z", "KeyY", platform.KeyZ},
		// Shifted and composed characters go by the key.
		{"!", "Digit1", platform.Key1},
		{"å", "KeyA", platform.KeyA},
		{"ß", "Minus", platform.KeyMinus},
		{" ", "Space", platform.KeySpace},
		{"Enter", "Enter", platform.KeyEnter},
		{"ArrowLeft", "ArrowLeft", platform.KeyLeft},
		{"F12", "F12", platform.KeyF12},
		{"BrowserBack", "BrowserBack", platform.KeyBack},
		{"Unidentified", "", platform.KeyUnknown},
	} {
		if got := keyOf(tc.key, tc.code); got != tc.want {
			t.Errorf("keyOf(%q, %q) = %v, want %v", tc.key, tc.code, got, tc.want)
		}
	}
}

func TestCodeKey(t *testing.T) {
	// The key by position, whatever the layout types: ы is on S.
	for code, want := range map[string]platform.Key{
		"KeyS": platform.KeyS, "Digit1": platform.Key1, "Semicolon": platform.KeySemicolon,
		"IntlBackslash": platform.KeyUnknown, "": platform.KeyUnknown,
	} {
		if got := codeKey(code); got != want {
			t.Errorf("codeKey(%q) = %v, want %v", code, got, want)
		}
	}
}

func TestAccelText(t *testing.T) {
	for _, tc := range []struct {
		accel string
		mac   bool
		want  string
	}{
		{"CmdOrCtrl+C", true, "⌘C"},
		{"CmdOrCtrl+C", false, "Ctrl+C"},
		{"CmdOrCtrl+Shift+z", true, "⌘⇧Z"},
		{"Alt+F4", false, "Alt+F4"},
		// Command comes as Control and Control as Super (mods).
		{"Ctrl+d", true, "⌘D"},
		{"Super+d", true, "⌃D"},
		{"Super+d", false, "Win+D"},
		{"", true, ""},
	} {
		if got := accelText(tc.accel, tc.mac); got != tc.want {
			t.Errorf("accelText(%q, %v) = %q, want %q", tc.accel, tc.mac, got, tc.want)
		}
	}
}

func TestButtonOf(t *testing.T) {
	// DOM: 0 primary, 1 middle, 2 secondary; MyGo: 0 primary, 1
	// secondary, 2 middle.
	for dom, want := range []int{0, 2, 1} {
		if got := buttonOf(dom); got != want {
			t.Errorf("buttonOf(%d) = %d, want %d", dom, got, want)
		}
	}
}

func TestUnpremul(t *testing.T) {
	for _, tc := range []struct{ c, a, want byte }{{128, 128, 255}, {64, 128, 128}, {0, 10, 0}, {200, 255, 200}} {
		if got := unpremul(tc.c, tc.a); got != tc.want {
			t.Errorf("unpremul(%d, %d) = %d, want %d", tc.c, tc.a, got, tc.want)
		}
	}
}

// TestDroppedFiles reads files dropped through os, as apps do with the
// paths of FileDrop, and leaves other paths to the fs object (Node's, in
// tests).
func TestDroppedFiles(t *testing.T) {
	installFiles()
	paths := drops.add([]string{"notes.txt", "notes.txt", "a/b.png"}, [][]byte{[]byte("hello"), []byte("again"), {1, 2, 3}})
	dir := path.Dir(paths[0])
	want := []string{dir + "/notes.txt", dir + "/2-notes.txt", dir + "/a_b.png"}
	if !slices.Equal(paths, want) {
		t.Fatalf("paths %v, want %v", paths, want)
	}
	for i, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil || len(b) == 0 {
			t.Fatalf("ReadFile(%s) = %q, %v", p, b, err)
		}
		if i == 0 && string(b) != "hello" {
			t.Errorf("ReadFile(%s) = %q", p, b)
		}
	}
	if st, err := os.Stat(paths[2]); err != nil || st.Size() != 3 || st.IsDir() {
		t.Errorf("Stat(%s) = %v, %v", paths[2], st, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Fatalf("ReadDir(%s) = %v, %v", dir, entries, err)
	}
	f, err := os.Open(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 3)
	if n, err := f.ReadAt(buf, 2); err != nil || string(buf[:n]) != "llo" {
		t.Errorf("ReadAt = %q, %v", buf[:n], err)
	}
	f.Close()
	if err := os.WriteFile(paths[0], []byte("x"), 0o644); err == nil {
		t.Error("a file dropped was written")
	}
	if _, err := os.ReadFile(dir + "/missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file: %v", err)
	}
	// Other paths are the fs object's.
	other := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(other, []byte("node"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(other); err != nil || string(b) != "node" {
		t.Errorf("ReadFile(%s) = %q, %v", other, b, err)
	}
	// The oldest drops go.
	for range keptDrops {
		drops.add([]string{"x"}, [][]byte{{0}})
	}
	if _, err := os.Stat(paths[0]); err == nil {
		t.Error("the files of the oldest drop stay")
	}
}

// TestWebViewAvailable: browsers have no system webview, so the call says
// so, and an app opens a window of native UI instead of one showing a page
// it could not show.
func TestWebViewAvailable(t *testing.T) {
	if New().WebViewAvailable() {
		t.Error("WebViewAvailable = true in a browser, which has no webview")
	}
}

func TestChord(t *testing.T) {
	// A DOM pointermove with button (DOM numbering) going down or up while
	// another is held, and buttons held after it.
	for _, tc := range []struct {
		button, buttons int
		kind            platform.SurfaceEventKind
		want            int
		ok              bool
	}{
		{-1, 1, 0, 0, false},                      // a move
		{2, 1 | 2, platform.PointerDown, 1, true}, // the secondary goes down while the primary is held
		{2, 1, platform.PointerUp, 1, true},       // and up
		{1, 2 | 4, platform.PointerDown, 2, true}, // the middle while the secondary is held
		{0, 4, platform.PointerUp, 0, true},       // the primary up while the middle is held
		{3, 1 | 8, 0, 0, false},                   // a side button
	} {
		kind, b, ok := chord(tc.button, tc.buttons)
		if ok != tc.ok || ok && (kind != tc.kind || b != tc.want) {
			t.Errorf("chord(%d, %d) = %v, %d, %v; want %v, %d, %v", tc.button, tc.buttons, kind, b, ok, tc.kind, tc.want, tc.ok)
		}
	}
}

func TestDevice(t *testing.T) {
	// A PointerEvent's pointerType and pressure, which browsers give a
	// mouse too, and an event of a browser without them.
	for _, tc := range []struct {
		props    map[string]any
		want     platform.PointerKind
		pressure float64
	}{
		{map[string]any{"pointerType": "mouse", "pressure": 0.5}, platform.PointerMouse, 0.5},
		{map[string]any{"pointerType": "pen", "pressure": 0.75}, platform.PointerPen, 0.75},
		{map[string]any{"pointerType": "touch", "pressure": 0}, platform.PointerTouch, 0},
		{map[string]any{}, platform.PointerMouse, 0},
	} {
		e := js.Global().Get("Object").New()
		for k, v := range tc.props {
			e.Set(k, v)
		}
		if k, p := device(e); k != tc.want || p != tc.pressure {
			t.Errorf("device(%v) = %d, %v; want %d, %v", tc.props, k, p, tc.want, tc.pressure)
		}
	}
}

func TestCoalescedPointerEvents(t *testing.T) {
	makeSample := func(time float64) js.Value {
		e := js.Global().Get("Object").New()
		e.Set("timeStamp", time)
		return e
	}
	samples := js.Global().Get("Array").New()
	samples.Call("push", makeSample(10.25), makeSample(10.5), makeSample(10.75))
	getSamples := js.FuncOf(func(js.Value, []js.Value) any { return samples })
	defer getSamples.Release()
	e := js.Global().Get("Object").New()
	e.Set("getCoalescedEvents", getSamples)

	got := coalescedPointerEvents(e)
	if !got.Truthy() || got.Length() != 3 {
		t.Fatalf("coalesced events = %v, want 3 samples", got)
	}
	for i, want := range []float64{10.25, 10.5, 10.75} {
		if time := got.Index(i).Get("timeStamp").Float(); time != want {
			t.Errorf("coalesced sample %d time = %v, want %v", i, time, want)
		}
	}
	if got := coalescedPointerEvents(js.Global().Get("Object").New()); got.Truthy() {
		t.Errorf("event without coalesced samples returned %v", got)
	}
}

func TestPointerSample(t *testing.T) {
	for _, tc := range []struct {
		props map[string]any
		want  platform.SurfaceEvent
	}{
		{map[string]any{"pointerType": "pen", "pressure": 0.75, "timeStamp": 10.25, "tiltX": -20, "tiltY": 15, "twist": 90},
			platform.SurfaceEvent{Kind: platform.PointerMove, Pointer: platform.PointerPen, Pressure: 0.75, Time: 10.25, TiltX: -20, TiltY: 15, Twist: 90}},
		{map[string]any{"pointerType": "mouse", "pressure": 0.5, "timeStamp": 11.5},
			platform.SurfaceEvent{Kind: platform.PointerMove, Pointer: platform.PointerMouse, Pressure: 0.5, Time: 11.5}},
		{map[string]any{}, platform.SurfaceEvent{Kind: platform.PointerMove}},
	} {
		e := js.Global().Get("Object").New()
		for key, value := range tc.props {
			e.Set(key, value)
		}
		got := pointerSample(platform.PointerMove, e)
		if got.Kind != tc.want.Kind || got.Pointer != tc.want.Pointer || got.Pressure != tc.want.Pressure ||
			got.Time != tc.want.Time || got.TiltX != tc.want.TiltX || got.TiltY != tc.want.TiltY || got.Twist != tc.want.Twist {
			t.Errorf("pointer sample = %+v, want %+v", got, tc.want)
		}
	}
}

func TestContact(t *testing.T) {
	// A PointerEvent's width and height, in CSS pixels: 1 by 1 where the
	// browser does not tell the contact, as for a mouse, and an event of a
	// browser without them (#1879).
	for _, tc := range []struct {
		props map[string]any
		w, h  float64
	}{
		{map[string]any{"width": 24.5, "height": 30}, 24.5, 30},
		{map[string]any{"width": 1, "height": 1}, 0, 0},
		{map[string]any{"width": 1, "height": 12}, 1, 12},
		{map[string]any{}, 0, 0},
	} {
		e := js.Global().Get("Object").New()
		for k, v := range tc.props {
			e.Set(k, v)
		}
		if w, h := contact(e); w != tc.w || h != tc.h {
			t.Errorf("contact(%v) = %v, %v; want %v, %v", tc.props, w, h, tc.w, tc.h)
		}
	}
}

func TestCursorNames(t *testing.T) {
	// Every cursor has its CSS name.
	for c := platform.CursorDefault; c <= platform.CursorNoDrop; c++ {
		if int(c) >= len(cursors) || cursors[c] == "" {
			t.Errorf("cursor %d has no CSS name", c)
		}
	}
	if cursors[platform.CursorProgress] != "progress" || cursors[platform.CursorNoDrop] != "no-drop" {
		t.Errorf("progress is %q, no-drop %q", cursors[platform.CursorProgress], cursors[platform.CursorNoDrop])
	}
}

type wheelTestHandler struct {
	platform.WindowHandler
	take   bool
	called bool
	event  platform.SurfaceEvent
}

func (h *wheelTestHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	h.called = true
	h.event = ev
	return h.take
}

func TestWheelPreventDefault(t *testing.T) {
	rectFn := js.FuncOf(func(js.Value, []js.Value) any {
		return map[string]any{"left": 10.0, "top": 20.0}
	})
	defer rectFn.Release()
	canvas := js.Global().Get("Object").New()
	canvas.Set("getBoundingClientRect", rectFn)

	for _, tc := range []struct {
		name        string
		props       map[string]any
		fullPage    bool
		take        bool
		wantCalled  bool
		wantKind    platform.SurfaceEventKind
		wantPrevent bool
	}{
		{
			name:        "scroll consumed",
			props:       map[string]any{"deltaX": 0.0, "deltaY": 40.0, "deltaMode": 0, "ctrlKey": false, "cancelable": true},
			take:        true,
			wantCalled:  true,
			wantKind:    platform.PointerScroll,
			wantPrevent: true,
		},
		{
			name:        "scroll unconsumed",
			props:       map[string]any{"deltaX": 0.0, "deltaY": 40.0, "deltaMode": 0, "ctrlKey": false, "cancelable": true},
			take:        false,
			wantCalled:  true,
			wantKind:    platform.PointerScroll,
			wantPrevent: false,
		},
		{
			name:        "non-cancelable scroll skipped",
			props:       map[string]any{"deltaX": 0.0, "deltaY": 40.0, "deltaMode": 0, "ctrlKey": false, "cancelable": false},
			take:        true,
			wantCalled:  false,
			wantPrevent: false,
		},
		{
			name:        "full page, scroll unconsumed",
			props:       map[string]any{"deltaX": 0.0, "deltaY": 40.0, "deltaMode": 0, "ctrlKey": false, "cancelable": true},
			fullPage:    true,
			take:        false,
			wantCalled:  true,
			wantKind:    platform.PointerScroll,
			wantPrevent: true,
		},
		{
			name:        "full page, non-cancelable scroll still delivered",
			props:       map[string]any{"deltaX": 0.0, "deltaY": 40.0, "deltaMode": 0, "ctrlKey": false, "cancelable": false},
			fullPage:    true,
			take:        true,
			wantCalled:  true,
			wantKind:    platform.PointerScroll,
			wantPrevent: true,
		},
		{
			name:        "pinch always prevented",
			props:       map[string]any{"deltaX": 0.0, "deltaY": -10.0, "deltaMode": 0, "ctrlKey": true, "cancelable": true},
			take:        false,
			wantCalled:  true,
			wantKind:    platform.PointerZoom,
			wantPrevent: true,
		},
		{
			name:        "ctrl pixel wheel with wheelDeltaY 120 prevented",
			props:       map[string]any{"deltaX": 0.0, "deltaY": -10.0, "deltaMode": 0, "wheelDeltaY": 120, "ctrlKey": true, "cancelable": true},
			take:        false,
			wantCalled:  true,
			wantKind:    platform.PointerScroll,
			wantPrevent: true,
		},
		{
			name:        "ctrl line wheel prevented",
			props:       map[string]any{"deltaX": 0.0, "deltaY": 3.0, "deltaMode": 1, "ctrlKey": true, "cancelable": true},
			take:        false,
			wantCalled:  true,
			wantKind:    platform.PointerScroll,
			wantPrevent: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &wheelTestHandler{take: tc.take}
			s := &surface{w: &window{b: &Backend{}, h: h, embedded: !tc.fullPage}, canvas: canvas, width: 400, height: 300}
			prevented := false
			preventFn := js.FuncOf(func(js.Value, []js.Value) any {
				prevented = true
				return nil
			})
			defer preventFn.Release()

			e := js.Global().Get("Object").New()
			e.Set("clientX", 50.0)
			e.Set("clientY", 60.0)
			e.Set("shiftKey", false)
			e.Set("altKey", false)
			e.Set("metaKey", false)
			e.Set("preventDefault", preventFn)
			for k, v := range tc.props {
				e.Set(k, v)
			}

			s.wheel(e)
			if h.called != tc.wantCalled {
				t.Errorf("called = %v, want %v", h.called, tc.wantCalled)
			}
			if tc.wantCalled && h.event.Kind != tc.wantKind {
				t.Errorf("kind = %v, want %v", h.event.Kind, tc.wantKind)
			}
			if prevented != tc.wantPrevent {
				t.Errorf("preventDefault = %v, want %v", prevented, tc.wantPrevent)
			}
		})
	}
}

// The backend of a browser says so, and answers the check an app makes with
// errors.Is to find out whether a call it can live without is worth making.
func TestErrorsAreUnsupported(t *testing.T) {
	var got error
	(&Backend{}).ShowNotification(&platform.Notification{ID: "1", Title: "Hi"}, func(err error) { got = err })
	if got == nil {
		t.Fatal("ShowNotification returned no error")
	}
	if !errors.Is(got, platform.ErrUnsupported) || !errors.Is(got, errors.ErrUnsupported) {
		t.Errorf("errors.Is(%v, ...) = false, want an unsupported error", got)
	}
	if want := "mygo: browsers do not support this"; got.Error() != want {
		t.Errorf("Error() = %q, want %q", got.Error(), want)
	}
}

// TestInputMode checks the textarea's inputmode, which chooses a phone's
// The textarea asks the browser to fill in what the focused input holds,
// as a one-time code from a message, and nothing while none takes text.
func TestAutocomplete(t *testing.T) {
	for _, tc := range []struct {
		state platform.TextInputState
		want  string
	}{
		{platform.TextInputState{}, "off"},
		{platform.TextInputState{Traits: platform.TextTraits{Autofill: platform.AutofillOneTimeCode}}, "off"},
		{platform.TextInputState{Active: true}, "off"},
		{platform.TextInputState{Active: true, Traits: platform.TextTraits{Autofill: platform.AutofillOneTimeCode}}, "one-time-code"},
		{platform.TextInputState{Active: true, Traits: platform.TextTraits{Autofill: platform.AutofillPassword}}, "current-password"},
		{platform.TextInputState{Active: true, Traits: platform.TextTraits{Autofill: platform.AutofillCreditCard}}, "cc-number"},
	} {
		if got := autocomplete(tc.state); got != tc.want {
			t.Errorf("autocomplete(%+v) = %q, want %q", tc.state, got, tc.want)
		}
	}
}

// on-screen keyboard: none while nothing takes text, and the layout the
// input asks for, as digits for a time field's hours.
func TestInputMode(t *testing.T) {
	for _, tc := range []struct {
		state platform.TextInputState
		want  string
	}{
		{platform.TextInputState{}, "none"},
		{platform.TextInputState{Traits: platform.TextTraits{Keyboard: platform.KeyboardNumber}}, "none"},
		{platform.TextInputState{Active: true}, "text"},
		{platform.TextInputState{Active: true, Traits: platform.TextTraits{Keyboard: platform.KeyboardNumber}}, "numeric"},
		{platform.TextInputState{Active: true, Traits: platform.TextTraits{Keyboard: platform.KeyboardDecimal}}, "decimal"},
		{platform.TextInputState{Active: true, Traits: platform.TextTraits{Keyboard: platform.KeyboardPhone}}, "tel"},
		{platform.TextInputState{Active: true, Traits: platform.TextTraits{Keyboard: platform.KeyboardEmail}}, "email"},
		{platform.TextInputState{Active: true, Traits: platform.TextTraits{Keyboard: platform.KeyboardURL}}, "url"},
		{platform.TextInputState{Active: true, Traits: platform.TextTraits{Keyboard: platform.KeyboardSearch}}, "search"},
		{platform.TextInputState{Active: true, Traits: platform.TextTraits{Keyboard: platform.KeyboardASCII}}, "text"},
	} {
		if got := inputMode(tc.state); got != tc.want {
			t.Errorf("inputMode(%+v) = %q, want %q", tc.state, got, tc.want)
		}
	}
}

// toStraightRGBA converts the pixels of a rectangle of a premultiplied
// BGRA frame, and of the rectangle only, for PresentDamage.
func TestToStraightRGBA(t *testing.T) {
	const w, h = 4, 3
	pix := make([]byte, 4*w*h)
	for i := range w * h {
		// B, G, R, A: pixel i is blue i, green 0x20, red 0x40, and
		// half transparent from the third on.
		a := byte(255)
		if i >= 2 {
			a = 128
		}
		pix[4*i], pix[4*i+1], pix[4*i+2], pix[4*i+3] = byte(i), 0x20, 0x40, a
	}
	r := image.Rect(1, 1, 3, 3) // pixels 5, 6, 9, 10
	dst := make([]byte, 4*r.Dx()*r.Dy())
	toStraightRGBA(dst, pix, 4*w, r)
	for k, i := range []int{5, 6, 9, 10} {
		want := []byte{unpremul(0x40, 128), unpremul(0x20, 128), unpremul(byte(i), 128), 128}
		if got := dst[4*k : 4*k+4]; !slices.Equal(got, want) {
			t.Errorf("pixel %d: got %v, want %v", i, got, want)
		}
	}
	// Opaque pixels keep their values.
	toStraightRGBA(dst[:8], pix, 4*w, image.Rect(0, 0, 2, 1))
	if want := []byte{0x40, 0x20, 0, 255, 0x40, 0x20, 1, 255}; !slices.Equal(dst[:8], want) {
		t.Errorf("opaque: got %v, want %v", dst[:8], want)
	}
}

// TestMainBeforeInit checks that before Init only the goroutine main runs
// on, which initializes packages, passes for the main thread: a test runs
// on another (#3678).
func TestMainBeforeInit(t *testing.T) {
	if New().IsMainThread() {
		t.Error("a goroutine other than main passes for the main thread before Init")
	}
}
