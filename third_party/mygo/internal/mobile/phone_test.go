package mobile

import (
	"bytes"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

// textClient is a document of a text input, without its layout.
type textClient struct {
	text        string
	sel, marked platform.TextRange
	isMarked    bool
}

func (c *textClient) TextForRange(r platform.TextRange) (string, platform.TextRange) {
	a, z := min(r.Start, len(c.text)), min(r.End, len(c.text))
	return c.text[a:z], platform.TextRange{Start: a, End: z}
}
func (c *textClient) Selection() platform.TextSelection { return platform.TextSelection{Range: c.sel} }
func (c *textClient) MarkedRange() (platform.TextRange, bool) {
	return c.marked, c.isMarked
}
func (c *textClient) ReplaceText(r *platform.TextRange, s string) {
	to := c.sel
	if r != nil {
		to = *r
	} else if c.isMarked {
		to = c.marked
	}
	c.text = c.text[:to.Start] + s + c.text[to.End:]
	c.sel = platform.TextRange{Start: to.Start + len(s), End: to.Start + len(s)}
	c.isMarked = false
}
func (c *textClient) SetMarkedText(r *platform.TextRange, s string, sel platform.TextRange) {
	c.ReplaceText(r, s)
	c.marked, c.isMarked = platform.TextRange{Start: c.sel.Start - len(s), End: c.sel.Start}, true
}
func (c *textClient) UnmarkText() { c.isMarked = false }
func (c *textClient) BoundsForRange(r platform.TextRange) (platform.RectF, platform.TextRange, bool) {
	return platform.RectF{X: float64(r.Start) * 10, Y: 20, W: 2, H: 16}, r, true
}
func (c *textClient) IndexForPoint(x, y float64) (int, bool) { return int(x) / 10, true }

// surfaceEvents hears what a surface sends its content.
type surfaceEvents struct {
	platform.WindowHandler
	mu     sync.Mutex
	events []platform.SurfaceEvent
	// hears, when set, runs as each event comes.
	hears func(platform.SurfaceEvent)
}

func (w *surfaceEvents) SurfaceEvent(ev platform.SurfaceEvent) bool {
	if w.hears != nil {
		w.hears(ev)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.events = append(w.events, ev)
	return false
}

func (w *surfaceEvents) kinds(k platform.SurfaceEventKind) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for _, e := range w.events {
		if e.Kind == k {
			n++
		}
	}
	return n
}

// surfaceWindow makes a window of native UI, with a surface to draw on.
func surfaceWindow(t *testing.T, b *Backend, h *fakeHost) (*window, *surfaceEvents) {
	t.Helper()
	wh := &surfaceEvents{}
	var w *window
	onMain(b, func() {
		pw, err := b.NewWindow(&platform.WindowOptions{Surface: true}, wh)
		if err != nil {
			t.Fatal(err)
		}
		w = pw.(*window)
		w.s.handle = 1
		w.width, w.height = 400, 800
	})
	return w, wh
}

// settle waits until the main thread has handled the events the host sent,
// as onMain does not: what it runs may come before them. They are handled in
// order, so the answer to one more, of no window, comes after them.
func settle(h *fakeHost) {
	h.onUI(func() {
		deliver(encodeEvent(func(wr *wire.Writer) {
			wr.Uvarint(wire.EventAccessibilityTree)
			wr.Int(0)
		}), true)
	})
}

func TestKeyboardNames(t *testing.T) {
	for _, tc := range []struct {
		kind platform.KeyboardKind
		want string
	}{
		{platform.KeyboardDefault, ""},
		{platform.KeyboardEmail, "email"},
		{platform.KeyboardNumber, "number"},
		{platform.KeyboardDecimal, "decimal"},
		{platform.KeyboardPhone, "phone"},
		{platform.KeyboardURL, "url"},
		{platform.KeyboardSearch, "search"},
		{platform.KeyboardASCII, "ascii"},
	} {
		if got := keyboardNames[tc.kind]; got != tc.want {
			t.Errorf("keyboardNames[%d] = %q, want %q", tc.kind, got, tc.want)
		}
	}
}

// The keyboard edits the document through its client, by UTF-16 offsets, and
// gets the state after each edit in the answer.
func TestKeyboardEdits(t *testing.T) {
	b, h := startBackend(t)
	w, _ := surfaceWindow(t, b, h)
	c := &textClient{text: "hello", sel: platform.TextRange{Start: 5, End: 5}}
	onMain(b, func() {
		w.s.SetTextInput(platform.TextInputState{Active: true, Client: c,
			Traits: platform.TextTraits{Keyboard: platform.KeyboardEmail, Secure: true}})
	})
	wait.Until(t, "the host to hear of the input", func() bool { return h.called(wire.CallSetTextInput) })
	ask := func(f func(w *wire.Writer)) wire.TextStateReply {
		var reply []byte
		h.onUI(func() { reply = deliver(encodeEvent(f), true) })
		r := wire.Reader{Buf: reply}
		return wire.TextStateReply{Text: r.String(), Base: r.Int(), Length: r.Int(), SelStart: r.Int(), SelEnd: r.Int(), MarkStart: r.Int(), MarkEnd: r.Int()}
	}
	st := ask(func(wr *wire.Writer) {
		wr.Uvarint(wire.EventTextReplace)
		wr.Int(w.id)
		wr.Bool(false)
		wr.Int(0)
		wr.Int(0)
		wr.String(" big")
	})
	if c.text != "hello big" || st.Text != "hello big" || st.SelStart != 9 || st.Length != 9 || st.MarkStart != -1 {
		t.Errorf("typed: %q, state %+v", c.text, st)
	}
	st = ask(func(wr *wire.Writer) {
		wr.Uvarint(wire.EventTextMark)
		wr.Int(w.id)
		wr.Bool(false)
		wr.Int(0)
		wr.Int(0)
		wr.String("xy")
		wr.Int(2)
		wr.Int(2)
	})
	if st.MarkStart != 9 || st.MarkEnd != 11 {
		t.Errorf("composing: state %+v", st)
	}
	st = ask(func(wr *wire.Writer) {
		wr.Uvarint(wire.EventTextReplace)
		wr.Int(w.id)
		wr.Bool(false)
		wr.Int(0)
		wr.Int(0)
		wr.String("!")
	})
	if c.text != "hello big!" || st.MarkStart != -1 {
		t.Errorf("committed: %q, state %+v", c.text, st)
	}
	// A return typed is the key, not text.
	st = ask(func(wr *wire.Writer) {
		wr.Uvarint(wire.EventTextReplace)
		wr.Int(w.id)
		wr.Bool(false)
		wr.Int(0)
		wr.Int(0)
		wr.String("\n")
	})
	if c.text != "hello big!" {
		t.Errorf("return: %q", c.text)
	}
	if wh := w.h.(*surfaceEvents); wh.kinds(platform.KeyPressed) != 1 {
		t.Errorf("return: %d keys", wh.kinds(platform.KeyPressed))
	}
}

// The return key's action, which Android's keyboards ask for with a word
// still marked, keeps the word as text before the key submits it, in a
// document and in content without one.
func TestReturnKeepsMarkedText(t *testing.T) {
	for _, document := range []bool{true, false} {
		b, h := startBackend(t)
		w, wh := surfaceWindow(t, b, h)
		c := &textClient{text: "hello ", sel: platform.TextRange{Start: 6, End: 6}}
		var typed, submitted string
		onMain(b, func() {
			st := platform.TextInputState{Active: true}
			if document {
				st.Client = c
			}
			w.s.SetTextInput(st)
			wh.hears = func(ev platform.SurfaceEvent) {
				switch {
				case ev.Kind == platform.TextInput:
					typed += ev.Text
				case ev.Kind == platform.KeyPressed && ev.Key == platform.KeyEnter:
					submitted = "hello " + typed
					if document {
						submitted = c.text
					}
					if c.isMarked || w.s.marked != "" {
						t.Errorf("document %v: the key came with the word still marked", document)
					}
				}
			}
		})
		h.onUI(func() {
			deliver(encodeEvent(func(wr *wire.Writer) {
				wr.Uvarint(wire.EventTextMark)
				wr.Int(w.id)
				wr.Bool(false)
				wr.Int(0)
				wr.Int(0)
				wr.String("world")
				wr.Int(5)
				wr.Int(5)
			}), true)
			deliver(encodeEvent(func(wr *wire.Writer) {
				wr.Uvarint(wire.EventTextCommand)
				wr.Int(w.id)
				wr.String("newline")
			}), true)
		})
		if submitted != "hello world" {
			t.Errorf("document %v: the return key submitted %q", document, submitted)
		}
	}
}

// A hardware keyboard's keys are the ones the desktop tells: letters, digits
// and punctuation by what they type, the others by their names.
func TestHardwareKeys(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	for _, tc := range []struct {
		name string
		want platform.Key
	}{
		{"a", platform.KeyA}, {"Z", platform.KeyZ}, {"0", platform.Key0}, {"9", platform.Key9},
		{"-", platform.KeyMinus}, {"=", platform.KeyEqual}, {",", platform.KeyComma}, {".", platform.KeyPeriod},
		{"/", platform.KeySlash}, {";", platform.KeySemicolon}, {"'", platform.KeyQuote},
		{"[", platform.KeyBracketLeft}, {"]", platform.KeyBracketRight}, {"\\", platform.KeyBackslash},
		{"`", platform.KeyBackquote}, {"Enter", platform.KeyEnter}, {"Space", platform.KeySpace},
		{"", platform.KeyUnknown}, {"é", platform.KeyUnknown}, {"UIKeyInputF1", platform.KeyUnknown},
	} {
		h.onUI(func() {
			deliver(encodeEvent(func(wr *wire.Writer) {
				wr.Uvarint(wire.EventKey)
				wr.Int(w.id)
				wr.Bool(true)
				wr.String(tc.name)
				wr.String("")
				wr.Int(0)
				wr.Bool(false)
			}), true)
		})
		wh.mu.Lock()
		got := wh.events[len(wh.events)-1]
		wh.mu.Unlock()
		if got.Kind != platform.KeyPressed || got.Key != tc.want {
			t.Errorf("%q pressed is key %v, want %v", tc.name, got.Key, tc.want)
		}
	}
}

// A password's document does not show: what the keyboard deletes goes as keys.
func TestSecureDeletesByKeys(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	onMain(b, func() {
		w.s.SetTextInput(platform.TextInputState{Active: true, Client: &textClient{}, Traits: platform.TextTraits{Secure: true}})
	})
	h.onUI(func() {
		deliver(encodeEvent(func(wr *wire.Writer) {
			wr.Uvarint(wire.EventTextDelete)
			wr.Int(w.id)
			wr.Int(2)
			wr.Int(0)
		}), true)
	})
	if n := wh.kinds(platform.KeyPressed); n != 2 {
		t.Errorf("%d keys", n)
	}
}

// An input method deletes all the text around the selection with counts of
// Int.MAX_VALUE, as WeType's swipe up from backspace clears the field: the
// document takes ranges within it, and a password as many keys as it can
// hold, not two billion.
func TestKeyboardDeletesAll(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	c := &textClient{text: "hello world", sel: platform.TextRange{Start: 5, End: 5}}
	set := func(secure bool) {
		onMain(b, func() {
			w.s.SetTextInput(platform.TextInputState{Active: true, Client: c, Traits: platform.TextTraits{Secure: secure}})
		})
	}
	del := func() {
		h.onUI(func() {
			deliver(encodeEvent(func(wr *wire.Writer) {
				wr.Uvarint(wire.EventTextDelete)
				wr.Int(w.id)
				wr.Int(math.MaxInt32)
				wr.Int(math.MaxInt32)
			}), true)
		})
	}
	set(false)
	del()
	if c.text != "" || c.sel != (platform.TextRange{}) {
		t.Errorf("deleted all: %q, selection %v", c.text, c.sel)
	}
	set(true)
	del()
	if n := wh.kinds(platform.KeyPressed); n != 2*textWindow {
		t.Errorf("password: %d keys", n)
	}
}

// Frames stop in the background, where iOS ends apps that use the GPU, and the
// one held back draws as the app comes back.
func TestNoFramesInBackground(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	frame := func() {
		h.onUI(func() {
			deliver(encodeEvent(func(wr *wire.Writer) {
				wr.Uvarint(wire.EventFrame)
				wr.Int(w.id)
			}), true)
		})
		settle(h)
	}
	bg := func(on bool) {
		h.onUI(func() {
			deliver(encodeEvent(func(wr *wire.Writer) {
				wr.Uvarint(wire.EventBackground)
				wr.Bool(on)
			}), true)
		})
	}
	frame()
	if n := wh.kinds(platform.SurfaceFrame); n != 1 {
		t.Fatalf("%d frames", n)
	}
	bg(true)
	frame()
	if n := wh.kinds(platform.SurfaceFrame); n != 1 {
		t.Fatalf("in the background: %d frames", n)
	}
	h.mu.Lock()
	h.calls = nil
	h.mu.Unlock()
	bg(false)
	wait.Until(t, "the frame to be asked for", func() bool { return h.called(wire.CallRequestFrame) })
}

// The display's refreshes send paced frames, which the content may leave to
// draw once the renderer has a drawable, off the main thread; FrameNow draws
// that one at once, not paced.
func TestRefreshesArePaced(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	h.onUI(func() {
		deliver(encodeEvent(func(wr *wire.Writer) {
			wr.Uvarint(wire.EventFrame)
			wr.Int(w.id)
		}), true)
	})
	settle(h)
	onMain(b, func() { w.s.FrameNow() })
	wh.mu.Lock()
	defer wh.mu.Unlock()
	var paced []bool
	for _, e := range wh.events {
		if e.Kind == platform.SurfaceFrame {
			paced = append(paced, e.Paced)
		}
	}
	if len(paced) != 2 || !paced[0] || paced[1] {
		t.Fatalf("frames paced: %v, want [true false]", paced)
	}
}

// A link the app is opened with, sent before the app made its backend, reaches
// it.
func TestEarlyEvents(t *testing.T) {
	current.Store(nil)
	deliver(encodeEvent(func(w *wire.Writer) {
		w.Uvarint(wire.EventOpenURLs)
		w.Strings([]string{"myapp://first"})
	}), true)
	b := New()
	if len(b.events) != 1 {
		t.Fatalf("%d events wait", len(b.events))
	}
	if !bytes.Contains(b.events[0].msg, []byte("myapp://first")) {
		t.Errorf("event %q", b.events[0].msg)
	}
	early.events = nil
}

// File URLs from the mobile host reach the app as decoded local paths, while
// other URLs remain URL events.
func TestOpenURLs(t *testing.T) {
	_, h, a := startBackendApp(t)
	h.onUI(func() {
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventOpenURLs)
			w.Strings([]string{
				"file:///var/mobile/My%20Song%20%E6%AD%8C.flac",
				"file://localhost/var/mobile/a%20b.txt",
				"myapp://open?x=1",
			})
		}), true)
	})
	wait.Until(t, "the open URL events", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.urls) == 1 && len(a.files) == 2
	})
	a.mu.Lock()
	urls, files := slices.Clone(a.urls), slices.Clone(a.files)
	a.mu.Unlock()
	if !slices.Equal(urls, []string{"myapp://open?x=1"}) {
		t.Errorf("URLs = %q, want [myapp://open?x=1]", urls)
	}
	if !slices.Equal(files, []string{"/var/mobile/My Song 歌.flac", "/var/mobile/a b.txt"}) {
		t.Errorf("files = %q, want decoded local paths", files)
	}
}

