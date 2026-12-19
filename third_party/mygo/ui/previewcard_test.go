package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// cardApp is a view with a link opening a preview card of a button and a
// text, a button before it and one after it.
func cardApp(top float32, clicks *[]string, o ...PreviewCardOptions) func() {
	return func() {
		Column().Style(style.Padding(top, 20, 20, 20), style.Gap(10), style.Align(style.Start)).Children(func() {
			Button("Before")
			Row().Style(style.Padding(0, 0, 0, 100)).Children(func() {
				ada := Link("@ada", "").Style(style.Width(40)).OnClick(func() { *clicks = append(*clicks, "trigger") })
				PreviewCard(ada, func(panel Element) {
					panel.Style(style.Width(200))
					Text("Ada Lovelace")
					Button("Follow").OnClick(func() { *clicks = append(*clicks, "follow") })
				}, o...)
			})
			Button("After")
		})
	}
}

// TestPreviewCardHover: the card opens after the pointer rested on the
// trigger for 0.6 seconds, below it and centered on it, and closes 0.3
// seconds after the pointer left, unless it comes back before.
func TestPreviewCardHover(t *testing.T) {
	var clicks []string
	tt := NewTester(cardApp(20, &clicks), 500, 400)
	tt.Hover("@ada")
	tt.Advance(500 * time.Millisecond)
	if tt.HasText("Ada Lovelace") {
		t.Fatal("the card opens before the pointer rested 0.6 seconds")
	}
	tt.Advance(150 * time.Millisecond)
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("no card once the pointer rested on the trigger")
	}
	a, c := box(t, tt, "@ada"), box(t, tt, "Ada Lovelace")
	card := tt.e.absRect(tt.e.layers[0].root)
	if card.Y < a.Y+a.H+7.5 || card.Y > a.Y+a.H+8.5 || absf(card.X+card.W/2-(a.X+a.W/2)) > 0.5 || !card.Contains(Point{c.X + 1, c.Y + 1}) {
		t.Errorf("the card is at %v, not 8 DIPs below the middle of %v", card, a)
	}
	// Away, and back before it closed: it stays.
	tt.MoveTo(Point{490, 390})
	tt.Advance(200 * time.Millisecond)
	tt.Hover("@ada")
	tt.Advance(time.Second)
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("the card closed as the pointer came back to the trigger in time")
	}
	tt.MoveTo(Point{490, 390})
	tt.Advance(250 * time.Millisecond)
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("the card closed before 0.3 seconds")
	}
	tt.Advance(100 * time.Millisecond)
	tt.Advance(time.Second) // its fade
	if tt.HasText("Ada Lovelace") {
		t.Fatal("the card stays 0.3 seconds after the pointer left")
	}
	// Passing over the trigger opens none.
	tt.Hover("@ada")
	tt.Advance(300 * time.Millisecond)
	tt.MoveTo(Point{490, 390})
	tt.Advance(time.Second)
	if tt.HasText("Ada Lovelace") || tt.Timers() != 0 {
		t.Errorf("a card opens as the pointer passes over the trigger (%d timers)", tt.Timers())
	}
}

