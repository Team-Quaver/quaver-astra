package update

import (
	"bytes"
	"io"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestDiffParallelChunks(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	// Large enough for multiple chunks, including a move across their boundary.
	const n = 1500 << 10
	old := make([]byte, n)
	for i := range old {
		old[i] = byte(r.Uint32())
	}
	newB := slices.Clone(old)
	for range 2000 {
		newB[r.IntN(len(newB))] += byte(1 + r.IntN(7))
	}
	// Move sections across chunk boundaries and insert new bytes.
	ins := make([]byte, 8192)
	for i := range ins {
		ins[i] = byte(r.Uint32())
	}
	newB = slices.Concat(newB[600<<10:900<<10], ins, newB[:600<<10], newB[910<<10:])
	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	serial := Diff(old, newB)
	runtime.GOMAXPROCS(2)
	patch := Diff(old, newB)
	if !bytes.Equal(serial, patch) {
		t.Fatal("patch changed with GOMAXPROCS")
	}
	var out bytes.Buffer
	if err := Patch(&out, int64(len(newB)), bytes.NewReader(old), int64(len(old)), bytes.NewReader(patch), int64(len(patch))); err != nil {
		t.Fatalf("Patch failed: %v", err)
	}
	if !bytes.Equal(out.Bytes(), newB) {
		t.Fatalf("patching made %d bytes that differ from new %d", out.Len(), len(newB))
	}
	if len(patch) > len(newB)/10 {
		t.Errorf("parallel patch took %d bytes for %d", len(patch), len(newB))
	}
}

// TestDiffShortMatches checks that Diff finds short matches anywhere in a
// large old file: an executable's patch saves most through them, and an
// index of every few bytes of old, which misses them, made deltas a third
// larger.
func TestDiffShortMatches(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	old := make([]byte, 6<<20)
	for i := range old {
		old[i] = byte(r.Uint32())
	}
	var newB []byte
	for len(newB) < 512<<10 {
		at := r.IntN(len(old) - 14)
		newB = append(newB, old[at:at+14]...)
		newB = append(newB, byte(r.Uint32()))
	}
	patch := Diff(old, newB)
	var out bytes.Buffer
	if err := Patch(&out, int64(len(newB)), bytes.NewReader(old), int64(len(old)), bytes.NewReader(patch), int64(len(patch))); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), newB) {
		t.Fatal("patching made another file")
	}
	if len(patch) > len(newB)*3/4 {
		t.Errorf("the patch of %d bytes of 14-byte matches took %d bytes", len(newB), len(patch))
	}
}

func TestDiffPatch(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	random := func(n int) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(r.Uint32())
		}
		return b
	}
	base := random(200_000)
	// A new version: blocks moved, bytes changed here and there (like
	// addresses in code), some inserted and removed.
	edited := slices.Clone(base)
	for range 500 {
		edited[r.IntN(len(edited))] += byte(1 + r.IntN(3))
	}
	edited = slices.Concat(edited[100_000:150_000], random(3000), edited[:100_000], edited[160_000:])
	cases := []struct {
		name     string
		old, new []byte
	}{
		{"empty", nil, nil},
		{"from empty", nil, []byte("hello")},
		{"to empty", []byte("hello"), nil},
		{"same", base, base},
		{"edited", base, edited},
		{"unrelated", random(5000), random(7000)},
		{"zeros", make([]byte, 100_000), append(make([]byte, 50_000), 1)},
	}
	for _, c := range cases {
		patch := Diff(c.old, c.new)
		var out bytes.Buffer
		if err := Patch(&out, int64(len(c.new)), bytes.NewReader(c.old), int64(len(c.old)), bytes.NewReader(patch), int64(len(patch))); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !bytes.Equal(out.Bytes(), c.new) {
			t.Fatalf("%s: patching made %d bytes that differ from the new %d", c.name, out.Len(), len(c.new))
		}
		if c.name == "edited" && len(patch) > len(c.new)/10 {
			t.Errorf("the patch of an edited file takes %d bytes, for %d", len(patch), len(c.new))
		}
	}
}

