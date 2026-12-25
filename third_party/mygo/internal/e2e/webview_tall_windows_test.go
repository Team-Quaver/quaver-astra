package e2e

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestContentWindowWebViewTallPage scrolls the container of a web view
// with ScrollToContainer, as tall as its page and taller than WebView2
// draws (about 16k pixels), near its end: the page lays out no taller
// than WebView2 draws, scrolled to the part on screen, and a click there
// reaches what shows under it.
func TestContentWindowWebViewTallPage(t *testing.T) {
	const rows, rowHeight, to = 400, 100, 35000
	reader := ui.NewSignal[*mygo.WebView](nil)
	scroll := ui.NewScrollState()
	w := newWindow(t, mygo.WindowOptions{Title: "Tall web view", Width: 400, Height: 300, Content: ui.View(func() {
		ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Column().Style(style.Align(style.Stretch)).Children(func() { webViewSlot(reader, style.Height(rows*rowHeight)) })
		})
	})})
	r, err := w.NewWebView(mygo.WebViewOptions{ScrollToContainer: true})
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { reader.Set(r) })
	var page strings.Builder
	page.WriteString(`<body style="margin:0" onmousedown="window.hit = event.target.id">`)
	for i := range rows {
		fmt.Fprintf(&page, `<div id="r%d" style="height:%dpx"></div>`, i, rowHeight)
	}
	page.WriteString(`<script>requestAnimationFrame(() => requestAnimationFrame(() => { window.ready = true }))</script></body>`)
	r.Page().LoadHTML(page.String(), "")
	waitForPage(t, r.Page(), "window.ready")
	// Kept at its band from the first, as the page could scroll itself.
	eventually(t, "the page kept at its top", func() bool {
		ok, _ := mygo.EvalAs[bool](r.Page(), "getComputedStyle(document.documentElement).overflowY === 'hidden' && scrollY === 0")
		return ok
	})
	mygo.RunOnMain(func() { scroll.ScrollTo(0, to) })
	eventually(t, "the page to lay out within what WebView2 draws, scrolled to the part on screen", func() bool {
		ok, _ := mygo.EvalAs[bool](r.Page(), fmt.Sprintf("innerHeight * devicePixelRatio <= 16384 && scrollY <= %d && scrollY + innerHeight >= %d", to, to+300))
		return ok
	})
	// The page scrolls before the view moves to where it shows: a click
	// meanwhile may land elsewhere.
	want := fmt.Sprintf("r%d", (to+150)/rowHeight)
	eventually(t, "a click to reach "+want, func() bool {
		if !click(w, 100, 150) {
			t.Skip("click automation not available")
		}
		hit, _ := mygo.EvalAs[string](r.Page(), "window.hit || ''")
		return hit == want
	})
	// A new page starts at its top, and is kept at the part on screen.
	r.Page().LoadHTML(page.String(), "")
	waitForPage(t, r.Page(), "window.ready")
	eventually(t, "the new page to show the part on screen", func() bool {
		ok, _ := mygo.EvalAs[bool](r.Page(), fmt.Sprintf("!window.hit && scrollY <= %d && scrollY + innerHeight >= %d", to, to+300))
		return ok
	})
	eventually(t, "a click on the new page to reach "+want, func() bool {
		click(w, 100, 150)
		hit, _ := mygo.EvalAs[string](r.Page(), "window.hit || ''")
		return hit == want
	})
}

