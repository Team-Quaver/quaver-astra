//go:build !mygo_noinspector

package ui

import "testing"

// TestStyleCompactionInspected checks a window with developer tools, as
// every build but a production one has: with no edit of the Styles tab
// it compacts, and while the inspector keeps ids of its edits
// (keepStyles) it compacts nothing, as they name the slots they named.
func TestStyleCompactionInspected(t *testing.T) {
	for _, edited := range []bool{false, true} {
		w := newCompactWorld(1)
		w.churn(40)
		e := w.tt.e
		if e.insp == nil {
			newInspector(e)
		}
		in, ok := e.insp.(*inspector)
		if !ok {
			t.Fatal("no inspector")
		}
		if edited {
			in.setEdits(w.lateEl.id, []inspEdit{{field: fieldIndex("Width"), value: "91"}})
		}
		n := len(e.styles.list)
		moved := w.rest(t, true)
		if compacted := moved && 2*len(e.styles.list) <= n; compacted == edited {
			t.Fatalf("edited %v: compacted %v, %d slots, was %d", edited, compacted, len(e.styles.list), n)
		}
	}
}
