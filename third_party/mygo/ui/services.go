package ui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/internal/reactive"
)

// After runs fn on the main thread once d has passed, as an event handler
// runs, batched and untracked, and returns a function cancelling it: a
// copy button that says "Copied" for two seconds, text revealed a word at
// a time. A Tester runs it as its clock passes the time (Tester.Advance).
func (c *Context) After(d time.Duration, fn func()) (cancel func()) {
	return c.e.schedule(d, fn)
}

// WriteClipboard puts text on the system clipboard.
func (c *Context) WriteClipboard(text string) {
	if cb := c.e.host.clipboard(); cb != nil {
		cb.WriteText(text)
	}
}

// Locale returns the language of the window's interface, as a BCP 47 tag
// such as "en-US" or "zh-Hans": "" when the system does not tell. A
// binding, memo or effect reading it runs again when it changes.
func (c *Context) Locale() string {
	readChanges(&c.e.localeSig)
	if reactive.InBody() {
		// Read once: a change of the language makes the view anew.
		c.e.langInBody = true
	}
	if h, ok := c.e.host.(localeHost); ok {
		return h.locale()
	}
	return ""
}

// localeHost is a host that knows the interface's language: a window's,
// or a Tester's (Tester.SetLocale).
type localeHost interface{ locale() string }

// ShortcutText writes a key with modifiers as menus show it: "⇧⌘K" on a
// Mac, "Ctrl+Shift+K" elsewhere.
func ShortcutText(mods Modifiers, key Key) string { return shortcutText(mods, key) }

// Blur clears keyboard focus and dismisses the software keyboard.
// Call on the UI thread.
func (c *Context) Blur() {
	if c == nil || c.e == nil || c.e.closed {
		return
	}
	c.e.byFinger = false
	c.e.focusAfter = nil
	c.e.revealFocus = false
	c.e.setFocus(0, false)
	c.e.updateTextInput()
}

// SafeToOpen reports whether a link to url can open in the system when
// others wrote it, as a message, a language model's reply or a pasted
// document: an http, https or mailto address. Other schemes and paths
// open files and run programs (on Windows, "calc" and \\host\x.exe
// run), and javascript: runs script in a browser. Markdown views and the
// rich text editor open only these, unless the app opens links itself.
func SafeToOpen(url string) bool {
	for i := 0; i < len(url); i++ {
		if c := url[i]; c < ' ' || c == 0x7f || c == '\\' {
			return false
		}
	}
	scheme, _, ok := strings.Cut(url, ":")
	if !ok {
		return false
	}
	switch strings.ToLower(scheme) {
	case "http", "https", "mailto":
		return true
	}
	return false
}
