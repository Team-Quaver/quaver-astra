package ui

import (
	"testing"
	"time"
)

// TestTooltipDescriptionRepeatingName: a tip that only repeats its
// element's name is not read again as its description, as HTML-AAM has it
// for title; what else describes the element stays.
func TestTooltipDescriptionRepeatingName(t *testing.T) {
	name := NewSignal("Play")
	tt := NewTester(func() {
		Button("Close").Tooltip("Close")
		Button("Save").Tooltip("Save (Ctrl+S)")
		Button("×").Label("Dismiss").Tooltip("Dismiss")
		Button("Send").Tooltip("Send").Invalid(true).Description("Sends the draft")
		Button("Help").Description("Help").Tooltip("Help")
		Button("Toggle").Label(name).Tooltip("Pause")
		// A link among the words of a text has a node of its own.
		RichText(func() {
			Link("docs", "https://a.example").Tooltip("docs")
			Text(" and ")
			Link("more", "https://b.example").Tooltip("Read more")
		})
	}, 300, 300)
	defer tt.Close()
	tt.Frame()

	check := func(name, want string) {
		t.Helper()
		n, ok := tt.AccessByRole(RoleButton, name)
		if !ok {
			t.Fatalf("no button named %q", name)
		}
		if n.Description != want {
			t.Errorf("%s is described as %q, not %q", name, n.Description, want)
		}
	}
	check("Close", "")
	check("Save", "Save (Ctrl+S)")
	check("Dismiss", "")
	check("Send", "Sends the draft")
	// What Description says is the app's own, even as it repeats the name.
	check("Help", "Help")

	for name, want := range map[string]string{"docs": "", "more": "Read more"} {
		if n, ok := tt.AccessByRole(RoleLink, name); !ok || n.Description != want {
			t.Errorf("link %s is described as %q (found %v), not %q", name, n.Description, ok, want)
		}
	}

	check("Play", "Pause")
	name.Set("Pause")
	tt.Frame()
	check("Pause", "")

	// The tip still shows.
	tt.Hover("Close")
	tt.Advance(time.Second)
	if !tt.HasText("Close") || len(tt.e.layers) == 0 {
		t.Error("the tip that repeats the name does not show")
	}
}
