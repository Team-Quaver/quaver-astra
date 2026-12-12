package richtext

import (
	"encoding/json"
	"strings"
	"testing"
)

func lineBreakText() Text {
	return TextOf(Paragraph{Runs: []Run{
		{Text: "alpha" + string(LineSeparator) + "beta"},
	}})
}

func TestLineSeparatorString(t *testing.T) {
	const wantPlain = "alpha\nbeta"
	text := lineBreakText()
	if text.ParagraphCount() != 1 {
		t.Fatalf("%d paragraphs, want 1", text.ParagraphCount())
	}
	if got := text.String(); got != "alpha"+string(LineSeparator)+"beta" {
		t.Errorf("String() = %q, want raw LineSeparator", got)
	}
	if got := text.PlainText(); got != wantPlain {
		t.Errorf("PlainText() = %q, want %q", got, wantPlain)
	}
}

func TestLineSeparatorHTML(t *testing.T) {
	text := lineBreakText()
	html := text.HTML()
	if !strings.Contains(html, "alpha<br>beta") {
		t.Fatalf("HTML() = %q, want a <br>", html)
	}
	got := ParseHTML(html)
	if !got.Equal(text) {
		t.Fatalf("HTML reimport = %q, want %q", runsOf(got), runsOf(text))
	}

	bold := ParseHTML("<p><b>alpha<br>beta</b></p>")
	if bold.ParagraphCount() != 1 || bold.PlainText() != "alpha\nbeta" {
		t.Fatalf("<br> in bold = %d paragraphs, %q", bold.ParagraphCount(), bold.PlainText())
	}
	for _, r := range bold.Paragraphs() {
		for _, run := range r.Runs {
			if run.Attributes.Weight != 700 {
				t.Errorf("run %q lost bold across <br>", run.Text)
			}
		}
	}

	pre := ParseHTML("<pre><code>alpha<br>beta</code></pre>")
	if pre.ParagraphCount() != 2 || pre.PlainText() != "alpha\nbeta" {
		t.Fatalf("<br> in <pre> = %d paragraphs, %q", pre.ParagraphCount(), pre.PlainText())
	}
	for _, p := range pre.Paragraphs() {
		if !p.Style.CodeBlock {
			t.Errorf("<pre> paragraph is not code: %+v", p.Style)
		}
	}
}

func TestLineSeparatorRTF(t *testing.T) {
	got := ParseRTF([]byte(`{\rtf1 alpha\line beta}`))
	if got.ParagraphCount() != 1 {
		t.Fatalf("%d paragraphs, want 1", got.ParagraphCount())
	}
	if got.PlainText() != "alpha\nbeta" {
		t.Errorf("PlainText() = %q, want %q", got.PlainText(), "alpha\nbeta")
	}
}

func TestLineSeparatorClipboard(t *testing.T) {
	text := lineBreakText()
	encoded, err := text.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var clip clipText
	if err := json.Unmarshal(encoded, &clip); err != nil {
		t.Fatal(err)
	}
	if got := clip.Paragraphs[0].Runs[0].Text; got != "alpha\nbeta" {
		t.Errorf("clipboard JSON text = %q, want %q", got, "alpha\nbeta")
	}

	for _, c := range []struct {
		name, text string
	}{
		{"LF", `alpha\nbeta`},
		{"CRLF", `alpha\r\nbeta`},
		{"CR", `alpha\rbeta`},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := []byte(`{"paragraphs":[{"style":{},"runs":[{"text":"` + c.text + `","attributes":{}}]}]}`)
			got, ok := decodeClip(src)
			if !ok {
				t.Fatal("not decoded")
			}
			for _, p := range got.Paragraphs() {
				if p.Runs[0].Text != "alpha"+string(LineSeparator)+"beta" || !got.Equal(lineBreakText()) {
					t.Errorf("decoded text = %q, want a LineSeparator in one paragraph", runsOf(got))
				}
			}
		})
	}
}

// A line break within a paragraph goes through HTML, the clipboard's JSON
// and Markdown, and comes back as it was.
func TestLineSeparatorRoundTrips(t *testing.T) {
	text := lineBreakText()
	if got := ParseHTML(text.HTML()); !got.Equal(text) {
		t.Errorf("HTML: %q, want %q", runsOf(got), runsOf(text))
	}
	b, err := text.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := decodeClip(b); !ok || !got.Equal(text) {
		t.Errorf("clipboard: %q, want %q", runsOf(got), runsOf(text))
	}
	if got := ParseMarkdown(text.Markdown()); !got.Equal(text) {
		t.Errorf("Markdown: %q, want %q", runsOf(got), runsOf(text))
	}
}