// Non-local and malformed file URLs stay URL events, and URL metadata is not
// included in paths delivered to the file handler.
func TestOpenURLsFileURLValidation(t *testing.T) {
	_, h, a := startBackendApp(t)
	h.onUI(func() {
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventOpenURLs)
			w.Strings([]string{
				"file:///var/mobile/with%20metadata.flac?download=1#part",
				"file://server/var/mobile/remote.txt",
				"file://localhost/var/mobile/bad%zz.txt",
			})
		}), true)
	})
	wait.Until(t, "the validated file URL events", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.urls) == 2 && len(a.files) == 1
	})
	a.mu.Lock()
	urls, files := slices.Clone(a.urls), slices.Clone(a.files)
	a.mu.Unlock()
	if !slices.Equal(urls, []string{
		"file://server/var/mobile/remote.txt",
		"file://localhost/var/mobile/bad%zz.txt",
	}) {
		t.Errorf("URLs = %q, want non-local or malformed file URLs", urls)
	}
	if !slices.Equal(files, []string{"/var/mobile/with metadata.flac"}) {
		t.Errorf("files = %q, want query and fragment stripped", files)
	}
}

// A plugin's method answers through its request, or with its error.
func TestPluginCall(t *testing.T) {
	b, h := startBackend(t)
	type res struct {
		data []byte
		err  error
	}
	got := make(chan res, 2)
	call := func() {
		onMain(b, func() {
			b.PluginCall("location", "current", []byte("{}"), func(d []byte, err error) { got <- res{d, err} })
		})
	}
	call()
	wait.Until(t, "the call", func() bool { return h.called(wire.CallPluginCall) })
	h.onUI(func() {
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventPluginResult)
			w.Int(1)
			w.String(`{"a":1}`)
			w.String("")
			w.String("")
		}), true)
	})
	r := wait.For(t, "the answer", got)
	if string(r.data) != `{"a":1}` || r.err != nil {
		t.Errorf("answer %q, %v", r.data, r.err)
	}
	call()
	h.onUI(func() {
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventPluginResult)
			w.Int(2)
			w.String("")
			w.String("no")
			w.String("Denied")
		}), true)
	})
	r = wait.For(t, "the error", got)
	if pe, ok := r.err.(*platform.PluginError); !ok || pe.Code != "Denied" {
		t.Errorf("error %v", r.err)
	}
}

