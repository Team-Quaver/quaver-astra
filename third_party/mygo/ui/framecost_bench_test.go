package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// liveRows is the frame-cost fixture: n rows, none virtualized, each a
// label bound to a signal of its own and a button, in a scroll view under
// a text input.
type liveRows struct {
	labels []*Signal[string]
	query  *Signal[string]
}

func newLiveRows(n int) *liveRows {
	v := &liveRows{query: NewSignal("")}
	for i := range n {
		v.labels = append(v.labels, NewSignal(fmt.Sprintf("Row %d", i)))
	}
	return v
}

func (v *liveRows) view() {
	Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		TextInput(v.query).Placeholder("Search")
		ScrollView().Children(func() {
			for _, l := range v.labels {
				Row().Style(style.Gap(8), style.Padding(4, 8)).Children(func() {
					Text(l).Style(style.Grow(1))
					Button("Open")
				})
			}
		})
	})
}

func benchRows(b *testing.B, n int, step func(t *Tester, v *liveRows, i int)) {
	v := newLiveRows(n)
	t := NewTester(v.view, 800, 600)
	before := t.Stats()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		step(t, v, i)
	}
	d := diff(t.Stats(), before)
	per := func(n int) float64 { return float64(n) / float64(b.N) }
	b.ReportMetric(per(d.Bindings), "bindings/op")
	b.ReportMetric(per(d.Measured), "measured/op")
	b.ReportMetric(per(d.Shaped), "shaped/op")
	b.ReportMetric(per(d.Painted), "painted/op")
}

// One label of the rows changes.
func changeLabel(t *Tester, v *liveRows, i int) {
	v.labels[len(v.labels)/2].Set(fmt.Sprint("Changed ", i%2))
	t.Frame()
}

// The pointer moves from one button to another.
func crossRows(t *Tester, v *liveRows, i int) {
	t.MoveTo(Point{760, float32(46 + 36*(i%5))})
}

// A key is typed into the input.
func typeKey(t *Tester, v *liveRows, i int) {
	if i == 0 {
		t.Focus("Search")
	}
	if i%2 == 0 {
		t.Type("a")
	} else {
		t.Key(0, KeyBackspace)
	}
}

func BenchmarkRows1000Change(b *testing.B) { benchRows(b, 1000, changeLabel) }
func BenchmarkRows3000Change(b *testing.B) { benchRows(b, 3000, changeLabel) }
func BenchmarkRows3000Hover(b *testing.B)  { benchRows(b, 3000, crossRows) }
func BenchmarkRows3000Type(b *testing.B)   { benchRows(b, 3000, typeKey) }

// Making the 3,000 rows and laying out and painting their first frame.
func BenchmarkRows3000Mount(b *testing.B) {
	v := newLiveRows(3000)
	b.ReportAllocs()
	for b.Loop() {
		t := NewTester(v.view, 800, 600)
		t.e.close()
	}
}

// storeRows is the frame-cost fixture backed by a store: the same rows,
// made by a For over the store's slice, each binding its label with a
// Select of its row's store.
type storeRows struct {
	st    *Store[rowsModel]
	rows  []*Store[rowItem]
	query *Signal[string]
}

type rowItem struct {
	ID    int
	Label string
}

type rowsModel struct {
	Rows []rowItem
}

func newStoreRows(n int) *storeRows {
	var m rowsModel
	for i := range n {
		m.Rows = append(m.Rows, rowItem{ID: i, Label: fmt.Sprintf("Row %d", i)})
	}
	return &storeRows{st: NewStore(m), rows: make([]*Store[rowItem], n), query: NewSignal("")}
}

func (v *storeRows) view() {
	rows := v.st.Field(func(m *rowsModel) *[]rowItem { return &m.Rows })
	Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		TextInput(v.query).Placeholder("Search")
		ScrollView().Children(func() {
			ForStore(rows, func(r rowItem) int { return r.ID }, func(r *Store[rowItem]) {
				v.rows[r.Peek().ID] = r
				Row().Style(style.Gap(8), style.Padding(4, 8)).Children(func() {
					Text(r.Select(func(r *rowItem) string { return r.Label })).Style(style.Grow(1))
					Button("Open")
				})
			})
		})
	})
}

// forRows is the fixture with a signal per row, as liveRows, made by a
// For as storeRows is.
func (v *liveRows) forView() {
	ids := make([]int, len(v.labels))
	for i := range ids {
		ids[i] = i
	}
	Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		TextInput(v.query).Placeholder("Search")
		ScrollView().Children(func() {
			For(ids, func(i int) int { return i }, func(i int) {
				Row().Style(style.Gap(8), style.Padding(4, 8)).Children(func() {
					Text(v.labels[i]).Style(style.Grow(1))
					Button("Open")
				})
			})
		})
	})
}

func benchStore(b *testing.B, n int, step func(v *storeRows, i int)) {
	v := newStoreRows(n)
	t := NewTester(v.view, 800, 600)
	// What a release build does: the check of stray writes is for
	// development.
	reactive.StoreWrittenOutside = nil
	defer watchGraph()
	before := t.Stats()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		step(v, i)
		t.Frame()
	}
	d := diff(t.Stats(), before)
	per := func(n int) float64 { return float64(n) / float64(b.N) }
	b.ReportMetric(per(d.Bindings), "bindings/op")
	b.ReportMetric(per(d.Painted), "painted/op")
}

