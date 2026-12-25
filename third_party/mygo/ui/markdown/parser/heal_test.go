package parser

import "testing"

func streamed(src string) string {
	d := New(Default)
	d.SetStreaming(true)
	d.Set(src)
	return d.HTML()
}

func TestHealing(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"Some **bol", "<p>Some <strong>bol</strong></p>\n"},
		{"Some **bold** and *ita", "<p>Some <strong>bold</strong> and <em>ita</em></p>\n"},
		{"**a *b", "<p><strong>a <em>b</em></strong></p>\n"},
		{"a ~~gone", "<p>a <del>gone</del></p>\n"},
		{"run `go te", "<p>run <code>go te</code></p>\n"},
		{"run ``a`", "<p>run <code>a</code></p>\n"},
		{"hello **", "<p>hello</p>\n"},
		{"hello *", "<p>hello</p>\n"},
		{"hello `", "<p>hello</p>\n"},
		{"2*3 is", "<p>2*3 is</p>\n"},
		{"snake_case_name", "<p>snake_case_name</p>\n"},
		{"see [the docs](https://exa", `<p>see <a href="https://exa">the docs</a></p>` + "\n"},
		{"see [the docs](", `<p>see <a href="">the docs</a></p>` + "\n"},
		{"math $$x^2", `<p>math <span class="math display">x^2</span></p>` + "\n"},
		{"A paragraph\n-", "<p>A paragraph</p>\n"},
		{"A paragraph\n==", "<p>A paragraph</p>\n"},
		{"A paragraph\n---\n", "<h2>A paragraph</h2>\n"},
		{"Intro\n\n| a | b |\n", "<p>Intro</p>\n"},
		{"Intro\n\n| a | b |\n|--", "<p>Intro</p>\n"},
		{"| a | b |\n|---|---|\n| 1 | 2", "<table>\n<thead>\n<tr>\n<th>a</th>\n<th>b</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td>1</td>\n<td>2</td>\n</tr>\n</tbody>\n</table>\n"},
		{"| a | b |\n|---|---|\n| 1 | **2", "<table>\n<thead>\n<tr>\n<th>a</th>\n<th>b</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td>1</td>\n<td><strong>2</strong></td>\n</tr>\n</tbody>\n</table>\n"},
		{"```go\nfunc main() {", "<pre><code class=\"language-go\">func main() {\n</code></pre>\n"},
		{"caf\xc3", "<p>caf</p>\n"},
		{"Done **bold**\n\nnext", "<p>Done <strong>bold</strong></p>\n<p>next</p>\n"},
	} {
		if got := streamed(c.src); got != c.want {
			t.Errorf("%q:\ngot  %q\nwant %q", c.src, got, c.want)
		}
	}
}

// TestHealingOnlyTail checks that blocks already finished show as
// written.
func TestHealingOnlyTail(t *testing.T) {
	got := streamed("a **b\n\nc **d")
	want := "<p>a **b</p>\n<p>c <strong>d</strong></p>\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPendingLink(t *testing.T) {
	d := New(Default)
	d.SetStreaming(true)
	d.Set("see [docs](https://exa")
	in := d.Inlines(1)
	if len(in) < 2 || in[1].Kind != Link || !in[1].Pending {
		t.Fatalf("inlines %+v", in)
	}
	d.Append("mple.com) now")
	in = d.Inlines(1)
	if in[1].Kind != Link || in[1].Pending || in[1].Dest != "https://example.com" {
		t.Fatalf("inlines %+v", in)
	}
}