// Web views close with the window that holds them, and hear nothing of it.
func TestHeldViews(t *testing.T) {
	b, h := startBackend(t)
	w, _ := surfaceWindow(t, b, h)
	var v platform.WebView
	onMain(b, func() {
		var err error
		v, err = w.s.NewWebView(&platform.WindowOptions{}, &winHandler{})
		if err != nil {
			t.Error(err)
		}
		w.s.PlaceWebViews([]platform.WebViewPlacement{{WebView: v, Clip: platform.RectF{W: 10, H: 10}, Frame: platform.RectF{W: 10, H: 10}}})
	})
	wait.Until(t, "the host to hear where it goes", func() bool { return h.called(wire.CallPlaceViews) })
	child := v.(*window)
	onMain(b, func() { v.Close() })
	if !child.closed || len(w.children) != 0 {
		t.Errorf("closed %v, children %d", child.closed, len(w.children))
	}
}

// ScrollToContainer reaches the host on CreateWindow for embedded web views.
func TestHeldWebViewScrollToContainer(t *testing.T) {
	b, h := startBackend(t)
	w, _ := surfaceWindow(t, b, h)
	var mu sync.Mutex
	var got []bool
	h.mu.Lock()
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op == wire.CallCreateWindow {
			_ = r.Int()     // ID
			_ = r.Bool()    // Surface
			_ = r.Bool()    // OwnScene
			_ = r.Int()     // Background
			_ = r.Bool()    // HasBackground
			_ = r.Strings() // Schemes
			_ = r.Strings() // Scripts
			_ = r.Strings() // ScriptFlags
			_ = r.String()  // UserAgent
			_ = r.String()  // UserAgentSuffix
			_ = r.Bool()    // Inspectable
			_ = r.Bool()    // Autoplay
			_ = r.Bool()    // SwipeNavigation
			_ = r.Bool()    // PinchZoom
			_ = r.Bool()    // NoBackgroundThrottling
			stc := r.Bool() // ScrollToContainer
			parent := r.Int()
			if parent == w.id {
				mu.Lock()
				got = append(got, stc)
				mu.Unlock()
			}
		}
		return nil
	}
	h.mu.Unlock()

	for _, on := range []bool{true, false} {
		onMain(b, func() {
			v, err := w.s.NewWebView(&platform.WindowOptions{ScrollToContainer: on}, &winHandler{})
			if err != nil {
				t.Error(err)
				return
			}
			v.Close()
		})
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || !got[0] || got[1] {
		t.Fatalf("CreateWindow.ScrollToContainer = %v, want [true false]", got)
	}
}

