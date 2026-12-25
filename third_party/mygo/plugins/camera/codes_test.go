package camera

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestReadCodesRefusesNoImage(t *testing.T) {
	if !supported {
		t.Skip("no system reader here")
	}
	for _, data := range [][]byte{nil, {}} {
		if codes, err := ReadCodes(context.Background(), data); !errors.Is(err, ErrBadImage) || codes != nil {
			t.Errorf("ReadCodes(%v) = %v, %v; want %v", data, codes, err, ErrBadImage)
		}
	}
}

func TestReadCodesDoneContext(t *testing.T) {
	if !supported {
		t.Skip("no system reader here")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ReadCodes(ctx, []byte("an image")); !errors.Is(err, context.Canceled) {
		t.Errorf("ReadCodes with a done context = %v, want %v", err, context.Canceled)
	}
}

// Each text is told once, up to a NUL, as Vision gives it on every platform.
func TestCodesOfTellsEachTextOnce(t *testing.T) {
	got := codesOf([]string{"b", "a", "b", "", "a", "", "a\x00tail", "c\x00"})
	want := []Code{{"b"}, {"a"}, {""}, {"c"}}
	if !slices.Equal(got, want) {
		t.Errorf("codesOf = %q, want %q", got, want)
	}
	if got := codesOf(nil); got != nil {
		t.Errorf("codesOf(nil) = %v, want nil", got)
	}
}
