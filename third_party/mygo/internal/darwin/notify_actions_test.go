//go:build darwin && !ios

package darwin

import (
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// TestActionIdentifiers checks the response's identifiers of a click and a
// dismissal against UserNotifications' constants.
func TestActionIdentifiers(t *testing.T) {
	load()
	for name, want := range map[string]string{
		"UNNotificationDefaultActionIdentifier": unDefaultActionIdentifier,
		"UNNotificationDismissActionIdentifier": unDismissActionIdentifier,
	} {
		p, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
		if err != nil {
			t.Fatal(err)
		}
		if got := goString(**(**id)(unsafe.Pointer(&p))); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

// TestCategory checks the category made of a set of actions: named for
// them, the same name for the same set, each action with its options.
func TestCategory(t *testing.T) {
	load()
	actions := []platform.NotificationAction{
		{ID: "read", Title: "Mark as read"},
		{ID: "open", Title: "Open", Foreground: true},
		{ID: "delete", Title: "Delete", Destructive: true},
	}
	ident := categoryIdentifier(actions)
	// Must match Host.categoryIdentifier in internal/mobile/ios/Sources/MyGoHost/Host.swift.
	if want := "mygo.actions.gvcjr9c5i3fy"; ident != want {
		t.Fatalf("categoryIdentifier = %q, want %q", ident, want)
	}
	if !strings.HasPrefix(ident, "mygo.actions.") || ident != categoryIdentifier(slices.Clone(actions)) {
		t.Fatalf("categoryIdentifier = %q, not stable", ident)
	}
	other := slices.Clone(actions)
	other[0].Foreground = true
	if categoryIdentifier(other) == ident || categoryIdentifier(actions[:2]) == ident {
		t.Error("different actions have the same category")
	}
	t.Cleanup(func() {
		release(categories[ident])
		delete(categories, ident)
		delete(pendingCategories, ident)
	})
	withPool(func() {
		content := autorelease(alloc("UNMutableNotificationContent"))
		setCategory(content, actions)
		if got := goString(send(content, "categoryIdentifier")); got != ident {
			t.Errorf("categoryIdentifier = %q, want %q", got, ident)
		}
		if !pendingCategories[ident] {
			t.Error("the category is not pending")
		}
		buttons := arrayItems(send(categories[ident], "actions"))
		if len(buttons) != len(actions) {
			t.Fatalf("%d actions, want %d", len(buttons), len(actions))
		}
		for i, want := range []struct {
			id, title string
			options   int
		}{{"read", "Mark as read", 0}, {"open", "Open", 1 << 2}, {"delete", "Delete", 1 << 1}} {
			b := buttons[i]
			if id, title, opts := goString(send(b, "identifier")), goString(send(b, "title")), sendInt(b, "options"); id != want.id || title != want.title || opts != want.options {
				t.Errorf("action %d = %q %q %d, want %q %q %d", i, id, title, opts, want.id, want.title, want.options)
			}
		}
	})
}
