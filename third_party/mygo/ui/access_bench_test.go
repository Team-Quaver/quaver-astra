package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// gridCells is the fixture of the cost of what assistive technology
// reads: a text input above a grid of n cells, each a label and a button,
// keys typed into the input.
func gridCells(n int) func() {
	query := NewSignal("")
	return func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			TextInput(query).Placeholder("Search")
			Row().Style(style.Wrap(true), style.Gap(4)).Children(func() {
				for i := range n {
					Column().Style(style.Width(style.Px(60))).Children(func() {
						Text(fmt.Sprintf("Cell %d", i))
						Button("Go")
					})
				}
			})
		})
	}
}

func benchTyping(b *testing.B, reader bool) {
	t := NewTester(gridCells(600), 1280, 800)
	if reader {
		t.UseScreenReader()
		t.Frame()
	}
	t.Focus("Search")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		if i%2 == 0 {
			t.Type("a")
		} else {
			t.Key(0, KeyBackspace)
		}
	}
}

// BenchmarkTypeGrid600 types into an input above 600 cells, and
// BenchmarkTypeGrid600Reader does while a screen reader reads the window.
func BenchmarkTypeGrid600(b *testing.B)       { benchTyping(b, false) }
func BenchmarkTypeGrid600Reader(b *testing.B) { benchTyping(b, true) }
