package flac_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"github.com/egoist/mygo/audio/flac"
	"github.com/egoist/mygo/audio/internal/audiotest"
	libflac "github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

type seekCountingReader struct {
	io.ReadSeeker
	seeks int
	reads int
}

func (r *seekCountingReader) Seek(offset int64, whence int) (int64, error) {
	r.seeks++
	return r.ReadSeeker.Seek(offset, whence)
}

func (r *seekCountingReader) Read(p []byte) (int, error) {
	r.reads++
	return r.ReadSeeker.Read(p)
}

type testSeekPoint struct {
	sample uint64
	offset uint64
	n      uint16
}

func TestSeektableExactHitUsesDirectPoint(t *testing.T) {
	base := audiotest.Read(t, "testdata/tone.flac")
	target := int64(46080)
	plainSeeks, plainReads := setPositionCounts(t, base, target)
	withTable := withSeekTable(t, base)
	seeks, reads := setPositionCounts(t, withTable, target)
	if seeks >= plainSeeks || reads >= plainReads {
		t.Fatalf("seektable did not narrow exact hit: plain seeks=%d reads=%d, table seeks=%d reads=%d", plainSeeks, plainReads, seeks, reads)
	}
	assertSeekLands(t, withTable, base, target)
}

func TestSeektableBetweenPoints(t *testing.T) {
	base := audiotest.Read(t, "testdata/tone.flac")
	withTable := withSeekTable(t, base)
	target := int64(50000)
	plainSeeks, _ := setPositionCounts(t, base, target)
	seeks, _ := setPositionCounts(t, withTable, target)
	if seeks >= plainSeeks {
		t.Fatalf("seektable did not narrow between-point seek: plain seeks=%d, table seeks=%d", plainSeeks, seeks)
	}
	assertSeekLands(t, withTable, base, target)
}

func TestSeektableBeforeFirstAndAfterLast(t *testing.T) {
	base := audiotest.Read(t, "testdata/tone.flac")
	points := seekPoints(t, base)
	withTable := withSeekPoints(t, base, points[3:len(points)-3])
	assertSeekLands(t, withTable, base, 100)
	assertSeekLands(t, withTable, base, 85000)
}

func TestSeektablePlaceholdersAreSkipped(t *testing.T) {
	base := audiotest.Read(t, "testdata/tone.flac")
	points := seekPoints(t, base)
	points = append(points, testSeekPoint{sample: ^uint64(0), offset: 0})
	withTable := withSeekPoints(t, base, points)
	seeks, reads := setPositionCounts(t, withTable, 46080)
	if seeks != 2 || reads != 1 {
		t.Fatalf("placeholder points changed exact seek: seeks=%d reads=%d", seeks, reads)
	}
	assertSeekLands(t, withTable, base, 46080)
}

func TestSeektablePlaceholdersMustBeTrailing(t *testing.T) {
	base := audiotest.Read(t, "testdata/tone.flac")
	points := seekPoints(t, base)
	points = []testSeekPoint{
		points[0],
		{sample: ^uint64(0), offset: ^uint64(0)},
		points[1],
	}
	withTable := withSeekPoints(t, base, points)
	plainSeeks, _ := setPositionCounts(t, base, 50000)
	seeks, _ := setPositionCounts(t, withTable, 50000)
	if seeks < plainSeeks {
		t.Fatalf("non-trailing placeholder narrowed search: plain seeks=%d, corrupt seeks=%d", plainSeeks, seeks)
	}
	assertSeekLands(t, withTable, base, 50000)
}

func TestDuplicateSeektableBlocksAreIgnored(t *testing.T) {
	base := audiotest.Read(t, "testdata/tone.flac")
	points := seekPoints(t, base)
	withTables := withSeekTableBodies(t, base, seekPointBytes(points[:1]), seekPointBytes(points[1:]))
	plainSeeks, _ := setPositionCounts(t, base, 50000)
	seeks, _ := setPositionCounts(t, withTables, 50000)
	if seeks < plainSeeks {
		t.Fatalf("duplicate seektables narrowed search: plain seeks=%d, duplicate seeks=%d", plainSeeks, seeks)
	}
	assertSeekLands(t, withTables, base, 50000)
}

func TestCorruptSeektableFallsBackToFullSearch(t *testing.T) {
	base := audiotest.Read(t, "testdata/tone.flac")
	points := seekPoints(t, base)
	plainSeeks, _ := setPositionCounts(t, base, 50000)
	staleLo := []testSeekPoint{points[10], points[11]}
	staleLo[0].offset = staleLo[1].offset
	staleHi := []testSeekPoint{points[10], points[11]}
	staleHi[1].offset = staleHi[0].offset
	cases := []struct {
		name string
		body []byte
	}{
		{name: "misaligned", body: make([]byte, 17)},
		{name: "out of bounds", body: seekPointBytes([]testSeekPoint{{sample: 0, offset: uint64(len(base))}})},
		{name: "unsorted", body: seekPointBytes([]testSeekPoint{points[1], points[0]})},
		{name: "stale lower offset", body: seekPointBytes(staleLo)},
		{name: "stale upper offset", body: seekPointBytes(staleHi)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withTable := withSeekTableBody(t, base, tc.body)
			seeks, _ := setPositionCounts(t, withTable, 50000)
			if seeks < plainSeeks {
				t.Fatalf("corrupt seektable narrowed search: plain seeks=%d, corrupt seeks=%d", plainSeeks, seeks)
			}
			assertSeekLands(t, withTable, base, 50000)
		})
	}
}

