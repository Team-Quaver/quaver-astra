package terminal

import (
	"fmt"
	"strings"
	"testing"
)

// BenchmarkOutput measures how fast the terminal takes a program's output:
// lines of text with some colors.
func BenchmarkOutput(b *testing.B) {
	benchmarkOutput(b, Options{Conn: newPipe()})
}

func benchmarkOutput(b *testing.B, opts Options) {
	if err := Load(); err != nil {
		b.Skip(err)
	}
	term, err := New(opts)
	if err != nil {
		b.Fatal(err)
	}
	defer term.Close()
	var sb strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&sb, "\x1b[32m%6d\x1b[0m  the quick brown fox jumps over the lazy dog \x1b[1;34m%x\x1b[0m\r\n", i, i*7919)
	}
	data := []byte(sb.String())
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		term.write(data)
	}
}

// BenchmarkProgramStatus measures observation on ordinary output, an
// unchanged report, and one job progressing in a full set of records.
func BenchmarkProgramStatus(b *testing.B) {
	if err := Load(); err != nil {
		b.Skip(err)
	}
	options := func() Options {
		return Options{Conn: newPipe(), OnProgramStatus: func([]ProgramStatus) {}}
	}
	b.Run("Output", func(b *testing.B) { benchmarkOutput(b, options()) })
	b.Run("Repeated", func(b *testing.B) {
		term, err := New(options())
		if err != nil {
			b.Fatal(err)
		}
		defer term.Close()
		data := []byte(report7501("state=working:progress=50"))
		term.Feed(data)
		for b.Loop() {
			term.Feed(data)
		}
	})
	b.Run("Progress256", func(b *testing.B) {
		term, err := New(options())
		if err != nil {
			b.Fatal(err)
		}
		defer term.Close()
		for i := range 256 {
			term.Feed([]byte(report7501(fmt.Sprintf("state=working:id=job%d", i))))
		}
		data := []byte(report7501("state=working:id=job0:progress=50"))
		next := []byte(report7501("state=working:id=job0:progress=51"))
		for b.Loop() {
			term.Feed(data)
			data, next = next, data
		}
	})
}

// BenchmarkFrame measures a frame of a 1600×1000 window whose every row
// changed, as while a program scrolls.
func BenchmarkFrame(b *testing.B) {
	if err := Load(); err != nil {
		b.Skip(err)
	}
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		b.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { View(term).Style(fill) }, 1600, 1000)
	tt.SetScale(2)
	i := 0
	for b.Loop() {
		i++
		term.write([]byte(fmt.Sprintf("\x1b[32m%6d\x1b[0m  the quick brown fox jumps over the lazy dog \x1b[1;34m%x\x1b[0m %s\r\n", i, i*7919, strings.Repeat("=", i%100))))
		for range 60 {
			term.write([]byte("line " + strings.Repeat("abc ", i%40) + "\r\n"))
		}
		tt.Frame()
	}
}

// BenchmarkScroll measures a frame of a 1600×1000 window while a program
// prints a line or a few at a time, as a log scrolling: most rows only
// moved up.
func BenchmarkScroll(b *testing.B) {
	for _, n := range []int{1, 16} {
		b.Run(fmt.Sprintf("lines=%d", n), func(b *testing.B) {
			if err := Load(); err != nil {
				b.Skip(err)
			}
			term, err := New(Options{Conn: newPipe()})
			if err != nil {
				b.Fatal(err)
			}
			defer term.Close()
			tt := newTester(func() { View(term).Style(fill) }, 1600, 1000)
			tt.SetScale(2)
			i := 0
			line := func() []byte {
				i++
				return fmt.Appendf(nil, "\x1b[32m%6d\x1b[0m  the quick brown fox jumps over the lazy dog \x1b[1;34m%x\x1b[0m %s\r\n", i, i*7919, strings.Repeat("=", i%100))
			}
			for range 100 {
				term.write(line())
			}
			tt.Frame()
			for b.Loop() {
				for range n {
					term.write(line())
				}
				tt.Frame()
			}
		})
	}
}

// BenchmarkRightClick measures a secondary click with the scrollback selected.
func BenchmarkRightClick(b *testing.B) {
	if err := Load(); err != nil {
		b.Skip(err)
	}
	for _, tc := range []struct {
		name   string
		action RightClickAction
	}{{"ignore", RightClickIgnore}, {"copy", RightClickCopy}} {
		b.Run(tc.name, func(b *testing.B) {
			term, err := New(Options{Conn: newPipe(), RightClick: tc.action})
			if err != nil {
				b.Fatal(err)
			}
			defer term.Close()
			tt := newTester(func() { show(term) }, 800, 600)
			term.Feed([]byte(strings.Repeat("the quick brown fox jumps over the lazy dog\r\n", 1000)))
			tt.Frame()
			x, y := cellCenter(term, 1, 0)
			tt.Command("selectAll")
			for b.Loop() {
				tt.RightClickAt(x, y)
				if tc.action == RightClickCopy {
					tt.Command("selectAll")
				}
			}
		})
	}
}