// TestHealingDollarMath heals math a single dollar opens (ExtDollarMath)
// as it streams, whose _ and * are TeX rather than emphasis, while money,
// escaped dollars and finished text read as before.
func TestHealingDollarMath(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"where $x_i", `<p>where <span class="math inline">x_i</span></p>` + "\n"},
		{"where $a*b", `<p>where <span class="math inline">a*b</span></p>` + "\n"},
		{"where $x_i^2 + y_", `<p>where <span class="math inline">x_i^2 + y_</span></p>` + "\n"},
		{"where $\\frac{a}{b", `<p>where <span class="math inline">\frac{a}{b</span></p>` + "\n"},
		{"where $x \\", `<p>where <span class="math inline">x</span></p>` + "\n"},
		{"where $x $", `<p>where <span class="math inline">x</span></p>` + "\n"},
		{"*see $x_i", `<p><em>see <span class="math inline">x_i</span></em></p>` + "\n"},
		{"**see $a_b", `<p><strong>see <span class="math inline">a_b</span></strong></p>` + "\n"},
		{"$a$ and $b_", `<p><span class="math inline">a</span> and <span class="math inline">b_</span></p>` + "\n"},
		{"see [link $x", `<p>see link <span class="math inline">x</span></p>` + "\n"},
		{"math $$x^2", `<p>math <span class="math display">x^2</span></p>` + "\n"},
		{"math $$x_i *y", `<p>math <span class="math display">x_i *y</span></p>` + "\n"},
		// Money and escapes open no math.
		{"costs $5 and *more", "<p>costs $5 and <em>more</em></p>\n"},
		{"costs $ 5 and _more", "<p>costs $ 5 and <em>more</em></p>\n"},
		{"costs \\$x and *more", "<p>costs $x and <em>more</em></p>\n"},
		{"costs $", "<p>costs</p>\n"},
		{"costs 5$", "<p>costs 5$</p>\n"},
	} {
		d := New(Default | ExtDollarMath)
		d.SetStreaming(true)
		d.Set(c.src)
		if got := d.HTML(); got != c.want {
			t.Errorf("%q:\ngot  %q\nwant %q", c.src, got, c.want)
		}
	}
	// Without ExtDollarMath, a dollar is text.
	if got := streamed("where $x_i *y"); got != "<p>where $x_i <em>y</em></p>\n" {
		t.Errorf("without ExtDollarMath: %q", got)
	}
	// Finished, unclosed math is text, as before.
	for _, c := range []struct{ src, want string }{
		{"where $x_i", "<p>where $x_i</p>\n"},
		{"where $a *b*", "<p>where $a <em>b</em></p>\n"},
		{"costs $5 and $x$", `<p>costs $5 and <span class="math inline">x</span></p>` + "\n"},
	} {
		d := New(Default | ExtDollarMath)
		d.Set(c.src)
		if got := d.HTML(); got != c.want {
			t.Errorf("finished %q:\ngot  %q\nwant %q", c.src, got, c.want)
		}
	}
}

// TestDollarMathDigits reads math whose first character is a digit
// ($1+z$, $4$), as Pandoc does, while money ($5 and $10, $5-$10,
// $5 and $x$) stays text, and a later formula keeps its dollars (#3225).
func TestDollarMathDigits(t *testing.T) {
	m := func(x string) string { return `<span class="math inline">` + x + `</span>` }
	for _, c := range []struct {
		src, want string
		streaming bool
	}{
		{src: `Values: $1+z$, $1/2$, $2\ln 2$, $a<0$, $4$.`,
			want: "<p>Values: " + m("1+z") + ", " + m("1/2") + ", " + m(`2\ln 2`) + ", " + m("a&lt;0") + ", " + m("4") + ".</p>\n"},
		{src: `Sum $0=\int_0^1 f(t)dt$ and **$8/e^2$**.`,
			want: "<p>Sum " + m(`0=\int_0^1 f(t)dt`) + " and <strong>" + m("8/e^2") + "</strong>.</p>\n"},
		{src: "costs $5 and $10", want: "<p>costs $5 and $10</p>\n"},
		{src: "costs $5-$10 today", want: "<p>costs $5-$10 today</p>\n"},
		{src: "costs $5 and $x$", want: "<p>costs $5 and " + m("x") + "</p>\n"},
		{src: "costs $5, $10 and $x$", want: "<p>costs $5, $10 and " + m("x") + "</p>\n"},
		{src: "costs $5 and *more*", want: "<p>costs $5 and <em>more</em></p>\n"},
		{src: "costs $5 and *more", want: "<p>costs $5 and <em>more</em></p>\n", streaming: true},
		{src: "costs $5 and $x_i", want: "<p>costs $5 and " + m("x_i") + "</p>\n", streaming: true},
		{src: "so $1+z$, $1/", want: "<p>so " + m("1+z") + ", $1/</p>\n", streaming: true},
	} {
		d := New(Default | ExtDollarMath)
		d.SetStreaming(c.streaming)
		d.Set(c.src)
		if got := d.HTML(); got != c.want {
			t.Errorf("%q (streaming %v):\ngot  %q\nwant %q", c.src, c.streaming, got, c.want)
		}
	}
}