func TestSeektableWithID3Prefix(t *testing.T) {
	base := audiotest.Read(t, "testdata/tone.flac")
	tag := append([]byte("ID3\x04\x00\x00\x00\x00\x01\x00"), make([]byte, 128)...)
	withTable := append(tag, withSeekTable(t, base)...)
	assertSeekLands(t, withTable, append(tag, base...), 50000)
}

func setPositionCounts(t *testing.T, b []byte, target int64) (seeks, reads int) {
	t.Helper()
	r := &seekCountingReader{ReadSeeker: bytes.NewReader(b)}
	d, err := flac.NewDecoder(r)
	if err != nil {
		t.Fatal(err)
	}
	r.seeks, r.reads = 0, 0
	if err := d.SetPosition(target); err != nil {
		t.Fatal(err)
	}
	return r.seeks, r.reads
}

func assertSeekLands(t *testing.T, gotBytes, base []byte, target int64) {
	t.Helper()
	ref := audiotest.ReadAll(t, audiotest.Open(t, base, "flac"))
	d := audiotest.Open(t, gotBytes, "flac")
	if err := d.SetPosition(target); err != nil {
		t.Fatal(err)
	}
	got := audiotest.ReadAll(t, d)
	want := ref[target*2:]
	if len(got) != len(want) || audiotest.MaxDiff(got, want) != 0 {
		t.Fatalf("seek to %d decoded %d samples, want %d, off by up to %g", target, len(got), len(want), audiotest.MaxDiff(got, want))
	}
}

func withSeekTable(t *testing.T, base []byte) []byte {
	points := seekPoints(t, base)
	return withSeekPoints(t, base, points)
}

func withSeekPoints(t *testing.T, base []byte, points []testSeekPoint) []byte {
	return withSeekTableBody(t, base, seekPointBytes(points))
}

func withSeekTableBody(t *testing.T, base, body []byte) []byte {
	return withSeekTableBodies(t, base, body)
}

func withSeekTableBodies(t *testing.T, base []byte, bodies ...[]byte) []byte {
	t.Helper()
	insertAt := metadataLastStart(t, base)
	capacity := len(base)
	for _, body := range bodies {
		if len(body) > 0xffffff {
			t.Fatal("seektable too large")
		}
		capacity += 4 + len(body)
	}
	out := make([]byte, 0, capacity)
	out = append(out, base[:insertAt]...)
	for _, body := range bodies {
		length := len(body)
		header := []byte{3, byte(length >> 16), byte(length >> 8), byte(length)}
		out = append(out, header...)
		out = append(out, body...)
	}
	out = append(out, base[insertAt:]...)
	return out
}

func seekPointBytes(points []testSeekPoint) []byte {
	body := make([]byte, 18*len(points))
	for i, p := range points {
		at := body[i*18:]
		binary.BigEndian.PutUint64(at[0:8], p.sample)
		binary.BigEndian.PutUint64(at[8:16], p.offset)
		binary.BigEndian.PutUint16(at[16:18], p.n)
	}
	return body
}

func seekPoints(t *testing.T, base []byte) []testSeekPoint {
	t.Helper()
	st, err := libflac.New(bytes.NewReader(base))
	if err != nil {
		t.Fatal(err)
	}
	points := framePoints(t, base, metadataEnd(t, base), st.Info)
	if len(points) < 4 {
		t.Fatalf("only %d frame points", len(points))
	}
	// The fixture's final partial frame uses a variable sample number. The
	// preceding points are sufficient to exercise every seek-table boundary.
	return points[:len(points)-1]
}

func metadataLastStart(t *testing.T, b []byte) int {
	t.Helper()
	o := 4
	for {
		if o+4 > len(b) {
			t.Fatal("truncated metadata header")
		}
		h := b[o : o+4]
		last := o
		o += 4 + int(h[1])<<16 + int(h[2])<<8 + int(h[3])
		if h[0]&0x80 != 0 {
			return last
		}
	}
}

func metadataEnd(t *testing.T, b []byte) int64 {
	t.Helper()
	last := metadataLastStart(t, b)
	return int64(last) + 4 + int64(b[last+1])<<16 + int64(b[last+2])<<8 + int64(b[last+3])
}

func framePoints(t *testing.T, b []byte, start int64, st *meta.StreamInfo) []testSeekPoint {
	t.Helper()
	var points []testSeekPoint
	for off := start; off < int64(len(b)); {
		r := bytes.NewReader(b[off:])
		f, err := frame.New(r)
		if err != nil {
			t.Fatalf("frame at %d: %v", off, err)
		}
		if f.BitsPerSample == 0 {
			f.BitsPerSample = st.BitsPerSample
		}
		if f.SampleRate == 0 {
			f.SampleRate = st.SampleRate
		}
		if err := f.Parse(); err != nil {
			t.Fatalf("frame at %d: %v", off, err)
		}
		consumed := int64(len(b[off:]) - r.Len())
		if consumed <= 0 {
			t.Fatal("frame consumed no bytes")
		}
		points = append(points, testSeekPoint{sample: f.SampleNumber(), offset: uint64(off - start), n: f.BlockSize})
		off += consumed
	}
	return points
}