// TestPreviewCardBridge: on its way from the trigger to the card, the
// pointer keeps it open, across the gap and in the triangle from where it
// left to the card's facing edge, though it takes longer than the close
// delay; in the card, the card stays and its button takes clicks, the
// focus staying where it is. Leaving away from the card, or off the way
// to it, closes it.
func TestPreviewCardBridge(t *testing.T) {
	var clicks []string
	tt := NewTester(cardApp(20, &clicks), 500, 400)
	open := func() (Rect, Rect) {
		t.Helper()
		tt.MoveTo(Point{490, 390})
		tt.Advance(time.Second)
		tt.Hover("@ada")
		tt.Advance(time.Second)
		if !tt.HasText("Ada Lovelace") {
			t.Fatal("no card")
		}
		return box(t, tt, "@ada"), tt.e.absRect(tt.e.layers[len(tt.e.layers)-1].root)
	}
	a, card := open()
	if card.W <= a.W+20 {
		t.Fatalf("the card %v is not wider than the trigger %v", card, a)
	}
	// Down across the gap, slowly: the card waits.
	x := a.X + a.W/2
	for _, y := range []float32{a.Y + a.H + 1, a.Y + a.H + 3, a.Y + a.H + 5, a.Y + a.H + 7} {
		tt.MoveTo(Point{x, y})
		tt.Advance(200 * time.Millisecond)
	}
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("the card closed with the pointer in the gap to it")
	}
	// In the card: its button takes clicks, and the focus stays.
	tt.Hover("Follow")
	tt.Advance(time.Second)
	if err := tt.Click("Follow"); err != nil {
		t.Fatal(err)
	}
	if len(clicks) != 1 || clicks[0] != "follow" || !tt.HasText("Ada Lovelace") {
		t.Errorf("clicking the card's button: clicks %q", clicks)
	}
	if tt.Focused("Follow") {
		t.Error("the press in the card focused its button")
	}
	// Out of the card back up to the trigger, through the gap: it stays.
	tt.MoveTo(Point{x, card.Y - 2})
	tt.Advance(200 * time.Millisecond)
	tt.Hover("@ada")
	tt.Advance(time.Second)
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("the card closed as the pointer went back to the trigger")
	}

	// Leaving at the trigger's left, heading to the card's right across
	// the triangle, out of the gap above the trigger's width: it waits.
	a, card = open()
	tt.MoveTo(Point{a.X + 3, a.Y + a.H - 1})
	tt.MoveTo(Point{a.X + 3, a.Y + a.H + 0.5})
	for _, p := range []Point{{a.X + a.W + 4, a.Y + a.H + 3}, {a.X + a.W + 8, a.Y + a.H + 5}} {
		if p.X < a.X+a.W {
			t.Fatal("not beside the trigger")
		}
		tt.MoveTo(p)
		tt.Advance(200 * time.Millisecond)
	}
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("the card closed with the pointer in the triangle to it")
	}
	tt.Hover("Ada Lovelace")
	tt.Advance(time.Second)
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("the card closed as the pointer reached it")
	}
	// Out of the card's far side: it closes.
	tt.MoveTo(Point{card.X + card.W/2, card.Y + card.H + 3})
	tt.Advance(time.Second)
	if tt.HasText("Ada Lovelace") {
		t.Error("the card stays after the pointer left its far side")
	}

	// Off the way, moving all the time: it closes after the delay.
	a, _ = open()
	tt.MoveTo(Point{a.X + 3, a.Y + a.H + 0.5})
	for i := range 4 {
		tt.MoveTo(Point{a.X + a.W + 60 + float32(i)*20, a.Y + a.H + 1})
		tt.Advance(100 * time.Millisecond)
	}
	tt.Advance(time.Second)
	if tt.HasText("Ada Lovelace") {
		t.Error("the card stays with the pointer moving off the way to it")
	}

	// Away from the card, above the trigger: it closes after the delay.
	a, _ = open()
	tt.MoveTo(Point{a.X + a.W/2, a.Y - 1})
	tt.Advance(350 * time.Millisecond)
	tt.Advance(time.Second)
	if tt.HasText("Ada Lovelace") {
		t.Error("the card stays with the pointer gone the other way")
	}
	if tt.e.cards.(*cardSet).bridges != 0 {
		t.Errorf("%d cards still wait for the pointer", tt.e.cards.(*cardSet).bridges)
	}
}

// TestPreviewCardFocus: the focus coming to the trigger from the keyboard
// opens the card after the delay, one a press gives does not; Tab passes
// the card by, its leaving closing the card; Escape closes it, which
// opens again only as the focus comes back.
func TestPreviewCardFocus(t *testing.T) {
	var clicks []string
	tt := NewTester(cardApp(20, &clicks), 500, 400)
	tt.Focus("Before")
	tt.Key(0, KeyTab)
	if !tt.Focused("@ada") {
		t.Fatal("Tab did not focus the trigger")
	}
	tt.Advance(500 * time.Millisecond)
	if tt.HasText("Ada Lovelace") {
		t.Fatal("the card opens before the focus stayed 0.6 seconds")
	}
	tt.Advance(150 * time.Millisecond)
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("no card once the focus stayed on the trigger")
	}
	if !tt.Focused("@ada") {
		t.Error("the card took the focus as it opened")
	}
	// The pointer passing over and away leaves it open.
	tt.Hover("@ada")
	tt.MoveTo(Point{490, 390})
	tt.Advance(time.Second)
	if !tt.HasText("Ada Lovelace") {
		t.Error("the pointer leaving closed the card the focus opened")
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("After") {
		t.Error("Tab from the trigger went into the card")
	}
	tt.Advance(time.Second)
	if tt.HasText("Ada Lovelace") {
		t.Error("the card stays as the focus left the trigger")
	}
	// Back, and Escape.
	tt.Key(Shift, KeyTab)
	tt.Advance(time.Second)
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("no card as the focus came back")
	}
	tt.Key(0, KeyEscape)
	tt.Advance(time.Second)
	if tt.HasText("Ada Lovelace") || !tt.Focused("@ada") {
		t.Error("Escape left the card open, or moved the focus")
	}
	tt.Advance(time.Second)
	if tt.HasText("Ada Lovelace") {
		t.Error("the card opens again after Escape, the focus staying")
	}
	// A click focuses the trigger without showing it: no card.
	tt.MoveTo(Point{490, 390})
	tt.Focus("Before")
	tt.Advance(time.Second)
	tt.ClickAt(center(box(t, tt, "@ada")))
	tt.MoveTo(Point{490, 390})
	tt.Advance(time.Second)
	if tt.HasText("Ada Lovelace") {
		t.Error("a click's focus opened the card")
	}
}

