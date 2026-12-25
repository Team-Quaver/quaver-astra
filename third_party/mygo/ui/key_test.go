package ui

import (
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

type keyItem struct{ title string }

// keyedRows makes a row of For for each of items, keyed by key, and
// counts the rows made.
func keyedRows[T any, K comparable](items *Signal[[]T], key func(T) K, made *int) func() {
	return func() {
		Column().Children(func() {
			For(items, key, func(T) {
				*made++
				Box().Style(style.Width(10), style.Height(10))
			})
		})
	}
}

// A pointer keys the object it points to: its row stays as the object
// changes, and two objects alike keep a row each.
func TestPointerKeysFollowTheirObjects(t *testing.T) {
	a, b := &keyItem{"a"}, &keyItem{"b"}
	items := NewSignalFunc([]*keyItem{a, b}, nil)
	made := 0
	tt := NewTester(keyedRows[*keyItem, *keyItem](items, func(p *keyItem) *keyItem { return p }, &made), 50, 50)
	a.title = "renamed"
	items.Set([]*keyItem{b, a})
	tt.Frame()
	if made != 2 {
		t.Fatalf("renaming the object and moving it made %d rows, want the 2 first", made)
	}
	b.title = "renamed" // alike, and still another object
	items.Set([]*keyItem{a, b})
	tt.Frame()
	if made != 2 || rowsIn(tt) != 2 {
		t.Fatalf("two objects alike: %d rows made", made)
	}
}

// Keys equal in value but of different types are different keys, as in a
// map.
func TestKeysOfDifferentTypesDiffer(t *testing.T) {
	type id int32
	keys := []any{int(1), int64(1), uint64(1), int32(1), uint32(1), id(1), [1]int32{1}, keyItem{"a"}}
	made := 0
	NewTester(keyedRows[any, any](NewSignalFunc(keys, nil), func(k any) any { return k }, &made), 50, 50)
	if made != len(keys) {
		t.Fatalf("%d keys of different types made %d rows", len(keys), made)
	}
}

// A key not equal to itself, as a NaN, keeps its row as the items
// change, though a map finds no entry by it, and its rows go with their
// items.
func TestNaNKeys(t *testing.T) {
	a, b, c := &keyItem{"a"}, &keyItem{"b"}, &keyItem{"c"}
	weight := map[*keyItem]float64{a: math.NaN(), b: 1, c: math.NaN()}
	items := NewSignalFunc([]*keyItem{a, b, c}, nil)
	made := 0
	tt := NewTester(keyedRows[*keyItem, float64](items, func(p *keyItem) float64 { return weight[p] }, &made), 50, 50)
	for range 3 {
		items.Set([]*keyItem{a, b, c})
		tt.Frame()
	}
	if made != 3 {
		t.Errorf("NaN keys made %d rows, want the 3 first", made)
	}
	if n := rowsIn(tt); n != 3 {
		t.Errorf("the column holds %d rows, want 3", n)
	}
	items.Set([]*keyItem{b})
	tt.Frame()
	if n := rowsIn(tt); n != 1 {
		t.Errorf("the rows of NaN keys gone, the column holds %d", n)
	}
	items.Set([]*keyItem{a, b})
	tt.Frame()
	if n := rowsIn(tt); n != 2 || made != 4 {
		t.Errorf("a NaN key back: %d rows shown, %d made", n, made)
	}
}

// rowsIn counts the rows of the column of keyedRows, those on their way
// out left out.
func rowsIn(tt *Tester) int {
	n := 0
	col := tt.e.n(tt.e.root).first
	var walk func(id nodeID)
	walk = func(id nodeID) {
		for c := tt.e.n(id).first; c != 0; c = tt.e.n(c).next {
			if tt.e.n(c).flags&(flagRemoved|flagExiting) != 0 {
				continue
			}
			if tt.e.n(c).kind == kindGroup {
				walk(c)
				continue
			}
			n++
		}
	}
	walk(col)
	return n
}

// A key Go cannot compare, as a slice in an any, keys its row by its
// value, as it prints: its row stays as the items change, and keys of
// other values keep rows of their own. It panicked inside the engine,
// hashing the key. Lists key their rows the same way, and grids and trees
// take such keys.
func TestUncomparableKeys(t *testing.T) {
	one, two := []int{1}, []int{2}
	items := NewSignalFunc([]any{one, two}, nil)
	made, listed := 0, 0
	key := func(k any) any { return k }
	tt := NewTester(func() {
		keyedRows[any, any](items, key, &made)()
		List(items, key, func(any, ListRow) { listed++; Text("item") }).Style(style.Height(100))
		GridView(items, key, func(any, ListRow) { Text("cell") }).Style(style.Height(100))
		Tree(items, key, func(any) []any { return nil }, func(any, TreeRow) { Text("node") }).Style(style.Height(100))
	}, 300, 600)
	if made != 2 || rowsIn(tt) != 2 {
		t.Fatalf("slice keys: %d rows made, %d shown", made, rowsIn(tt))
	}
	items.Set([]any{[]int{2}, []int{1}})
	tt.Frame()
	if made != 2 || rowsIn(tt) != 2 {
		t.Errorf("the same keys, moved: %d rows made, %d shown", made, rowsIn(tt))
	}
	if listed != 2 {
		t.Errorf("the same keys, moved: %d items listed, want the 2 first", listed)
	}
	for _, s := range []string{"item", "cell", "node"} {
		if n := len(slices.DeleteFunc(tt.Texts(), func(t string) bool { return t != s })); n != 2 {
			t.Errorf("%d of %q shown, want 2", n, s)
		}
	}
	items.Set([]any{[]int{2}, []int{3}})
	tt.Frame()
	if made != 3 || rowsIn(tt) != 2 {
		t.Errorf("a key of another value: %d rows made, %d shown", made, rowsIn(tt))
	}
}

// DynamicOn keyed by a key Go can't compare, as a slice in an any, or
// not equal to itself, as a NaN, takes it by its value printed, as
// pre-1.0's keyed elements did: it makes nothing anew while the key
// prints the same, and panics on none.
func TestDynamicOnUncomparableKeys(t *testing.T) {
	slice := NewSignalFunc[any]([]int{1}, nil)
	nan := NewSignalFunc(math.NaN(), nil)
	runs, nanRuns := 0, 0
	tt := NewTester(func() {
		DynamicOn(slice.Get, func(k any) {
			runs++
			Textf("slice %v", k)
		})
		DynamicOn(nan.Get, func(f float64) {
			nanRuns++
			Textf("float %v", f)
		})
	}, 300, 200)
	if runs != 1 || nanRuns != 1 {
		t.Fatalf("%d and %d runs", runs, nanRuns)
	}
	slice.Set([]int{1})
	nan.Set(math.NaN())
	tt.Frame()
	if runs != 1 || nanRuns != 1 {
		t.Errorf("the same keys set again: %d and %d runs, want 1 each", runs, nanRuns)
	}
	slice.Set([]int{2})
	nan.Set(1)
	tt.Frame()
	if runs != 2 || nanRuns != 2 || !tt.HasText("slice [2]") || !tt.HasText("float 1") {
		t.Errorf("other keys: %d and %d runs, texts %q", runs, nanRuns, tt.Texts())
	}
}

// DynamicOnFunc keyed by a slice makes its elements anew only when equal
// says the key changed, and with a nil equal whenever the key is set.
func TestDynamicOnFunc(t *testing.T) {
	ids := NewSignalFunc([]string{"a"}, nil)
	runs, nilRuns := 0, 0
	tt := NewTester(func() {
		DynamicOnFunc(ids.Get, func(k []string) {
			runs++
			Textf("ids %v", k)
		}, slices.Equal)
		DynamicOnFunc(ids.Get, func([]string) { nilRuns++ }, nil)
	}, 300, 200)
	if runs != 1 || nilRuns != 1 {
		t.Fatalf("%d and %d runs", runs, nilRuns)
	}
	ids.Set([]string{"a"})
	tt.Frame()
	if runs != 1 || nilRuns != 2 {
		t.Errorf("an equal slice set: %d and %d runs, want 1 and 2", runs, nilRuns)
	}
	ids.Set([]string{"a", "b"})
	tt.Frame()
	if runs != 2 || nilRuns != 3 || !tt.HasText("ids [a b]") {
		t.Errorf("another slice: %d and %d runs, texts %q", runs, nilRuns, tt.Texts())
	}
}

// What a DynamicOnFunc's equal reads is not what its key does: a change of
// it asks for no key.
func TestDynamicOnFuncEqualReads(t *testing.T) {
	ids, loose := NewSignalFunc([]string{"a"}, nil), NewSignal(false)
	keys, runs := 0, 0
	tt := NewTester(func() {
		DynamicOnFunc(func() []string { keys++; return ids.Get() }, func([]string) { runs++ }, func(a, b []string) bool {
			return loose.Get() || slices.Equal(a, b)
		})
	}, 300, 200)
	ids.Set([]string{"a"}) // equal reads loose
	tt.Frame()
	if keys != 2 || runs != 1 {
		t.Fatalf("%d keys, %d runs, want 2 and 1", keys, runs)
	}
	loose.Set(true)
	tt.Frame()
	if keys != 2 || runs != 1 {
		t.Errorf("a signal equal read set: %d keys, %d runs, want 2 and 1", keys, runs)
	}
}

// DynamicOn makes its elements anew for each key it tells from the one
// they were made with: a key whose sources change but which stays the
// same makes nothing anew, nor does one changed and changed back in a
// batch (an event's handling), and changes in a batch make the last key's
// once. Struct keys, as apps key remade parts by, and interface keys
// holding them compare with ==.
func TestDynamicOnKeyChanges(t *testing.T) {
	type place struct {
		page int
		name string
	}
	page, name, other := NewSignal(1), NewSignal("a"), NewSignal(0)
	var made []place
	var madeAny []any
	tt := NewTester(func() {
		DynamicOn(func() place { other.Get(); return place{page.Get(), name.Get()} }, func(p place) {
			made = append(made, p)
			Textf("%d %s", p.page, p.name)
		})
		DynamicOn(func() any { return place{page.Get(), "any"} }, func(k any) {
			madeAny = append(madeAny, k)
		})
	}, 300, 200)
	check := func(step string, want []place, wantAny int) {
		t.Helper()
		tt.Frame()
		if !slices.Equal(made, want) || len(madeAny) != wantAny {
			t.Errorf("%s: made %v and %d with the any key, want %v and %d", step, made, len(madeAny), want, wantAny)
		}
	}
	check("shown", []place{{1, "a"}}, 1)
	other.Set(1)
	check("a source changed, the key the same", []place{{1, "a"}}, 1)
	reactive.Batch(func() { page.Set(2); page.Set(1) })
	check("changed and changed back in a batch", []place{{1, "a"}}, 1)
	reactive.Batch(func() { page.Set(2); name.Set("b") })
	check("two changes in a batch", []place{{1, "a"}, {2, "b"}}, 2)
	page.Set(3)
	page.Set(2)
	check("changed and changed back", []place{{1, "a"}, {2, "b"}, {3, "b"}, {2, "b"}}, 4)
	for i := range 3 {
		reactive.Batch(func() { page.Set(10 + i); page.Set(20 + i) })
	}
	check("three batches of two changes", []place{{1, "a"}, {2, "b"}, {3, "b"}, {2, "b"}, {20, "b"}, {21, "b"}, {22, "b"}}, 7)
	if !tt.HasText("22 b") || madeAny[6] != (place{22, "any"}) {
		t.Errorf("texts %q, the any key %v; want 22 b and {22 any}", tt.Texts(), madeAny[6])
	}
}