// TestContentWindowWebViewTallPageShort scrolls back and forth past the
// end of a page shorter than its web view, which is taller than WebView2
// draws: the page stays at its end, short of each band asked for, and no
// DevTools call is left waiting for it to move.
func TestContentWindowWebViewTallPageShort(t *testing.T) {
	const rows, rowHeight = 300, 100
	reader := ui.NewSignal[*mygo.WebView](nil)
	scroll := ui.NewScrollState()
	w := newWindow(t, mygo.WindowOptions{Title: "Short web view", Width: 400, Height: 300, Content: ui.View(func() {
		ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Column().Style(style.Align(style.Stretch)).Children(func() { webViewSlot(reader, style.Height(40000)) })
		})
	})})
	r, err := w.NewWebView(mygo.WebViewOptions{ScrollToContainer: true})
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { reader.Set(r) })
	var page strings.Builder
	page.WriteString(`<body style="margin:0">`)
	for range rows {
		fmt.Fprintf(&page, `<div style="height:%dpx"></div>`, rowHeight)
	}
	page.WriteString(`<script>requestAnimationFrame(() => requestAnimationFrame(() => { window.ready = true }))</script></body>`)
	r.Page().LoadHTML(page.String(), "")
	waitForPage(t, r.Page(), "window.ready")
	for _, to := range []float32{35000, 33000, 36000, 34000} {
		mygo.RunOnMain(func() { scroll.ScrollTo(0, to) })
		eventually(t, "the page to stay at its end", func() bool {
			ok, _ := mygo.EvalAs[bool](r.Page(), fmt.Sprintf("await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))); return scrollY + innerHeight >= %d", rows*rowHeight-1))
			return ok
		})
	}
	eventually(t, "no DevTools call left waiting", func() bool {
		var n int
		mygo.RunOnMain(func() { n = win.TestDevToolsWaiting(w.NativeHandle()) })
		return n == 0
	})
}

// TestContentWindowWebViewTallPageStopsEvents scrolls the container of a
// web view taller than WebView2 draws, whose page stops an event at its
// document before it reaches the window: the page is kept at the part on
// screen, and goes back to it when it scrolls itself.
func TestContentWindowWebViewTallPageStopsEvents(t *testing.T) {
	const rows, rowHeight, to = 20000, 2, 35000
	for _, event := range []string{"DOMContentLoaded", "scroll"} {
		t.Run(event, func(t *testing.T) {
			reader := ui.NewSignal[*mygo.WebView](nil)
			scroll := ui.NewScrollState()
			w := newWindow(t, mygo.WindowOptions{Title: "Tall web view", Width: 400, Height: 300, Content: ui.View(func() {
				ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					ui.Column().Style(style.Align(style.Stretch)).Children(func() { webViewSlot(reader, style.Height(rows*rowHeight)) })
				})
			})})
			r, err := w.NewWebView(mygo.WebViewOptions{ScrollToContainer: true})
			if err != nil {
				t.Fatal(err)
			}
			mygo.RunOnMain(func() { reader.Set(r) })
			var page strings.Builder
			// So many rows, the page is still loading as it is asked for its band.
			fmt.Fprintf(&page, `<script>document.addEventListener(%q, e => e.stopPropagation())</script><body style="margin:0">`, event)
			for range rows {
				fmt.Fprintf(&page, `<div style="height:%dpx">row</div>`, rowHeight)
			}
			page.WriteString(`<script>requestAnimationFrame(() => requestAnimationFrame(() => { window.ready = true }))</script></body>`)
			r.Page().LoadHTML(page.String(), "")
			waitForPage(t, r.Page(), "window.ready")
			mygo.RunOnMain(func() { scroll.ScrollTo(0, to) })
			onScreen := fmt.Sprintf("await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))); return scrollY <= %d && scrollY + innerHeight >= %d", to, to+300)
			eventually(t, "the page to scroll to the part on screen", func() bool {
				ok, _ := mygo.EvalAs[bool](r.Page(), onScreen)
				return ok
			})
			if _, err := r.Page().Eval("scrollTo(0, 0)"); err != nil {
				t.Fatal(err)
			}
			eventually(t, "the page to go back to the part on screen", func() bool {
				ok, _ := mygo.EvalAs[bool](r.Page(), onScreen)
				return ok
			})
		})
	}
}

