package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestTable: a table of many rows makes those in view under its column
// headers; a click selects a row, the arrows and End move the selection,
// and Enter and a double click open the row selected.
func TestTable(t *testing.T) {
	names := make([]string, 100)
	for i := range names {
		names[i] = "file" + string(rune('A'+i%26)) + string(rune('0'+i/26))
	}
	sel, opened := NewSignal(-1), -1
	cols := []TableColumn{{Title: "Name"}, {Title: "Size", Width: 80, Align: style.End}}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10)).Children(func() {
			Table(ints(len(names)), self, cols, func(row, col int) {
				if col == 0 {
					Text(names[row])
				} else {
					Textf("%d KB", row)
				}
			}).Select(sel).OnActivate(func(i int) { opened = i }).Style(style.Grow(1))
		})
	}, 400, 300)
	if !tt.HasText("Name") || !tt.HasText("fileA0") || tt.HasText(names[99]) {
		t.Fatalf("texts %q: the header and the first rows, not the last", tt.Texts())
	}
	if err := tt.Click("fileC0"); err != nil {
		t.Fatal(err)
	}
	if sel.Peek() != 2 {
		t.Errorf("clicked the third row: selected %d", sel.Peek())
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	if sel.Peek() != 4 {
		t.Errorf("Down twice from the third row: %d", sel.Peek())
	}
	tt.Key(0, KeyEnd)
	if sel.Peek() != 99 || !tt.HasText(names[99]) {
		t.Errorf("End: selected %d, last row shown %v", sel.Peek(), tt.HasText(names[99]))
	}
	tt.Key(0, KeyEnter)
	if opened != 99 {
		t.Errorf("Enter opened %d", opened)
	}
	tt.Key(0, KeyHome)
	// A double click is a click, then the second in a row on the row.
	tt.ClickCount(box(t, tt, "fileA0").Center(), 1)
	tt.ClickCount(box(t, tt, "fileA0").Center(), 2)
	tt.Frame()
	if sel.Peek() != 0 || opened != 0 {
		t.Errorf("a double click on the first row: selected %d, opened %d", sel.Peek(), opened)
	}
}

// TestTableRows: a table's rows measured (RowHeight(0)) are as high as
// their tallest cell, the others in their middle; a header row spans the columns, building one
// cell; scrolled, the rows go under the column headers, the header of
// the section in view staying at the top.
func TestTableRows(t *testing.T) {
	// Sections of a header and 9 rows; every seventh row says a lot.
	header := func(i int) bool { return i%10 == 0 }
	headerCols := 0
	cols := []TableColumn{{Title: "Name"}, {Title: "Notes", Width: 120}}
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			tb = Table(ints(1000), self, cols, func(row, col int) {
				switch {
				case header(row):
					if col != 0 {
						headerCols++
					}
					Textf("Section %d", row/10)
				case col == 0:
					Textf("Row %d", row)
				case row%7 == 0:
					Text("A note long enough to wrap over a few lines of its column")
				default:
					Text("Short")
				}
			}).Header(header).RowHeight(0).Style(style.Grow(1))
		})
	}, 400, 600)
	row1, _ := rowBox(tb.Rows, 1)
	if row1.H != 32 {
		t.Errorf("a row of one line is %v high", row1.H)
	}
	row7, _ := rowBox(tb.Rows, 7)
	if row7.H < 3*16 {
		t.Errorf("a row of a cell wrapping over lines is %v high", row7.H)
	}
	if r := box(t, tt, "Row 7"); r.Y+r.H/2 < row7.Y+row7.H/2-1 || r.Y+r.H/2 > row7.Y+row7.H/2+1 {
		t.Errorf("the short cell of a tall row is at %v, not in the middle of %v", r, row7)
	}
	if top, _ := rowBox(tb.Rows, 0); top.W != 400 || headerCols != 0 {
		t.Errorf("a header row is %v wide and built %d other columns", top.W, headerCols)
	}
	tb.Rows.ScrollTo(505, style.Start)
	tt.Frame()
	head := box(t, tt, "Name")
	r505, _ := rowBox(tb.Rows, 505)
	r500, ok := rowBox(tb.Rows, 500)
	if !ok || r500.Y < head.Y+head.H || r500.Y+r500.H > r505.Y {
		t.Errorf("row 505 at %v under the column headers ending at %v; its section's header at %v (%v)", r505, head.Y+head.H, r500, ok)
	}
	if first, _ := tb.Rows.Visible(); first > 505 || first < 503 {
		t.Errorf("scrolled to row 505, the first row in view is %d", first)
	}
}

// TestNumberInputsKeepToTheirWidth: a number input given a width keeps
// its buttons inside it.
func TestNumberInputsKeepToTheirWidth(t *testing.T) {
	for _, input := range []func() *NumberInputElement{
		func() *NumberInputElement { return NumberInput(NewSignal(600.0), 100, 2000, 100) },
		func() *NumberInputElement { return DecimalInput(NewSignal("600"), "100", "2000", "100") },
	} {
		tt := NewTester(func() {
			Row().Style(style.Padding(10), style.Align(style.Center)).Children(func() {
				input().Style(style.Width(90)).Label("Wait")
				Text("after")
			})
		}, 400, 100)
		field, plus, after := box(t, tt, "Wait"), box(t, tt, "Increase"), box(t, tt, "after")
		if right := plus.X + plus.W; right > field.X+90 || right > after.X {
			t.Errorf("the + button ends at x %.0f, past the input's 90 (from x %.0f) and the text after it (from x %.0f)", right, field.X, after.X)
		}
	}
}