// One row's label changes with an Update of the whole store, which diffs
// every row.
func BenchmarkRows3000StoreChange(b *testing.B) {
	benchStore(b, 3000, func(v *storeRows, i int) {
		v.st.Update(func(m *rowsModel) { m.Rows[1500].Label = fmt.Sprint("Changed ", i%2) })
	})
}

// One row's label changes with an Update of its row's store.
func BenchmarkRows3000StoreRowChange(b *testing.B) {
	benchStore(b, 3000, func(v *storeRows, i int) {
		v.rows[1500].Update(func(r *rowItem) { r.Label = fmt.Sprint("Changed ", i%2) })
	})
}

// One row's label changes as a fresh copy of the rows is reconciled.
func BenchmarkRows3000StoreReconcile(b *testing.B) {
	v := newStoreRows(3000)
	fresh := [2][]rowItem{}
	for k := range fresh {
		fresh[k] = slices.Clone(v.st.Peek().Rows)
		fresh[k][1500].Label = fmt.Sprint("Changed ", k)
	}
	benchStore(b, 3000, func(v *storeRows, i int) {
		v.st.Update(func(m *rowsModel) { Reconcile(&m.Rows, fresh[i%2], func(r rowItem) int { return r.ID }) })
	})
}

// The signal-per-row fixture, made by a For as the store's is.
func BenchmarkRows3000ForChange(b *testing.B) {
	v := newLiveRows(3000)
	t := NewTester(v.forView, 800, 600)
	before := t.Stats()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		changeLabel(t, v, i)
	}
	d := diff(t.Stats(), before)
	b.ReportMetric(float64(d.Bindings)/float64(b.N), "bindings/op")
	b.ReportMetric(float64(d.Painted)/float64(b.N), "painted/op")
}

// Making the 3,000 rows of the store and their first frame.
func BenchmarkRows3000StoreMount(b *testing.B) {
	v := newStoreRows(3000)
	b.ReportAllocs()
	for b.Loop() {
		t := NewTester(v.view, 800, 600)
		t.e.close()
	}
}

// Making the 3,000 rows of signals by a For, and their first frame.
func BenchmarkRows3000ForMount(b *testing.B) {
	v := newLiveRows(3000)
	b.ReportAllocs()
	for b.Loop() {
		t := NewTester(v.forView, 800, 600)
		t.e.close()
	}
}

// The reactive work alone of changing one label, without the frame: the
// diff of the store, or the signal's write, and the binding it runs.
func BenchmarkRows3000UpdateOnly(b *testing.B) {
	b.Run("signal", func(b *testing.B) {
		v := newLiveRows(3000)
		NewTester(v.forView, 800, 600)
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			v.labels[1500].Set(labels2[i%2])
		}
	})
	b.Run("store", func(b *testing.B) {
		v := newStoreRows(3000)
		NewTester(v.view, 800, 600)
		reactive.StoreWrittenOutside = nil
		defer watchGraph()
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			v.st.Update(func(m *rowsModel) { m.Rows[1500].Label = labels2[i%2] })
		}
	})
	b.Run("row", func(b *testing.B) {
		v := newStoreRows(3000)
		NewTester(v.view, 800, 600)
		reactive.StoreWrittenOutside = nil
		defer watchGraph()
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			v.rows[1500].Update(func(r *rowItem) { r.Label = labels2[i%2] })
		}
	})
}

var labels2 = [2]string{"Changed 0", "Changed 1"}

// groupRows is the fixture of rows whose actions show while the row is
// hovered: by a group style (group), or by a signal OnHover sets and a
// style function of the actions reads, the way without groups.
func groupRows(n int, group bool) func() {
	act := style.Of(style.Width(20), style.Height(20), style.Opacity(0), style.GroupHover(style.Opacity(1)))
	plain := style.Of(style.Width(20), style.Height(20), style.Opacity(0))
	shown := style.Of(plain, style.Opacity(1))
	return func() {
		ScrollView().Children(func() {
			for i := range n {
				row := Row().Style(style.Gap(8), style.Padding(4, 8), style.Height(36))
				if group {
					row.Group().Children(func() {
						Text(fmt.Sprint("Row ", i)).Style(style.Grow(1))
						Box().Style(act)
					})
					continue
				}
				hovered := NewSignal(false)
				row.OnHover(hovered.Set).Children(func() {
					Text(fmt.Sprint("Row ", i)).Style(style.Grow(1))
					Box().Style(style.Dynamic(func() style.Attr {
						if hovered.Get() {
							return shown
						}
						return plain
					}))
				})
			}
		})
	}
}

func benchGroupHover(b *testing.B, group bool) {
	t := NewTester(groupRows(3000, group), 800, 600)
	before := t.Stats()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		t.MoveTo(Point{40, float32(18 + 36*(i%5))})
	}
	d := diff(t.Stats(), before)
	per := func(n int) float64 { return float64(n) / float64(b.N) }
	b.ReportMetric(per(d.Bindings), "bindings/op")
	b.ReportMetric(per(d.Restyled), "restyled/op")
	b.ReportMetric(per(d.Painted), "painted/op")
}

// The pointer moves from row to row, each showing its actions.
func BenchmarkRows3000GroupHover(b *testing.B)   { benchGroupHover(b, true) }
func BenchmarkRows3000OnHoverStyle(b *testing.B) { benchGroupHover(b, false) }