func TestHealedInlReuseAndFinalization(t *testing.T) {
	d := New(Default | ExtDollarMath)
	d.SetStreaming(true)
	// First paragraph streams and heals, then finalizes when a second starts.
	d.Append("first **bo")
	in1 := d.Inlines(1)
	if len(in1) == 0 || !d.Block(1).Healed() {
		t.Fatalf("expected healed first paragraph, got len=%d healed=%v", len(in1), d.Block(1).Healed())
	}
	d.Append("ld**\n\nsecond *ita")
	in1Final := d.Inlines(1)
	in2Healed := d.Inlines(2)
	if d.Block(1).Healed() || !d.Block(2).Healed() {
		t.Fatalf("healed state after second paragraph: b1=%v b2=%v", d.Block(1).Healed(), d.Block(2).Healed())
	}
	// Streaming more into paragraph 2 reuses healedInl and must not corrupt paragraph 1.
	d.Append("lic* [link](https://example.com")
	_ = d.Inlines(2)
	if got := PlainText(in1Final); got != "first bold" {
		t.Fatalf("finalized paragraph 1 corrupted: %q", got)
	}
	if len(in2Healed) == 0 {
		t.Fatalf("expected non-empty healed paragraph 2")
	}
	d.SetStreaming(false)
	if d.healedInl != nil {
		t.Fatalf("SetStreaming(false) did not release healedInl")
	}
	if got := d.HTML(); got != "<p>first <strong>bold</strong></p>\n<p>second <em>italic</em> [link](<a href=\"https://example.com\">https://example.com</a></p>\n" {
		t.Fatalf("final HTML mismatch:\ngot %q", got)
	}
}

func TestInlinesNonInlineBlockEditToParagraph(t *testing.T) {
	d := Parse("```\nhello\n```\n")
	for i := range d.Len() {
		d.Inlines(i)
	}
	// Remove the opening fence so "hello" becomes a paragraph.
	d.Edit(0, 4, "")
	var found bool
	for i := range d.Len() {
		if d.Block(i).Kind == Paragraph {
			found = true
			if got := PlainText(d.Inlines(i)); got != "hello" {
				t.Fatalf("edited paragraph text = %q, want %q", got, "hello")
			}
		}
	}
	if !found {
		t.Fatal("expected Paragraph after removing code fence")
	}
}

func TestTableAlignReuseNoAlias(t *testing.T) {
	d := New(Default)
	d.SetStreaming(true)
	src := "| A | B |\n| :--- | ---: |\n| 1 | 2 |\n\n| C | D |\n| :--- | ---: |\n| 3 | 4 |\n"
	for i := 0; i < len(src); i += 4 {
		d.Append(src[i:min(i+4, len(src))])
		if d.lastAlign != nil {
			t.Fatalf("lastAlign leaked after Append at offset %d", i)
		}
	}
	d.SetStreaming(false)
	var tables []*Block
	for i := range d.Len() {
		if b := d.Block(i); b.Kind == Table {
			tables = append(tables, b)
		}
	}
	if len(tables) != 2 {
		t.Fatalf("got %d tables, want 2", len(tables))
	}
	want := []Align{AlignLeft, AlignRight}
	for idx, tb := range tables {
		if len(tb.Align) != len(want) || tb.Align[0] != want[0] || tb.Align[1] != want[1] {
			t.Fatalf("table %d Align = %v, want %v", idx, tb.Align, want)
		}
	}
	if &tables[0].Align[0] == &tables[1].Align[0] {
		t.Fatal("distinct tables must not alias Align backing arrays")
	}
}

func TestStreamingEditBeforeHealedTail(t *testing.T) {
	d := New(Default)
	d.SetStreaming(true)
	d.Set("p1\n\np2\n\n*tail")
	tailIdx := d.Len() - 1
	if got := PlainText(d.Inlines(tailIdx)); got != "tail" || !d.Block(tailIdx).Healed() {
		t.Fatalf("initial healed tail: text=%q healed=%v", got, d.Block(tailIdx).Healed())
	}
	// Insert a new paragraph before p2 so Edit resyncs at p2 and shifts *tail by +1.
	d.Edit(0, 2, "p1a\n\np1b")
	newTail := d.Len() - 1
	if newTail != tailIdx+1 {
		t.Fatalf("expected tail shifted from %d to %d, got %d", tailIdx, tailIdx+1, newTail)
	}
	if got := PlainText(d.Inlines(newTail)); got != "tail" {
		t.Fatalf("healed tail after resynced Edit corrupted: got %q, want %q", got, "tail")
	}
	if !d.Block(newTail).Healed() {
		t.Fatal("expected tail block to remain healed while streaming")
	}
	// Ending streaming must unheal the shifted tail block cleanly.
	d.SetStreaming(false)
	if d.Block(newTail).Healed() {
		t.Fatal("shifted tail block remained healed after SetStreaming(false)")
	}
	if got := PlainText(d.Inlines(newTail)); got != "*tail" {
		t.Fatalf("finalized tail text = %q, want %q", got, "*tail")
	}
}
