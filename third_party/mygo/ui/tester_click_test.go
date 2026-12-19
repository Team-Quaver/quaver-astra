package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// abs places an element at (left, top), w×h, over what is in its parent.
func abs(left, top, w, h float32) style.Attr {
	return style.Of(style.Position(style.Absolute), style.Left(left), style.Top(top), style.Width(w), style.Height(h))
}

// An element the window never shows, as one moved past its edge, takes no
// click: Click and RightClick report the miss, while one that shows
// clicks as before (#425).
func TestClickOffWindowElement(t *testing.T) {
	entered := ""
	tt := NewTester(func() {
		Column().Children(func() {
			Row().Style(style.Translate(1400, 100)).Children(func() {
				Button("off").OnClick(func() { t.Error("the button off the window was clicked") }).
					ContextMenu(func(m *Menu) { m.Item("off-menu") })
			})
			Button("on").OnClick(func() { entered = "on" })
		})
	}, 1200, 800)
	if err := tt.Click("off"); err == nil {
		t.Fatal("Click on an element off the window returned nil")
	}
	tt.HoldModifiers(Shift)
	if err := tt.Click("off"); err == nil {
		t.Fatal("a Shift-click on an element off the window returned nil")
	}
	tt.HoldModifiers(0)
	if err := tt.RightClick("off"); err == nil || len(tt.Menu()) != 0 {
		t.Fatalf("RightClick on an element off the window: %v, menu %v", err, tt.Menu())
	}
	if err := tt.Click("on"); err != nil {
		t.Fatalf("Click on an element in the window failed: %v", err)
	}
	if entered != "on" {
		t.Fatal("Click on an element in the window did not reach it")
	}
}

// A click by name that the element would not take sends no input: what
// shows of it is clipped away, scrolled away, covered, ignores input, or
// another control inside it takes the press. A control without a menu of
// its own stays covered, for a right-click, by one that carries only a
// menu ("menucover", "menunested"): the right-click would open that one's
// menu, which is not inside it or not its content's (#1414).
func TestClickRejectsClippedOrCoveredElement(t *testing.T) {
	actions := []struct {
		name string
		run  func(*Tester, string) error
	}{
		{"Click", (*Tester).Click},
		{"ShiftClick", func(tt *Tester, s string) error {
			tt.HoldModifiers(Shift)
			defer tt.HoldModifiers(0)
			return tt.Click(s)
		}},
		{"RightClick", (*Tester).RightClick},
	}
	for _, fixture := range []string{"clipped", "scrolled", "covered", "ignored", "inset", "nested", "menucover", "menunested"} {
		for _, action := range actions {
			t.Run(fixture+"/"+action.name, func(t *testing.T) {
				clicks, presses := 0, 0
				menu := func(name string) func(m *Menu) {
					return func(m *Menu) { m.Item(name) }
				}
				pressed := func(ev InputEvent) {
					if ev.Kind == InputPointerDown {
						presses++
					}
				}
				tt := NewTester(func() {
					Box().Style(style.Width(200), style.Height(200)).Children(func() {
						target := func() {
							Button("target").Style(abs(0, 60, 100, 40)).OnClick(func() { clicks++ }).ContextMenu(menu("target-menu"))
						}
						switch fixture {
						case "clipped":
							Box().Style(style.Width(100), style.Height(40), style.Overflow(style.Clip)).Children(target)
						case "scrolled":
							ScrollView().Style(style.Width(100), style.Height(40)).Children(func() {
								Box().Style(style.Width(100), style.Height(60), style.NoShrink(true))
								Button("target").Style(style.Width(100), style.Height(40), style.NoShrink(true)).OnClick(func() { clicks++ })
							})
						case "ignored":
							Button("target").Style(abs(0, 60, 100, 40)).IgnoreInput(true).OnClick(func() { clicks++ })
						case "inset":
							Button("target").Style(abs(0, 60, 100, 40)).Style(style.ClipInset(style.Inset{Right: 80, Percent: true})).OnClick(func() { clicks++ })
						case "nested":
							Box().Label("target").Style(abs(0, 60, 100, 40)).Children(func() {
								Button("cover").Style(abs(0, 0, 100, 40)).OnClick(func() { clicks++ }).ContextMenu(menu("cover-menu"))
							})
						case "menucover":
							Button("target").Style(abs(0, 60, 100, 40)).OnClick(func() { clicks++ })
							Box().Style(abs(0, 60, 100, 40)).ContextMenu(menu("cover-menu"))
						case "menunested":
							Button("").Label("target").Style(abs(0, 60, 100, 40)).OnClick(func() { clicks++ }).Children(func() {
								Box().Style(abs(0, 0, 100, 40)).ContextMenu(menu("cover-menu")).OnPointer(func(ev PointerEvent) {
									if ev.Kind == PointerPress {
										presses++
									}
								})
							})
						default:
							target()
						}
						if fixture == "clipped" || fixture == "covered" || fixture == "ignored" || fixture == "scrolled" {
							Button("cover").Style(abs(0, 60, 100, 40)).OnClick(func() { clicks++ }).ContextMenu(menu("cover-menu")).ObserveInput(pressed)
						}
					})
				}, 200, 200)
				focus := tt.e.focused
				if fixture == "menucover" && action.name != "RightClick" {
					// What only opens a menu takes no primary press, which
					// goes through it to the button (hitIn).
					if err := action.run(tt, "target"); err != nil || clicks != 1 {
						t.Errorf("a click through what only opens a menu: %v, %d clicks", err, clicks)
					}
					return
				}
				if err := action.run(tt, "target"); err == nil {
					t.Error("a click on a target it does not reach returned nil")
				}
				if clicks != 0 || presses != 0 || len(tt.Menu()) != 0 {
					t.Errorf("the rejected click sent input: clicks=%d presses=%d menu=%v", clicks, presses, tt.Menu())
				}
				if tt.e.focused != focus {
					t.Error("the rejected click moved the focus")
				}
			})
		}
	}
}

