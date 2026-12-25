package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

type eqTreeNode struct {
	Text         string
	Parent, Next *eqTreeNode
	First        *eqTreeNode
}

// eqBlock is a non-comparable item (it holds a slice) whose Node links
// into a larger tree. Without Equal, reflect.DeepEqual would walk the
// tree on every update.
type eqBlock struct {
	ID   int
	Text string
	Src  []byte
	Node *eqTreeNode
	Note string // ignored by Equal
}

var eqBlockCalls int

func (a eqBlock) Equal(b eqBlock) bool {
	eqBlockCalls++
	return a.ID == b.ID && a.Text == b.Text
}

func makeEqBlocks(texts ...string) []eqBlock {
	src := []byte("source")
	root := &eqTreeNode{Text: "document"}
	out := make([]eqBlock, len(texts))
	var last *eqTreeNode
	for i, text := range texts {
		nd := &eqTreeNode{Text: text, Parent: root}
		if last == nil {
			root.First = nd
		} else {
			last.Next = nd
		}
		last = nd
		out[i] = eqBlock{ID: i, Text: text, Src: src, Node: nd}
	}
	return out
}

// For compares non-pointer items that have an Equal method with it,
// keeping rows that Equal says are unchanged and remaking only the ones
// that changed.
func TestForEqualMethod(t *testing.T) {
	items := NewSignalFunc(makeEqBlocks("a", "b", "c"), nil)
	made := map[int]int{}
	tt := NewTester(func() {
		For(items, func(b eqBlock) int { return b.ID }, func(b eqBlock) {
			made[b.ID]++
			Text(b.Text)
		})
	}, 300, 200)

	// New tree nodes and slice addresses, same logical values (plus a
	// change to a field Equal ignores): Equal is called once per row and
	// no row is remade.
	eqBlockCalls = 0
	next := makeEqBlocks("a", "b", "c")
	next[1].Note = "ignored"
	items.Set(next)
	tt.Frame()
	if eqBlockCalls != 3 {
		t.Errorf("Equal called %d times, want 3", eqBlockCalls)
	}
	if made[0] != 1 || made[1] != 1 || made[2] != 1 {
		t.Errorf("rows remade on equal update: %v", made)
	}

	// Changing one item remakes only its row.
	eqBlockCalls = 0
	items.Set(makeEqBlocks("a", "B", "c"))
	tt.Frame()
	if eqBlockCalls != 3 {
		t.Errorf("Equal called %d times after change, want 3", eqBlockCalls)
	}
	if made[0] != 1 || made[1] != 2 || made[2] != 1 {
		t.Errorf("rows made after single change: %v, want {0:1, 1:2, 2:1}", made)
	}
	if !tt.HasText("B") {
		t.Errorf("changed row not shown: %q", tt.Texts())
	}
}

type eqPtrRecv struct {
	ID   int
	Text string
	Tags []string
}

var eqPtrRecvCalls int

func (a *eqPtrRecv) Equal(b eqPtrRecv) bool {
	eqPtrRecvCalls++
	return a.ID == b.ID && a.Text == b.Text
}

// A non-pointer item type whose Equal has a pointer receiver is also
// compared with Equal, matching Store and ForStore.
func TestForPointerReceiverEqualMethod(t *testing.T) {
	items := NewSignalFunc([]eqPtrRecv{
		{ID: 1, Text: "one", Tags: []string{"x"}},
		{ID: 2, Text: "two", Tags: []string{"y"}},
	}, nil)
	made := map[int]int{}
	tt := NewTester(func() {
		For(items, func(it eqPtrRecv) int { return it.ID }, func(it eqPtrRecv) {
			made[it.ID]++
			Text(it.Text)
		})
	}, 300, 200)

	eqPtrRecvCalls = 0
	items.Set([]eqPtrRecv{
		{ID: 1, Text: "one", Tags: []string{"different-slice"}},
		{ID: 2, Text: "TWO", Tags: []string{"y"}},
	})
	tt.Frame()
	if eqPtrRecvCalls != 2 {
		t.Errorf("Equal called %d times, want 2", eqPtrRecvCalls)
	}
	if made[1] != 1 || made[2] != 2 {
		t.Errorf("rows made %v, want {1:1, 2:2}", made)
	}
	if !tt.HasText("TWO") {
		t.Errorf("changed row not shown: %q", tt.Texts())
	}
}

type eqPtrItem struct {
	ID    int
	Title string
	Tags  []string
}

var eqPtrItemCalls int

func (d *eqPtrItem) Equal(o *eqPtrItem) bool {
	eqPtrItemCalls++
	return d.Title == o.Title
}

