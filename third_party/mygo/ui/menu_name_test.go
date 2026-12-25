package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// A menu button's menu is named by the button, as ARIA's menu button
// pattern has it: by its Label, what labels it (LabelledBy), or its text,
// unless the app names the menu.
func TestMenuButtonNamesItsMenu(t *testing.T) {
	for _, c := range []struct {
		name string
		make func(m *MenuParts)
		want string
	}{
		{"label", func(m *MenuParts) { m.Trigger.Label("More") }, "More"},
		{"text", func(m *MenuParts) { m.Trigger.Children(func() { Text("Sort") }) }, "Sort"},
		{"labelled by", func(m *MenuParts) {
			l := Text("Font size")
			m.Trigger.LabelledBy(l).Children(func() { Text("12") })
		}, "Font size"},
	} {
		t.Run(c.name, func(t *testing.T) {
			open := NewSignal(true)
			var panelName string
			tt := NewTester(func() {
				m := MenuBase(open)
				c.make(m)
				m.Popup(func(panel Element) {
					if panelName != "" {
						panel.Label(panelName)
					}
					m.Item().Label("First").Children(func() { Text("First") })
				})
			}, 300, 300)
			tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
			accessNode(t, tt.accessTree(), platform.RoleMenu, c.want)
			// Named by the app, it keeps its name.
			open.Set(false)
			tt.Frame()
			panelName = "Choices"
			open.Set(true)
			tt.Frame()
			accessNode(t, tt.accessTree(), platform.RoleMenu, "Choices")
		})
	}
}
