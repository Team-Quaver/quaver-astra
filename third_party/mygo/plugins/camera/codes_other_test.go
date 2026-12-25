//go:build !darwin && !android

package camera

import (
	"context"
	"errors"
	"os"
	"testing"
)

func TestReadCodesUnsupported(t *testing.T) {
	data, err := os.ReadFile("testdata/one.png")
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{data, nil} {
		if codes, err := ReadCodes(context.Background(), data); !errors.Is(err, errors.ErrUnsupported) || codes != nil {
			t.Errorf("ReadCodes(%d bytes) = %v, %v; want %v", len(data), codes, err, errors.ErrUnsupported)
		}
	}
}
