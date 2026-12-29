package ogg

import (
	"bytes"
	"io"
	"testing"
)

func TestStreamSeekBounds(t *testing.T) {
	r := bytes.NewReader([]byte("0123456789abcdef"))
	if _, err := r.Seek(10, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	s := stream{r, 10}

	pos, err := s.Seek(0, io.SeekCurrent)
	if err != nil || pos != 0 {
		t.Fatalf("SeekCurrent(0) = %d, %v", pos, err)
	}
	pos, err = s.Seek(2, io.SeekStart)
	if err != nil || pos != 2 {
		t.Fatalf("SeekStart(2) = %d, %v", pos, err)
	}

	if _, err := s.Seek(-1, io.SeekStart); err == nil {
		t.Fatal("SeekStart(-1) succeeded")
	}
	if _, err := s.Seek(-3, io.SeekCurrent); err == nil {
		t.Fatal("SeekCurrent(-3) succeeded")
	}
	if _, err := s.Seek(-7, io.SeekEnd); err == nil {
		t.Fatal("SeekEnd(-7) succeeded")
	}

	// Failed seeks must leave the stream position unchanged.
	pos, err = s.Seek(0, io.SeekCurrent)
	if err != nil || pos != 2 {
		t.Fatalf("position after failed seeks = %d, %v, want 2", pos, err)
	}
	var b [4]byte
	if _, err := io.ReadFull(s, b[:]); err != nil || string(b[:]) != "cdef" {
		t.Fatalf("ReadFull = %q, %v, want %q", b, err, "cdef")
	}
	pos, err = s.Seek(-6, io.SeekEnd)
	if err != nil || pos != 0 {
		t.Fatalf("SeekEnd(-6) = %d, %v, want 0", pos, err)
	}
}
