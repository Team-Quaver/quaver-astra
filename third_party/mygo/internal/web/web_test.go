//go:build js

package web

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall/js"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/transfer"
)

type fullscreenTestHandler struct {
	platform.WindowHandler
	entered, left int
}

func (h *fullscreenTestHandler) EnteredFullScreen() { h.entered++ }
func (h *fullscreenTestHandler) LeftFullScreen()    { h.left++ }

// TestFullScreenAsTheBrowserSays: a window is in full screen while the
// browser shows it there, which may refuse what the app asks, and which
// the user leaves without asking the app.
func TestFullScreenAsTheBrowserSays(t *testing.T) {
	g := js.Global()
	if !g.Get("document").IsUndefined() {
		t.Skip("the page has a document")
	}
	asked, exited := 0, 0
	promise := func(n *int) js.Func {
		return js.FuncOf(func(js.Value, []js.Value) any {
			*n++
			return g.Get("Promise").Call("resolve")
		})
	}
	request, exit := promise(&asked), promise(&exited)
	defer request.Release()
	defer exit.Release()
	el := js.ValueOf(map[string]any{"requestFullscreen": request})
	doc := js.ValueOf(map[string]any{"fullscreenElement": nil, "exitFullscreen": exit})
	g.Set("document", doc)
	defer g.Delete("document")
	h := &fullscreenTestHandler{}
	w := window{h: h, el: el}
	check := func(when string, full bool, a, x, entered, left int) {
		t.Helper()
		if w.IsFullScreen() != full || asked != a || exited != x || h.entered != entered || h.left != left {
			t.Errorf("%s: full screen %v, asked %d, exited %d, entered %d, left %d; want %v, %d, %d, %d, %d",
				when, w.IsFullScreen(), asked, exited, h.entered, h.left, full, a, x, entered, left)
		}
	}
	browser := func(full js.Value) {
		doc.Set("fullscreenElement", full)
		w.fullScreenChanged()
	}

	w.SetFullScreen(true)
	check("asked", false, 1, 0, 0, 0)
	w.SetFullScreen(true)
	check("refused, asked again", false, 2, 0, 0, 0)
	browser(el)
	check("entered", true, 2, 0, 1, 0)
	browser(js.Null())
	check("left by the user", false, 2, 0, 1, 1)
	w.SetFullScreen(true)
	browser(el)
	check("entered again", true, 3, 0, 2, 1)
	w.SetFullScreen(false)
	check("asked to leave", true, 3, 1, 2, 1)
	browser(js.Null())
	check("left", false, 3, 1, 2, 2)
	browser(js.ValueOf(map[string]any{}))
	check("another element of the page entered", false, 3, 1, 2, 2)
}

// TestFullScreenOnIPhones: a browser without full screen, as Safari there,
// which has none of its functions but says that no element is in it, or one
// without that property too.
func TestFullScreenOnIPhones(t *testing.T) {
	g := js.Global()
	if !g.Get("document").IsUndefined() {
		t.Skip("the page has a document")
	}
	defer g.Delete("document")
	for _, doc := range []map[string]any{{"fullscreenElement": nil}, {}} {
		g.Set("document", doc)
		w := window{h: &fullscreenTestHandler{}, el: js.ValueOf(map[string]any{})}
		w.SetFullScreen(true)
		if w.IsFullScreen() {
			t.Errorf("in full screen where there is none, document %v", doc)
		}
		w.SetFullScreen(false)
	}
}

