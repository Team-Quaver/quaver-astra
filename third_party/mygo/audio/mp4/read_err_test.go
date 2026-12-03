package mp4_test

import (
	"bytes"
	"errors"
	"testing"

	_ "github.com/egoist/mygo/audio/flac"
	"github.com/egoist/mygo/audio/internal/audiotest"
	"github.com/egoist/mygo/audio/mp4"
)

// A fragment's header that fails to read is the decoder's error, not the
// end of the file. The reader has the first fragment (moof at 809) but not
// the second one's header (the box at 15298).
func TestFragmentReadError(t *testing.T) {
	b := audiotest.Read(t, "../flac/testdata/fragmented.m4a")
	r := &coming{bytes.NewReader(b), 15300}
	d, err := mp4.NewDecoder(r)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 2*4096)
	got := 0
	for {
		n, err := d.Read(buf)
		got += n
		if err != nil {
			if !errors.Is(err, errNotYet) {
				t.Fatalf("after %d samples: %v, want %v", got, err, errNotYet)
			}
			return
		}
		if n == 0 {
			t.Fatalf("the decoder stopped after %d samples without the read error", got)
		}
	}
}

// A fragmented MP4 cut short inside a fragment's header plays the
// fragments before it, with a segment index or without.
func TestFragmentCutShort(t *testing.T) {
	full := audiotest.Read(t, "../flac/testdata/fragmented.m4a")
	noIndex := bytes.Clone(full)
	at := bytes.Index(noIndex, []byte("sidx"))
	copy(noIndex[at:], "free")
	for name, b := range map[string][]byte{"index": full, "no index": noIndex} {
		// The second fragment's box starts at 15298.
		want := len(audiotest.ReadAll(t, audiotest.Open(t, b[:15298], "mp4")))
		got := len(audiotest.ReadAll(t, audiotest.Open(t, b[:15320], "mp4")))
		if got != want {
			t.Errorf("%s: cut in the fragment's header, decoded %d samples, want %d", name, got, want)
		}
	}
}

// A fragment that fails to read is read again once it is in, not
// skipped.
func TestFragmentReadAgain(t *testing.T) {
	b := audiotest.Read(t, "../flac/testdata/fragmented.m4a")
	// The second fragment's box header is in, the rest of its moof not.
	r := &coming{bytes.NewReader(b), 15320}
	d, err := mp4.NewDecoder(r)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 2*4096)
	var got []float32
	for {
		n, err := d.Read(buf)
		got = append(got, buf[:n]...)
		if errors.Is(err, errNotYet) {
			break
		}
		if err != nil || n == 0 {
			t.Fatalf("after %d samples: %d, %v", len(got), n, err)
		}
	}
	r.n = int64(len(b))
	got = append(got, audiotest.ReadAll(t, d)...)
	if len(got) != 88200*2 {
		t.Fatalf("decoded %d samples, want %d", len(got), 88200*2)
	}
}
