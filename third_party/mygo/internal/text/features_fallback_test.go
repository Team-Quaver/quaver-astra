package text

import (
	"encoding/binary"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

type gsubFeature struct {
	tag  string
	subs map[rune]rune // target rune 0 maps to glyph 0 (.notdef)
}

// fontWithGSUB returns a copy of TTF data under family with a GSUB table
// implementing each SingleSubst feature in feats. A substitution target of 0
// substitutes glyph 0 (.notdef).
func fontWithGSUB(t *testing.T, data []byte, family string, feats ...gsubFeature) []byte {
	t.Helper()
	f, err := sfnt.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	var buf sfnt.Buffer
	gidOf := func(r rune) uint16 {
		if r == 0 {
			return 0
		}
		g, err := f.GlyphIndex(&buf, r)
		if err != nil || g == 0 {
			t.Fatalf("%q has no glyph", r)
		}
		return uint16(g)
	}

	// OpenType FeatureList requires features sorted alphabetically by tag.
	feats = slices.Clone(feats)
	slices.SortFunc(feats, func(a, b gsubFeature) int { return strings.Compare(a.tag, b.tag) })

	be := binary.BigEndian
	tables := map[string][]byte{}
	for i := range int(be.Uint16(data[4:])) {
		rec := data[12+16*i:]
		off, n := be.Uint32(rec[8:]), be.Uint32(rec[12:])
		tables[string(rec[:4])] = slices.Clone(data[off : off+n])
	}
	be.PutUint32(tables["head"][8:], 0) // checkSumAdjustment, computed below

	// Unique font names so engines never confuse it with Go Regular.
	names := []string{family, "Regular", family, family, strings.ReplaceAll(family, " ", "")}
	ids := []uint16{1, 2, 3, 4, 6}
	name := make([]byte, 6+12*len(names))
	be.PutUint16(name[2:], uint16(len(names)))
	be.PutUint16(name[4:], uint16(len(name)))
	var strs []byte
	for i, s := range names {
		var u []byte
		for _, c := range utf16.Encode([]rune(s)) {
			u = be.AppendUint16(u, c)
		}
		rec := name[6+12*i:]
		be.PutUint16(rec[0:], 3)     // Windows
		be.PutUint16(rec[2:], 1)     // Unicode BMP
		be.PutUint16(rec[4:], 0x409) // en-US
		be.PutUint16(rec[6:], ids[i])
		be.PutUint16(rec[8:], uint16(len(u)))
		be.PutUint16(rec[10:], uint16(len(strs)))
		strs = append(strs, u...)
	}
	tables["name"] = append(name, strs...)

	// ScriptList: DFLT and latn both point to a shared ScriptTable/LangSysTable
	// enabling all features.
	var scriptList []byte
	scriptList = be.AppendUint16(scriptList, 2) // scriptCount
	scriptList = append(scriptList, "DFLT"...)
	scriptList = be.AppendUint16(scriptList, 14)
	scriptList = append(scriptList, "latn"...)
	scriptList = be.AppendUint16(scriptList, 14)
	// ScriptTable at +14:
	scriptList = be.AppendUint16(scriptList, 4) // defaultLangSysOffset
	scriptList = be.AppendUint16(scriptList, 0) // langSysCount
	// LangSysTable at +18:
	scriptList = be.AppendUint16(scriptList, 0)                  // lookupOrderOffset
	scriptList = be.AppendUint16(scriptList, 0xFFFF)             // requiredFeatureIndex
	scriptList = be.AppendUint16(scriptList, uint16(len(feats))) // featureIndexCount
	for i := range feats {
		scriptList = be.AppendUint16(scriptList, uint16(i))
	}

	// FeatureList: one FeatureTable per feature, mapping 1:1 to lookup i.
	var featureList []byte
	featureList = be.AppendUint16(featureList, uint16(len(feats)))
	featDataOff := 2 + 6*len(feats)
	for i, ft := range feats {
		if len(ft.tag) != 4 {
			t.Fatalf("feature tag %q must be 4 bytes", ft.tag)
		}
		featureList = append(featureList, ft.tag...)
		featureList = be.AppendUint16(featureList, uint16(featDataOff+6*i))
	}
	for i := range feats {
		featureList = be.AppendUint16(featureList, 0)         // featureParamsOffset
		featureList = be.AppendUint16(featureList, 1)         // lookupIndexCount
		featureList = be.AppendUint16(featureList, uint16(i)) // lookupListIndices[0]
	}

	// LookupList: one LookupType 1 (SingleSubstFormat2) per feature.
	var lookups [][]byte
	for _, ft := range feats {
		type pair struct{ from, to uint16 }
		pairs := make([]pair, 0, len(ft.subs))
		for from, to := range ft.subs {
			pairs = append(pairs, pair{gidOf(from), gidOf(to)})
		}
		slices.SortFunc(pairs, func(a, b pair) int { return int(a.from) - int(b.from) })

		covOff := uint16(6 + 2*len(pairs))
		var subtable []byte
		subtable = be.AppendUint16(subtable, 2) // substFormat = 2
		subtable = be.AppendUint16(subtable, covOff)
		subtable = be.AppendUint16(subtable, uint16(len(pairs)))
		for _, p := range pairs {
			subtable = be.AppendUint16(subtable, p.to)
		}
		subtable = be.AppendUint16(subtable, 1) // coverageFormat = 1
		subtable = be.AppendUint16(subtable, uint16(len(pairs)))
		for _, p := range pairs {
			subtable = be.AppendUint16(subtable, p.from)
		}

		var lk []byte
		lk = be.AppendUint16(lk, 1) // lookupType = Single
		lk = be.AppendUint16(lk, 0) // lookupFlag
		lk = be.AppendUint16(lk, 1) // subTableCount
		lk = be.AppendUint16(lk, 8) // subtableOffset
		lk = append(lk, subtable...)
		lookups = append(lookups, lk)
	}

	var lookupList []byte
	lookupList = be.AppendUint16(lookupList, uint16(len(lookups)))
	lkOff := 2 + 2*len(lookups)
	for _, lk := range lookups {
		lookupList = be.AppendUint16(lookupList, uint16(lkOff))
		lkOff += len(lk)
	}
	for _, lk := range lookups {
		lookupList = append(lookupList, lk...)
	}

	scriptOff := uint16(10)
	featureOff := scriptOff + uint16(len(scriptList))
	lookupOff := featureOff + uint16(len(featureList))
	var gsub []byte
	gsub = be.AppendUint16(gsub, 1) // majorVersion
	gsub = be.AppendUint16(gsub, 0) // minorVersion
	gsub = be.AppendUint16(gsub, scriptOff)
	gsub = be.AppendUint16(gsub, featureOff)
	gsub = be.AppendUint16(gsub, lookupOff)
	gsub = append(gsub, scriptList...)
	gsub = append(gsub, featureList...)
	gsub = append(gsub, lookupList...)
	tables["GSUB"] = gsub

	tags := make([]string, 0, len(tables))
	for tag := range tables {
		tags = append(tags, tag)
	}
	sort.Strings(tags)

	checksum := func(b []byte) uint32 {
		var sum uint32
		for i := 0; i < len(b); i += 4 {
			var w [4]byte
			copy(w[:], b[i:])
			sum += be.Uint32(w[:])
		}
		return sum
	}

	sr, sel := 1, 0
	for sr*2 <= len(tags) {
		sr, sel = sr*2, sel+1
	}
	out := make([]byte, 12, 12+16*len(tags))
	copy(out[:4], data[:4])
	be.PutUint16(out[4:], uint16(len(tags)))
	be.PutUint16(out[6:], uint16(sr*16))
	be.PutUint16(out[8:], uint16(sel))
	be.PutUint16(out[10:], uint16(len(tags)*16-sr*16))
	out = append(out, make([]byte, 16*len(tags))...)
	head := 0
	for i, tag := range tags {
		b := tables[tag]
		if tag == "head" {
			head = len(out)
		}
		rec := out[12+16*i:]
		copy(rec, tag)
		be.PutUint32(rec[4:], checksum(b))
		be.PutUint32(rec[8:], uint32(len(out)))
		be.PutUint32(rec[12:], uint32(len(b)))
		out = append(out, b...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	be.PutUint32(out[head+8:], 0xb1b0afba-checksum(out))
	return out
}

func digitNotdefSubs() map[rune]rune {
	m := make(map[rune]rune, 10)
	for r := '0'; r <= '9'; r++ {
		m[r] = 0
	}
	return m
}

func TestLayoutDropsFeaturesThatSubstituteNotdef(t *testing.T) {
	const family = "MyGo Test Broken Tnum"
	fontData := fontWithGSUB(t, goregular.TTF, family,
		gsubFeature{tag: "tnum", subs: digitNotdefSubs()},
		gsubFeature{tag: "smcp", subs: map[rune]rune{'a': 'A', 'b': 'B', 'c': 'C'}},
	)
	s := newSystem()
	if err := s.RegisterFont(fontData, family); err != nil {
		t.Fatal(err)
	}

	p := Params{
		Text:  "01:23 / 45:67",
		Style: Style{Size: 16, Family: family, Features: "tnum"},
	}

	// Verify the raw shaper actually substitutes .notdef for tnum so the test is meaningful.
	s.mu.Lock()
	var raw Layout
	raw.Params = p
	raw.Runes = []rune(p.Text)
	s.populateLayoutOnce(&raw, p, nil, raw.Runes, nil)
	s.mu.Unlock()
	if got := missingGlyphs(&raw); got != 8 {
		t.Fatalf("raw tnum layout missingGlyphs = %d, want 8", got)
	}

	// Layout (cached) retries without broken tnum and keeps Params.Style.Features.
	l := s.Layout(p)
	if l.Params.Style.Features != "tnum" {
		t.Errorf("Layout Params.Style.Features = %q, want tnum preserved", l.Params.Style.Features)
	}
	if got := missingGlyphs(l); got != 0 {
		t.Errorf("Layout missingGlyphs = %d, want 0", got)
	}
	plain := s.Layout(Params{Text: p.Text, Style: Style{Size: 16, Family: family}})
	if l.Width != plain.Width {
		t.Errorf("Layout width = %v, want plain width %v", l.Width, plain.Width)
	}

	// Shape (uncached) also falls back.
	shaped := s.Shape(p)
	if shaped.Params.Style.Features != "tnum" {
		t.Errorf("Shape Params.Style.Features = %q, want tnum preserved", shaped.Params.Style.Features)
	}
	if got := missingGlyphs(shaped); got != 0 {
		t.Errorf("Shape missingGlyphs = %d, want 0", got)
	}

	// LayoutInto (owned, reused by dynamic timers/clocks) also falls back across updates.
	owned := &Layout{}
	for _, tick := range []string{"01:23 / 45:67", "01:24 / 45:68"} {
		tp := p
		tp.Text = tick
		s.LayoutInto(owned, tp)
		if owned.Params.Style.Features != "tnum" {
			t.Errorf("LayoutInto(%q) Params.Style.Features = %q, want tnum preserved", tick, owned.Params.Style.Features)
		}
		if got := missingGlyphs(owned); got != 0 {
			t.Errorf("LayoutInto(%q) missingGlyphs = %d, want 0", tick, got)
		}
	}

	// RichText span: broken tnum span falls back while sibling smcp span keeps its feature.
	spans := EncodeSpans([]Span{
		{End: 4, Features: "smcp"},
		{End: 9, Features: "tnum"},
	})
	rich := s.Layout(Params{
		Text:  "abc 01:23",
		Style: Style{Size: 16, Family: family},
		Spans: spans,
	})
	if rich.Params.Spans != spans {
		t.Errorf("rich Params.Spans was modified")
	}
	if got := missingGlyphs(rich); got != 0 {
		t.Errorf("rich layout missingGlyphs = %d, want 0", got)
	}
	caps := s.Layout(Params{Text: "ABC", Style: Style{Size: 16, Family: family}})
	if len(rich.Lines) != 1 || len(caps.Lines) != 1 || len(rich.Lines[0].Glyphs) < 3 || len(caps.Lines[0].Glyphs) < 3 {
		t.Fatalf("unexpected glyph counts: rich=%v caps=%v", rich.Lines, caps.Lines)
	}
	for i := range 3 {
		if rich.Lines[0].Glyphs[i].ID != caps.Lines[0].Glyphs[i].ID {
			t.Errorf("smcp span glyph[%d] ID = %d, want uppercase ID %d", i, rich.Lines[0].Glyphs[i].ID, caps.Lines[0].Glyphs[i].ID)
		}
	}

	// Inline object (ID == 0, Object == true) must not be treated as .notdef or drop smcp.
	objSpans := EncodeSpans([]Span{
		{End: 3, Features: "smcp"},
		{End: 4, ObjectWidth: 16, ObjectHeight: 16},
	})
	withObj := s.Layout(Params{
		Text:  "abc\uFFFC",
		Style: Style{Size: 16, Family: family},
		Spans: objSpans,
	})
	if got := missingGlyphs(withObj); got != 0 {
		t.Errorf("inline object counted as missingGlyphs: %d", got)
	}
	for i := range 3 {
		if withObj.Lines[0].Glyphs[i].ID != caps.Lines[0].Glyphs[i].ID {
			t.Errorf("with inline object: smcp glyph[%d] ID = %d, want uppercase ID %d", i, withObj.Lines[0].Glyphs[i].ID, caps.Lines[0].Glyphs[i].ID)
		}
	}
}

// notdefEngine shapes 'a' as glyph 1 (or 101 when smcp is enabled), '\uE000'
// always as glyph 0 (.notdef), and '…' as glyph 0 when tnum is enabled.
type notdefEngine struct {
	stubEngine
	calls int
}

func (e *notdefEngine) shape(text []rune, style Style, spans []Span, width float32, rtl, wholeWords bool) []shapedLine {
	e.calls++
	f := e.font(style)
	run := shapedRun{font: f, end: len(text)}
	for i, r := range text {
		feats := style.Features
		if len(spans) > 0 {
			if k := spanIndex(spans, i); k < len(spans) && spans[k].Features != "" {
				feats = spans[k].Features
			}
		}
		var id uint32 = uint32(r)
		switch {
		case r == '\uE000':
			id = 0
		case r == 'a' && strings.Contains(feats, "smcp"):
			id = 101
		case r == '…' && strings.Contains(feats, "tnum"):
			id = 0
		}
		run.glyphs = append(run.glyphs, Glyph{Font: f, ID: id, X: float32(i) * f.Size / 2, Advance: f.Size / 2, Cluster: i, RTL: rtl})
	}
	return []shapedLine{{end: len(text), runs: []shapedRun{run}}}
}

func TestLayoutNotdefFallbackEdgeCases(t *testing.T) {
	// Genuinely missing glyph with a working feature: retry does not reduce .notdef,
	// so the original layout with smcp is preserved.
	eng := &notdefEngine{}
	s := New()
	s.eng = eng
	l := s.Layout(Params{Text: "a\uE000", Style: Style{Size: 16, Features: "smcp"}})
	if got := missingGlyphs(l); got != 1 {
		t.Fatalf("missingGlyphs = %d, want 1", got)
	}
	if l.Lines[0].Glyphs[0].ID != 101 {
		t.Errorf("working smcp glyph ID = %d, want 101 preserved", l.Lines[0].Glyphs[0].ID)
	}

	// Sibling span with a genuinely missing glyph and no features must not trigger a retry.
	eng.calls = 0
	spans := EncodeSpans([]Span{{End: 1, Features: "smcp"}, {End: 2}})
	l2 := s.Layout(Params{Text: "a\uE000", Style: Style{Size: 16}, Spans: spans})
	if eng.calls != 1 {
		t.Errorf("shape calls = %d, want 1 (no retry when missing glyph span has no features)", eng.calls)
	}
	if l2.Lines[0].Glyphs[0].ID != 101 {
		t.Errorf("smcp span glyph ID = %d, want 101", l2.Lines[0].Glyphs[0].ID)
	}

	// Ellipsis mark substituted to .notdef by a broken feature falls back without features.
	l3 := s.Layout(Params{
		Text:     "abcdefghij",
		Style:    Style{Size: 16, Features: "tnum"},
		Width:    40,
		MaxLines: 1,
		Ellipsis: "…",
	})
	if !l3.Truncated {
		t.Fatalf("expected truncated layout")
	}
	if got := missingGlyphs(l3); got != 0 {
		t.Errorf("truncated layout missingGlyphs = %d, want 0", got)
	}
}