func center(r Rect) Point { return Point{r.X + r.W/2, r.Y + r.H/2} }

// TestPreviewCardDismiss: Escape and a press outside close the card,
// which opens again only as the pointer leaves the trigger and comes
// back; a press on the trigger goes to it, leaving the card.
func TestPreviewCardDismiss(t *testing.T) {
	var clicks []string
	tt := NewTester(cardApp(20, &clicks), 500, 400)
	tt.Hover("@ada")
	tt.Advance(time.Second)
	tt.Key(0, KeyEscape)
	tt.Advance(2 * time.Second)
	if tt.HasText("Ada Lovelace") {
		t.Fatal("the card stays after Escape, or opened again with the pointer on the trigger")
	}
	tt.MoveTo(Point{490, 390})
	tt.Hover("@ada")
	tt.Advance(time.Second)
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("no card as the pointer came back after Escape")
	}
	if err := tt.Click("@ada"); err != nil {
		t.Fatal(err)
	}
	if len(clicks) != 1 || clicks[0] != "trigger" || !tt.HasText("Ada Lovelace") {
		t.Errorf("a click on the trigger: clicks %q, card %v", clicks, tt.HasText("Ada Lovelace"))
	}
	if err := tt.Click("Before"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if tt.HasText("Ada Lovelace") {
		t.Error("the card stays after a press outside it")
	}
}

// TestPreviewCardAccess: the trigger stays what assistive technology
// reads, a link, neither expanded nor described by the card, which is
// hidden from it.
func TestPreviewCardAccess(t *testing.T) {
	var clicks []string
	tt := NewTester(cardApp(20, &clicks), 500, 400)
	tt.Hover("@ada")
	tt.Advance(time.Second)
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("no card")
	}
	n, ok := tt.AccessNamed("@ada")
	if !ok || n.Role != RoleLink || n.Expanded || n.Expandable || n.Description != "" {
		t.Errorf("the trigger reads as %+v", n)
	}
	for _, name := range []string{"Ada Lovelace", "Follow"} {
		if _, ok := tt.AccessNamed(name); ok {
			t.Errorf("assistive technology reads the card's %q", name)
		}
	}
}

// TestPreviewCardPlacement: right to left, a card lined up with its
// trigger's start lines up with its right; at the window's bottom, a card
// goes above its trigger, and the pointer's way up to it keeps it open.
func TestPreviewCardPlacement(t *testing.T) {
	var clicks []string
	tt := NewTester(cardApp(20, &clicks, PreviewCardOptions{Placement: Placement{Align: style.Start}}), 500, 400)
	tt.SetDirection(RightToLeft)
	tt.Hover("@ada")
	tt.Advance(time.Second)
	a, card := box(t, tt, "@ada"), tt.e.absRect(tt.e.layers[0].root)
	if absf(card.X+card.W-(a.X+a.W)) > 0.5 || card.Y < a.Y+a.H {
		t.Errorf("right to left, the card %v does not line up with the right of %v", card, a)
	}

	tt = NewTester(cardApp(340, &clicks), 500, 400)
	tt.Hover("@ada")
	tt.Advance(time.Second)
	a, card = box(t, tt, "@ada"), tt.e.absRect(tt.e.layers[0].root)
	if card.Y+card.H > a.Y-7.5 {
		t.Fatalf("at the window's bottom, the card %v is not above %v", card, a)
	}
	if side := tt.e.layers[0].side; side != SideTop {
		t.Errorf("the card went to side %v", side)
	}
	x := a.X + a.W/2
	for _, y := range []float32{a.Y - 1, a.Y - 3, a.Y - 5, a.Y - 7} {
		tt.MoveTo(Point{x, y})
		tt.Advance(200 * time.Millisecond)
	}
	if !tt.HasText("Ada Lovelace") {
		t.Error("the card above closed with the pointer on its way up to it")
	}
}

