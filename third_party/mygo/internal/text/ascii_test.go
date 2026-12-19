//go:build darwin

package text

import "testing"

func TestCoreTextASCIIFastPath(t *testing.T) {
	samples := []string{
		"Row 0",
		"Row 12345",
		"#10200",
		"Olivia Schmidt",
		"1094 requests, 3 errors",
		"AVATAR Type To",
		"Paid",
		"office", // ligature "ffi" -> falls back to Core Text cleanly
		"file",   // ligature "fi" -> falls back to Core Text cleanly
		"Hello, World! (100%)",
	}
	styles := []Style{
		{Size: 13},
		{Size: 14, Weight: 600},
		{Size: 12, Italic: true},
		{Size: 14, Family: "Menlo"},
	}
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*coreText)
	for _, st := range styles {
		for _, sample := range samples {
			runes := []rune(sample)
			e.resetScratch()
			got := e.shapeASCII(runes, st, nil, 0, false)
			if got == nil {
				// Ligatures or unusable pairs are allowed to fall back.
				continue
			}
			want := e.shapeText(runes, st, nil, 0, false, false)
			if !sameNumber(got, want) {
				t.Errorf("%q in %+v: shapeASCII differs from Core Text", sample, st)
			}
		}
	}
	for _, f := range e.ascii {
		if f.disagreed {
			t.Error("an ASCII font disagreed with Core Text")
		}
	}
}
