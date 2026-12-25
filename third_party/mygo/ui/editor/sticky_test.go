package editor

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestScopeHeaders(t *testing.T) {
	ct := newEditorTest(t, "go", "func f() {\n\tif x {\n\t\ty()\n\t}\n}\n")
	ed := &ct.st.ed
	want := [][]int{nil, {0}, {1, 0}, {1, 0}, {0}, nil}
	for line, w := range want {
		if got := ed.scopeHeaders(line); !slices.Equal(got, w) {
			t.Fatalf("the scopes of line %d are %v, want %v", line, got, w)
		}
	}
}

func TestScopeHeadersOfElse(t *testing.T) {
	ct := newEditorTest(t, "go", "if a {\n\tb()\n} else {\n\tc()\n}\n")
	if got := ct.st.ed.scopeHeaders(3); !slices.Equal(got, []int{2}) {
		t.Fatalf("the scopes inside else are %v", got)
	}
}

const stickySource = "func f() {\n\tif x {\n\t\ty()\n\t\tz()\n\t}\n}\n" +
	"\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n"

func TestStickyHeadersFollowTheScroll(t *testing.T) {
	ct := newEditorTest(t, "go", stickySource)
	ed := &ct.st.ed
	// At the top of the text the function's line shows where it is, and
	// sticks to nothing.
	if got := ed.stickyHeight(); got != 0 {
		t.Fatalf("the top of the text takes %v of sticky headers", got)
	}
	ct.st.SetScrollY(float64(ed.view.lineHeight) * 2)
	ct.tt.Frame()
	if !slices.Equal(ed.sticky, []int{0, 1}) {
		t.Fatalf("pinned %v", ed.sticky)
	}
}

// A press on a pinned header brings its line into the text where it is.
func TestStickyHeaderClickGoesToItsLine(t *testing.T) {
	ct := newEditorTest(t, "go", stickySource)
	ed := &ct.st.ed
	lh := ed.view.lineHeight
	ct.st.SetScrollY(float64(lh) * 2)
	ct.tt.Frame()
	if ed.stickyHeight() != 2*lh {
		t.Fatalf("pinned %v", ed.sticky)
	}
	ct.tt.Press(80, lh*1.5)
	ct.tt.Release(80, lh*1.5)
	if got, want := ed.rowTop(1)-ct.st.ScrollY(), float64(lh); got != want {
		t.Fatalf("the if's line shows at %v, want %v", got, want)
	}
	if ct.st.CursorPos().Line != 0 {
		t.Fatal("the press moved the caret")
	}
}

// Moving the caret up brings it below the headers, not under them.
func TestStickyHeadersDoNotCoverTheCaret(t *testing.T) {
	ct := newEditorTest(t, "go", stickySource)
	ed := &ct.st.ed
	lh := float64(ed.view.lineHeight)
	ct.st.ScrollMargin = -1
	ct.st.Select(ed.view.text.LineStart(3), ed.view.text.LineStart(3))
	ct.st.Refresh()
	ct.tt.Frame()
	ct.st.SetScrollY(10 * lh)
	ct.tt.Frame()
	ct.st.Select(ed.view.text.LineStart(3), ed.view.text.LineStart(3))
	ct.tt.Frame()
	ct.tt.Frame()
	if got := ed.rowTop(3) - ct.st.ScrollY(); got < float64(ed.stickyHeight()) {
		t.Fatalf("the caret's line at %v is under %v of headers", got, ed.stickyHeight())
	}
}

func TestStickyBandIsOpaqueAndNumbersItsHeaders(t *testing.T) {
	ct := newEditorTest(t, "go", stickySource)
	red := style.RGB(255, 0, 0)
	ct.st.Theme = &Theme{Background: style.RGB(255, 255, 255), LineNumber: red, ActiveLineNumber: red}
	ct.st.LineBackgrounds = []LineBackground{{First: 0, Last: 5, Color: style.RGB(0, 0, 255)}}
	ct.st.Refresh()
	ct.tt.Frame()
	ct.st.SetScrollY(float64(ct.st.ed.view.lineHeight) * 2)
	ct.tt.Frame()
	img := ct.tt.Image()
	s := float32(img.Bounds().Dx()) / 600
	for row := range 2 {
		y := (float32(row)*ct.st.ed.view.lineHeight + 2) * s
		c := img.RGBAAt(int(500*s), int(y))
		if c.R != 255 || c.G != 255 || c.B != 255 {
			t.Fatalf("the empty end of header %d painted %v, want the opaque background", row, c)
		}
	}
	redPixels := 0
	for y := range int(2 * ct.st.ed.view.lineHeight * s) {
		for x := range int(ct.st.ed.gutterW * s) {
			if c := img.RGBAAt(x, y); c.R > 200 && c.G < 60 && c.B < 60 {
				redPixels++
			}
		}
	}
	if redPixels == 0 {
		t.Fatal("the pinned headers have no line numbers")
	}
}

