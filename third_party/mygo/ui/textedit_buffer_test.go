package ui

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// areaOf shows s in a text area, from a signal or a TextBuffer, and
// returns its editor.
func areaOf(t *testing.T, s string, buffer bool) *textEdit {
	t.Helper()
	tt := NewTester(func() {
		if buffer {
			TextAreaBuffer(NewTextBuffer(s)).Label("area").Style(style.Width(300), style.Height(200))
		} else {
			TextArea(NewSignal(s)).Label("area").Style(style.Width(300), style.Height(200))
		}
	}, 400, 300)
	return editOf(t, tt, "area")
}

// TestTextEditParagraphsOfUTF8 splits a text into its paragraphs at its
// newlines, in runes, invalid UTF-8 counting a rune for each byte that
// does not decode, as range does.
func TestTextEditParagraphsOfUTF8(t *testing.T) {
	for _, s := range []string{
		"", "\n", "ascii\ncode\n", "long ASCII line without a newline",
		"é\n日本語\n😀\r\n", "1234567é\n12345678😀tail",
		"bad\xff\xfe\nutf8\xc0\xaf\n", "\xf0\x9f\n\x80\x00",
	} {
		ed := areaOf(t, s, false)
		if n := ed.n(); n != len([]rune(s)) {
			t.Fatalf("%q: %d runes, want %d", s, n, len([]rune(s)))
		}
		k, runes := 1, 0
		for _, r := range s {
			runes++
			if r == '\n' {
				if a, _ := ed.edges(k); a != runes {
					t.Fatalf("%q: paragraph %d starts at %d, want %d", s, k, a, runes)
				}
				k++
			}
		}
		if k != len(ed.paras) {
			t.Fatalf("%q: %d paragraphs, want %d", s, len(ed.paras), k)
		}
	}
}

// TestTextEditWords moves by words, and finds the word around a place,
// as the text's word boundaries say, in a value or a TextBuffer.
func TestTextEditWords(t *testing.T) {
	for _, s := range []string{
		"one, two_3\n  four\n\nfive",
		"今天天气很好，我们去公园散步\nGo语言 is fun",
		"今日は直接骨を見た。カタカナー",
		"한국어 문장, abc",
	} {
		var tb text.Boundaries
		tb.Reset([]rune(s))
		for _, buffer := range []bool{false, true} {
			ed := areaOf(t, s, buffer)
			for i := 0; i <= ed.n(); i++ {
				if got, want := ed.nextWord(i), tb.NextWord(i); got != want {
					t.Errorf("%q buffer %v: nextWord(%d) = %d, want %d", s, buffer, i, got, want)
				}
				if got, want := ed.prevWord(i), tb.PrevWord(i); got != want {
					t.Errorf("%q buffer %v: prevWord(%d) = %d, want %d", s, buffer, i, got, want)
				}
				if i < ed.n() && []rune(s)[i] != '\n' {
					gs, ge := ed.unitAt(i, 2)
					ws, we := tb.WordAt(i)
					if gs != ws || ge != we {
						t.Errorf("%q buffer %v: the word at %d is %d, %d, want %d, %d", s, buffer, i, gs, ge, ws, we)
					}
				}
			}
		}
	}
}

// TestTextEditGraphemes moves by graphemes, a CRLF one of them, as the
// text's boundaries say.
func TestTextEditGraphemes(t *testing.T) {
	s := "éx\r\n👍🏽\n\nz"
	ed := areaOf(t, s, false)
	var tb text.Boundaries
	tb.Reset([]rune(s))
	for i := 0; i <= ed.n(); i++ {
		if got, want := ed.nextGrapheme(i), tb.NextGrapheme(i); got != want {
			t.Errorf("next(%d) = %d, want %d", i, got, want)
		}
		if got, want := ed.prevGrapheme(i), tb.PrevGrapheme(i); got != want {
			t.Errorf("prev(%d) = %d, want %d", i, got, want)
		}
	}
}