// Click clicks an element partly clipped, zoomed, disabled (which takes
// no click), one whose own text and an empty box inside take the hit,
// and a search field by its label.
func TestClickVisibleElement(t *testing.T) {
	for _, fixture := range []string{"text", "partial", "zoom", "disabled", "sibling", "field"} {
		t.Run(fixture, func(t *testing.T) {
			clicks := 0
			query := NewSignal("search")
			tt := NewTester(func() {
				Column().Style(style.Align(style.Start)).Children(func() {
					if fixture == "field" {
						SearchField(query).Label("target").Style(style.Width(200), style.Height(40))
						return
					}
					build := func() {
						b := Button("target").Style(style.Width(100), style.Height(40), style.NoShrink(true)).Disabled(fixture == "disabled").
							OnClick(func() { clicks++ })
						if fixture == "sibling" {
							b.Children(func() {
								Text("target")
								Box().Style(abs(0, 0, 100, 40))
							})
						}
					}
					if fixture == "partial" {
						Box().Style(style.Width(60), style.Height(30), style.NoShrink(true), style.Overflow(style.Clip)).Children(build)
					} else {
						build()
					}
				})
			}, 240, 160)
			if fixture == "zoom" {
				tt.SetZoom(2)
			}
			if err := tt.Click("target"); err != nil {
				t.Fatal(err)
			}
			want := 1
			if fixture == "disabled" {
				want = 0
			}
			if fixture == "field" {
				if !tt.Focused("target") {
					t.Error("the field did not focus its input")
				}
			} else if clicks != want {
				t.Errorf("clicks=%d, want %d", clicks, want)
			}
		})
	}
}

// A click whose middle is under a scroll bar that shows reaches the bar,
// not the element: Click reports it, sending nothing.
func TestClickRejectsVisibleScrollbarOverElement(t *testing.T) {
	clicks := 0
	var sc Element
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			sc = ScrollView().Style(style.Width(100), style.Height(80), style.NoShrink(true)).KeepScrollbars(true).Children(func() {
				Button("").Label("target").Style(abs(94, 10, 6, 40)).OnClick(func() { clicks++ })
				Box().Style(style.Width(100), style.Height(400), style.NoShrink(true))
			})
		})
	}, 200, 200)
	if err := tt.Click("target"); err == nil {
		t.Error("a click the scroll bar takes returned nil")
	}
	if x, y := tt.e.scrollOffset(tt.e.x(sc.node())); clicks != 0 || x != 0 || y != 0 {
		t.Errorf("the rejected click: clicks=%d, scrolled to (%v, %v)", clicks, x, y)
	}
}

// A child that only has a context menu leaves primary clicks to its
// button, but a right-click there opens the child's menu, not the
// button's: RightClick by the button's name reports it.
func TestNamedClickUsesTheRequestedButton(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Button("").Label("target").Style(style.Width(100), style.Height(40)).OnClick(func() { clicks++ }).
			ContextMenu(func(m *Menu) { m.Item("button-menu") }).
			Children(func() {
				Box().Style(abs(0, 0, 100, 40)).ContextMenu(func(m *Menu) { m.Item("child-menu") })
			})
	}, 200, 100)
	if err := tt.Click("target"); err != nil {
		t.Error(err)
	}
	if clicks != 1 {
		t.Errorf("the primary click did not reach the button: %d", clicks)
	}
	if err := tt.RightClick("target"); err == nil {
		t.Error("a right-click opening another menu returned nil")
	}
	if len(tt.Menu()) != 0 {
		t.Errorf("the rejected right-click opened %v", tt.Menu())
	}
}