// Four fingers open the inspector where developer tools are on, and do nothing
// in a release, whose apps may take them.
func TestFourFingers(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	touch := func(pointer int) {
		onMain(b, func() {
			w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: pointer, Phase: "down", Kind: "touch", X: float64(pointer) * 40, Y: 100})
		})
	}
	lift := func(pointer int) {
		onMain(b, func() {
			w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: pointer, Phase: "up", Kind: "touch", X: float64(pointer) * 40, Y: 100})
		})
	}
	for p := 1; p <= 4; p++ {
		touch(p)
	}
	if n := wh.kinds(platform.KeyPressed); n != 0 {
		t.Errorf("without developer tools, %d keys", n)
	}
	for p := 1; p <= 4; p++ {
		lift(p)
	}
	onMain(b, func() { w.devTools = true })
	for p := 1; p <= 4; p++ {
		touch(p)
	}
	if n := wh.kinds(platform.KeyPressed); n != 1 {
		t.Errorf("with them, %d keys", n)
	}
}

// The frame rate the content asks for reaches the host, for its display link
// to tick as often, and 0 has it tick at the display's rate again.
func TestFrameRateReachesHost(t *testing.T) {
	b, h := startBackend(t)
	w, _ := surfaceWindow(t, b, h)
	var mu sync.Mutex
	var rates []float64
	h.mu.Lock()
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op == wire.CallSetFrameRate && r.Int() == w.id {
			mu.Lock()
			rates = append(rates, r.Float())
			mu.Unlock()
		}
		return nil
	}
	h.mu.Unlock()
	onMain(b, func() {
		w.s.SetFrameRate(30)
		w.s.SetFrameRate(0)
	})
	got := func() []float64 {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(rates)
	}
	wait.Until(t, "the host to hear of both rates", func() bool { return len(got()) == 2 })
	if r := got(); r[0] != 30 || r[1] != 0 {
		t.Errorf("rates %v, want [30 0]", r)
	}
}

