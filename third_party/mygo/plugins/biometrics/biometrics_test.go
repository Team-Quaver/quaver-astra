package biometrics

import (
	"errors"
	"testing"

	"github.com/egoist/mygo"
)

func TestClassify(t *testing.T) {
	if got := classify(nil); got != nil {
		t.Errorf("nil: got %v, want nil", got)
	}
	for code, want := range codes {
		native := &mygo.NativeError{Code: code, Message: "detail"}
		got := classify(native)
		if !errors.Is(got, want) {
			t.Errorf("%s: %v is not %v", code, got, want)
		}
		if want == ErrCanceled || want == ErrFailed {
			if got != want {
				t.Errorf("%s: got %v, want exact %v", code, got, want)
			}
		} else if n, ok := errors.AsType[*mygo.NativeError](got); !ok || n.Code != code || n.Message != "detail" {
			t.Errorf("%s: lost the native error: %v", code, got)
		}
	}
	other := &mygo.NativeError{Code: "Failed", Message: "boom"}
	if got := classify(other); got != error(other) {
		t.Errorf("an unknown code changed: %v", got)
	}
	if got := classify(errors.ErrUnsupported); !errors.Is(got, errors.ErrUnsupported) {
		t.Errorf("unsupported: %v", got)
	}
}