// An app puts its rows' context menus on the rows' own content, a box as
// big as the row: the right-click at the row's middle opens the content's
// menu, as RightClickAt there does, and RightClick by the row's label
// does too (#1414).
func TestRightClickRowWithMenuOnItsContent(t *testing.T) {
	titles := []string{"Write the docs", "Add the feature", "Fix the bug"}
	sel := NewSet[string]()
	menuRow := ""
	tt := NewTester(func() {
		List(titles, func(s string) string { return s }, func(s string, r ListRow) {
			Box().Style(style.Height(30), style.Grow(1)).ContextMenu(func(m *Menu) {
				menuRow = s
				m.Item("Delete")
			}).Children(func() { Text(s) })
		}).SelectMany(sel).RowLabel(func(s string) string { return s }).Style(style.Grow(1))
	}, 300, 200)
	if err := tt.Click("Add the feature"); err != nil {
		t.Fatal(err)
	}
	if got := sel.Keys(); len(got) != 1 || !sel.Has("Add the feature") {
		t.Fatalf("a click on the row chose %v", got)
	}
	if err := tt.RightClick("Add the feature"); err != nil {
		t.Fatal(err)
	}
	if menuRow != "Add the feature" || !slices.Equal(tt.Menu(), []string{"Delete"}) {
		t.Fatalf("a right-click on the row: the menu of %q, %v", menuRow, tt.Menu())
	}
	tt.CloseMenu()
}

// The system gives the pointer to a web view, which IgnoreInput does not
// stop, nor a container around it that ignores input: Click, a
// Shift-click and RightClick by its name reach it.
func TestNamedClickOnWebViewIgnoringInput(t *testing.T) {
	for _, nested := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct", true: "container"}[nested], func(t *testing.T) {
			page := newTestWebView()
			tt := NewTester(func() {
				Column().Style(style.Align(style.Start)).Children(func() {
					if nested {
						Box().Style(style.Width(100), style.Height(80)).IgnoreInput(true).Children(func() {
							WebView(page).Label("page").Style(style.Width(style.Fill), style.Height(style.Fill))
						})
					} else {
						WebView(page).Label("page").Style(style.Width(100), style.Height(80)).IgnoreInput(true)
					}
				})
			}, 200, 100)
			if tt.WebViewAt(Point{50, 40}) != page {
				t.Fatal("the web view does not take the pointer")
			}
			for _, click := range []func() error{
				func() error { return tt.Click("page") },
				func() error { tt.HoldModifiers(Shift); defer tt.HoldModifiers(0); return tt.Click("page") },
				func() error { return tt.RightClick("page") },
			} {
				if err := click(); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

// A paragraph showing only an inline link has the link's words too: Click
// by them clicks the link, not the row around the paragraph, and reports
// the link covered by an overlay, clicking nothing.
func TestTesterClicksInlineLinkWithParagraphLabel(t *testing.T) {
	linkClicks, rowClicks, overlayClicks := 0, 0, 0
	covered := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(100)).Children(func() {
			Row().Style(style.Width(300), style.Height(80)).OnClick(func() { rowClicks++ }).Children(func() {
				RichText(func() {
					Link("Artist", "").OnClick(func() { linkClicks++ })
				})
			})
			Show(covered.Get, func() {
				Box().Style(abs(0, 0, 300, 100)).OnClick(func() { overlayClicks++ })
			})
		})
	}, 300, 100)
	if err := tt.Click("Artist"); err != nil {
		t.Fatal(err)
	}
	if linkClicks != 1 || rowClicks != 0 {
		t.Fatalf("clicked the link %d times and the row %d times", linkClicks, rowClicks)
	}
	covered.Set(true)
	tt.Frame()
	if err := tt.Click("Artist"); err == nil {
		t.Fatal("clicked a covered inline link")
	}
	if linkClicks != 1 || rowClicks != 0 || overlayClicks != 0 {
		t.Fatalf("the rejected click sent input: link %d, row %d, overlay %d", linkClicks, rowClicks, overlayClicks)
	}
}

// Focused finds the field holding the focus among elements named alike,
// as a form's row, whose label says the name its field has.
func TestTesterFocusedAmongSameNames(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Text("User-Agent")
			TextInput(NewSignal("")).Label("User-Agent").AutoFocus()
			Button("Reset")
		})
	}, 240, 120)
	if !tt.Focused("User-Agent") {
		t.Error("the field named as the label before it has the focus, which Focused missed")
	}
	tt.Key(0, KeyTab)
	if tt.Focused("User-Agent") {
		t.Error("Focused with the focus gone from the field")
	}
}