func TestFullscreenWithoutEval(t *testing.T) {
	// A page's content security policy can forbid new Function even for
	// an empty body. Record the attempt without logging inside the JS
	// callback (go test -v writes synchronously via fsCall, which would
	// deadlock inside a synchronous syscall/js callback).
	g := js.Global()
	fn := g.Get("Function")
	constructed := false
	eval := js.FuncOf(func(js.Value, []js.Value) any {
		constructed = true
		return fn.Get("prototype")
	})
	defer eval.Release()
	g.Set("Function", g.Get("Proxy").New(fn, map[string]any{"construct": eval, "apply": eval}))
	defer g.Set("Function", fn)

	var handler js.Value
	catch := js.FuncOf(func(_ js.Value, args []js.Value) any {
		handler = args[0]
		return nil
	})
	defer catch.Release()
	promise := js.FuncOf(func(js.Value, []js.Value) any {
		return map[string]any{"catch": catch}
	})
	defer promise.Release()

	checkHandler := func(name string) {
		t.Helper()
		if constructed {
			t.Errorf("%s: constructed a function from a string", name)
			constructed = false
		}
		if handler.Type() != js.TypeFunction || !handler.Invoke("denied").IsUndefined() {
			t.Errorf("%s: expected a no-op rejection handler", name)
		}
		handler = js.Undefined()
	}

	el := js.ValueOf(map[string]any{"requestFullscreen": promise})
	w := window{h: &fullscreenTestHandler{}, el: el}
	w.SetFullScreen(true)
	checkHandler("requestFullscreen")

	if g.Get("document").IsUndefined() {
		g.Set("document", map[string]any{"fullscreenElement": el, "exitFullscreen": promise})
		defer g.Delete("document")
		w.full = true
		w.SetFullScreen(false)
		checkHandler("exitFullscreen")
	}

	if nav := g.Get("navigator"); !nav.IsUndefined() {
		obj := g.Get("Object")
		origDesc := obj.Call("getOwnPropertyDescriptor", nav, "clipboard")
		obj.Call("defineProperty", nav, "clipboard", map[string]any{
			"value":        map[string]any{"writeText": promise},
			"configurable": true,
		})
		defer func() {
			if origDesc.IsUndefined() {
				nav.Delete("clipboard")
			} else {
				obj.Call("defineProperty", nav, "clipboard", origDesc)
			}
		}()
		clipboard{b: &Backend{}}.WriteText("hello")
		checkHandler("clipboard.writeText")
	}

	// A real rejected promise settles cleanly without an unhandled rejection.
	ignoreRejection(g.Get("Promise").Call("reject", "denied"))
	if constructed {
		t.Error("ignoreRejection: constructed a function from a string")
	}
}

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
		known    bool
	}{
		{map[string]any{"pointerType": "mouse", "pressure": 0.5}, platform.PointerMouse, 0.5, false},
		{map[string]any{"pointerType": "pen", "pressure": 0.75}, platform.PointerPen, 0.75, true},
		{map[string]any{"pointerType": "pen", "pressure": 0}, platform.PointerPen, 0, true},
		{map[string]any{"pointerType": "touch", "pressure": 0}, platform.PointerTouch, 0, false},
		{map[string]any{}, platform.PointerMouse, 0, false},
	} {
		e := js.Global().Get("Object").New()
		for k, v := range tc.props {
			e.Set(k, v)
		}
		if k, p, known := device(e); k != tc.want || p != tc.pressure || known != tc.known {
			t.Errorf("device(%v) = %d, %v, %v; want %d, %v, %v", tc.props, k, p, known, tc.want, tc.pressure, tc.known)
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
			platform.SurfaceEvent{Kind: platform.PointerMove, Pointer: platform.PointerPen, Pressure: 0.75, PressureKnown: true, Time: 10.25, TiltX: -20, TiltY: 15, Twist: 90}},
		{map[string]any{"pointerType": "pen", "pressure": 0, "timeStamp": 10.5},
			platform.SurfaceEvent{Kind: platform.PointerMove, Pointer: platform.PointerPen, Pressure: 0, PressureKnown: true, Time: 10.5}},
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
			got.PressureKnown != tc.want.PressureKnown ||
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

// Shift+Insert pastes as Ctrl+V does: the content gets no key, and the
// browser goes on to its paste event, which brings the clipboard's text
// (surface.paste). Ctrl+Insert and Shift+Delete go to the content, which
// copies and cuts, as other keys with a name do.
func TestCUAClipboardKeys(t *testing.T) {
	for _, tc := range []struct {
		name        string
		key         string
		shift, ctrl bool
		capture     bool
		wantKey     platform.Key
		wantPrevent bool
	}{
		{name: "Shift+Insert", key: "Insert", shift: true},
		{name: "Ctrl+V", key: "v", ctrl: true},
		{name: "Shift+Insert with keys captured", key: "Insert", shift: true, capture: true, wantKey: platform.KeyInsert, wantPrevent: true},
		{name: "Ctrl+Insert", key: "Insert", ctrl: true, wantKey: platform.KeyInsert, wantPrevent: true},
		{name: "Shift+Delete", key: "Delete", shift: true, wantKey: platform.KeyDelete, wantPrevent: true},
		{name: "Insert", key: "Insert", wantKey: platform.KeyInsert, wantPrevent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &wheelTestHandler{take: true}
			s := &surface{w: &window{b: &Backend{}, h: h}, capture: tc.capture}
			prevented := false
			preventFn := js.FuncOf(func(js.Value, []js.Value) any {
				prevented = true
				return nil
			})
			defer preventFn.Release()
			code := tc.key
			if code == "v" {
				code = "KeyV"
			}
			e := js.Global().Get("Object").New()
			e.Set("key", tc.key)
			e.Set("code", code)
			e.Set("shiftKey", tc.shift)
			e.Set("ctrlKey", tc.ctrl)
			e.Set("altKey", false)
			e.Set("metaKey", false)
			e.Set("isComposing", false)
			e.Set("keyCode", 0)
			e.Set("repeat", false)
			e.Set("preventDefault", preventFn)
			s.key(e, true)
			got := platform.KeyUnknown
			if h.called && h.event.Kind == platform.KeyPressed {
				got = h.event.Key
			}
			if got != tc.wantKey {
				t.Errorf("the content got key %v, want %v", got, tc.wantKey)
			}
			if prevented != tc.wantPrevent {
				t.Errorf("preventDefault = %v, want %v", prevented, tc.wantPrevent)
			}
		})
	}
}

