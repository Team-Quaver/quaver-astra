package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// A run's FontFeatures reach the shaper as its span's features, in a
// RichText and in ShapeRichText, as small capitals inside a paragraph.
func TestSpanFontFeatures(t *testing.T) {
	tt := NewTester(func() {
		RichText(func() {
			Text("Read ")
			Text("small caps").Style(style.FontFeatures("smcp, c2sc"))
			Text(" here")
		}).Label("para")
	}, 600, 200)
	tn := tt.e.ext[tt.find("para")].widget.(*textNode)
	spans := text.DecodeSpans(tn.spanParams())
	var got []string
	for _, sp := range spans {
		got = append(got, sp.Features)
	}
	if len(spans) != 3 || spans[0].Features != "" || spans[1].Features != "smcp, c2sc" || spans[1].End != 15 || spans[2].Features != "" {
		t.Errorf("RichText's runs' features %q (spans %+v), want the second run's smcp, c2sc", got, spans)
	}

	look := resolved(style.FontFeatures("smcp"))
	if r := (&Span{Text: "caps"}).run(&look, 4); r.Features != "smcp" {
		t.Errorf("ShapeRichText's run's features %q, want smcp", r.Features)
	}
}
