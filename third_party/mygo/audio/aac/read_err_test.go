package aac_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	"github.com/egoist/mygo/audio/internal/audiotest"
)

// readErrSeeker reads through r except for the nth read asking for a packet,
// which fails with err.
type readErrSeeker struct {
	r           *bytes.Reader
	fail, calls int
	err         error
}

func (s *readErrSeeker) Read(b []byte) (int, error) {
	if len(b) > 64 {
		s.calls++
		if s.calls == s.fail {
			return 0, s.err
		}
	}
	return s.r.Read(b)
}

func (s *readErrSeeker) Seek(off int64, whence int) (int64, error) {
	return s.r.Seek(off, whence)
}

// A read that fails where a packet should be is not a clean end: ReadSound
// must get the error, not a truncated sound.
func TestADTSReadErrorAfterPackets(t *testing.T) {
	b := audiotest.Read(t, "testdata/tone.aac")
	failure := errors.New("disk gone")
	d, _, err := audio.NewDecoder(&readErrSeeker{r: bytes.NewReader(b), fail: 3, err: failure})
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 4096)
	got := 0
	for {
		n, err := d.Read(buf)
		got += n
		if err != nil {
			if !errors.Is(err, failure) {
				t.Fatalf("after %d samples: %v, want %v", got, err, failure)
			}
			return
		}
		if n == 0 {
			t.Fatal("the decoder stopped without the read error")
		}
	}
}