// On Android the content makes its EGL surface anew as the native surface
// changes size, as the screen rotates (#2219), but not as the display's
// refresh rate changes; on iOS a resize renews nothing.
func TestResizeRenewsSurface(t *testing.T) {
	for _, android := range []bool{true, false} {
		was := renewsOnResize
		renewsOnResize = android
		b, h := startBackend(t)
		w, wh := surfaceWindow(t, b, h)
		onMain(b, func() { w.s.handle = 0 })
		changed := func(handle int, width, height, refresh float64) {
			h.onUI(func() {
				deliver(encodeEvent(func(wr *wire.Writer) {
					wr.Uvarint(wire.EventSurfaceChanged)
					wr.Int(w.id)
					wr.Int(handle)
					wr.Float(width)
					wr.Float(height)
					wr.Float(2)
					wr.Float(refresh)
				}), true)
			})
			settle(h)
		}
		changed(7, 400, 800, 60)
		changed(7, 400, 800, 120)
		if n := wh.kinds(platform.SurfaceRenew); n != 0 {
			t.Fatalf("android %v: %d renewals of a surface made, its rate changed", android, n)
		}
		changed(7, 800, 400, 120)
		want := 0
		if android {
			want = 1
		}
		if n := wh.kinds(platform.SurfaceRenew); n != want {
			t.Fatalf("android %v: %d renewals after a rotation, want %d", android, n, want)
		}
		renewsOnResize = was
	}
}

