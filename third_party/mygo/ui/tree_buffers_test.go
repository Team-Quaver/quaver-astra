package ui

import (
	"fmt"
	"testing"
)

func TestTreeReusesRowsAfterExpansion(t *testing.T) {
	selected := NewSignal("")
	opened := NewSet[string]()
	var tree *TreeElement[string, string]
	tt := NewTester(func() {
		tree = Tree([]string{"src", "README.md"}, pathKey, outlineKids,
			func(p string, _ TreeRow) { Text(baseName(p)) })
		tree.Expanded(opened).Select(selected)
	}, 400, 400)
	defer tt.Close()

	if err := tt.Click("README.md"); err != nil {
		t.Fatal(err)
	}
	first := &tree.items[0]
	arrowOf(t, tt, "src", 0)
	if !opened.PeekHas("src") || !tt.HasText("main.go") || selected.Peek() != "README.md" {
		t.Fatalf("expanding src: selection %q, rows %q", selected.Peek(), tt.Texts())
	}
	if first == &tree.items[0] {
		t.Fatal("the next snapshot overwrote the current rows")
	}
	arrowOf(t, tt, "src", 0)
	if opened.PeekHas("src") || tt.HasText("main.go") || selected.Peek() != "README.md" {
		t.Fatalf("collapsing src: selection %q, rows %q", selected.Peek(), tt.Texts())
	}
	if first != &tree.items[0] {
		t.Fatal("the previous row buffer was not reused")
	}
}

func TestTreeDiscardsLargeRowsAfterCollapse(t *testing.T) {
	const entries = 2_000
	files := make([]int, entries)
	for i := range files {
		files[i] = i + 2
	}
	open := NewSet(1)
	roots := NewSignalFunc([]int{1}, nil)
	var tree *TreeElement[int, int]
	tt := NewTester(func() {
		tree = Tree(roots, self, func(k int) []int {
			if k == 1 {
				return files
			}
			return nil
		}, func(k int, _ TreeRow) { Textf("Item %d", k) }).Expanded(open).RowHeight(24)
	}, 480, 380)
	defer tt.Close()

	// Build two large snapshots before collapsing to one row.
	roots.Set([]int{1})
	tt.Frame()
	if len(tree.items) != entries+1 {
		t.Fatalf("expanded rows: got %d", len(tree.items))
	}
	open.Delete(1)
	tt.Frame()
	if len(tree.items) != 1 || cap(tree.items) > 2 {
		t.Fatalf("collapsed rows: len %d, cap %d", len(tree.items), cap(tree.items))
	}
}

func BenchmarkTreeExpandLarge(b *testing.B) {
	const folders = 50
	for _, perFolder := range []int{100, 1000} {
		b.Run(fmt.Sprint(folders*perFolder), func(b *testing.B) {
			roots := make([]int, folders)
			children := make([][]int, folders)
			open := NewSet[int]()
			for i := range roots {
				roots[i] = i + 1
				children[i] = make([]int, perFolder)
				for j := range children[i] {
					children[i][j] = folders + i*perFolder + j + 1
				}
				if i > 0 {
					open.Add(roots[i])
				}
			}
			tt := NewTester(func() {
				Tree(roots, self, func(k int) []int {
					if k <= folders {
						return children[k-1]
					}
					return nil
				}, func(k int, _ TreeRow) { Textf("Item %d", k) }).Expanded(open).RowHeight(24)
			}, 480, 380)
			defer tt.Close()
			expanded := false
			for b.Loop() {
				expanded = !expanded
				open.Set(1, expanded)
				tt.Frame()
			}
		})
	}
}
