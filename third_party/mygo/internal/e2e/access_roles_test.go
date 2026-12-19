//go:build !js

package e2e

import (
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// landmarksAndLiveRegions shows a region, a search landmark, an article,
// a log, a timer, an alert, a tab panel, the main, banner, content information, complementary and form landmarks, a toolbar's rule and a table's row header, labelled to be found but for
// the rule, which is the toolbar's only child but its buttons.
func landmarksAndLiveRegions(frames *atomic.Int32) func() {
	return func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(10)).Draw(countFrames(frames)).Children(func() {
			ui.Column().Role(platform.RoleRegion).Label("Activity").Children(func() {
				ui.Text("Ann joined")
			})
			ui.Row().Role(platform.RoleSearch).Label("Site search").Children(func() {
				ui.Button("Go")
			})
			ui.Column().Role(platform.RoleArticle).Label("Post by Ann").Children(func() {
				ui.Text("Shipped the beta")
			})
			ui.Column().Role(platform.RoleLog).Label("Messages").Children(func() {
				ui.Text("Hi")
			})
			ui.Row().Role(platform.RoleTimer).Label("Time left").Children(func() {
				ui.Text("5:00")
			})
			ui.Column().Role(platform.RoleAlert).Label("Error").Children(func() {
				ui.Text("Name is required")
			})
			ui.Row().Role(ui.RoleToolbar).Label("Format").Style(style.Height(24), style.Gap(4)).Children(func() {
				ui.Button("Bold")
				ui.Divider().Role(ui.RoleSeparator)
				ui.Button("Left")
			})
			ui.Row().Role(platform.RoleBanner).Label("Top bar").Children(func() {
				ui.Text("Mail")
			})
			ui.Column().Role(platform.RoleMain).Label("Messages area").Children(func() {
				ui.Text("Hello")
			})
			ui.Column().Role(platform.RoleComplementary).Label("Folders").Children(func() {
				ui.Text("Inbox")
			})
			ui.Row().Role(platform.RoleContentInfo).Label("Footer").Children(func() {
				ui.Text("3 unread")
			})
			ui.Column().Role(platform.RoleForm).Label("Sign in").Children(func() {
				ui.Text("Password")
			})
			ui.Column().Role(ui.RoleTabPanel).Label("Settings panel").Children(func() {
				ui.Text("Volume")
			})
			ui.Column().Role(ui.RoleTable).Label("Prices").Children(func() {
				ui.Row().Role(ui.RoleRow).Children(func() {
					ui.Text("Apples").Role(platform.RoleRowHeader)
					ui.Text("3").Role(ui.RoleCell)
				})
			})
		})
	}
}

// TestAccessLandmarksAndLiveRegions reads, as screen readers do, the
// roles WAI-ARIA's Core Accessibility API Mappings give a region, a
// search landmark, an article, a log, a timer, an alert, a separator and
// a row header on each platform.
func TestAccessLandmarksAndLiveRegions(t *testing.T) {
	var frames atomic.Int32
	w := newWindow(t, mygo.WindowOptions{Title: "Landmarks and live regions", Width: 400, Height: 400, Content: ui.View(landmarksAndLiveRegions(&frames))})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	if _, ok := accessibility(w); !ok {
		t.Skip("accessibility automation not available on this platform")
	}
	// The roles by label; the separator, unlabelled, by "".
	want := map[string]map[string]string{
		"darwin": {"Activity": "AXGroup/AXLandmarkRegion", "Site search": "AXGroup/AXLandmarkSearch",
			"Post by Ann": "AXGroup/AXDocumentArticle", "Messages": "AXGroup/AXApplicationLog", "Time left": "AXGroup/AXApplicationTimer",
			"Error": "AXGroup/AXApplicationAlert", "": "AXSplitter", "Apples": "AXCell", "Settings panel": "AXGroup",
			"Top bar": "AXGroup/AXLandmarkBanner", "Messages area": "AXGroup/AXLandmarkMain", "Folders": "AXGroup/AXLandmarkComplementary", "Footer": "AXGroup/AXLandmarkContentInfo",
			"Sign in": "AXGroup/AXLandmarkForm"},
		// GTK 4 presents regions, banners and main landmarks as fillers,
		// and searches as forms; it has no role of complementary content
		// nor of content information, groups.
		"linux": {"Activity": "filler", "Site search": "form", "Post by Ann": "article", "Messages": "log", "Time left": "timer", "Error": "alert", "": "separator",
			"Apples": "row header", "Settings panel": "panel",
			"Top bar": "filler", "Messages area": "filler", "Folders": "grouping", "Footer": "grouping",
			"Sign in": "form"},
		"windows": {"Activity": "Group", "Site search": "Group", "Post by Ann": "Group", "Messages": "Group", "Time left": "Group", "Error": "Group", "": "Separator",
			"Apples": "HeaderItem", "Settings panel": "Pane",
			"Top bar": "Group", "Messages area": "Group", "Folders": "Group", "Footer": "Group",
			"Sign in": "Group"},
	}[runtime.GOOS]
	if want == nil {
		t.Skipf("no roles to expect on %s", runtime.GOOS)
	}
	for label, role := range want {
		eventually(t, label+" as "+role, func() bool {
			nodes, _ := accessibility(w)
			for _, n := range nodes {
				if n.label == label && n.role == role {
					return true
				}
			}
			return false
		})
	}
}

// TestAccessDeletionInsertion reads, as screen readers do, the roles
// Core-AAM gives ARIA's deletion and insertion, an old price struck out
// and the new one, on each platform.
func TestAccessDeletionInsertion(t *testing.T) {
	var frames atomic.Int32
	view := func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(6)).Draw(countFrames(&frames)).Children(func() {
			ui.Text("$40").Style(style.Strikethrough(true)).Role(ui.RoleDeletion)
			ui.Text("$30").Role(ui.RoleInsertion)
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Deletion and insertion", Width: 300, Height: 200, Content: ui.View(view)})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	if _, ok := accessibility(w); !ok {
		t.Skip("accessibility automation not available on this platform")
	}
	want := map[string]map[string]string{
		"darwin":  {"$40": "AXGroup/AXDeleteStyleGroup", "$30": "AXGroup/AXInsertStyleGroup"},
		"linux":   {"$40": "label", "$30": "label"}, // GTK 4 has no roles of these: their text
		"windows": {"$40": "Text", "$30": "Text"},
	}[runtime.GOOS]
	if want == nil {
		t.Skipf("no roles to expect on %s", runtime.GOOS)
	}
	for label, role := range want {
		eventually(t, label+" as "+role, func() bool {
			nodes, _ := accessibility(w)
			for _, n := range nodes {
				if n.label == label && n.role == role {
					return true
				}
			}
			return false
		})
	}
}