// A change of light or dark that came while the app was in the background
// with no window to hear it, as the app's own choice in a process Android
// started without one (an always-on VPN), is told as the app comes back.
func TestThemeChangedInBackground(t *testing.T) {
	b, h, a := startBackendApp(t)
	var dark atomic.Bool
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op != wire.CallTheme {
			return nil
		}
		var w wire.Writer
		w.Bool(dark.Load())
		w.Int(0)
		w.Bool(false)
		w.Bool(false)
		w.Bool(false)
		w.Float(1)
		return w.Buf
	}
	bg := func(on bool) {
		h.onUI(func() {
			deliver(encodeEvent(func(wr *wire.Writer) {
				wr.Uvarint(wire.EventBackground)
				wr.Bool(on)
			}), true)
		})
		settle(h)
	}
	bg(true)
	dark.Store(true)
	bg(false)
	var isDark bool
	onMain(b, func() { isDark = b.Theme().IsDark() })
	if !isDark || a.themes.Load() != 1 {
		t.Fatalf("dark %v, told %d times", isDark, a.themes.Load())
	}
	// Coming back with no change tells nothing.
	bg(true)
	bg(false)
	if n := a.themes.Load(); n != 1 {
		t.Errorf("told %d times", n)
	}
}

// A phone's primary pointer is a finger, which does not hover, also with a
// mouse connected, which is then the most accurate of all and hovers.
func TestPointerPreferences(t *testing.T) {
	const none, coarse, fine = platform.PointerNone, platform.PointerCoarse, platform.PointerFine
	b, h, _ := startBackendApp(t)
	var touchscreen, mouse bool
	h.answer = func(op uint64, _ *wire.Reader) []byte {
		if op != wire.CallTheme {
			return nil
		}
		var w wire.Writer
		w.Bool(false)
		w.Int(0)
		w.Bool(false)
		w.Bool(false)
		w.Bool(false)
		w.Float(1)
		w.Float(0)
		w.Float(0)
		w.Int(0)
		w.Float(0)
		w.Float(0)
		w.Bool(touchscreen)
		w.Bool(mouse)
		return w.Buf
	}
	for _, tc := range []struct {
		name                string
		touchscreen, mouse  bool
		pointer, any        platform.PointerAccuracy
		noHover, noAnyHover bool
	}{
		{"finger", true, false, coarse, coarse, true, true},
		{"finger and mouse", true, true, coarse, fine, true, false},
		{"mouse", false, true, fine, fine, false, false},
		{"nothing", false, false, none, none, true, true},
	} {
		var p platform.Preferences
		onMain(b, func() {
			touchscreen, mouse = tc.touchscreen, tc.mouse
			p = b.Theme().Preferences()
		})
		if p.Pointer != tc.pointer || p.AnyPointer != tc.any || p.NoHover != tc.noHover || p.NoAnyHover != tc.noAnyHover {
			t.Errorf("%s: pointer %d, any %d, no hover %v, none hovers %v", tc.name, p.Pointer, p.AnyPointer, p.NoHover, p.NoAnyHover)
		}
	}
}

