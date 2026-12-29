package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

func TestVirtualRowHostAvoidsPerRowExtAndServesAccessKeyPointer(t *testing.T) {
	sel := NewSignal(2)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(100), self, textRow).
			RowHeight(24).
			Select(sel).
			Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0), style.Gap(0))
	}, 300, 200)

	if len(l.v.order) == 0 {
		t.Fatal("expected mounted rows")
	}
	if len(tt.e.keys) != 0 {
		t.Errorf("engine.keys has %d entries, want 0 (virtual rows resolve keys lazily)", len(tt.e.keys))
	}
	for _, r := range l.v.order {
		x := tt.e.ext[r.node]
		if x == nil {
			t.Fatalf("row %d missing nodeExt", r.i)
		}
		if x.acc != &emptyAcc {
			t.Errorf("row %d allocated accessExt; want lazy virtualRowHost.rowPosition", r.i)
		}
		if x.more != &emptyMore {
			t.Errorf("row %d allocated moreExt; want lazy virtualRowHost.rowPointer and owner disposal on virtual", r.i)
		}
		if got := tt.e.nodeKey(r.node); got != r.key {
			t.Errorf("nodeKey(row %d) = %v, want %v", r.i, got, r.key)
		}
	}

	// Accessibility tree still reports 1-based PosInSet and SetSize via virtualRowHost.
	tree := tt.e.accessTree()
	posByID := map[uint64][2]int{}
	for _, n := range tree.Nodes {
		posByID[n.ID] = [2]int{n.PosInSet, n.SetSize}
	}
	r3 := l.v.rows[3]
	if r3 == nil {
		t.Fatal("row 3 not mounted")
	}
	if got := posByID[uint64(r3.node)]; got != [2]int{4, 100} {
		t.Errorf("accessTree row 3 PosInSet/SetSize = %v, want [4 100]", got)
	}

	// Pointer click on row 4 selects key 4 through virtualRowHost.rowPointer.
	r4 := l.v.rows[4]
	if r4 == nil {
		t.Fatal("row 4 not mounted")
	}
	box := tt.e.absRect(r4.node)
	tt.ClickAt(Point{box.X + box.W/2, box.Y + box.H/2})
	tt.Frame()
	if got := sel.Peek(); got != 4 {
		t.Errorf("after click on row 4, sel = %d, want 4", got)
	}

	// Accessibility default action on row 1 selects key 1 through virtualRowHost.rowPointer.
	r1 := l.v.rows[1]
	if r1 == nil {
		t.Fatal("row 1 not mounted")
	}
	tt.e.accessAction(platform.SurfaceEvent{
		Kind:   platform.AccessAction,
		ID:     uint64(r1.node),
		Action: platform.AccessPress,
	})
	tt.Frame()
	if got := sel.Peek(); got != 1 {
		t.Errorf("after access click on row 1, sel = %d, want 1", got)
	}
}

func TestVirtualListChoiceSyncAndRowSignals(t *testing.T) {
	sel := NewSignal(0)
	selSeen := map[int]bool{}
	focSeen := map[int]bool{}
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(50), self, func(i int, r ListRow) {
			reactive.NewEffect(func() { selSeen[i] = r.Selected() })
			reactive.NewEffect(func() { focSeen[i] = r.Focused() })
			Textf("Row %d", i)
		}).
			RowHeight(24).
			Select(sel).
			KeepAccent().
			Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0), style.Gap(0))
	}, 300, 160)

	if !selSeen[0] || selSeen[1] {
		t.Fatalf("initial selected signals: row0=%v row1=%v, want true/false", selSeen[0], selSeen[1])
	}
	if tt.e.n(l.v.rows[0].node).state&stateChecked == 0 {
		t.Error("row 0 missing stateChecked")
	}
	if tt.e.n(l.v.rows[1].node).state&stateChecked != 0 {
		t.Error("row 1 unexpectedly has stateChecked")
	}

	// Move selection via signal: only old and new rows update.
	sel.Set(2)
	tt.Frame()
	if selSeen[0] || !selSeen[2] {
		t.Errorf("after sel.Set(2): row0=%v row2=%v, want false/true", selSeen[0], selSeen[2])
	}
	if tt.e.n(l.v.rows[0].node).state&stateChecked != 0 || tt.e.n(l.v.rows[2].node).state&stateChecked == 0 {
		t.Error("stateChecked did not follow sel.Set(2)")
	}

	// Focus enters and leaves with KeepAccent: Focused() signal must still track keyboard focus.
	tt.e.setFocus(l.id, true)
	tt.Frame()
	if !focSeen[2] {
		t.Error("row 2 Focused() = false while list has focus, want true")
	}
	tt.e.setFocus(0, false)
	tt.Frame()
	if focSeen[2] {
		t.Error("row 2 Focused() = true after list lost focus (with KeepAccent), want false")
	}

	// SelectMany same-length swap via Replace updates both old and new rows.
	set := NewSet(1)
	manySel := map[int]bool{}
	var lm *ListElement[int, int]
	tt2 := NewTester(func() {
		lm = List(ints(20), self, func(i int, r ListRow) {
			reactive.NewEffect(func() { manySel[i] = r.Selected() })
			Textf("Row %d", i)
		}).RowHeight(24).SelectMany(set).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 300, 160)
	if !manySel[1] || manySel[3] {
		t.Fatalf("initial SelectMany: row1=%v row3=%v, want true/false", manySel[1], manySel[3])
	}
	set.Replace(3)
	tt2.Frame()
	if manySel[1] || !manySel[3] {
		t.Errorf("after same-length set.Replace(3): row1=%v row3=%v, want false/true", manySel[1], manySel[3])
	}
	if tt2.e.n(lm.v.rows[1].node).state&stateChecked != 0 || tt2.e.n(lm.v.rows[3].node).state&stateChecked == 0 {
		t.Error("SelectMany stateChecked did not follow set.Replace(3)")
	}
}

func TestVirtualListRowOwnerDisposedAndRelinkPreservesTextStyleGen(t *testing.T) {
	show := NewSignal(true)
	live := map[int]bool{}
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Show(show, func() {
			l = List(ints(200), self, func(i int, r ListRow) {
				live[i] = true
				reactive.OnCleanup(func() { delete(live, i) })
				Textf("Row %d", i)
			}).RowHeight(24).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0), style.Gap(0))
		})
	}, 300, 140)

	if len(live) == 0 {
		t.Fatal("expected mounted rows to register cleanups")
	}

	// Scrolling reorders rows with relink and must not bump textStyleGen.
	genBefore := tt.e.textStyleGen
	l.ScrollTo(40, style.Start)
	tt.Frame()
	if tt.e.textStyleGen != genBefore {
		t.Errorf("textStyleGen bumped from %d to %d during virtual list scroll", genBefore, tt.e.textStyleGen)
	}
	if live[0] {
		t.Error("row 0 cleanup did not run after scrolling away")
	}

	// Unmounting the list must dispose every remaining row owner even without per-row moreExt.owner.
	show.Set(false)
	tt.Frame()
	if len(live) != 0 {
		t.Errorf("%d row owners still live after list unmounted, want 0", len(live))
	}
}
