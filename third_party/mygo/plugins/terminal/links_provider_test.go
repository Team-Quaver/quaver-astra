package terminal

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// changedCells reports, for each column of row, whether the image changed
// between plain and hover: the cells of the link's underline.
func changedCells(plain, hover *image.RGBA, v *view, row int) []bool {
	diff := make([]bool, v.cols)
	bounds := hover.Bounds()
	y0 := v.oy + row*v.cellH
	for col := range v.cols {
		x0 := v.ox + col*v.cellW
		x1 := x0 + v.cellW
		for y := y0; y < y0+v.cellH && y < bounds.Max.Y; y++ {
			for x := x0; x < x1 && x < bounds.Max.X; x++ {
				if plain.RGBAAt(x, y) != hover.RGBAAt(x, y) {
					diff[col] = true
					break
				}
			}
		}
	}
	return diff
}

func cellsIn(cols int, spans ...LinkSpan) []bool {
	want := make([]bool, cols)
	for _, s := range spans {
		for c := max(s.Col0, 0); c < min(s.Col1, cols); c++ {
			want[c] = true
		}
	}
	return want
}

// TestLinkProviderIndentedContinuation: a link an app supplies over two
// rows, the second indented, underlines only its two ranges (not the
// indent), HoveredLink reports its bounding box, and a click opens its
// whole text.
func TestLinkProviderIndentedContinuation(t *testing.T) {
	loadLib(t)
	const first = "/home/user/docs/01-project-"
	const second = "notes.md"
	const full = first + second
	var opened []string
	term, err := New(Options{
		Conn: newPipe(),
		LinkAt: func(screen LinkScreen, col, row int) (Link, bool) {
			spans := []LinkSpan{
				{Row: 0, Col0: 0, Col1: len(first)},
				{Row: 1, Col0: 2, Col1: 2 + len(second)},
			}
			for _, s := range spans {
				if s.Row == row && col >= s.Col0 && col < s.Col1 {
					return Link{Text: full, Path: true, Spans: spans}, true
				}
			}
			return Link{}, false
		},
		OpenLink: func(link string) bool {
			opened = append(opened, link)
			return true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { show(term) }, 480, 200)
	defer tt.Close()
	term.Feed([]byte(first + "\r\n  " + second + "\r\n"))
	tt.Frame()
	v := term.v
	if v.cols < len(first)+2 {
		t.Fatalf("the view has %d columns, want room for %d", v.cols, len(first)+2)
	}

	// Hover the second row inside the link, after the indent.
	x, y := cellCenter(term, 4, 1)
	tt.Move(x, y)
	plain := clone(tt.Image())
	tt.HoldModifiers(ui.Cmd)
	hover := tt.Image()
	if got := changedCells(plain, hover, v, 0); !slices.Equal(got, cellsIn(v.cols, LinkSpan{Row: 0, Col0: 0, Col1: len(first)})) {
		t.Errorf("row 0 underline = %v, want only the path's cells", got)
	}
	want1 := cellsIn(v.cols, LinkSpan{Row: 1, Col0: 2, Col1: 2 + len(second)})
	if got := changedCells(plain, hover, v, 1); !slices.Equal(got, want1) {
		t.Errorf("row 1 underline = %v, want columns 2..%d only (not the indent)", got, 2+len(second))
	}
	if link, path, at := term.HoveredLink(); link != full || !path {
		t.Errorf("HoveredLink = %q, %v, want %q, true", link, path, full)
	} else {
		cw, ch := float32(v.cellW)/v.scale, float32(v.cellH)/v.scale
		want := ui.Rect{
			X: float32(v.ox) / v.scale,
			Y: float32(v.oy) / v.scale,
			W: float32(len(first)) * cw,
			H: 2 * ch,
		}
		if at != want {
			t.Errorf("HoveredLink rect = %+v, want the bounding box %+v of both ranges", at, want)
		}
	}

	tt.HoldModifiers(0)
	tx, ty := cellCenter(term, 4, 1)
	tt.ClickAtWith(ui.Cmd, tx, ty)
	if want := []string{full}; !slices.Equal(opened, want) {
		t.Errorf("opened %q, want %q", opened, want)
	}
}

// TestLinkProviderFallback: a provider that answers false, with no text or
// with only invalid spans falls back to the built-in detection, giving the
// same result as without LinkAt.
func TestLinkProviderFallback(t *testing.T) {
	loadLib(t)
	const path = "src/app.go:12"
	const url = "https://example.org/x"
	const row = "see " + path + " or " + url

	run := func(provider func(LinkScreen, int, int) (Link, bool), calls *int) (link string, isPath bool, opened, urls []string) {
		opts := Options{
			Conn: newPipe(),
			OpenLink: func(l string) bool {
				opened = append(opened, l)
				return l != url
			},
		}
		if provider != nil {
			opts.LinkAt = func(screen LinkScreen, col, row int) (Link, bool) {
				if calls != nil {
					*calls++
				}
				return provider(screen, col, row)
			}
		}
		term, err := New(opts)
		if err != nil {
			t.Fatal(err)
		}
		defer term.Close()
		tt := newTester(func() { show(term) }, 400, 200)
		defer tt.Close()
		term.Feed([]byte(row + "\r\nplain words"))
		tt.Frame()
		pc := strings.Index(row, path) + 1
		uc := strings.Index(row, url) + 1
		px, py := cellCenter(term, pc, 0)
		ux, uy := cellCenter(term, uc, 0)
		tt.ClickAtWith(ui.Cmd, px, py)
		tt.ClickAtWith(ui.Cmd, ux, uy)
		tt.Move(ux, uy)
		tt.HoldModifiers(ui.Cmd)
		link, isPath, _ = term.HoveredLink()
		tt.HoldModifiers(0)
		return link, isPath, opened, tt.OpenedURLs()
	}
	baseLink, basePath, baseOpened, baseURLs := run(nil, nil)
	for name, provider := range map[string]func(LinkScreen, int, int) (Link, bool){
		"false": func(LinkScreen, int, int) (Link, bool) {
			return Link{}, false
		},
		"empty text": func(screen LinkScreen, col, row int) (Link, bool) {
			return Link{Text: "", Spans: []LinkSpan{{Row: row, Col0: col, Col1: col + 1}}}, true
		},
		"invalid spans": func(screen LinkScreen, col, row int) (Link, bool) {
			return Link{Text: "https://other.example/nope", Spans: []LinkSpan{
				{Row: 0, Col0: 4, Col1: 4},
				{Row: -1, Col0: 0, Col1: 3},
				{Row: 1000, Col0: 0, Col1: 3},
			}}, true
		},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			link, isPath, opened, urls := run(provider, &calls)
			if calls == 0 {
				t.Error("LinkAt was not asked")
			}
			if link != baseLink || isPath != basePath || !slices.Equal(opened, baseOpened) || !slices.Equal(urls, baseURLs) {
				t.Errorf("got %q, %v, opened %q, urls %q; without LinkAt %q, %v, opened %q, urls %q",
					link, isPath, opened, urls, baseLink, basePath, baseOpened, baseURLs)
			}
		})
	}
	if baseLink != url || basePath || !slices.Equal(baseOpened, []string{path, url}) || !slices.Equal(baseURLs, []string{url}) {
		t.Errorf("without LinkAt: link %q, path %v, opened %q, urls %q", baseLink, basePath, baseOpened, baseURLs)
	}
}