// TestRowHeights measures rows at random, and remeasures them: each row
// starts below the heights of those above it, measured or, where not,
// the average of those measured, and the row at a height is the one
// there.
func TestRowHeights(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	const n = 300
	var hs rowHeights
	hs.resize(n)
	hs.def = 17
	known := make([]float32, n)
	for i := range known {
		if rng.IntN(3) > 0 {
			known[i] = float32(10 + rng.IntN(40))
			hs.set(i, known[i])
		}
	}
	naiveTop := func(p int, gap float64) float64 {
		sum, count := 0.0, 0
		for _, h := range known {
			if h > 0 {
				sum += float64(h)
				count++
			}
		}
		est := hs.def
		if count > 0 {
			est = sum / float64(count)
		}
		var y float64
		for _, h := range known[:p] {
			if h > 0 {
				y += float64(h)
			} else {
				y += est
			}
		}
		return y + float64(p)*gap
	}
	for range 200 {
		p := rng.IntN(n)
		known[p] = float32(10 + rng.IntN(40))
		hs.set(p, known[p])
		for _, gap := range []float64{0, 3} {
			for q := 0; q <= n; q++ {
				if got, want := hs.top(q, gap), naiveTop(q, gap); math.Abs(got-want) > 1e-6 {
					t.Fatalf("gap %v: top(%d) = %v, want %v", gap, q, got, want)
				}
			}
			for range 20 {
				y := rng.Float64() * (naiveTop(n, gap) + 50)
				got := hs.rowAt(y, gap)
				if got < n-1 && !(naiveTop(got, gap) <= y && y < naiveTop(got+1, gap)) || got == n-1 && y < naiveTop(got, gap) {
					t.Fatalf("gap %v: rowAt(%v) = %d, whose top is %v", gap, y, got, naiveTop(got, gap))
				}
			}
		}
	}
}

// TestTextInputCJKWords moves and deletes by words in Chinese, Japanese
// and Korean as the text's word boundaries find them, and a double click
// in Chinese selects one character.
func TestTextInputCJKWords(t *testing.T) {
	typed := func(s string) (*Tester, *Signal[string]) {
		t.Helper()
		v := NewSignal("")
		tt := NewTester(func() {
			Column().Style(style.Grow(1), style.Padding(20)).Children(func() {
				TextInput(v).AutoFocus().Label("field").Style(style.Width(400))
			})
		}, 500, 120)
		tt.Type(s)
		if v.Peek() != s {
			t.Fatalf("typed %q, the field has %q", s, v.Peek())
		}
		return tt, v
	}
	for _, c := range []struct{ s, want string }{
		{"hello brave new world", "hello brave new "},
		{"今天天气很好，我们去公园散步", "今天天气很好，我们去公园散"},
		{"今日は直接骨を見た", "今日は直接骨を見"},
		{"한국어 문장", "한국어 "},
		{"Go语言", "Go语"},
	} {
		tt, v := typed(c.s)
		tt.Key(wordMod(), KeyBackspace)
		if v.Peek() != c.want {
			t.Errorf("word backspace in %q leaves %q, want %q", c.s, v.Peek(), c.want)
		}
	}
	for _, c := range []struct{ s, want string }{
		{"hello brave new world", "hello brave new |world"},
		{"我们去公园散步", "我们去公园散|步"},
		{"abc语言", "abc语|言"},
	} {
		tt, v := typed(c.s)
		tt.Key(wordMod(), KeyLeft)
		tt.Type("|")
		if v.Peek() != c.want {
			t.Errorf("word left in %q, then |: %q, want %q", c.s, v.Peek(), c.want)
		}
	}
	s := "我们去公园散步吧"
	tt, _ := typed(s)
	r, ok := tt.Find("field")
	if !ok {
		t.Fatal("no field")
	}
	p := Point{r.X + 12 + float32(utf8.RuneCountInString(s))*4, r.Y + r.H/2}
	tt.ClickCount(p, 2)
	tt.Command("copy")
	if got := tt.Clipboard(); utf8.RuneCountInString(got) != 1 || !strings.Contains(s, got) {
		t.Errorf("a double click in %q selects %q, want one character", s, got)
	}
}