// TestPreviewCardTriggerGone: a trigger going while its card shows or
// waits closes the card, leaving no timer.
func TestPreviewCardTriggerGone(t *testing.T) {
	shown := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			Show(shown, func() {
				PreviewCard(Button("Issue #12"), func(panel Element) { Text("Crash on start") })
			})
		})
	}, 400, 300)
	tt.Hover("Issue #12")
	tt.Advance(time.Second)
	if !tt.HasText("Crash on start") {
		t.Fatal("no card")
	}
	shown.Set(false)
	tt.Advance(time.Second)
	if tt.HasText("Crash on start") || tt.Timers() != 0 {
		t.Errorf("the trigger went: card %v, %d timers", tt.HasText("Crash on start"), tt.Timers())
	}
	shown.Set(true)
	tt.Frame()
	tt.Hover("Issue #12")
	tt.Advance(300 * time.Millisecond)
	shown.Set(false)
	tt.Advance(time.Second)
	if tt.HasText("Crash on start") || tt.Timers() != 0 || len(tt.e.cards.(*cardSet).live) != 0 {
		t.Errorf("the trigger went while the card waited: card %v, %d timers", tt.HasText("Crash on start"), tt.Timers())
	}
}

// TestPreviewCardOptions: Open follows the card and opens it, the delays
// are the options', and a finger opens no card.
func TestPreviewCardOptions(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(10), style.Align(style.Start)).Children(func() {
			PreviewCardBase(Button("Ada"), func(panel Element) { Text("Ada Lovelace") },
				PreviewCardOptions{Open: open, Delay: 100 * time.Millisecond, CloseDelay: -1})
		})
	}, 400, 300)
	tt.Hover("Ada")
	tt.Advance(110 * time.Millisecond)
	if !tt.HasText("Ada Lovelace") || !open.Peek() {
		t.Fatal("no card after the options' delay")
	}
	tt.MoveTo(Point{390, 290})
	tt.Advance(16 * time.Millisecond)
	if open.Peek() {
		t.Error("the card stays with no close delay")
	}
	open.Set(true)
	tt.Advance(time.Second)
	if !tt.HasText("Ada Lovelace") {
		t.Error("setting Open shows no card")
	}
	open.Set(false)
	tt.Advance(time.Second)
	// A finger's press and lift opens none.
	a := box(t, tt, "Ada")
	tt.FingerDown(center(a))
	tt.Advance(time.Second)
	tt.FingerUp(center(a))
	tt.Advance(time.Second)
	if open.Peek() {
		t.Error("a finger opened the card")
	}
}

// TestPreviewCardRun: a link of a RichText opens a card by its words, and
// a card inside a card keeps the outer one open while the pointer is on
// it.
func TestPreviewCardRun(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("Thanks to ")
				ada := Link("@ada", "https://example.com/ada")
				PreviewCard(ada, func(panel Element) {
					Text("Ada Lovelace")
					Row().Style(style.Padding(0, 0, 0, 40)).Children(func() {
						PreviewCard(Button("Analytical Engine"), func(panel Element) {
							Text("A mechanical computer")
						}, PreviewCardOptions{Placement: Placement{Side: SideRight}})
					})
				})
				Text(" for the notes.")
			})
		})
	}, 600, 400)
	r, ok := tt.Find("@ada")
	if !ok {
		t.Fatal("no link")
	}
	tt.MoveTo(center(r))
	tt.Advance(time.Second)
	if !tt.HasText("Ada Lovelace") {
		t.Fatal("no card from the link of the RichText")
	}
	tt.Hover("Analytical Engine")
	tt.Advance(time.Second)
	if !tt.HasText("A mechanical computer") {
		t.Fatal("no card inside the card")
	}
	tt.Hover("A mechanical computer")
	tt.Advance(time.Second)
	if !tt.HasText("Ada Lovelace") || !tt.HasText("A mechanical computer") {
		t.Error("the pointer on the inner card closed a card")
	}
	tt.MoveTo(Point{590, 390})
	tt.Advance(2 * time.Second)
	if tt.HasText("Ada Lovelace") || tt.HasText("A mechanical computer") {
		t.Errorf("the cards stay with the pointer away: %q", tt.Texts())
	}
}

// TestPreviewCardMotion: the card fades in as it grows from 96%, and
// while the system asks for less motion it only fades.
func TestPreviewCardMotion(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		var clicks []string
		tt := NewTester(cardApp(20, &clicks), 500, 400)
		tt.SetReduceMotion(reduce)
		tt.Hover("@ada")
		tt.Advance(600 * time.Millisecond)
		tt.Frame()
		id := panelOf(t, tt)
		tt.Advance(20 * time.Millisecond)
		o, s := shows(tt, id)
		if o <= 0.1 || o >= 0.95 {
			t.Errorf("reduce %v: early in, opacity %v", reduce, o)
		}
		if reduce && s != 1 || !reduce && (s <= 0.96 || s >= 1) {
			t.Errorf("reduce %v: early in, scale %v", reduce, s)
		}
		tt.Advance(time.Second)
		if o, s := shows(tt, id); o != 1 || s != 1 {
			t.Errorf("reduce %v: once in, opacity %v, scale %v", reduce, o, s)
		}
	}
}
