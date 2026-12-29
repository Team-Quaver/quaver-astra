package ui

import "github.com/egoist/mygo/style"

// linkStyle is the look of a Link.
var linkStyle = &lazyStyle{make: func() style.Attr {
	return style.Of(style.TextColor(style.Palette.Accent), style.Cursor(style.CursorPointer), style.Hover(style.Underline(true)))
}}

// linkContrast is what a Link adds under HighContrast.
var linkContrast = &lazyStyle{make: func() style.Attr { return style.Underline(true) }}

// Link returns a text that opens url in the browser when clicked, or
// activated from the keyboard (Enter or Space while it has the focus). In
// the theme's accent, it is underlined while the pointer is on it, and
// always where the desktop asks for more contrast (HighContrast). With
// an empty url, it does what its OnClick says:
//
//	ui.Link("Learn more", "https://example.com")
//	ui.Link("Undo", "").OnClick(undo)
//
// A url that is a path, as "/notes/42" or "edit", goes to that page of
// the Router showing the link. Inside a RichText, a link is one of the
// sentence's runs, which wraps with its words:
//
//	ui.RichText(func() {
//		ui.Text("Read ")
//		ui.Link("the guide", "https://example.com/guide")
//		ui.Text(" first.")
//	})
func Link[V StringValue](label V, url string) Element {
	c := cur()
	el := Text(label).baseStyle(linkStyle.get()).Focusable().Role(RoleLink)
	// Underlined at rest too where the desktop asks for more contrast, so
	// that a link shows by more than its color (WCAG G182). A style of
	// the app's, set after, still wins.
	el.Style(style.When(func() bool { return c.Preferences().HighContrast }, linkContrast.get()))
	if url != "" {
		e, id := c.e, el.id
		if e.n(id).kind == kindRun {
			// Assistive technology reads where a link of a RichText goes.
			e.x(id).accOf().value = url
		}
		el.OnClick(func() {
			// A path goes to the page of the router the link is in.
			if linkNavigate == nil || !linkNavigate(e, id, url) {
				e.openURL(url)
			}
		})
	}
	return el
}

// urlOpener is a host that opens URLs: a window's, or a Tester's.
type urlOpener interface{ openURL(url string) }

// openURL opens url in the browser.
func (e *engine) openURL(url string) {
	if o, ok := e.host.(urlOpener); ok && url != "" {
		o.openURL(url)
	}
}

func (h *windowHost) openURL(url string) {
	if h.conn.OpenURL != nil {
		h.conn.OpenURL(url, nil)
	}
}