// The separator is a visible rule at the bottom of the band, with a
// short shadow beneath it.
func TestStickyBorderSeparatesTheBand(t *testing.T) {
	ct := newEditorTest(t, "go", stickySource)
	ct.st.Theme = &Theme{Background: style.RGB(255, 255, 255), StickyBorder: style.RGB(0, 0, 255)}
	ct.st.NoActiveLine = true
	ct.st.Refresh()
	ct.tt.Frame()
	ct.st.SetScrollY(float64(ct.st.ed.view.lineHeight) * 2)
	ct.tt.Frame()
	img := ct.tt.Image()
	s := float32(img.Bounds().Dx()) / 600
	at := func(y float32) (r, g, b uint8) {
		c := img.RGBAAt(int(500*s), int(y*s))
		return c.R, c.G, c.B
	}
	r, g, b := at(ct.st.ed.stickyHeight() - 1)
	if b < 200 || r > 60 || g > 60 {
		t.Fatalf("the band's bottom rule is (%d, %d, %d), want its visible border", r, g, b)
	}
	r, g, b = at(ct.st.ed.stickyHeight() + 1)
	if r >= 250 || r != g || g != b {
		t.Fatalf("the separator's shadow is (%d, %d, %d), want a light shade", r, g, b)
	}
}

func TestIndentScopeHeaders(t *testing.T) {
	source := "class A:\n" + // 0
		"    def f(\n" + // 1
		"        self,\n" + // 2
		"    ) -> None:\n" + // 3
		"        if self:\n" + // 4
		"            x = {\n" + // 5
		"# a comment at the margin\n" + // 6
		"\n" + // 7
		"                'a': 1,\n" + // 8
		"            }\n" + // 9
		"        else:\n" + // 10
		"            pass\n" + // 11
		"y = 1\n" // 12
	ct := newEditorTest(t, "py", source)
	ed := &ct.st.ed
	for line, want := range map[int][]int{
		0: nil, 4: {1, 0}, 6: {5, 4, 1, 0}, 8: {5, 4, 1, 0}, 11: {10, 1, 0}, 12: nil,
	} {
		if got := ed.scopeHeaders(line); !slices.Equal(got, want) {
			t.Errorf("the scopes of line %d are %v, want %v", line, got, want)
		}
	}
}

func TestYAMLStickyHeaders(t *testing.T) {
	ct := newEditorTest(t, "yaml", "jobs:\n  build:\n    steps:\n"+strings.Repeat("      - run: a\n", 60))
	ed := &ct.st.ed
	ct.st.SetScrollY(float64(ed.view.lineHeight) * 20)
	ct.tt.Frame()
	if !slices.Equal(ed.sticky, []int{0, 1, 2}) {
		t.Fatalf("pinned %v", ed.sticky)
	}
	ct.st.NoStickyScroll = true
	ct.st.Refresh()
	ct.tt.Frame()
	ct.tt.Frame()
	if len(ed.sticky) != 0 {
		t.Fatalf("turned off, pinned %v", ed.sticky)
	}
}

// What changes of a pinned header's text or gutter, as its lines do,
// shows in the band at once, not once the view scrolls.
func TestStickyHeadersPaintWhatChanged(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(st *State)
	}{
		{"semantic tokens", func(st *State) { st.SemanticTokens = []SemanticToken{{Start: 5, End: 6, Kind: TokenString}} }},
		{"the diff base", func(st *State) { st.DiffBase = NewBuffer(strings.Replace(stickySource, "f()", "g()", 1)) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			ct := newEditorTest(t, "go", stickySource)
			ct.st.NoScrollbars, ct.st.ChangeColumn = true, true
			y := float64(ct.st.ed.view.lineHeight) * 2
			ct.st.SetScrollY(y)
			ct.st.Refresh()
			ct.tt.Frame()
			if !slices.Equal(ct.st.ed.sticky, []int{0, 1}) {
				t.Fatalf("pinned %v", ct.st.ed.sticky)
			}
			before := ct.tt.Image()
			c.change(ct.st)
			ct.st.Refresh()
			ct.tt.Frame()
			got := ct.tt.Image()
			// Scrolled away and back, the band paints anew.
			ct.st.SetScrollY(0)
			ct.tt.Frame()
			ct.st.SetScrollY(y)
			ct.tt.Frame()
			want := ct.tt.Image()
			if bytes.Equal(before.Pix, want.Pix) {
				t.Fatal("the change shows nowhere")
			}
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Fatal("the band kept what it showed before the change")
			}
		})
	}
}

// Deeper than the band holds, the outermost headers are the ones pinned.
func TestStickyHeadersKeepTheOutermost(t *testing.T) {
	var source strings.Builder
	for i := range 8 {
		source.WriteString(strings.Repeat("\t", i) + "{\n")
	}
	source.WriteString(strings.Repeat("\t\t\t\t\t\t\t\tx\n", 60))
	ct := newEditorTest(t, "go", source.String())
	ed := &ct.st.ed
	ct.st.SetScrollY(float64(ed.view.lineHeight) * 30)
	ct.tt.Frame()
	if !slices.Equal(ed.sticky, []int{0, 1, 2, 3, 4}) {
		t.Fatalf("pinned %v", ed.sticky)
	}
}

// What is kept of the lines' indentation follows their edits.
func TestIndentHeadersFollowEdits(t *testing.T) {
	ct := newEditorTest(t, "py", "def f():\n    if a:\n        b()\n")
	ed := &ct.st.ed
	if got := ed.scopeHeaders(2); !slices.Equal(got, []int{1, 0}) {
		t.Fatalf("the scopes are %v", got)
	}
	start := ed.view.text.LineStart(1)
	ct.st.Buffer.Edit(Edit{Start: start, End: start + 4})
	ct.tt.Frame()
	if got := ed.scopeHeaders(2); !slices.Equal(got, []int{1}) {
		t.Fatalf("after outdenting line 1, the scopes are %v", got)
	}
}
