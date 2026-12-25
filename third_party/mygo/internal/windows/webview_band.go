//go:build windows && (amd64 || arm64)

package windows

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
)

// A web view with ScrollToContainer is as tall as its page, which the
// native UI around it scrolls. WebView2 draws no more of a view than about
// 16k pixels (the GPU's largest texture), and leaves the rest of a taller
// one blank: a page taller than tallestPage lays out that tall, its band,
// scrolled to the part of the view that shows. bandScript keeps it there,
// in the world of keys.js of each of its documents: Go asks it for a band
// (Runtime.evaluate in that world, which it learns as the script first
// tells through its binding), and it tells where the page is through
// bandBinding once the page drew there, as when the page moved as it grew
// or shrank. The view shows the page from where it told, never from where
// it was asked to be.

// tallestPage is the tallest, in pixels, that a page of a web view with
// ScrollToContainer lays out.
const tallestPage = 8192

// bandBinding is the binding bandScript tells where the page is through,
// in pixels (y), and whether it tells it first in its document.
const bandBinding = "mygoBand"

// bandScript runs in each document of a web view with ScrollToContainer,
// and in its top frame does nothing until asked for a band
// (window.__mygoBand), but tell where the page is, first, so that Go
// learns its world. Asked, it scrolls the page to the band and answers
// where the page is once it drew there. It keeps it there from then on:
// the page itself has nothing to scroll, as its container scrolls it, but
// it might, as to show the match of a find, and goes back to its band, or
// as near as it can while it is too short for it, and on to it as it
// grows. It tells where the page is once it drew there whenever it moved.
// What may change how far the page scrolls without scrolling it, as
// content overflowing a body of height: 100% grows, has it look again in
// the next frame: a change of the DOM, a load, fonts, the end of a
// transition or an animation, a resize. It hears of the page loading and
// scrolling on the window as these go down to the document, which the
// page cannot stop. While it keeps a band the page's vertical overflow is
// hidden, as a page of a view as tall as it has: no scroll bar, and the
// keys that would scroll it go to the container (keys.js). Asked for none
// (a negative band), it puts the page back at its top, and leaves its
// overflow and its scrolling to it.
const bandScript = `(() => {
	if (window.top !== window || window.__mygoBand) return;
	let asked = -1, told = 0, telling = false, later = false, watching = false, overflow;
	const loaded = new Promise(r => document.readyState === 'loading' ? addEventListener('DOMContentLoaded', r, {once: true, capture: true}) : r());
	const at = () => scrollY * devicePixelRatio;
	const tell = first => { try { mygoBand(JSON.stringify({y: told = at(), first})); } catch {} };
	const drawn = () => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)));
	const go = () => { if (asked >= 0 && Math.abs(at() - asked) >= 1) scrollTo({left: scrollX, top: asked / devicePixelRatio, behavior: 'instant'}); };
	const keep = () => {
		if (asked < 0) return;
		go();
		if (telling) return;
		telling = true;
		drawn().then(() => { telling = false; if (asked >= 0 && Math.abs(at() - told) >= 1) tell(false); });
	};
	const soon = () => {
		if (later) return;
		later = true;
		requestAnimationFrame(() => { later = false; keep(); });
	};
	window.__mygoBand = async y => {
		await loaded;
		const root = document.documentElement.style;
		if (!watching) {
			watching = true;
			addEventListener('scroll', e => e.target === document && keep(), true);
			addEventListener('resize', soon);
			new ResizeObserver(soon).observe(document.documentElement);
			new MutationObserver(soon).observe(document, {childList: true, subtree: true, attributes: true, characterData: true});
			for (const type of ['load', 'transitionend', 'animationend']) addEventListener(type, soon, true);
			document.fonts?.addEventListener?.('loadingdone', soon);
		}
		if (y >= 0 && asked < 0) {
			overflow = [root.getPropertyValue('overflow-y'), root.getPropertyPriority('overflow-y')];
			root.setProperty('overflow-y', 'hidden', 'important');
		} else if (y < 0 && asked >= 0) {
			scrollTo({left: scrollX, top: 0, behavior: 'instant'});
			root.setProperty('overflow-y', ...overflow);
		}
		asked = y;
		go();
		await drawn();
		return String(told = at());
	};
	tell(true);
})();`

// placeBand is (*window).placeBand once NewWebView makes a web view with
// ScrollToContainer: only apps that can make web views in native UI link
// bands, their script and the DevTools calls it makes, as they do the
// script of keys.
var placeBand func(w *window, height, top, visible float32, radii *[4]float32) (float32, float32)

