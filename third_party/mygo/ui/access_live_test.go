package ui

import (
	"slices"
	"strconv"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func wantTold(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

// TestStatusRead checks that a status whose text changes is read out
// once, and not again in the frames after it.
func TestStatusRead(t *testing.T) {
	saved := NewSignal(0)
	tt := NewTester(func() {
		Text(func() string { return "Saved " + strconv.Itoa(saved.Get()) + " files" }).Role(RoleStatus)
	}, 300, 100)
	tt.UseScreenReader()
	tt.Frame()
	wantTold(t, "Announcements at attach", tt.Announcements())
	saved.Set(2)
	tt.Frame()
	wantTold(t, "Announcements", tt.Announcements(), "Saved 2 files")
	tt.Frame()
	tt.Frame()
	wantTold(t, "Announcements later", tt.Announcements())
	wantTold(t, "Alerts", tt.Alerts())
}

// TestStatusBeforeScreenReader checks that what a status showed before
// the screen reader came is not read.
func TestStatusBeforeScreenReader(t *testing.T) {
	text := NewSignal("Ready")
	tt := NewTester(func() { Text(text).Role(RoleStatus) }, 300, 100)
	tt.Frame()
	tt.UseScreenReader()
	tt.Frame()
	wantTold(t, "Announcements at attach", tt.Announcements())
	text.Set("Done")
	tt.Frame()
	wantTold(t, "Announcements", tt.Announcements(), "Done")
}

// TestLogRead checks that what is added to a log is read once, its rows
// read whole, and that the rows already there are not.
func TestLogRead(t *testing.T) {
	lines := NewSignalFunc([]string{"hi"}, slices.Equal[[]string])
	tt := NewTester(func() {
		Column().Role(RoleLog).Label("Chat").Children(func() {
			For(lines, func(s string) string { return s }, func(s string) {
				Row().Children(func() {
					Text("Ann:")
					Text(s)
				})
			})
		})
	}, 300, 200)
	tt.Frame()
	tt.UseScreenReader()
	tt.Frame()
	lines.Set([]string{"hi", "hello again"})
	tt.Frame()
	wantTold(t, "Announcements", tt.Announcements(), "Ann: hello again")
	tt.Frame()
	wantTold(t, "Announcements later", tt.Announcements())
}

// TestAlertRead checks that an alert is read out at once as it shows, in
// Alerts, not in Announcements, and once.
func TestAlertRead(t *testing.T) {
	show := NewSignal(false)
	tt := NewTester(func() {
		Text("Page")
		Show(show.Get, func() { Text("Disk full").Role(RoleAlert) })
	}, 300, 100)
	tt.UseScreenReader()
	tt.Frame()
	show.Set(true)
	tt.Frame()
	wantTold(t, "Announcements", tt.Announcements())
	wantTold(t, "Alerts", tt.Alerts(), "Disk full")
	tt.Frame()
	wantTold(t, "Alerts later", tt.Alerts())
}

// TestAnnounceAndStatus checks that an announcement and a status of one
// frame are each read once, and that reading the tree between frames
// neither swallows nor repeats them.
func TestAnnounceAndStatus(t *testing.T) {
	var c *Context
	text := NewSignal("A")
	tt := NewTester(func() {
		c = Current()
		Text(text).Role(RoleStatus)
	}, 300, 100)
	tt.UseScreenReader()
	tt.Frame()
	handle(func() {
		text.Set("B")
		c.Announce("Hello")
	})
	tt.accessTree()
	tt.Frame()
	got := tt.Announcements()
	slices.Sort(got)
	wantTold(t, "Announcements", got, "B", "Hello")
	tt.accessTree()
	tt.Frame()
	wantTold(t, "Announcements later", tt.Announcements())
}

// TestStatusInsideLogReadOnce checks that a status inside a log is read
// as the log's, not on its own as well.
func TestStatusInsideLogReadOnce(t *testing.T) {
	n := NewSignal(1)
	tt := NewTester(func() {
		Column().Role(RoleLog).Children(func() {
			Text(func() string { return strconv.Itoa(n.Get()) + " new" }).Role(RoleStatus)
		})
	}, 300, 100)
	tt.UseScreenReader()
	tt.Frame()
	n.Set(2)
	tt.Frame()
	wantTold(t, "Announcements", tt.Announcements())
}

// TestTesterAccessKeepsAnnouncements checks that reading the tree between
// frames neither swallows nor repeats a status's announcement.
func TestTesterAccessKeepsAnnouncements(t *testing.T) {
	text := NewSignal("A")
	tt := NewTester(func() { Text(text).Role(RoleStatus) }, 300, 100)
	tt.UseScreenReader()
	tt.Frame()
	text.Set("B")
	tt.Frame()
	tt.AccessAll()
	tt.AccessNamed("B")
	tt.Frame()
	tt.AccessAll()
	wantTold(t, "Announcements", tt.Announcements(), "B")
	tt.AccessAll()
	wantTold(t, "Announcements later", tt.Announcements())
}

// TestTesterAnnouncementsWithoutScreenReader checks that what the app
// announces is returned without a screen reader, once, and no alert is.
func TestTesterAnnouncementsWithoutScreenReader(t *testing.T) {
	tt := NewTester(func() {
		c := Current()
		Text("x").Role(RoleAlert)
		Button("Go").OnClick(func() { c.Announce("Went") })
	}, 300, 100)
	tt.Click("Go")
	wantTold(t, "Announcements", tt.Announcements(), "Went")
	wantTold(t, "Announcements again", tt.Announcements())
	wantTold(t, "Alerts", tt.Alerts())
}

// TestLiveRegions checks what logs and alerts read out: what a log gains
// once it showed, politely, whole for what is added with content of its
// own, and an alert's text as it appears and as it changes, at once.
// Timers and what was there as assistive technology came read nothing.
func TestLiveRegions(t *testing.T) {
	messages := NewSignalFunc([]string{"Hi"}, slices.Equal[[]string])
	errText, clock := NewSignal(""), NewSignal("5:00")
	show := NewSignal(true)
	tt := NewTester(func() {
		Column().Children(func() {
			Show(show.Get, func() {
				Column().Role(RoleLog).Label("Messages").Children(func() {
					For(func() []int { return ints(len(messages.Get())) }, self, func(i int) {
						Row().Style(style.Gap(4)).Children(func() {
							Text("Ann:")
							Text(func() string {
								if m := messages.Get(); i < len(m) {
									return m[i]
								}
								return ""
							})
						})
					})
				})
			})
			Row().Role(RoleTimer).Label("Time left").Children(func() { Text(clock) })
			Show(func() bool { return errText.Get() != "" }, func() { Text(errText).Role(RoleAlert) })
			Column().Role(RoleAlert).Label("Saved")
		})
	}, 400, 300)
	tt.UseScreenReader()
	tt.Frame()
	// What each frame read out: a frame that changes nothing sends no
	// tree.
	check := func(step string, announced, alerted []string) {
		t.Helper()
		if got := tt.Announcements(); !slices.Equal(got, announced) {
			t.Errorf("%s: announcements %q, want %q", step, got, announced)
		}
		if got := tt.Alerts(); !slices.Equal(got, alerted) {
			t.Errorf("%s: alerts %q, want %q", step, got, alerted)
		}
	}
	check("as it came", nil, nil)
	accessNode(t, tt.accessTree(), RoleLog, "Messages")
	accessNode(t, tt.accessTree(), RoleTimer, "Time left")

	messages.Set([]string{"Hi", "How are you?"})
	clock.Set("4:59")
	tt.Frame()
	check("a message", []string{"Ann: How are you?"}, nil)
	tt.Frame()
	check("nothing new", nil, nil)

	errText.Set("Name is required")
	tt.Frame()
	check("an error", nil, []string{"Name is required"})
	tt.Frame()
	check("the same error", nil, nil)
	errText.Set("Name is too long")
	tt.Frame()
	check("another error", nil, []string{"Name is too long"})

	// A log shown anew reads nothing of what it shows.
	show.Set(false)
	tt.Frame()
	show.Set(true)
	messages.Set([]string{"Hi", "How are you?", "Bye"})
	tt.Frame()
	check("the log again", nil, nil)
}

// TestStatusLiveRegion checks that a status reads out its whole text,
// politely, when it changes: not as assistive technology came nor as the
// status first shows, not when unchanged, and still when another element
// appears before it; a status inside a log or an alert is read as part
// of it.
func TestStatusLiveRegion(t *testing.T) {
	selected, banner := NewSignal("3"), NewSignal("")
	showStatus, extra, logged := NewSignal(true), NewSignal(false), NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Show(extra.Get, func() { Text("Something new") })
			Show(showStatus.Get, func() {
				Row().Role(RoleStatus).Style(style.Gap(4)).Children(func() {
					Text(selected)
					Text("rows selected")
				})
			})
			Show(logged.Get, func() {
				Column().Role(RoleLog).Label("Messages").Children(func() {
					Text("Hi")
					Text(selected).Role(RoleStatus)
				})
			})
			Show(func() bool { return banner.Get() != "" }, func() {
				Column().Role(RoleAlert).Children(func() { Text(banner).Role(RoleStatus) })
			})
		})
	}, 400, 300)
	tt.UseScreenReader()
	tt.Frame()
	check := func(step string, announced ...string) {
		t.Helper()
		if got := tt.Announcements(); !slices.Equal(got, announced) {
			t.Errorf("%s: announcements %q, want %q", step, got, announced)
		}
	}
	check("as it came")
	tt.Frame()
	check("unchanged")
	selected.Set("4")
	tt.Frame()
	check("changed", "4 rows selected")
	tt.Frame()
	check("unchanged again")
	// Another element appears before the status.
	extra.Set(true)
	selected.Set("5")
	tt.Frame()
	check("an element before", "5 rows selected")
	// A status in a log or an alert is not read on its own.
	logged.Set(true)
	banner.Set("Saved")
	tt.Frame()
	check("inside others")
	selected.Set("6")
	tt.Frame()
	check("changed with others", "6 rows selected")
	// A status shown anew reads nothing.
	showStatus.Set(false)
	tt.Frame()
	showStatus.Set(true)
	selected.Set("7")
	tt.Frame()
	check("shown anew")
}