// TestDiffShiftedMatch diffs a new file one of whose long matches is also
// in the old file at the alignment of the previous match, but for a byte
// at either end: Diff then steps byte by byte through the match, which
// took time quadratic in its length while each search compared it whole.
func TestDiffShiftedMatch(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	x := make([]byte, 1<<20)
	for i := range x {
		x[i] = byte(r.Uint32())
	}
	near := slices.Clone(x)
	near[0]++
	near[len(near)-1]++
	head := []byte("a header found once in the old file")
	old, new := slices.Concat(x, head, near), slices.Concat(head, x)
	done := make(chan []byte)
	go func() { done <- Diff(old, new) }()
	var patch []byte
	select {
	case patch = <-done:
	case <-time.After(time.Minute):
		t.Fatal("Diff takes over a minute")
	}
	var out bytes.Buffer
	if err := Patch(&out, int64(len(new)), bytes.NewReader(old), int64(len(old)), bytes.NewReader(patch), int64(len(patch))); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), new) {
		t.Fatal("patching made bytes that differ from the new file")
	}
}

// eofReaderAt returns io.EOF alongside a full read when the read reaches
// the exact end of data, which is valid per io.ReaderAt.
type eofReaderAt []byte

func (b eofReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= int64(len(b)) {
		return 0, io.EOF
	}
	n := copy(p, b[off:])
	if off+int64(n) == int64(len(b)) {
		return n, io.EOF
	}
	return n, nil
}

func TestPatchNegativeSizesAndReaderAtEOF(t *testing.T) {
	old := []byte("hello world")
	newData := []byte("hello mygo!")
	patch := Diff(old, newData)

	var out bytes.Buffer
	if err := Patch(&out, int64(len(newData)), eofReaderAt(old), int64(len(old)), bytes.NewReader(patch), int64(len(patch))); err != nil {
		t.Fatalf("Patch with EOF-on-exact-end ReaderAt: %v", err)
	}
	if !bytes.Equal(out.Bytes(), newData) {
		t.Fatalf("Patch output = %q, want %q", out.Bytes(), newData)
	}

	for _, tc := range []struct {
		name      string
		size      int64
		oldSize   int64
		patchSize int64
	}{
		{"negative size", -1, int64(len(old)), int64(len(patch))},
		{"negative oldSize", int64(len(newData)), -1, int64(len(patch))},
		{"negative patchSize", int64(len(newData)), int64(len(old)), -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := Patch(&buf, tc.size, bytes.NewReader(old), tc.oldSize, bytes.NewReader(patch), tc.patchSize); err != errDamagedPatch {
				t.Errorf("Patch(%s) = %v, want errDamagedPatch", tc.name, err)
			}
		})
	}
}

func FuzzPatch(f *testing.F) {
	f.Add([]byte("old file"), Diff([]byte("old file"), []byte("new file, longer")))
	f.Add([]byte("old file"), Diff([]byte("old file, longer"), []byte("new file, longer")))
	f.Add([]byte{}, []byte{0, 0})
	f.Fuzz(func(t *testing.T, old, patch []byte) {
		var out bytes.Buffer
		const size = 16
		err := Patch(&out, size, bytes.NewReader(old), int64(len(old)), bytes.NewReader(patch), int64(len(patch)))
		if out.Len() > size || err == nil && out.Len() != size {
			t.Errorf("a patch made %d bytes, not %d (%v)", out.Len(), size, err)
		}
	})
}

// BenchmarkDiff diffs the files of MYGO_DIFF_OLD and MYGO_DIFF_NEW, such
// as two builds of an app.
func BenchmarkDiff(b *testing.B) {
	oldName, newName := os.Getenv("MYGO_DIFF_OLD"), os.Getenv("MYGO_DIFF_NEW")
	if oldName == "" || newName == "" {
		b.Skip("set MYGO_DIFF_OLD and MYGO_DIFF_NEW")
	}
	old, _ := os.ReadFile(oldName)
	new, _ := os.ReadFile(newName)
	for b.Loop() {
		patch := Diff(old, new)
		b.ReportMetric(float64(len(patch)), "patch-bytes")
	}
	whole, _ := (&targetFile{data: new}).deflatedSmaller(0)
	b.ReportMetric(float64(len(whole)), "file-bytes")
}
