//go:build !mygo_noinspector && !js

package mygo

import (
	"testing"

	"github.com/egoist/mygo/internal/fake"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestContentInspector toggles the inspector of native UI with the Toggle
// Developer Tools role, beside the content and not as a web inspector, in
// development builds, and not where DevTools are off.
func TestContentInspector(t *testing.T) {
	var box ui.Element
	view := func() {
		ui.Box().Ref(&box).Style(style.Width(style.Fill), style.Height(style.Fill))
	}
	width := func() (w float32) {
		onMain(func() { w = box.Bounds().W })
		return w
	}
	// Development builds turn DevTools on: Toggle Developer Tools opens
	// the inspector of native UI beside the content, not a web inspector.
	w, fw, s := contentWindow(t, view)
	if got := width(); got != 300 {
		t.Fatalf("the content is %v wide", got)
	}
	onMain(func() { performRole(RoleToggleDevTools, w) })
	frame(s)
	if got := width(); got != 150 {
		t.Errorf("beside the inspector, the content is %v wide", got)
	}
	if fw.IsDevToolsOpened() {
		t.Error("the role opened a web inspector")
	}
	onMain(func() { performRole(RoleToggleDevTools, w) })
	frame(s)
	if got := width(); got != 300 {
		t.Errorf("with the inspector closed, the content is %v wide", got)
	}

	off := NewWindow(WindowOptions{Width: 300, Height: 200, Content: ui.View(view), Page: PageOptions{DevTools: DevToolsDisabled}})
	t.Cleanup(off.Destroy)
	so := off.conn.Surface.(*fake.Surface)
	onMain(func() { so.Frame() })
	onMain(func() { performRole(RoleToggleDevTools, off) })
	frame(so)
	if got := width(); got != 300 {
		t.Errorf("without DevTools, the role opened the inspector: the content is %v wide", got)
	}
}