// Pointer item types are not compared with Equal, matching Store: pointer
// identity (==) decides, and nil items never call Equal.
func TestForPointerItemEqualMethodUnused(t *testing.T) {
	a := &eqPtrItem{ID: 1, Title: "same"}
	b := &eqPtrItem{ID: 2, Title: "two"}
	items := NewSignalFunc([]*eqPtrItem{a, b}, nil)
	made := map[int]int{}
	tt := NewTester(func() {
		For(items, func(d *eqPtrItem) int {
			if d == nil {
				return -1
			}
			return d.ID
		}, func(d *eqPtrItem) {
			if d == nil {
				made[-1]++
				Text("nil")
				return
			}
			made[d.ID]++
			Text(d.Title)
		})
	}, 300, 200)

	eqPtrItemCalls = 0
	// Same pointer for b keeps its row; new pointer with same Title for a
	// remakes its row; nil item does not panic.
	items.Set([]*eqPtrItem{{ID: 1, Title: "same"}, b, nil})
	tt.Frame()
	if eqPtrItemCalls != 0 {
		t.Errorf("Equal called %d times for pointer items, want 0", eqPtrItemCalls)
	}
	if made[1] != 2 || made[2] != 1 || made[-1] != 1 {
		t.Errorf("rows made %v, want {1:2, 2:1, -1:1}", made)
	}
}

// A comparable item type with Equal (such as time.Time) uses Equal,
// matching Store and ForStore: two values for the same instant in
// different locations keep the row.
func TestForComparableEqualMethod(t *testing.T) {
	utc := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	fixed := utc.In(time.FixedZone("UTC+8", 8*3600))
	later := utc.Add(time.Hour)
	items := NewSignalFunc([]time.Time{utc}, nil)
	made := 0
	tt := NewTester(func() {
		For(items, func(time.Time) int { return 0 }, func(ts time.Time) {
			made++
			Text(ts.Format(time.RFC3339))
		})
	}, 300, 100)

	items.Set([]time.Time{fixed})
	tt.Frame()
	if made != 1 {
		t.Errorf("same instant in different location: row made %d times, want 1", made)
	}

	items.Set([]time.Time{later})
	tt.Frame()
	if made != 2 {
		t.Errorf("different instant: row made %d times, want 2", made)
	}
}

// List, Table, Tree and GridView all use sameItem and compare items with
// Equal as For does.
func TestCollectionsEqualMethod(t *testing.T) {
	items := NewSignalFunc(makeEqBlocks("a", "b"), nil)
	listMade := map[int]int{}
	tableMade := map[int]int{}
	treeMade := map[int]int{}
	gridMade := map[int]int{}
	tt := NewTester(func() {
		Column().Style(style.Width(300), style.Height(400)).Children(func() {
			List(items, func(b eqBlock) int { return b.ID }, func(b eqBlock, _ ListRow) {
				listMade[b.ID]++
				Text(b.Text)
			}).Style(style.Height(80))
			Table(items, func(b eqBlock) int { return b.ID },
				[]TableColumn{{Title: "Text", Width: 200}},
				func(b eqBlock, col int) {
					tableMade[b.ID]++
					Text(b.Text)
				},
			).Style(style.Height(80))
			Tree(items, func(b eqBlock) int { return b.ID },
				func(eqBlock) []eqBlock { return nil },
				func(b eqBlock, _ TreeRow) {
					treeMade[b.ID]++
					Text(b.Text)
				},
			).Style(style.Height(80))
			GridView(items, func(b eqBlock) int { return b.ID }, func(b eqBlock, _ ListRow) {
				gridMade[b.ID]++
				Text(b.Text)
			}).CellSize(100, 40).Style(style.Height(80))
		})
	}, 300, 400)

	// Equal items with new addresses: Equal is called, no row/cell is remade.
	eqBlockCalls = 0
	items.Set(makeEqBlocks("a", "b"))
	tt.Frame()
	if eqBlockCalls == 0 {
		t.Error("Equal was not called by collections")
	}
	for name, m := range map[string]map[int]int{
		"List": listMade, "Table": tableMade, "Tree": treeMade, "GridView": gridMade,
	} {
		if m[0] != 1 || m[1] != 1 {
			t.Errorf("%s remade rows on equal update: %v", name, m)
		}
	}

	// Changing item 1 remakes only item 1 in each collection.
	eqBlockCalls = 0
	items.Set(makeEqBlocks("a", "B"))
	tt.Frame()
	if eqBlockCalls == 0 {
		t.Error("Equal was not called after change")
	}
	for name, m := range map[string]map[int]int{
		"List": listMade, "Table": tableMade, "Tree": treeMade, "GridView": gridMade,
	} {
		if m[0] != 1 || m[1] != 2 {
			t.Errorf("%s rows made after change: %v, want {0:1, 1:2}", name, m)
		}
	}
}