// Frame requests made in the background, such as after a memory warning, do
// not wake the host's display loop until the app returns to the foreground.
func TestRequestFrameDeferredInBackground(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	bg := func(on bool) {
		h.onUI(func() {
			deliver(encodeEvent(func(wr *wire.Writer) {
				wr.Uvarint(wire.EventBackground)
				wr.Bool(on)
			}), true)
		})
		settle(h)
	}
	bg(true)
	h.mu.Lock()
	h.calls = nil
	h.mu.Unlock()
	onMain(b, func() { w.s.RequestFrame() })
	settle(h)
	if h.called(wire.CallRequestFrame) {
		t.Fatal("requested a frame from the host while in the background")
	}
	h.onUI(func() {
		deliver(encodeEvent(func(wr *wire.Writer) {
			wr.Uvarint(wire.EventMemoryWarning)
		}), true)
	})
	settle(h)
	if wh.kinds(platform.SurfaceLowMemory) != 1 {
		t.Fatalf("low memory events = %d, want 1", wh.kinds(platform.SurfaceLowMemory))
	}
	if h.called(wire.CallRequestFrame) {
		t.Fatal("memory warning requested a frame from the host while in the background")
	}
	bg(false)
	wait.Until(t, "the deferred frame to be asked for", func() bool { return h.called(wire.CallRequestFrame) })
}

// A mouse's or a trackpad's quick presses count, as on the desktop: a
// double click selects a word, a triple one a line. A pen's taps do too.
func TestMouseDoubleClicks(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	for _, c := range []struct {
		what    string
		kind    string
		x, time float64
		buttons int
		want    int
	}{
		{"a click", "mouse", 100, 10, 1, 1},
		{"a second one soon after", "mouse", 102, 10.2, 1, 2},
		{"a third", "mouse", 102, 10.4, 1, 3},
		{"one of the other button", "mouse", 102, 10.5, 2, 1},
		{"one elsewhere", "mouse", 140, 10.6, 2, 1},
		{"one later", "mouse", 140, 12, 2, 1},
		// Up for 60 days: past what 32 bits of milliseconds hold.
		{"a click after months", "mouse", 100, 5184000, 1, 1},
		{"a slow second one", "mouse", 100, 5184001, 1, 1},
		{"a quick third", "mouse", 100, 5184001.2, 1, 2},
		{"a pen's tap", "pen", 200, 5184010, 1, 1},
		{"a pen's second, further off than a mouse's", "pen", 207, 5184010.2, 1, 2},
	} {
		wh.mu.Lock()
		before := len(wh.events)
		wh.mu.Unlock()
		onMain(b, func() {
			for _, phase := range []string{"down", "up"} {
				w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 1, Phase: phase, Kind: c.kind, X: c.x, Y: 50, Buttons: c.buttons, Time: c.time})
			}
		})
		wh.mu.Lock()
		var got []int
		for _, e := range wh.events[before:] {
			if e.Kind == platform.PointerDown || e.Kind == platform.PointerUp {
				got = append(got, e.Clicks)
			}
		}
		wh.mu.Unlock()
		if len(got) != 2 || got[0] != c.want || got[1] != c.want {
			t.Errorf("%s: pressed and released with clicks %v, want %d both", c.what, got, c.want)
		}
	}
}