// placeBand returns how far down the page of a web view height pixels
// tall lays out and how tall, for the part from top, visible pixels tall,
// to show, all in the page's pixels: a page taller than tallestPage shows
// from where it told it is, and is asked for another band as nextBand
// says; a page no taller is put back at its top and left to scroll
// itself, as one that never was. radii loses the corners of the page's
// ends the band does not reach.
func (w *window) placeBand(height, top, visible float32, radii *[4]float32) (float32, float32) {
	if w.controller == 0 || !w.opts.ScrollToContainer {
		return 0, height
	}
	if height <= tallestPage {
		if w.bandKept && !w.banding {
			w.askBand(-1)
		}
		return 0, height
	}
	if want, ask := nextBand(w.band, w.bandAsked, w.bandKept, height, top, visible); ask && !w.banding && w.bandWorld != 0 {
		w.askBand(want)
	}
	if w.band > 0 {
		radii[0], radii[1] = 0, 0
	}
	if w.band < height-tallestPage {
		radii[2], radii[3] = 0, 0
	}
	return w.band, tallestPage
}

// nextBand returns the band of a page height pixels tall with the part
// from top, visible pixels tall, in its middle, and whether to ask the
// page for it: at once if the page keeps no band yet, as it could scroll
// itself, else once the part nears an edge of the band it shows from,
// band, short of the page's ends, unless the page is there already or on
// its way, having been asked for it (asked). A page too short for the
// band asked for stops as near as it can, and goes on to it as it grows.
func nextBand(band, asked float32, kept bool, height, top, visible float32) (float32, bool) {
	last := height - tallestPage
	want := float32(math.Round(float64(min(max(top-(tallestPage-visible)/2, 0), last))))
	if !kept {
		return want, true
	}
	margin := max(0, min(visible, (tallestPage-visible)/2))
	near := band > last || band > 0 && top < band+margin || band < last && top+visible > band+tallestPage-margin
	return want, near && want != band && want != asked
}

// keepBands has each document of a web view with ScrollToContainer run
// bandScript in the world of keys.js, with bandBinding, once
// forwardUnhandledKeys enabled the domains and subscribed to
// Runtime.bindingCalled.
func (w *window) keepBands(logFailure func(string, error)) {
	params, err := json.Marshal(map[string]string{"source": bandScript, "worldName": keysWorld})
	if err != nil {
		return
	}
	w.devtools("Runtime.addBinding", `{"name":"`+bandBinding+`","executionContextName":"`+keysWorld+`"}`, logFailure)
	w.devtools("Page.addScriptToEvaluateOnNewDocument", string(params), logFailure)
}

// bandTold handles bandScript telling where the page is, from its world
// ctx: told first, from a new page, which keeps no band yet. What a page
// gone tells after that, from another process, is not the page's.
func (w *window) bandTold(ctx int, payload string) {
	var told struct {
		Y     float32 `json:"y"`
		First bool    `json:"first"`
	}
	if json.Unmarshal([]byte(payload), &told) != nil {
		return
	}
	if told.First {
		w.bandWorld = ctx
		w.bandGen++
		w.banding, w.bandKept = false, false
	} else if ctx != w.bandWorld {
		return
	}
	w.band = told.Y
	w.showBand()
}

// askBand asks the page for the band y pixels from its top, or for none
// if y is negative, and shows it where it is once it drew there.
func (w *window) askBand(y float32) {
	gen := w.bandGen
	w.banding, w.bandAsked, w.bandKept = true, y, y >= 0
	params := fmt.Sprintf(`{"expression":"window.__mygoBand(%g)","contextId":%d,"awaitPromise":true,"returnByValue":true}`, y, w.bandWorld)
	w.devtools("Runtime.evaluate", params, func(res string, err error) {
		if gen != w.bandGen {
			return
		}
		w.banding = false
		var out struct {
			Result struct {
				Value string `json:"value"`
			} `json:"result"`
		}
		if err != nil || json.Unmarshal([]byte(res), &out) != nil {
			return
		}
		got, err := strconv.ParseFloat(out.Result.Value, 32)
		if err != nil {
			return
		}
		w.band = float32(got)
		w.showBand()
	})
}

// showBand places the web view again, where its page shows from now.
func (w *window) showBand() {
	if w.host == nil {
		return
	}
	if s := w.host.surface; s != nil && s.layer != nil && w.shown {
		w.placeEmbedded()
		s.layer.commit()
	}
}
