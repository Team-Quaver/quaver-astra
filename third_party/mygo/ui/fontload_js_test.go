//go:build js

package ui

import (
	"syscall/js"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
)

// fakeFonts is a page whose text is 10 DIPs a character, or 20 in the
// face a FontFace registered once loadFont ran.
const fakeFonts = `(() => {
	let loaded = ""
	globalThis.FontFace = class {
		constructor(family) { this.family = family }
		load() { return new Promise(done => { globalThis.loadFont = () => { loaded = this.family; done(this) } }) }
	}
	globalThis.document = {
		fonts: { add() {} },
		createElement: () => ({ getContext: () => ({
			measureText(s) {
				const w = [...s].length * (loaded && this.font.includes(loaded) ? 20 : 10)
				return { width: w, fontBoundingBoxAscent: 8, fontBoundingBoxDescent: 2, actualBoundingBoxAscent: 5,
					actualBoundingBoxDescent: 2, actualBoundingBoxLeft: 0, actualBoundingBoxRight: w }
			},
			getImageData: (x, y, w, h) => ({ data: new Uint8ClampedArray(w * h * 4) }),
			setTransform() {}, clearRect() {}, fillRect() {}, fillText() {}, save() {}, restore() {}, scale() {}, translate() {},
		}) }),
	}
})()`

// Browsers load a font registered in the background: once it has, the
// windows open lay out the text that names it anew, until they close.
func TestBrowserFontLoads(t *testing.T) {
	js.Global().Call("eval", fakeFonts)
	t.Cleanup(func() {
		for _, name := range []string{"document", "FontFace", "loadFont"} {
			js.Global().Delete(name)
		}
	})
	// open opens a window with a text in family, which runs what is posted
	// to it as width tells how wide the text is.
	open := func(family string) (conn *surface.Conn, posted chan func(), width func() float32) {
		posted = make(chan func(), 16)
		conn = &surface.Conn{Surface: &testSurface{}, Post: func(fn func()) { posted <- fn }}
		var label Element
		View(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				label = Text("four").Style(style.Font(family))
			})
		}).AttachContent(conn)
		return conn, posted, func() float32 {
			for len(posted) > 0 {
				(<-posted)()
			}
			conn.Event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
			return label.Bounds().W
		}
	}
	load := func(family string, width func() float32) {
		if w := width(); w != 40 {
			t.Fatalf("before %s, the text is %v wide, want 40", family, w)
		}
		if err := RegisterFont(goregular.TTF, family); err != nil {
			t.Fatal(err)
		}
		js.Global().Call("loadFont")
		wait.Until(t, "the text laid out in "+family, func() bool { return width() == 80 })
	}
	a, postedA, width := open("Late")
	load("Late", width)

	b, _, width := open("Second")
	a.Detach()
	for len(postedA) > 0 {
		<-postedA
	}
	load("Second", width)
	if len(postedA) != 0 {
		t.Error("a window closed hears of the fonts that load")
	}
	b.Detach()
}