// TestContentWindowWebViewTallPageCollapses makes a web view taller than
// WebView2 draws, then shorter than its page and no taller than WebView2
// draws, then tall again: the page scrolls itself while the view is short,
// as it did before, with its overflow its own, and lays out at its band
// again once the view is tall.
func TestContentWindowWebViewTallPageCollapses(t *testing.T) {
	const rows, rowHeight, to = 400, 100, 35000
	reader := ui.NewSignal[*mygo.WebView](nil)
	height := ui.NewSignal[float32](600)
	scroll := ui.NewScrollState()
	w := newWindow(t, mygo.WindowOptions{Title: "Collapsing web view", Width: 400, Height: 300, Content: ui.View(func() {
		ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Column().Style(style.Align(style.Stretch)).Children(func() {
				ui.Dynamic(func() { webViewSlot(reader, style.Height(height.Get())) })
			})
		})
	})})
	r, err := w.NewWebView(mygo.WebViewOptions{ScrollToContainer: true})
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { reader.Set(r) })
	var page strings.Builder
	page.WriteString(`<body style="margin:0">`)
	for range rows {
		fmt.Fprintf(&page, `<div style="height:%dpx"></div>`, rowHeight)
	}
	page.WriteString(`<script>requestAnimationFrame(() => requestAnimationFrame(() => { window.ready = true }))</script></body>`)
	r.Page().LoadHTML(page.String(), "")
	waitForPage(t, r.Page(), "window.ready")
	mygo.RunOnMain(func() {
		height.Set(rows * rowHeight)
		scroll.ScrollTo(0, to)
	})
	banded := fmt.Sprintf("getComputedStyle(document.documentElement).overflowY === 'hidden' && scrollY <= %d && scrollY + innerHeight >= %d", to, to+300)
	eventually(t, "the page to scroll to the part on screen", func() bool {
		ok, _ := mygo.EvalAs[bool](r.Page(), banded)
		return ok
	})
	mygo.RunOnMain(func() { height.Set(600) })
	eventually(t, "the page to scroll itself", func() bool {
		ok, _ := mygo.EvalAs[bool](r.Page(), "scrollTo(0, 250); await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))); return innerHeight < 1000 && Math.abs(scrollY - 250) < 1 && getComputedStyle(document.documentElement).overflowY !== 'hidden'")
		return ok
	})
	mygo.RunOnMain(func() {
		height.Set(rows * rowHeight)
		scroll.ScrollTo(0, to)
	})
	eventually(t, "the page to scroll to the part on screen again", func() bool {
		ok, _ := mygo.EvalAs[bool](r.Page(), banded)
		return ok
	})
}

// TestContentWindowWebViewTallPageGrows scrolls a web view taller than
// WebView2 draws past the end of its page, which then grows to it, as its
// body does or past a body as tall as the view: the page stops at its
// end, short of the band asked for, and goes on to the band once it can,
// where a click reaches what shows.
func TestContentWindowWebViewTallPageGrows(t *testing.T) {
	const rows, first, rowHeight, to = 400, 300, 100, 35000
	for _, layout := range []struct{ name, style string }{
		{"its body", ""},
		{"past its body", "html, body { height: 100% }"},
	} {
		t.Run(layout.name, func(t *testing.T) {
			reader := ui.NewSignal[*mygo.WebView](nil)
			scroll := ui.NewScrollState()
			w := newWindow(t, mygo.WindowOptions{Title: "Growing web view", Width: 400, Height: 300, Content: ui.View(func() {
				ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					ui.Column().Style(style.Align(style.Stretch)).Children(func() { webViewSlot(reader, style.Height(rows*rowHeight)) })
				})
			})})
			r, err := w.NewWebView(mygo.WebViewOptions{ScrollToContainer: true})
			if err != nil {
				t.Fatal(err)
			}
			mygo.RunOnMain(func() { reader.Set(r) })
			var page strings.Builder
			fmt.Fprintf(&page, `<style>%s</style><body style="margin:0" onmousedown="window.hit = event.target.id">`, layout.style)
			for i := range first {
				fmt.Fprintf(&page, `<div id="r%d" style="height:%dpx"></div>`, i, rowHeight)
			}
			page.WriteString(`<script>requestAnimationFrame(() => requestAnimationFrame(() => { window.ready = true }))</script></body>`)
			r.Page().LoadHTML(page.String(), "")
			waitForPage(t, r.Page(), "window.ready")
			mygo.RunOnMain(func() { scroll.ScrollTo(0, to) })
			// Two frames on, it has heard of its scrolling.
			eventually(t, "the page to stop at its end", func() bool {
				ok, _ := mygo.EvalAs[bool](r.Page(), fmt.Sprintf("await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))); return innerHeight * devicePixelRatio <= 16384 && scrollY + innerHeight >= %d", first*rowHeight-1))
				return ok
			})
			if _, err := r.Page().Eval(fmt.Sprintf(`for (let i = %d; i < %d; i++) {
	const row = document.createElement('div')
	row.id = 'r' + i
	row.style.height = '%dpx'
	document.body.append(row)
}`, first, rows, rowHeight)); err != nil {
				t.Fatal(err)
			}
			eventually(t, "the page to go on to the part on screen", func() bool {
				ok, _ := mygo.EvalAs[bool](r.Page(), fmt.Sprintf("scrollY <= %d && scrollY + innerHeight >= %d", to, to+300))
				return ok
			})
			want := fmt.Sprintf("r%d", (to+150)/rowHeight)
			eventually(t, "a click to reach "+want, func() bool {
				if !click(w, 100, 150) {
					t.Skip("click automation not available")
				}
				hit, _ := mygo.EvalAs[string](r.Page(), "window.hit || ''")
				return hit == want
			})
		})
	}
}