// A mouse's buttons and the modifier keys held with it come as on the
// desktop: the secondary button opens menus, Shift+click selects up to there.
func TestMouseButtonsAndModifiers(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	onMain(b, func() {
		for _, e := range []wire.TouchEvent{
			{Phase: "down", Kind: "mouse", Buttons: 2, Time: 1},
			{Phase: "up", Kind: "mouse", Buttons: 1, Time: 1.1},
			{Phase: "down", Kind: "mouse", Buttons: 4, Time: 2, Mods: 2},
			{Phase: "up", Kind: "mouse", Buttons: 1, Time: 2.1, Mods: 2},
			{Phase: "down", Kind: "mouse", Buttons: 1, Time: 3, Mods: 1},
			{Phase: "up", Kind: "mouse", Buttons: 1, Time: 3.1},
			{Phase: "down", Kind: "touch", Buttons: 1, Time: 4, Mods: 8},
			{Phase: "up", Kind: "touch", Buttons: 1, Time: 4.1, Mods: 8},
		} {
			e.ID, e.Pointer = w.id, 1
			w.s.touch(&e)
		}
		r := wire.Reader{Buf: encodeEvent(func(ev *wire.Writer) {
			ev.Int(w.id)
			for range 4 {
				ev.Float(1)
			}
			ev.Bool(true)
			ev.String("")
			ev.Int(3)
		})}
		b.handleSurface(wire.EventScroll, &r, &wire.Writer{})
	})
	wh.mu.Lock()
	defer wh.mu.Unlock()
	type press struct {
		kind   platform.SurfaceEventKind
		button int
		mods   platform.Modifiers
	}
	var got []press
	for _, e := range wh.events {
		switch e.Kind {
		case platform.PointerDown, platform.PointerUp, platform.PointerScroll:
			got = append(got, press{e.Kind, e.Button, e.Mods})
		}
	}
	want := []press{
		{platform.PointerDown, 1, 0}, {platform.PointerUp, 1, 0},
		{platform.PointerDown, 2, platform.ModCtrl}, {platform.PointerUp, 2, platform.ModCtrl},
		{platform.PointerDown, 0, platform.ModShift}, {platform.PointerUp, 0, 0},
		{platform.PointerDown, 0, platform.ModSuper}, {platform.PointerUp, 0, platform.ModSuper},
		{platform.PointerScroll, 0, platform.ModShift | platform.ModCtrl},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// A pen (an Apple Pencil, a stylus) presses, moves and lifts as a pointer
// of its own, with its pressure, as on the desktop; a mouse stays a mouse.
func TestPenIsAPen(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	onMain(b, func() {
		for _, e := range []wire.TouchEvent{
			{Phase: "down", Kind: "pen", X: 10, Y: 20, Pressure: 0.25, Buttons: 1, Time: 10.25, TiltX: -20, TiltY: 15, Twist: 90},
			{Phase: "move", Kind: "pen", X: 12, Y: 22, Pressure: 0.75, Buttons: 1, Time: 10.5, TiltX: -30, TiltY: 20, Twist: 180},
			{Phase: "move", Kind: "pen", X: 13, Y: 23, Pressure: 0, Buttons: 1, Time: 10.6, TiltX: -35, TiltY: 22, Twist: 225},
			{Phase: "up", Kind: "pen", X: 12, Y: 22, Pressure: 0, Buttons: 1, Time: 10.75, TiltX: -40, TiltY: 25, Twist: 270},
			{Phase: "move", Kind: "mouse", X: 30, Y: 40, Pressure: 0.5},
		} {
			e.ID, e.Pointer = w.id, 1
			w.s.touch(&e)
		}
	})
	wh.mu.Lock()
	defer wh.mu.Unlock()
	var got []platform.SurfaceEvent
	for _, e := range wh.events {
		switch e.Kind {
		case platform.PointerDown, platform.PointerMove, platform.PointerUp:
			got = append(got, e)
		}
	}
	want := []struct {
		kind          platform.SurfaceEventKind
		pointer       platform.PointerKind
		pressure      float64
		pressureKnown bool
		time          float64
		tiltX         int
		tiltY         int
		twist         int
	}{
		{platform.PointerDown, platform.PointerPen, 0.25, true, 10250, -20, 15, 90},
		{platform.PointerMove, platform.PointerPen, 0.75, true, 10500, -30, 20, 180},
		{platform.PointerMove, platform.PointerPen, 0, true, 10600, -35, 22, 225},
		{platform.PointerUp, platform.PointerPen, 0, false, 10750, -40, 25, 270},
		{platform.PointerMove, platform.PointerMouse, 0, false, 0, 0, 0, 0},
	}
	if len(got) != len(want) {
		t.Fatalf("%d pointer events, want %d: %+v", len(got), len(want), got)
	}
	for i, e := range got {
		if w := want[i]; e.Kind != w.kind || e.Pointer != w.pointer || e.Pressure != w.pressure ||
			e.PressureKnown != w.pressureKnown || e.Time != w.time ||
			e.TiltX != w.tiltX || e.TiltY != w.tiltY || e.Twist != w.twist {
			t.Errorf("event %d: %+v, want kind %v pointer %v pressure %v known %v time %v tilt %v/%v twist %v", i, e,
				w.kind, w.pointer, w.pressure, w.pressureKnown, w.time, w.tiltX, w.tiltY, w.twist)
		}
	}
}