// TestDateInputWide: a date input in a wide window shows its calendar
// under it, not across the window.
func TestDateInputWide(t *testing.T) {
	date := NewSignal(time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC))
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() { DateInput(date).Label("Due") })
	}, 800, 420)
	tt.Click("Due")
	field := box(t, tt, "Due")
	next, ok := accessNodeOf(tt, "Next month")
	if !ok {
		t.Fatalf("no calendar after a click: %q", tt.Texts())
	}
	if right := float32(next.Bounds.X + next.Bounds.W); right > field.X+field.W*2 {
		t.Errorf("the calendar under a field %v wide reaches %v", field.W, right)
	}
}

// TestProgressReverse: a progress bar fills from its start, the right
// right to left, and from the other side with Reverse.
func TestProgressReverse(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		for _, reverse := range []bool{false, true} {
			tt := NewTester(func() {
				dir := LeftToRight
				if rtl {
					dir = RightToLeft
				}
				Column().Direction(dir).Style(style.Padding(10)).Children(func() {
					ProgressBar(0.25).Style(style.Height(10), style.Reverse(reverse))
				})
			}, 220, 30)
			filled := func(x float32) bool { return sameColor(tt, x, 15, style.Palette.Accent) }
			// The fill takes a quarter of the 200 DIPs of the bar, from the
			// left, or from the right right to left or reversed.
			right := rtl != reverse
			if filled(20) == right || filled(200) != right || filled(110) {
				t.Errorf("rtl %v, reverse %v: filled at 20 %v, at 110 %v, at 200 %v", rtl, reverse, filled(20), filled(110), filled(200))
			}
		}
	}
}

// TestTooltipHidesOnPress: a click by the keys hides a tip, and a press
// before the delay keeps it from showing. (TestTooltip has a click hide
// it, and TestTooltipHidesWithMenu a menu its button opens.)
func TestTooltipHidesOnPress(t *testing.T) {
	tt := NewTester(func() {
		Row().Style(style.Gap(40), style.Padding(40), style.Align(style.Start)).Children(func() {
			Button("Save").Tooltip("Save the file").OnClick(func() {})
		})
	}, 400, 200)
	rest := func(p Point) {
		tt.MoveTo(p)
		tt.Advance(time.Second)
	}
	save := box(t, tt, "Save").Center()
	rest(save)
	if !tt.HasText("Save the file") {
		t.Fatal("no tooltip over the button")
	}
	// A click by the keys closes it.
	tt.Focus("Save")
	tt.Key(0, KeyEnter)
	if tt.HasText("Save the file") {
		t.Error("the tooltip shows after Enter clicked the button")
	}
	// A press before it shows keeps it from showing.
	rest(Point{5, 5})
	tt.MoveTo(save)
	tt.ClickAt(save)
	rest(save)
	if tt.HasText("Save the file") {
		t.Error("the tooltip shows after a click before the delay")
	}
}

// TestTimeInputTouch: with the on-screen keyboard's digits up, a
// hardware keyboard's key types its digit once, by its text, as do the
// digits of other scripts; after a click, the keys type as on the
// desktop. (TestTimeInputTouchKeyboard has the taps.)
func TestTimeInputTouch(t *testing.T) {
	alarm := NewSignal(time.Date(2026, 10, 4, 7, 30, 0, 0, time.UTC))
	tt := NewTester(func() { TimeInput(alarm).Label("Alarm") }, 300, 100)
	tt.SetRegion(i18n.Region{Locale: "en-US", FirstWeekday: time.Sunday, HourCycle: 12})
	r := box(t, tt, "30")
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
	tt.Frame()
	if !tt.Focused("30") || !tt.TextInputState().Active {
		t.Fatalf("a tap on the minutes: focused %v, %+v", tt.Focused("30"), tt.TextInputState())
	}
	// A hardware keyboard's key, which sends its text too.
	for _, k := range []struct {
		key  Key
		text string
	}{{Key4, "4"}, {Key5, "5"}} {
		tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(k.key), Text: k.text})
		tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: k.text})
		tt.Frame()
	}
	if m := alarm.Peek().Minute(); m != 45 {
		t.Fatalf("4 and 5 in the minutes: %v", alarm.Peek())
	}
	// Digits of other scripts, as Arabic's keyboard types.
	tt.Advance(time.Second)
	tt.Type("٠٥")
	if m := alarm.Peek().Minute(); m != 5 {
		t.Fatalf("٠٥ in the minutes: %v", alarm.Peek())
	}
	// A mouse's click focuses alone, and keys type, as on the desktop.
	tt.Click("7")
	if tt.TextInputState().Active {
		t.Error("the hours take text after a click")
	}
	tt.Key(0, Key3)
	if h := alarm.Peek().Hour(); h != 3 {
		t.Errorf("3 after a click: %v", alarm.Peek())
	}
}