// TestRegionSeparatorRowHeader checks the roles of landmarks, a rule and
// a row's header: a region or form is one only with a name, a search
// landmark holds its field and button, an article holds its post, named
// or not, a rule taller than wide runs up and down, and a row header is
// named by its content.
func TestRegionSeparatorRowHeader(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Column().Role(RoleRegion).Label("Activity").Children(func() { Text("Ann joined") })
			Column().Role(RoleRegion).Children(func() { Text("Unnamed") })
			Column().Role(RoleForm).Label("Sign in").Children(func() { Text("Password") })
			Column().Role(RoleForm).Children(func() { Text("Unnamed form") })
			Row().Role(RoleSearch).Label("Site search").Children(func() {
				Text("Query").Role(RoleTextField)
				Text("Go").Role(RoleButton)
			})
			Column().Role(RoleArticle).Label("Post by Ann").Children(func() { Text("Shipped the beta") })
			Column().Role(RoleArticle).Children(func() { Text("An unnamed post") })
			Row().Role(RoleToolbar).Label("Format").Style(style.Height(20)).Children(func() {
				Text("Bold")
				Divider().Role(RoleSeparator)
				Text("Left")
			})
			Divider().Role(RoleSeparator).Style(style.Width(100))
			Column().Role(RoleTable).Label("Prices").Children(func() {
				Row().Role(RoleRow).Children(func() {
					Text("Apples").Role(RoleRowHeader)
					Text("3").Role(RoleCell)
				})
			})
		})
	}, 400, 300)
	tree := tt.accessTree()
	activity := accessNode(t, tree, RoleRegion, "Activity")
	if text := accessNode(t, tree, RoleText, "Ann joined"); !inside(tree, text, activity.ID) {
		t.Errorf("the text is not in the region")
	}
	search := accessNode(t, tree, RoleSearch, "Site search")
	for _, name := range []string{"Query", "Go"} {
		for _, n := range tree.Nodes {
			if n.Label == name && !inside(tree, n, search.ID) {
				t.Errorf("%s is not in the search landmark", name)
			}
		}
	}
	post := accessNode(t, tree, RoleArticle, "Post by Ann")
	if text := accessNode(t, tree, RoleText, "Shipped the beta"); !inside(tree, text, post.ID) {
		t.Errorf("the post's text is not in the article")
	}
	if text := accessNode(t, tree, RoleText, "An unnamed post"); text.Parent < 0 || tree.Nodes[text.Parent].Role != RoleArticle {
		t.Errorf("an article without a name is not one")
	}
	for _, n := range tree.Nodes {
		if n.Role == RoleRegion && n.Label != "Activity" {
			t.Errorf("a region without a name is a landmark: %+v", n)
		}
		if n.Role == RoleForm && n.Label != "Sign in" {
			t.Errorf("a form without a name is a landmark: %+v", n)
		}
	}
	form := accessNode(t, tree, RoleForm, "Sign in")
	if text := accessNode(t, tree, RoleText, "Password"); !inside(tree, text, form.ID) {
		t.Errorf("the text is not in the form")
	}
	var rules []platform.AccessNode
	for _, n := range tree.Nodes {
		if n.Role == RoleSeparator {
			rules = append(rules, n)
		}
	}
	if len(rules) != 2 {
		t.Fatalf("%d separators, want 2", len(rules))
	}
	if rules[0].States&platform.AccessVertical == 0 || tree.Nodes[rules[0].Parent].Role != RoleToolbar {
		t.Errorf("the toolbar's rule: %+v", rules[0])
	}
	if rules[1].States&platform.AccessVertical != 0 {
		t.Errorf("the rule across runs up and down: %+v", rules[1])
	}
	accessNode(t, tree, RoleRowHeader, "Apples")
}