// TestWindowPageAfterScrollToContainer loads a page in a window of its own
// once a web view with ScrollToContainer was made: bands are such web
// views' alone.
func TestWindowPageAfterScrollToContainer(t *testing.T) {
	reader := ui.NewSignal[*mygo.WebView](nil)
	host := newWindow(t, mygo.WindowOptions{Title: "Host", Width: 300, Height: 200, Content: ui.View(func() {
		webViewSlot(reader, style.Height(200))
	})})
	r, err := host.NewWebView(mygo.WebViewOptions{ScrollToContainer: true})
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { reader.Set(r) })
	r.Page().LoadHTML(`<script>window.ready = true</script>`, "")
	waitForPage(t, r.Page(), "window.ready")
	w := newWindow(t, mygo.WindowOptions{Title: "Page", Width: 300, Height: 200})
	w.Page().LoadHTML(`<script>window.ready = true</script>`, "")
	waitFor(t, w, "window.ready")
}

// TestContentWindowWebViewTallPageScaled scrolls a web view taller than
// WebView2 draws, in a scroll view a transform scales by half: its band
// is in the page's pixels, at the part on screen.
func TestContentWindowWebViewTallPageScaled(t *testing.T) {
	const rows, rowHeight, to = 400, 100, 35000
	reader := ui.NewSignal[*mygo.WebView](nil)
	scroll := ui.NewScrollState()
	w := newWindow(t, mygo.WindowOptions{Title: "Scaled tall web view", Width: 400, Height: 300, Content: ui.View(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Pose(style.Transform{Scale: 0.5, OriginX: style.Frac(0), OriginY: style.Frac(0)})).Children(func() {
			ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Column().Style(style.Align(style.Stretch)).Children(func() { webViewSlot(reader, style.Height(rows*rowHeight)) })
			})
		})
	})})
	r, err := w.NewWebView(mygo.WebViewOptions{ScrollToContainer: true})
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { reader.Set(r) })
	var page strings.Builder
	page.WriteString(`<body style="margin:0">`)
	for range rows {
		fmt.Fprintf(&page, `<div style="height:%dpx"></div>`, rowHeight)
	}
	page.WriteString(`<script>requestAnimationFrame(() => requestAnimationFrame(() => { window.ready = true }))</script></body>`)
	r.Page().LoadHTML(page.String(), "")
	waitForPage(t, r.Page(), "window.ready")
	mygo.RunOnMain(func() { scroll.ScrollTo(0, to) })
	eventually(t, "the page to lay out within what WebView2 draws, scrolled to the part on screen", func() bool {
		ok, _ := mygo.EvalAs[bool](r.Page(), fmt.Sprintf("innerHeight * devicePixelRatio <= 16384 && scrollY <= %d && scrollY + innerHeight >= %d", to, to+300))
		return ok
	})
}
