package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const findLogLine = "2026-12-11T09:30:00Z INFO [desktop] saved preferences for workspace and committed the database transaction\n"

func BenchmarkEditorFindLogQuery(b *testing.B) {
	for _, lines := range []int{10000, 170000} {
		b.Run(fmt.Sprintf("lines-%d", lines), func(b *testing.B) {
			log := strings.Repeat(findLogLine, lines) + "ERROR [desktop] Connection reset by peer\n"
			st := &State{Buffer: NewBuffer(log)}
			st.Find("connection")
			queries := []string{"Connection r", "Connection re", "Connection res", "Connection rese", "Connection reset"}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				st.SetFindQuery(FindQuery{Text: queries[i%len(queries)]})
				if count, _ := st.FindMatches(); count != 1 {
					b.Fatalf("matches = %d, want 1", count)
				}
			}
			b.ReportMetric(float64(len(log))/1e6, "MB-input")
		})
	}
}

func TestFindUpdatesFoldedTextAfterEdit(t *testing.T) {
	ct := newEditorTest(t, "", "|ERROR Connection reset by peer\n")
	ct.key(ui.Cmd, ui.KeyF)
	ct.tt.Type("connection")
	if count, _ := ct.st.FindMatches(); count != 1 {
		t.Fatalf("before edit: got %d matches, want 1", count)
	}
	ct.st.Buffer.Reset("INFO Connection opened\nERROR Connection refused\n")
	ct.tt.Frame()
	ct.tt.Type(" ref")
	if count, _ := ct.st.FindMatches(); count != 1 {
		t.Fatalf("after edit: got %d matches for %q, want 1", count, ct.st.FindQuery().Text)
	}
	ct.st.SetFindQuery(FindQuery{Text: "connection reset"})
	if count, _ := ct.st.FindMatches(); count != 0 {
		t.Fatalf("old text: got %d matches, want 0", count)
	}
}