// TestRowHeaderKeepsChildren checks that a row header shows what is
// inside it, as a cell does (ARIA's rowheader is not
// children-presentational): a button in it stays reachable, while the
// header is still named by its content.
func TestRowHeaderKeepsChildren(t *testing.T) {
	pressed := 0
	tt := NewTester(func() {
		Column().Role(RoleTable).Label("Prices").Children(func() {
			Row().Role(RoleRow).Children(func() {
				Row().Role(RoleRowHeader).Style(style.Gap(4)).Children(func() {
					Text("Apples")
					Button("Pin").OnClick(func() { pressed++ })
				})
				Text("3").Role(RoleCell)
			})
		})
	}, 400, 300)
	tree := tt.accessTree()
	header := accessNode(t, tree, RoleRowHeader, "Apples Pin")
	pin := accessNode(t, tree, RoleButton, "Pin")
	if !inside(tree, pin, header.ID) {
		t.Errorf("the button is not in the row header")
	}
	if pin.Actions&platform.ActionPress == 0 {
		t.Errorf("the button can't be pressed: %+v", pin)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: pin.ID, Action: platform.AccessPress})
	tt.Frame()
	if pressed != 1 {
		t.Errorf("pressed %d times through assistive technology, want 1", pressed)
	}
}

// TestTableRowHeaders checks that the cells of a Table's RowHeader column
// are row headers, named by their text, and the others cells.
func TestTableRowHeaders(t *testing.T) {
	cols := []TableColumn{{Title: "#", RowHeader: true, Width: 40}, {Title: "Name"}}
	tt := NewTester(func() {
		Table(ints(2), self, cols, func(row, col int) {
			if col == 0 {
				Textf("%d", row+1)
				return
			}
			Textf("file %d", row)
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 400, 300)
	tree := tt.accessTree()
	accessNode(t, tree, RoleRowHeader, "2")
	for _, n := range tree.Nodes {
		if n.Role == RoleRowHeader && n.Label != "1" && n.Label != "2" {
			t.Errorf("a row header %q", n.Label)
		}
	}
	accessNode(t, tree, RoleText, "file 1")
}

// TestRuleToldItsOrientationByAccess: a rule taller than wide that the app
// tells runs across, with Access, runs across only, as the e2e test reads
// it over AT-SPI: what it is told comes before what its box suggests.
func TestRuleToldItsOrientationByAccess(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(2), style.Height(40)).Role(RoleSeparator).Label("Rule").
			access(func(n *platform.AccessNode) { n.States |= platform.AccessHorizontal })
	}, 100, 100)
	rule := accessNode(t, tt.accessTree(), RoleSeparator, "Rule")
	if rule.States&platform.AccessHorizontal == 0 || rule.States&platform.AccessVertical != 0 {
		t.Errorf("the rule told it runs across: %+v", rule)
	}
}
