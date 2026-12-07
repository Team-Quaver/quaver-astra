//go:build darwin && !ios

package darwin

import (
	"testing"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/internal/platform"
)

// TestContentType: the surface's view tells AppKit's AutoFill what the
// input with the focus holds (NSTextContent), as a one-time code, and
// nothing while none has it.
func TestContentType(t *testing.T) {
	load()
	if objc.GetClass("MyGoSurfaceView") == 0 {
		registerSurfaceClass()
	}
	withPool(func() {
		view := class("MyGoSurfaceView")
		if !objc.Send[bool](view, sel("conformsToProtocol:"), uintptr(unsafe.Pointer(objc.GetProtocol("NSTextContent")))) {
			t.Fatal("the view does not adopt NSTextContent")
		}
		if !objc.Send[bool](view, sel("instancesRespondToSelector:"), sel("contentType")) {
			t.Fatal("the view has no contentType")
		}
		s := &surface{}
		if got := s.contentType(); got != 0 {
			t.Fatalf("no input: content type %q", goString(got))
		}
		s.input = platform.TextInputState{Active: true, Traits: platform.TextTraits{Autofill: platform.AutofillOneTimeCode}}
		if got := goString(s.contentType()); got != "one-time-code" {
			t.Fatalf("a one-time code's content type %q", got)
		}
		s.input.Traits.Autofill = platform.AutofillNone
		if got := s.contentType(); got != 0 {
			t.Fatalf("an input without autofill: content type %q", goString(got))
		}
	})
}