// TestLinkScreenNoDeadlock: LinkScreen reads the rows and the size inside
// the callback, which runs with the terminal's lock held, without waiting
// on the lock.
func TestLinkScreenNoDeadlock(t *testing.T) {
	loadLib(t)
	var calls int
	var cols, rows int
	var text string
	var textCols []int
	var wraps bool
	term, err := New(Options{
		Conn: newPipe(),
		LinkAt: func(screen LinkScreen, col, row int) (Link, bool) {
			calls++
			cols, rows = screen.Size()
			text, textCols = screen.RowText(0)
			wraps = screen.Wraps(0)
			return Link{}, false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { show(term) }, 400, 200)
	defer tt.Close()
	term.Feed([]byte("hello world\r\n"))
	tt.Frame()
	x, y := cellCenter(term, 2, 0)
	tt.Move(x, y)
	tt.HoldModifiers(ui.Cmd)
	if calls == 0 {
		t.Fatal("LinkAt was not asked")
	}
	vp := term.Viewport()
	if cols != vp.Cols || rows != vp.Rows {
		t.Errorf("LinkScreen.Size = %d×%d, want the viewport's %d×%d", cols, rows, vp.Cols, vp.Rows)
	}
	if want := term.RowText(0); text != want {
		t.Errorf("LinkScreen.RowText(0) = %q, want Terminal.RowText's %q", text, want)
	}
	if len(textCols) != len([]rune(text)) {
		t.Errorf("RowText has %d columns for %d runes", len(textCols), len([]rune(text)))
	}
	if !strings.HasPrefix(text, "hello world") || len(textCols) < 11 {
		t.Fatalf("RowText = %q, %v", text, textCols)
	}
	for i := range 11 {
		if textCols[i] != i {
			t.Errorf("RowText columns = %v, want 0..10 at the start", textCols[:11])
			break
		}
	}
	if wraps {
		t.Error("Wraps(0) = true for a row ended by a newline")
	}

	// A soft-wrapped row reports Wraps(0).
	tt.HoldModifiers(0)
	term.Feed([]byte("\x1b[2J\x1b[H" + strings.Repeat("x", term.v.cols+5)))
	tt.Frame()
	tt.Move(x, y)
	tt.HoldModifiers(ui.Cmd)
	if calls == 0 || !wraps {
		t.Error("Wraps(0) = false for a row that soft-wraps into the next")
	}
}

// TestLinkProviderInvalidSpans: out of range spans are dropped, columns are
// clipped, empty ranges are dropped and overlaps merged; a provider with
// only invalid spans falls back to the built-in detection.
func TestLinkProviderInvalidSpans(t *testing.T) {
	loadLib(t)
	term, err := New(Options{
		Conn: newPipe(),
		LinkAt: func(screen LinkScreen, col, row int) (Link, bool) {
			cols, rows := screen.Size()
			return Link{
				Text: "https://example.org/docs",
				Spans: []LinkSpan{
					{Row: -1, Col0: 0, Col1: 5},
					{Row: rows, Col0: 0, Col1: 5},
					{Row: 0, Col0: -4, Col1: 4},
					{Row: 0, Col0: 2, Col1: 10},
					{Row: 0, Col0: 4, Col1: 4},
					{Row: 1, Col0: cols - 2, Col1: cols + 5},
					{Row: 1, Col0: 3, Col1: 3},
				},
			}, true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { show(term) }, 400, 200)
	defer tt.Close()
	term.Feed([]byte("anything here\r\nmore\r\n"))
	tt.Frame()
	v := term.v
	if v.cols < 12 || v.rows < 3 {
		t.Fatalf("the view is %d×%d, want at least 12×3", v.cols, v.rows)
	}
	x, y := cellCenter(term, 1, 0)
	tt.Move(x, y)
	plain := clone(tt.Image())
	tt.HoldModifiers(ui.Cmd)
	hover := tt.Image()
	if got, want := changedCells(plain, hover, v, 0), cellsIn(v.cols, LinkSpan{Row: 0, Col0: 0, Col1: 10}); !slices.Equal(got, want) {
		t.Errorf("row 0 underline = %v, want columns 0..9", got)
	}
	if got, want := changedCells(plain, hover, v, 1), cellsIn(v.cols, LinkSpan{Row: 1, Col0: v.cols - 2, Col1: v.cols}); !slices.Equal(got, want) {
		t.Errorf("row 1 underline = %v, want the last two columns", got)
	}
	if link, _, at := term.HoveredLink(); link == "" || at == (ui.Rect{}) {
		t.Errorf("HoveredLink = %q, %+v, want the clipped link", link, at)
	}
	tt.HoldModifiers(0)

	// Only invalid spans: the built-in URL is still the link.
	const url = "https://example.org/builtin"
	term2, err := New(Options{
		Conn: newPipe(),
		LinkAt: func(screen LinkScreen, col, row int) (Link, bool) {
			return Link{
				Text:  "https://other.example/nope",
				Spans: []LinkSpan{{Row: 0, Col0: 3, Col1: 3}, {Row: 1000, Col0: 0, Col1: 2}},
			}, true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term2.Close()
	tt2 := newTester(func() { show(term2) }, 400, 200)
	defer tt2.Close()
	term2.Feed([]byte("see " + url + "\r\n"))
	tt2.Frame()
	ux, uy := cellCenter(term2, 10, 0)
	tt2.ClickAtWith(ui.Cmd, ux, uy)
	if got := tt2.OpenedURLs(); !slices.Equal(got, []string{url}) {
		t.Errorf("system opened %q, want the built-in URL %q", got, url)
	}
}

// TestLinkScreenWideCharacters: RowText gives each rune the column of its
// cell, two cells for a wide character, as Terminal.RowText does.
func TestLinkScreenWideCharacters(t *testing.T) {
	loadLib(t)
	var calls int
	var text string
	var cols []int
	term, err := New(Options{
		Conn: newPipe(),
		LinkAt: func(screen LinkScreen, col, row int) (Link, bool) {
			calls++
			text, cols = screen.RowText(0)
			return Link{}, false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { show(term) }, 400, 200)
	defer tt.Close()
	term.Feed([]byte("a 中 b\r\n"))
	tt.Frame()
	x, y := cellCenter(term, 0, 0)
	tt.Move(x, y)
	tt.HoldModifiers(ui.Cmd)
	if calls == 0 {
		t.Fatal("LinkAt was not asked")
	}
	if want := term.RowText(0); text != want {
		t.Errorf("LinkScreen.RowText(0) = %q, want %q", text, want)
	}
	want := []int{0, 1, 2, 4, 5}
	if len(cols) < len(want) || !slices.Equal(cols[:len(want)], want) {
		t.Errorf("RowText columns = %v, want %v for the runes of %q", cols, want, "a 中 b")
	}
}

// TestLinkProviderURLWithoutOpenLink: a provider's link with Path false
// opens as a URL with the system when OpenLink is unset, as a built-in one
// does.
func TestLinkProviderURLWithoutOpenLink(t *testing.T) {
	loadLib(t)
	const url = "https://example.org/provider"
	term, err := New(Options{
		Conn: newPipe(),
		LinkAt: func(screen LinkScreen, col, row int) (Link, bool) {
			spans := []LinkSpan{{Row: 0, Col0: 0, Col1: len(url)}}
			if row == 0 && col >= 0 && col < len(url) {
				return Link{Text: url, Spans: spans}, true
			}
			return Link{}, false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { show(term) }, 500, 200)
	defer tt.Close()
	term.Feed([]byte("provider link\r\n"))
	tt.Frame()
	x, y := cellCenter(term, 5, 0)
	tt.Move(x, y)
	tt.HoldModifiers(ui.Cmd)
	if link, path, at := term.HoveredLink(); link != url || path || !at.Contains(pt(x, y)) {
		t.Errorf("HoveredLink = %q, %v, %+v, want the provider URL", link, path, at)
	}
	tt.HoldModifiers(0)
	tt.ClickAtWith(ui.Cmd, x, y)
	if got := tt.OpenedURLs(); !slices.Equal(got, []string{url}) {
		t.Errorf("system opened %q, want %q", got, url)
	}
}