// recordingTestHandler takes the first key pressed and stops capturing keys
// at it, as a shortcut recorder does with the shortcut it records.
type recordingTestHandler struct {
	platform.WindowHandler
	s        *surface
	recorded platform.Key
}

func (h *recordingTestHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	if ev.Kind != platform.KeyPressed || !h.s.capture {
		return false
	}
	h.recorded = ev.Key
	h.s.CaptureKeys(false)
	return true
}

// The browser does nothing with the key that ends the capture until it is
// up, as reloading at F5. The next press is the browser's again.
func TestCapturedKeyStaysFromBrowser(t *testing.T) {
	for _, tc := range []struct {
		name, key, code string
		alt             bool
		want            platform.Key
	}{
		{name: "F5", key: "F5", code: "F5", want: platform.KeyF5},
		{name: "F11", key: "F11", code: "F11", want: platform.KeyF11},
		{name: "Alt+D", key: "d", code: "KeyD", alt: true, want: platform.KeyD},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &recordingTestHandler{}
			s := &surface{w: &window{b: &Backend{}, h: h}}
			h.s = s
			s.CaptureKeys(true)
			prevented := false
			preventFn := js.FuncOf(func(js.Value, []js.Value) any {
				prevented = true
				return nil
			})
			defer preventFn.Release()
			press := func(repeat bool) bool {
				e := js.Global().Get("Object").New()
				e.Set("key", tc.key)
				e.Set("code", tc.code)
				e.Set("shiftKey", false)
				e.Set("ctrlKey", false)
				e.Set("altKey", tc.alt)
				e.Set("metaKey", false)
				e.Set("isComposing", false)
				e.Set("keyCode", 0)
				e.Set("repeat", repeat)
				e.Set("preventDefault", preventFn)
				prevented = false
				s.key(e, true)
				return prevented
			}
			if !press(false) {
				t.Error("the browser got the press")
			}
			if h.recorded != tc.want || s.capture {
				t.Fatalf("recorded key %v, capturing %v; want %v and no longer", h.recorded, s.capture, tc.want)
			}
			if !press(true) {
				t.Error("the browser got the repeat")
			}
			if press(false) {
				t.Error("the browser did not get the next press")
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

// TestStorageDenied: a page may not use its storage in a sandboxed frame, or
// where the user blocks cookies: reading window.localStorage throws there.
// The app starts all the same, in the page's language.
func TestStorageDenied(t *testing.T) {
	global, object := js.Global(), js.Global().Get("Object")
	before := object.Call("getOwnPropertyDescriptor", global, "localStorage")
	t.Cleanup(func() {
		if before.IsUndefined() {
			global.Delete("localStorage")
		} else {
			object.Call("defineProperty", global, "localStorage", before)
		}
	})
	object.Call("defineProperty", global, "localStorage", map[string]any{
		"configurable": true,
		"get":          global.Get("Function").New(`throw new DOMException("denied", "SecurityError")`),
	})
	if tag, kept := (app{}).SavedLocale(); tag != "" || kept {
		t.Errorf("SavedLocale is %q, %v without storage", tag, kept)
	}
	if (app{}).SaveLocale("fr") {
		t.Error("SaveLocale kept a language without storage")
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

// TestOpenExternal: what window.open throws, for a URL the browser can't
// parse, is the error, not the end of the app.
func TestOpenExternal(t *testing.T) {
	g := js.Global()
	before := g.Get("open")
	defer g.Set("open", before)
	// Browsers parse the URL first, against the page's.
	g.Set("open", g.Get("Function").New("url", "target", "features", "globalThis.opened = [new URL(url, 'https://app.example/').href, target, features].join(' ')"))
	defer g.Delete("opened")

	if err := (shell{}).OpenExternal("https://example.com/a"); err != nil {
		t.Error(err)
	}
	if got := g.Get("opened").String(); got != "https://example.com/a _blank noopener" {
		t.Errorf("opened %q", got)
	}
	for _, url := range []string{"http://localhost:80800/", "http://[::1/", "http://"} {
		if err := (shell{}).OpenExternal(url); err == nil {
			t.Errorf("%s: no error", url)
		}
	}
}

// A window showing takes away the spinner of mygo build's page
// (#mygo-loading), which it would cover still turning, and which screen
// readers would read as loading for as long as the app runs.
func TestShowDropsLoading(t *testing.T) {
	g := js.Global()
	doc := g.Get("document")
	defer g.Set("document", doc)
	removed := 0
	remove := js.FuncOf(func(js.Value, []js.Value) any { removed++; return nil })
	defer remove.Release()
	byID := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if args[0].String() == "mygo-loading" && removed == 0 {
			return map[string]any{"remove": remove}
		}
		return nil
	})
	defer byID.Release()
	g.Set("document", map[string]any{"getElementById": byID})
	dropLoading()
	dropLoading()
	if removed != 1 {
		t.Errorf("the spinner was removed %d times, want once", removed)
	}
}

func makeMockJSFile(name, mime string, raw []byte) (js.Value, func()) {
	u8 := js.Global().Get("Uint8Array").New(len(raw))
	js.CopyBytesToJS(u8, raw)
	buf := u8.Get("buffer")
	abFn := js.FuncOf(func(js.Value, []js.Value) any {
		return js.Global().Get("Promise").Call("resolve", buf)
	})
	f := js.Global().Get("Object").New()
	f.Set("name", name)
	f.Set("type", mime)
	f.Set("arrayBuffer", abFn)
	return f, abFn.Release
}

func makeTinyImage(t *testing.T, asJPEG bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if asJPEG {
		if err := jpeg.Encode(&buf, img, nil); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fakeBrowserPNG stands in for the browser's image decoding and encoding
// (createImageBitmap, OffscreenCanvas), which make png of any image, and
// returns what puts them back.
func fakeBrowserPNG(png []byte) func() {
	g := js.Global()
	prevBitmap, prevCanvas := g.Get("createImageBitmap"), g.Get("OffscreenCanvas")
	var funcs []js.Func
	fn := func(f func(this js.Value, args []js.Value) any) js.Func {
		jf := js.FuncOf(f)
		funcs = append(funcs, jf)
		return jf
	}
	resolve := func(v any) js.Value { return g.Get("Promise").Call("resolve", v) }
	g.Set("createImageBitmap", fn(func(js.Value, []js.Value) any {
		bmp := g.Get("Object").New()
		bmp.Set("width", 2)
		bmp.Set("height", 2)
		bmp.Set("close", fn(func(js.Value, []js.Value) any { return nil }))
		return resolve(bmp)
	}))
	g.Set("OffscreenCanvas", fn(func(this js.Value, _ []js.Value) any {
		ctx := g.Get("Object").New()
		ctx.Set("drawImage", fn(func(js.Value, []js.Value) any { return nil }))
		this.Set("getContext", fn(func(js.Value, []js.Value) any { return ctx }))
		this.Set("convertToBlob", fn(func(js.Value, []js.Value) any {
			blob := g.Get("Object").New()
			blob.Set("arrayBuffer", fn(func(js.Value, []js.Value) any {
				u8 := g.Get("Uint8Array").New(len(png))
				js.CopyBytesToJS(u8, png)
				return resolve(u8.Get("buffer"))
			}))
			return resolve(blob)
		}))
		return nil
	}))
	return func() {
		g.Set("createImageBitmap", prevBitmap)
		g.Set("OffscreenCanvas", prevCanvas)
		for _, f := range funcs {
			f.Release()
		}
	}
}

type pasteTestHandler struct {
	platform.WindowHandler
	events chan platform.SurfaceEvent
}

func (h *pasteTestHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	h.events <- ev
	return true
}

func TestPasteImage(t *testing.T) {
	installFiles()
	for _, tc := range []struct {
		name   string
		fname  string
		mime   string
		asJPEG bool
	}{
		{"png", "shot.png", "image/png", false},
		{"jpeg_converted_to_png", "", "image/jpeg", true},
		{"jpeg_without_a_decoder", "", "image/jpeg", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := makeTinyImage(t, tc.asJPEG)
			converted := makeTinyImage(t, false)
			if tc.name == "jpeg_converted_to_png" {
				defer fakeBrowserPNG(converted)()
			}
			fileObj, releaseFile := makeMockJSFile(tc.fname, tc.mime, raw)
			defer releaseFile()

			getAsFile := js.FuncOf(func(js.Value, []js.Value) any { return fileObj })
			defer getAsFile.Release()
			item := js.Global().Get("Object").New()
			item.Set("kind", "file")
			item.Set("type", tc.mime)
			item.Set("getAsFile", getAsFile)

			getData := js.FuncOf(func(js.Value, []js.Value) any { return "" })
			defer getData.Release()
			cd := js.Global().Get("Object").New()
			cd.Set("types", js.ValueOf([]any{"Files"}))
			cd.Set("items", js.ValueOf([]any{item}))
			cd.Set("getData", getData)

			prevent := js.FuncOf(func(js.Value, []js.Value) any { return nil })
			defer prevent.Release()
			ev := js.Global().Get("Object").New()
			ev.Set("clipboardData", cd)
			ev.Set("preventDefault", prevent)

			h := &pasteTestHandler{events: make(chan platform.SurfaceEvent, 1)}
			b := testBackend(t)
			s := &surface{w: &window{b: b, h: h}}
			s.paste(ev)

			if got := wait.For(t, "the paste", h.events); got.Kind != platform.SurfaceCommand || got.Text != "paste" {
				t.Fatalf("event = %+v, want paste command", got)
			}

			gotPNG := b.Clipboard().ReadImage()
			switch tc.name {
			case "png":
				if !bytes.Equal(gotPNG, raw) {
					t.Errorf("ReadImage returned %d bytes, not the PNG pasted", len(gotPNG))
				}
			case "jpeg_converted_to_png":
				if !bytes.Equal(gotPNG, converted) {
					t.Errorf("ReadImage returned %d bytes, not the browser's PNG", len(gotPNG))
				}
			default:
				// Without the browser's decoder: no PNG, the JPEG as it is.
				if gotPNG != nil {
					t.Errorf("ReadImage returned %d bytes without a decoder", len(gotPNG))
				}
			}
			if tc.asJPEG {
				d, err := b.Clipboard().ReadData([]transfer.Format{"image/jpeg"})
				if b, rerr := d.Read("image/jpeg"); err != nil || rerr != nil || !bytes.Equal(b, raw) {
					t.Errorf("the JPEG as pasted: %v, %v", err, rerr)
				}
			}

			d, err := b.Clipboard().ReadData([]transfer.Format{transfer.FileList})
			if err != nil {
				t.Fatalf("ReadData(FileList) = %v", err)
			}
			paths, err := d.Files()
			if err != nil || len(paths) != 1 {
				t.Fatalf("Files() = %v, %v", paths, err)
			}
			gotFile, err := os.ReadFile(paths[0])
			if err != nil || !bytes.Equal(gotFile, raw) {
				t.Errorf("ReadFile(%s) = %d bytes, %v (want %d bytes)", paths[0], len(gotFile), err, len(raw))
			}
		})
	}
}

func TestPasteTextAndHTML(t *testing.T) {
	getData := js.FuncOf(func(_ js.Value, args []js.Value) any {
		switch args[0].String() {
		case "text/plain":
			return "hello"
		case "text/html":
			return "<b>hello</b>"
		default:
			return ""
		}
	})
	defer getData.Release()
	cd := js.Global().Get("Object").New()
	cd.Set("types", js.ValueOf([]any{"text/plain", "text/html"}))
	cd.Set("getData", getData)

	prevent := js.FuncOf(func(js.Value, []js.Value) any { return nil })
	defer prevent.Release()
	ev := js.Global().Get("Object").New()
	ev.Set("clipboardData", cd)
	ev.Set("preventDefault", prevent)

	h := &pasteTestHandler{events: make(chan platform.SurfaceEvent, 1)}
	b := testBackend(t)
	s := &surface{w: &window{b: b, h: h}}
	s.paste(ev)

	evGot := <-h.events
	if evGot.Kind != platform.SurfaceCommand || evGot.Text != "paste" {
		t.Fatalf("event = %+v, want paste command", evGot)
	}
	if got := b.Clipboard().ReadText(); got != "hello" {
		t.Errorf("ReadText() = %q, want %q", got, "hello")
	}
	if got := b.Clipboard().ReadHTML(); got != "<b>hello</b>" {
		t.Errorf("ReadHTML() = %q, want %q", got, "<b>hello</b>")
	}
	if got := b.Clipboard().ReadImage(); got != nil {
		t.Errorf("ReadImage() = %d bytes, want nil", len(got))
	}
}

// Files chosen that the browser could not read are told, and not taken for
// a cancel: with the paths of those it could read, if any.
func TestShowOpenDialogUnreadable(t *testing.T) {
	installFiles()
	b := testBackend(t)
	origDoc := js.Global().Get("document")
	defer js.Global().Set("document", origDoc)

	good, release := makeMockJSFile("good.txt", "text/plain", []byte("hello"))
	defer release()
	rejectWith := func(name string, reason any) js.Value {
		fn := js.FuncOf(func(js.Value, []js.Value) any {
			return js.Global().Get("Promise").Call("reject", reason)
		})
		t.Cleanup(fn.Release)
		f := js.Global().Get("Object").New()
		f.Set("name", name)
		f.Set("type", "text/plain")
		f.Set("arrayBuffer", fn)
		return f
	}
	locked := func(name string) js.Value {
		return rejectWith(name, js.Global().Get("Error").New("permission problems"))
	}

	for _, tc := range []struct {
		name   string
		files  []any
		read   int
		failed []string
	}{
		{"none read", []any{locked("a.txt"), locked("b.txt")}, 0, []string{"could not read a.txt: Error: permission problems", "could not read b.txt: Error: permission problems"}},
		{"one read", []any{locked("a.txt"), good}, 1, []string{"could not read a.txt: Error: permission problems"}},
		{"non-object reasons", []any{
			rejectWith("str.txt", "denied"),
			rejectWith("empty.txt", js.Undefined()),
			rejectWith("nullproto.txt", js.Global().Get("Object").Call("create", js.Null())),
		}, 0, []string{"mygo: could not read str.txt: denied", "mygo: could not read empty.txt", "mygo: could not read nullproto.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listeners := map[string]js.Value{}
			listen := js.FuncOf(func(_ js.Value, args []js.Value) any {
				listeners[args[0].String()] = args[1]
				return nil
			})
			defer listen.Release()
			input := js.Global().Get("Object").New()
			input.Set("addEventListener", listen)
			click := js.FuncOf(func(js.Value, []js.Value) any {
				input.Set("files", js.ValueOf(tc.files))
				listeners["change"].Invoke()
				return nil
			})
			defer click.Release()
			input.Set("click", click)
			create := js.FuncOf(func(js.Value, []js.Value) any { return input })
			defer create.Release()
			doc := js.Global().Get("Object").New()
			doc.Set("createElement", create)
			js.Global().Set("document", doc)

			type result struct {
				paths []string
				err   error
			}
			done := make(chan result, 1)
			b.Dialogs().ShowOpenDialog(nil, &platform.OpenDialogOptions{OpenFiles: true, Multiple: true}, func(paths []string, err error) {
				done <- result{paths, err}
			})
			res := wait.For(t, "the open dialog's callback", done)
			if len(res.paths) != tc.read {
				t.Errorf("paths = %v, want %d", res.paths, tc.read)
			}
			if res.err == nil {
				t.Fatal("no error for files that could not be read")
			}
			for _, want := range tc.failed {
				if !strings.Contains(res.err.Error(), want) {
					t.Errorf("err = %q, want it to say %q", res.err, want)
				}
			}
			if strings.Contains(res.err.Error(), "empty.txt:") || strings.Contains(res.err.Error(), "nullproto.txt:") {
				t.Errorf("err = %q, want no trailing colon for empty reasons", res.err)
			}
			for _, p := range res.paths {
				if got, err := os.ReadFile(p); err != nil || string(got) != "hello" {
					t.Errorf("ReadFile(%s) = %q, %v", p, got, err)
				}
			}
		})
	}
}

func TestDialogAccept(t *testing.T) {
	got := dialogAccept([]platform.FileFilter{
		{Name: "Images", Extensions: []string{"png", ".jpg", "*.webp", "*"}, MIMETypes: []string{"image/*"}},
		{Name: "Dup", Extensions: []string{"png"}},
	})
	if want := "image/*,.png,.jpg,.webp"; got != want {
		t.Errorf("dialogAccept = %q, want %q", got, want)
	}
}

func TestShowOpenDialog(t *testing.T) {
	installFiles()
	b := testBackend(t)

	// Directory-only selection remains unsupported in browsers.
	var dirErr error
	b.Dialogs().ShowOpenDialog(nil, &platform.OpenDialogOptions{OpenDirectories: true}, func(_ []string, err error) {
		dirErr = err
	})
	if !errors.Is(dirErr, platform.ErrUnsupported) {
		t.Fatalf("OpenDirectories err = %v, want ErrUnsupported", dirErr)
	}

	// Mock document.createElement("input") for file selection and cancel.
	origDoc := js.Global().Get("document")
	defer js.Global().Set("document", origDoc)

	for _, tc := range []struct {
		name     string
		canceled bool
	}{
		{"selected", false},
		{"canceled", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte("picked-content")
			fileObj, releaseFile := makeMockJSFile("photo.png", "image/png", raw)
			defer releaseFile()

			listeners := map[string]js.Value{}
			addListener := js.FuncOf(func(_ js.Value, args []js.Value) any {
				listeners[args[0].String()] = args[1]
				return nil
			})
			defer addListener.Release()

			input := js.Global().Get("Object").New()
			input.Set("addEventListener", addListener)
			clickFn := js.FuncOf(func(js.Value, []js.Value) any {
				if tc.canceled {
					listeners["cancel"].Invoke()
				} else {
					input.Set("files", js.ValueOf([]any{fileObj}))
					listeners["change"].Invoke()
				}
				return nil
			})
			defer clickFn.Release()
			input.Set("click", clickFn)

			createEl := js.FuncOf(func(js.Value, []js.Value) any { return input })
			defer createEl.Release()
			doc := js.Global().Get("Object").New()
			doc.Set("createElement", createEl)
			js.Global().Set("document", doc)

			done := make(chan struct {
				paths []string
				err   error
			}, 1)
			b.Dialogs().ShowOpenDialog(nil, &platform.OpenDialogOptions{
				OpenFiles: true,
				Multiple:  true,
				Filters:   []platform.FileFilter{{Extensions: []string{"png"}}},
			}, func(paths []string, err error) {
				done <- struct {
					paths []string
					err   error
				}{paths, err}
			})

			{
				res := wait.For(t, "the open dialog's callback", done)
				if res.err != nil {
					t.Fatalf("ShowOpenDialog err = %v", res.err)
				}
				if tc.canceled {
					if res.paths != nil {
						t.Errorf("canceled paths = %v, want nil", res.paths)
					}
					return
				}
				if input.Get("type").String() != "file" || !input.Get("multiple").Bool() || input.Get("accept").String() != ".png" {
					t.Errorf("input attrs: type=%v multiple=%v accept=%v", input.Get("type"), input.Get("multiple"), input.Get("accept"))
				}
				if len(res.paths) != 1 {
					t.Fatalf("paths = %v, want 1 file", res.paths)
				}
				got, err := os.ReadFile(res.paths[0])
				if err != nil || !bytes.Equal(got, raw) {
					t.Errorf("ReadFile(%s) = %q, %v; want %q", res.paths[0], got, err, raw)
				}
			}
		})
	}
}

// testBackend returns a backend whose main goroutine runs the tasks of
// JavaScript's callbacks (Backend.sync), as Run does, until the test ends.
func testBackend(t *testing.T) *Backend {
	b := New()
	started := make(chan struct{})
	go func() {
		b.mainID = goroutineID()
		close(started)
		for {
			select {
			case f := <-b.tasks:
				f()
			case <-b.quit:
				return
			}
		}
	}()
	<-started
	t.Cleanup(func() { close(b.quit) })
	return b
}
