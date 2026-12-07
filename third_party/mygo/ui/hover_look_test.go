package ui

import (
	"fmt"
	"image"
	"testing"

	"github.com/egoist/mygo/style"
)

// hoverControls is a view of controls that look at their hover as they
// paint, by their styles' Hover, by a drawing and by a signal OnHover
// sets.
func hoverControls() {
	page := NewSignal("inbox")
	Row().Style(style.Grow(1), style.Gap(12), style.Padding(12)).Children(func() {
		Sidebar(page, func() {
			SidebarItem("inbox", nil, "Inbox")
			SidebarItem("sent", nil, "Sent")
		}).Style(style.Width(140))
		Column().Style(style.Gap(8), style.Width(300)).Children(func() {
			Row().Style(style.Gap(6)).Children(func() {
				Button("Plain")
				PrimaryButton("Primary")
				Button("Tipped").Tooltip("A tip")
			})
			SplitButton("Split")
			Toolbar(func() {
				Button("Cut")
				Button("Copy")
			})
			TextInput(NewSignal(""))
			SearchField(NewSignal(""))
			Checkbox(NewSignal(false), "Checked")
			Switch(NewSignal(false), "On")
			Slider(NewSignal(0.0), 0, 100)
			Stepper(NewSignal(0.0), 0, 10, 1)
			Tabs(NewSignal(0), "One", "Two", "Three")
			Segmented(NewSignal(0), "A", "B")
			Rating(NewSignal(0), 5)
			Select(NewSignal(""), []string{"Red", "Green"})
			RichText(func() { Link("A link", "https://example.com") })
			Collapsible("More", NewSignal(false), func() { Text("Inside") })
			// Read by a signal the hover sets.
			hovered := NewSignal(false)
			Box().OnHover(hovered.Set).Style(style.Dynamic(func() style.Attr {
				s := style.Of(style.Width(120), style.Height(24))
				if hovered.Get() {
					s = style.Of(s, style.Background(style.RGB(200, 60, 60)))
				}
				return s
			}))
			// Read as it paints, by a drawing.
			Box().Style(style.Width(120), style.Height(24)).Draw(func(p *Painter, r Rect) {
				if p.Hovered() {
					p.Fill(r, style.RGB(60, 60, 200), 4)
				}
			})
		})
		Column().Style(style.Gap(8), style.Grow(1)).Children(func() {
			rows := make([]int, 30)
			for i := range rows {
				rows[i] = i
			}
			List(rows, func(i int) int { return i }, func(i int, r ListRow) {
				Textf("Row %d", i).Style(style.Padding(4, 8), style.Hover(style.Background(style.RGB(230, 230, 120))))
			}).Style(style.Height(160))
			Table(rows[:20], func(i int) int { return i }, []TableColumn{{Title: "Name"}, {Title: "Size", Width: 60}}, func(i, col int) {
				Textf("%d:%d", i, col)
			}).Style(style.Height(160))
			ScrollView().Style(style.Height(120)).Children(func() {
				for i := range 20 {
					Row().Style(style.Gap(6)).Children(func() {
						Text(fmt.Sprintf("Item %d", i)).Style(style.Grow(1))
						Button("Go")
					})
				}
			})
		})
	})
}

// TestHoverLookPaintsAsBuilt moves the pointer over controls whose look
// follows their hover, as a window's surface sends the moves: a frame
// that paints again only what the hover changed shows what a frame
// painting everything shows.
func TestHoverLookPaintsAsBuilt(t *testing.T) {
	tt := NewTester(hoverControls, 980, 640)
	repaints := 0
	for y := float32(5); y < 640; y += 11 {
		for x := float32(5); x < 980; x += 29 {
			before := tt.Stats()
			tt.MoveTo(Point{x, y})
			if d := diff(tt.Stats(), before); d.Painted == 0 || d.Measured != 0 {
				continue // nothing painted, or laid out anew
			}
			repaints++
			painted := snapshot(tt.Image())
			// The same frame, everything painted.
			tt.e.markAll(dirtyPaint)
			tt.Frame()
			if !identicalImages(painted, tt.Image()) {
				t.Fatalf("at %v,%v: the frame painted for the hover differs from the frame painting everything", x, y)
			}
		}
	}
	if repaints < 50 {
		t.Fatalf("%d hovers painted without laying out, want 50 at least", repaints)
	}
}

// TestHoverReadAsBuiltBuilds tells that an element whose style reads the
// hover, by a signal OnHover sets, restyles as the pointer comes over it
// and leaves it, and one whose style's Hover follows it too, neither made
// anew nor laid out.
func TestHoverReadAsBuiltBuilds(t *testing.T) {
	hovered := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Gap(10), style.Padding(10)).Children(func() {
			Box().OnHover(hovered.Set).Style(style.Dynamic(func() style.Attr {
				s := style.Of(style.Width(100), style.Height(30))
				if hovered.Get() {
					s = style.Of(s, style.Background(style.RGB(255, 0, 0)))
				}
				return s
			}))
			Button("Paint")
		})
	}, 300, 200)
	r, _ := tt.Find("Paint")
	for i, step := range []struct {
		p   Point
		red bool
	}{
		{Point{20, 20}, true},            // onto the box read by its signal
		{Point{150, 150}, false},         // off it
		{Point{r.X + 5, r.Y + 5}, false}, // onto the button, its style's Hover
		{Point{150, 150}, false},         // off it
		{Point{20, 20}, true},            // onto the box again
	} {
		before := tt.Stats()
		tt.MoveTo(step.p)
		if d := diff(tt.Stats(), before); d.Made != 0 || d.Measured != 0 || d.Painted == 0 {
			t.Errorf("move %d: %+v, want it painted only", i, d)
		}
		c := tt.Image().RGBAAt(20, 20)
		if red := c.R == 255 && c.G == 0 && c.B == 0; red != step.red {
			t.Errorf("move %d: the box shows %v, red %v", i, c, step.red)
		}
	}
}

func snapshot(m *image.RGBA) *image.RGBA {
	c := image.NewRGBA(m.Rect)
	copy(c.Pix, m.Pix)
	return c
}

func identicalImages(a, b *image.RGBA) bool {
	if a.Rect != b.Rect {
		return false
	}
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return false
		}
	}
	return true
}
