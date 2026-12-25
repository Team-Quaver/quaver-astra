package text

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestStreamTailLayout(t *testing.T) {
	s := Shared()
	cases := []string{
		strings.Repeat("订单状态为 pending 时，用户可以通过 App 修改收货地址和联系方式。", 6),
		strings.Repeat("中文 hello ABC 说明 小组第1次提交。", 10),
		"订单发货之前，用户可以在订单详情页面修改收货地址和联系方式。",
		"Before dispatch you can change the shipping address on the order details page. ",
		"订单状态为 pending 时，用户可以通过 App 修改收货地址和联系方式。",
		"Hello 123 中文！测试 AV office 12.5% 中文，word-break test... ",
		"a veryveryverylongwordwithnospaces and more text. ",
	}
	for _, width := range []float32{110, 237.5, 327, 791} {
		for index, row := range cases {
			p := Params{Text: strings.Repeat(row, 10), Width: width, Style: Style{Size: 16}}
			var prev *Layout
			for step, tail := range []string{"", row, row, " 123", "hello", " world", "中文标点，", "继续测试。", "  office", "！", "🙂", "é", " שלום"} {
				p.Text += tail
				p.Spans = EncodeSpans([]Span{{End: utf8.RuneCountInString(p.Text)}})
				if index == 0 && step == 1 && stableLines(prev, p, []rune(p.Text)) == 0 {
					t.Fatalf("no mixed prefix reused at %v", width)
				}
				got := s.LayoutFrom(prev, p)
				s.mu.Lock()
				want := s.layout(p)
				s.mu.Unlock()
				l := &want.layout
				if got.Width != l.Width || got.Height != l.Height || len(got.Lines) != len(l.Lines) {
					t.Fatalf("width %v case %q step %d: extents differ", width, row, step)
				}
				for j, a := range got.Lines {
					b := l.Lines[j]
					if a.Start != b.Start || a.End != b.End || a.X != b.X || a.Y != b.Y || a.Width != b.Width || a.Height != b.Height || a.Baseline != b.Baseline || !slices.Equal(a.Glyphs, b.Glyphs) {
						t.Fatalf("width %v case %q step %d line %d: got [%d,%d) %v, want [%d,%d) %v", width, row, step, j, a.Start, a.End, a.Width, b.Start, b.End, b.Width)
					}
				}
				prev = got
			}
		}
	}
}

func TestStreamTailFallback(t *testing.T) {
	s := Shared()
	p := Params{Text: strings.Repeat("A short phrase to wrap. ", 20), Width: 200, Style: Style{Size: 16}}
	span := func(p Params) Params { p.Spans = EncodeSpans([]Span{{End: utf8.RuneCountInString(p.Text)}}); return p }
	prev := s.Layout(span(p))
	p.Text += " next"
	p = span(p)
	if stableLines(prev, p, []rune(p.Text)) == 0 {
		t.Fatal("no reusable prefix")
	}
	for _, change := range []func(*Params){
		func(p *Params) { p.Text += "中文"; *p = span(*p) }, func(p *Params) { p.Width++ }, func(p *Params) { p.Style.Size++ },
		func(p *Params) { p.Text = "x" + p.Text[1:] }, func(p *Params) { p.Balance = true },
		func(p *Params) { p.MaxLines = 2 }, func(p *Params) { p.Text += "🙂"; *p = span(*p) },
		func(p *Params) { p.Text += " مرحبا"; *p = span(*p) },
		func(p *Params) { p.Text += "e\u0301"; *p = span(*p) },
		func(p *Params) { p.Text += "\n"; *p = span(*p) },
		func(p *Params) {
			p.Spans = EncodeSpans([]Span{{End: 5, Weight: 700}, {End: utf8.RuneCountInString(p.Text)}})
		},
	} {
		q := p
		change(&q)
		if stableLines(prev, q, []rune(q.Text)) != 0 {
			t.Fatalf("reused changed paragraph %+v", q)
		}
	}
}
