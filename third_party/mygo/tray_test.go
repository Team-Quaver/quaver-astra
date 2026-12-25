//go:build !js

package mygo

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

// NewTray tells the icon what it was made with: its image, title, tool
// tip and menu, and nothing it was made without.
func TestTrayOptions(t *testing.T) {
	before := len(fb.TrayStates())
	menu := NewMenu([]*MenuItem{{ID: "about", Label: "About"}})
	rate, err := NewTray(TrayOptions{
		ID: "rate", Icon: []byte("png"), IconIsTemplate: true,
		Title: "60K", MonospacedTitle: true, ToolTip: "the rate", Menu: menu,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer rate.Destroy()
	quiet, err := NewTray(TrayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer quiet.Destroy()

	states := fb.TrayStates()
	if len(states) != before+2 {
		t.Fatalf("%d icons were told of, want %d", len(states), before+2)
	}
	st := states[before]
	if st.ID != "rate" || string(st.Image) != "png" || !st.ImageIsTemplate ||
		st.Title != "60K" || st.ToolTip != "the rate" || st.Menu == nil ||
		len(st.Menu.Items) != 1 || st.Menu.Items[0].Label != "About" {
		t.Fatalf("the icon was told %+v", st)
	}
	if got := fb.TrayStates()[before+1]; got.ID != "" || got.Title != "" || got.Menu != nil {
		t.Fatalf("an icon of no options was told %+v", got)
	}

	// An image the system refuses fails the icon, which is removed, and
	// nothing is told of after it.
	fb.TrayImageError = errors.New("no room")
	t.Cleanup(func() { fb.TrayImageError = nil })
	refused, err := NewTray(TrayOptions{Icon: []byte("png"), Title: "60K"})
	if err == nil || refused != nil {
		t.Fatalf("an icon the system refused: %v, %v", refused, err)
	}
	if got := fb.TrayStates()[before+2]; got.Title != "" || string(got.Image) != "" || !got.Destroyed {
		t.Fatalf("after the refused image the icon was told %+v", got)
	}
}

// TestTrayAutomationHook exposes a tray's metadata and menu through the
// optional inspector hook, invokes nested and normal items on the main thread,
// and removes the tray when it is destroyed.
func TestTrayAutomationHook(t *testing.T) {
	old := surface.TrayAutomate
	t.Cleanup(func() { surface.TrayAutomate = old })
	var inspected surface.TrayAutomation
	removed := false
	surface.TrayAutomate = func(tr surface.TrayAutomation) func() {
		inspected = tr
		return func() { removed = true }
	}
	normal, nested := 0, 0
	menu := NewMenu([]*MenuItem{
		{Label: "Play", Click: func(*MenuItem, *Window) { normal++ }},
		{Label: "Playback", Submenu: []*MenuItem{
			{Label: "Next", Checked: true, Click: func(*MenuItem, *Window) { nested++ }},
		}},
		{Label: "Disabled", Disabled: true, Click: func(*MenuItem, *Window) { t.Error("disabled item clicked") }},
		Separator(),
	})
	tray, err := NewTray(TrayOptions{ID: "player", Title: "Player", ToolTip: "Now playing", Menu: menu})
	if err != nil {
		t.Fatal(err)
	}
	if inspected.ID() != "player" || inspected.Title() != "Player" || inspected.ToolTip() != "Now playing" {
		t.Fatalf("tray metadata: %q %q %q", inspected.ID(), inspected.Title(), inspected.ToolTip())
	}
	snap := inspected.Menu()
	if snap == nil || len(snap.Items) != 4 || snap.Items[1].Submenu == nil || !snap.Items[1].Submenu.Items[0].Checked {
		t.Fatalf("tray menu snapshot: %+v", snap)
	}
	if got := inspected.Invoke(snap.Items[0].ID); got != nil || normal != 1 {
		t.Fatalf("normal item: %v, callback count %d", got, normal)
	}
	if got := inspected.Invoke(snap.Items[1].Submenu.Items[0].ID); got != nil || nested != 1 {
		t.Fatalf("nested item: %v, callback count %d", got, nested)
	}
	if got := inspected.Invoke(snap.Items[2].ID); got == nil || normal != 1 {
		t.Fatalf("disabled item: %v, callback count %d", got, normal)
	}
	if got := inspected.Invoke(snap.Items[3].ID); got == nil {
		t.Fatal("separator was clickable")
	}
	if snap.Items[3].Type != platform.MenuItemSeparator {
		t.Fatalf("separator type %v", snap.Items[3].Type)
	}
	tray.Destroy()
	if !removed {
		t.Error("destroyed tray remained in the inspector")
	}
}

// The setters tell the icon of the change, SetMenu(nil) takes the menu
// away so clicks reach OnClick, and PopUpMenu shows it.
func TestTraySetters(t *testing.T) {
	rate, err := NewTray(TrayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer rate.Destroy()
	i := len(fb.TrayStates()) - 1

	if err := rate.SetIcon([]byte("new"), true); err != nil {
		t.Fatal(err)
	}
	rate.SetTitle("1.3M")
	rate.SetToolTip("faster")
	rate.SetMenu(NewMenu([]*MenuItem{{ID: "about", Label: "About"}}))
	st := fb.TrayStates()[i]
	if string(st.Image) != "new" || !st.ImageIsTemplate || st.Title != "1.3M" ||
		st.ToolTip != "faster" || st.Menu == nil || len(st.Menu.Items) != 1 {
		t.Fatalf("the icon was told %+v", st)
	}

	rate.SetMenu(nil)
	if st := fb.TrayStates()[i]; st.Menu != nil {
		t.Fatalf("the menu was taken away, the icon has %v", st.Menu)
	}
	rate.PopUpMenu()
	if got := fb.TrayStates()[i].PopUps; got != 1 {
		t.Fatalf("the menu was shown %d times", got)
	}
}

// Concurrent SetMenu calls converge: the icon ends with the menu the
// tray keeps, which PopUpMenu shows. Calls reach the main thread in post
// order, so the menu is kept there, in the order the icon is told.
func TestTraySetMenuConcurrentConverges(t *testing.T) {
	rate, err := NewTray(TrayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer rate.Destroy()
	i := len(fb.TrayStates()) - 1
	for round := range 300 {
		var wg sync.WaitGroup
		start := make(chan struct{})
		for g := range 4 {
			wg.Go(func() {
				<-start
				rate.SetMenu(NewMenu([]*MenuItem{{Label: fmt.Sprintf("round%d-g%d", round, g)}}))
			})
		}
		close(start)
		wg.Wait()
		want := onMainValue(func() string { return rate.menu.items[0].Label })
		got := fb.TrayStates()[i].Menu
		if got == nil || len(got.Items) != 1 || got.Items[0].Label != want {
			t.Fatalf("round %d: the tray keeps %q, the icon was told %+v", round, want, got)
		}
	}
}

// Bounds is where the icon sits, clicks reach the listeners while they
// are on, and Destroy takes the icon away for good.
func TestTrayClicksAndBounds(t *testing.T) {
	rate, err := NewTray(TrayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	i := len(fb.TrayStates()) - 1
	if got := rate.Bounds(); got != (Rectangle{X: 1300, Width: 30, Height: 25}) {
		t.Fatalf("the icon is at %+v", got)
	}

	// A click has somewhere to go while a listener is on, and nowhere
	// once it is off.
	clicks := 0
	off := rate.OnClick(func() { clicks++ })
	onMain(func() {}) // the icon was told it answers activation
	if !fb.TrayStates()[i].Activatable {
		t.Error("an icon with a click listener answers no activation")
	}
	onMain(func() { fb.ClickTray(i) })
	if clicks != 1 {
		t.Fatalf("the icon was clicked %d times", clicks)
	}
	off()
	onMain(func() {})
	if fb.TrayStates()[i].Activatable {
		t.Error("an icon whose click listener is off still answers activation")
	}
	onMain(func() { fb.ClickTray(i) })
	if clicks != 1 {
		t.Fatalf("after off the icon was clicked %d times", clicks)
	}

	rights := 0
	rate.OnRightClick(func() { rights++ })
	onMain(func() { fb.RightClickTray(i) })
	if rights != 1 {
		t.Fatalf("the icon was right-clicked %d times", rights)
	}

	rate.Destroy()
	if st := fb.TrayStates()[i]; !st.Destroyed {
		t.Error("the destroyed icon is still there")
	}
	if got := rate.Bounds(); got != (Rectangle{}) {
		t.Fatalf("the destroyed icon is at %+v", got)
	}
	// Nothing is told of the icon after it is gone.
	rate.SetTitle("1.3M")
	if got := fb.TrayStates()[i].Title; got != "" {
		t.Fatalf("the destroyed icon was told of %q", got)
	}
}

func TestTrayAccessibilitySizeAndFileDrop(t *testing.T) {
	tray, err := NewTray(TrayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer tray.Destroy()
	i := len(fb.TrayStates()) - 1

	tray.SetAccessibilityLabel("Upload shelf")
	if got := fb.TrayStates()[i].AccessibilityLabel; got != "Upload shelf" {
		t.Fatalf("AccessibilityLabel = %q, want %q", got, "Upload shelf")
	}

	// Sizes that aren't positive are rejected without reaching the backend.
	for _, dims := range [][2]int{{0, 18}, {-1, 18}, {18, 0}, {18, -22}} {
		if err := tray.SetIconSize([]byte("png"), true, dims[0], dims[1]); err == nil {
			t.Errorf("SetIconSize(%d, %d) = nil, want error", dims[0], dims[1])
		}
	}
	if err := tray.SetIconSize([]byte("spark"), false, 64, 22); err != nil {
		t.Fatalf("SetIconSize valid: %v", err)
	}
	st := fb.TrayStates()[i]
	if string(st.Image) != "spark" || st.ImageIsTemplate || st.ImageWidth != 64 || st.ImageHeight != 22 {
		t.Fatalf("SetIconSize state = %+v", st)
	}
	// Empty png clears the image while preserving explicit dimensions.
	if err := tray.SetIconSize(nil, false, 18, 18); err != nil {
		t.Fatalf("SetIconSize clear: %v", err)
	}
	if got := fb.TrayStates()[i].Image; len(got) != 0 {
		t.Fatalf("cleared image = %q, want empty", got)
	}

	tray.SetFileDropEnabled(true)
	if !fb.TrayStates()[i].FileDropEnabled {
		t.Fatal("FileDropEnabled = false, want true")
	}
	var hovers []bool
	var drops [][]string
	offHover := tray.OnFileDragOver(func(over bool) { hovers = append(hovers, over) })
	offDrop := tray.OnFileDrop(func(paths []string) { drops = append(drops, paths) })

	onMain(func() {
		fb.DragFilesOverTray(i, true)
		fb.DropFilesOnTray(i, []string{"/tmp/a.png", "/tmp/b.txt"})
		fb.DragFilesOverTray(i, false)
	})
	if len(hovers) != 2 || !hovers[0] || hovers[1] {
		t.Fatalf("hovers = %v, want [true false]", hovers)
	}
	if len(drops) != 1 || len(drops[0]) != 2 || drops[0][0] != "/tmp/a.png" || drops[0][1] != "/tmp/b.txt" {
		t.Fatalf("drops = %v", drops)
	}

	// While listeners are still registered, disabling file drops suppresses
	// drag/drop delivery just like the real backend.
	tray.SetFileDropEnabled(false)
	if fb.TrayStates()[i].FileDropEnabled {
		t.Fatal("FileDropEnabled = true after disable")
	}
	onMain(func() {
		fb.DragFilesOverTray(i, true)
		fb.DropFilesOnTray(i, []string{"/tmp/c.txt"})
	})
	if len(hovers) != 2 || len(drops) != 1 {
		t.Fatalf("disabled tray still delivered drag/drop: hovers=%v drops=%v", hovers, drops)
	}

	// Re-enabling after unsubscribing delivers nothing to removed listeners.
	offHover()
	offDrop()
	tray.SetFileDropEnabled(true)
	onMain(func() {
		fb.DragFilesOverTray(i, true)
		fb.DropFilesOnTray(i, []string{"/tmp/d.txt"})
	})
	if len(hovers) != 2 || len(drops) != 1 {
		t.Fatalf("unsubscribed listeners still fired: hovers=%v drops=%v", hovers, drops)
	}
}

// Removable configures whether the user may ⌘-drag the icon out of the menu
// bar, Visible reports its current visibility, SetVisible changes it, and
// OnVisibleChange fires when it changes.
func TestTrayRemovableAndVisibility(t *testing.T) {
	icon, err := NewTray(TrayOptions{ID: "removable", Removable: true})
	if err != nil {
		t.Fatal(err)
	}
	i := len(fb.TrayStates()) - 1
	if st := fb.TrayStates()[i]; !st.Removable || !st.Visible {
		t.Fatalf("removable tray state = %+v, want Removable=true Visible=true", st)
	}
	if !icon.Visible() {
		t.Fatal("Visible() = false, want true")
	}

	var events []bool
	off := icon.OnVisibleChange(func(visible bool) { events = append(events, visible) })

	// System-initiated removal (e.g. ⌘-drag off the menu bar).
	onMain(func() { fb.SetTrayVisible(i, false) })
	if icon.Visible() {
		t.Fatal("Visible() = true after removal, want false")
	}
	if len(events) != 1 || events[0] != false {
		t.Fatalf("OnVisibleChange events = %v, want [false]", events)
	}

	// Restoring visibility via SetVisible(true).
	icon.SetVisible(true)
	if !icon.Visible() {
		t.Fatal("Visible() = false after SetVisible(true), want true")
	}
	if len(events) != 2 || events[1] != true {
		t.Fatalf("OnVisibleChange events = %v, want [false true]", events)
	}

	off()
	icon.SetVisible(false)
	if len(events) != 2 {
		t.Fatalf("after off, OnVisibleChange received %v", events)
	}

	icon.Destroy()
	if icon.Visible() {
		t.Fatal("Visible() = true after Destroy, want false")
	}
}

// TestTrayOnMenuWillOpen checks that a menu made as it opens is the one
// the icon shows, its items carry their IDs for the backends to match the
// items of the last menu, and its clicks reach the items made then.
func TestTrayOnMenuWillOpen(t *testing.T) {
	tray, err := NewTray(TrayOptions{Menu: NewMenu([]*MenuItem{{ID: "before", Label: "Before"}})})
	if err != nil {
		t.Fatal(err)
	}
	defer tray.Destroy()
	i := len(fb.TrayStates()) - 1

	opens := 0
	clicked := false
	var made *MenuItem
	off := tray.OnMenuWillOpen(func() {
		opens++
		made = &MenuItem{ID: "latency", Label: "18 ms", Click: func(*MenuItem, *Window) { clicked = true }}
		tray.SetMenu(NewMenu([]*MenuItem{made}))
	})
	onMain(func() { fb.OpenTrayMenu(i) })
	if opens != 1 {
		t.Fatalf("OnMenuWillOpen ran %d times as the menu opened", opens)
	}
	got := fb.TrayStates()[i].Menu
	if got == nil || len(got.Items) != 1 || got.Items[0].Label != "18 ms" || got.Items[0].Key != "latency" {
		t.Fatalf("the icon shows %+v, want the menu made as it opened", got)
	}
	onMain(func() { fb.ClickMenuItem(got.Items[0].ID) })
	if !clicked {
		t.Error("a click on an item made as the menu opened did not reach it")
	}

	off()
	onMain(func() { fb.OpenTrayMenu(i) })
	if opens != 1 {
		t.Errorf("after off OnMenuWillOpen ran %d times", opens)
	}
	tray.OnMenuWillOpen(func() { opens++ })
	tray.SetMenu(nil)
	onMain(func() { fb.OpenTrayMenu(i) })
	if opens != 1 {
		t.Errorf("an icon with no menu was told its menu opens")
	}
}
