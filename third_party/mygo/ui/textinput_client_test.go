package ui

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"
	"weak"

	"github.com/egoist/mygo/internal/platform"

	"github.com/egoist/mygo/style"
)

// clientTester shows a text input, or a text area, of v with the focus.
func clientTester(v *Signal[string], multi bool) *Tester {
	tt := NewTester(func() {
		if multi {
			TextArea(v).Label("field").Style(style.Width(300), style.Height(120)).AutoFocus()
		} else {
			TextInput(v).Label("field").Style(style.Width(300)).AutoFocus()
		}
	}, 300, 120)
	tt.Frame()
	return tt
}

// The client input methods read is the editor itself: what a key did
// before the frame, the client reads at once, and what it replaces the
// value takes, by UTF-16 ranges.
func TestWidgetInputUsesClientBetweenFrames(t *testing.T) {
	v := NewSignal("A😀cafe")
	tt := clientTester(v, false)
	c := tt.TextInputState().Client
	if c == nil {
		t.Fatal("no client")
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyLeft})
	c.ReplaceText(nil, "!")
	got, _ := c.TextForRange(TextInputRange{End: 100})
	if got != "A😀caf!e" {
		t.Fatalf("the client reads %q after a key and a text before the frame", got)
	}
	tt.Frame()
	if v.Peek() != got {
		t.Fatalf("the value is %q, the client reads %q", v.Peek(), got)
	}
	c.ReplaceText(&TextInputRange{Start: 1, End: 3}, "é")
	tt.Frame()
	if v.Peek() != "Aécaf!e" {
		t.Fatalf("a UTF-16 range replaced: %q", v.Peek())
	}
}

// A composition given up changes nothing: undo takes the edit before it
// back at once, not a step of its own that changes nothing.
func TestWidgetCompositionCancelLeavesNoUndoStep(t *testing.T) {
	for _, multi := range []bool{false, true} {
		v := NewSignal("さくら")
		tt := clientTester(v, multi)
		c := tt.TextInputState().Client
		var order platform.InputComposition
		tt.Type("!")
		c.SetMarkedText(nil, "にほｎ", TextInputRange{Start: 3, End: 3})
		tt.Frame()
		order.Cancel(c)
		order.End(c)
		tt.Frame()
		tt.Key(Cmd, KeyZ)
		if v.Peek() != "さくら" {
			t.Fatalf("multi %v: undo after a composition given up: %q", multi, v.Peek())
		}
		tt.Key(Cmd|Shift, KeyZ)
		if v.Peek() != "さくら!" {
			t.Fatalf("multi %v: redo: %q", multi, v.Peek())
		}
	}
}

// A password tells input methods none of its text, yet takes what they
// type; a read-only input turns them off, and a client kept from before
// edits it no more.
func TestWidgetInputPrivacyAndReadonly(t *testing.T) {
	for _, password := range []bool{true, false} {
		v := NewSignal("secret😀")
		ro := NewSignal(false)
		tt := NewTester(func() {
			TextInput(v).Password(password).ReadOnly(ro).Label("field").Style(style.Width(300)).AutoFocus()
		}, 300, 100)
		tt.Frame()
		st := tt.TextInputState()
		c := st.Client
		if password {
			if got := ""; c != nil {
				got, _ = c.TextForRange(TextInputRange{End: 1000})
				if got != "" {
					t.Fatalf("a password tells input methods %q", got)
				}
			}
			if st.Text != "" || !st.Traits.Secure {
				t.Fatalf("a password tells input methods %+v", st)
			}
			tt.Type("!")
		} else {
			c.ReplaceText(nil, "!")
			tt.Frame()
		}
		if v.Peek() != "secret😀!" {
			t.Fatalf("password %v: typed %q", password, v.Peek())
		}
		ro.Set(true)
		tt.Frame()
		if st := tt.TextInputState(); st.Active && !st.NoInputMethod {
			t.Fatalf("password %v: a read-only input takes input methods: %+v", password, st)
		}
		if c != nil {
			c.ReplaceText(nil, "wrong")
		}
		tt.Type("wrong")
		if v.Peek() != "secret😀!" {
			t.Fatalf("password %v: a read-only input was edited: %q", password, v.Peek())
		}
	}
}

func queryOldDocument() (*Tester, *Signal[string], weak.Pointer[byte], string) {
	s := strings.Repeat("short line\n", 10000)
	v := NewSignal(s)
	tt := clientTester(v, true)
	old := weak.Make(unsafe.StringData(s))
	c := tt.TextInputState().Client
	query, _ := c.TextForRange(TextInputRange{Start: 1, End: 2})
	c.ReplaceText(&TextInputRange{Start: 1, End: 2}, "")
	tt.Frame()
	return tt, v, old, query
}

// A query of input methods copies what it reads: the document before an
// edit goes once nothing else holds it.
func TestWidgetNativeQueryDoesNotRetainOldDocument(t *testing.T) {
	tt, v, old, query := queryOldDocument()
	runtime.GC()
	if old.Value() != nil {
		t.Fatal("a query of input methods kept the document before the edit")
	}
	if query != "h" {
		t.Fatalf("read %q", query)
	}
	runtime.KeepAlive(tt)
	runtime.KeepAlive(v)
	runtime.KeepAlive(query)
}

func singleLineOldDocument() (*Tester, *Signal[string], weak.Pointer[byte]) {
	s := strings.Repeat("a", 64<<10)
	v := NewSignal(s)
	tt := clientTester(v, false)
	old := weak.Make(unsafe.StringData(s))
	tt.TextInputState().Client.ReplaceText(&TextInputRange{Start: 10, End: 11}, "")
	tt.Frame()
	return tt, v, old
}

// A one-line input's layout keeps no document from before an edit.
func TestWidgetSingleLineLayoutReleasesOldDocument(t *testing.T) {
	tt, v, old := singleLineOldDocument()
	runtime.GC()
	if old.Value() != nil {
		t.Fatal("a one-line input's layout kept the document before the edit")
	}
	runtime.KeepAlive(tt)
	runtime.KeepAlive(v)
}

// Input methods read text that is not valid UTF-8 as valid, a replacement
// character for each bad byte, as the system's text services take it.
func TestWidgetNativeQueryMalformedUTF8(t *testing.T) {
	for _, multi := range []bool{false, true} {
		tt := clientTester(NewSignal("\xffbad\xf0\x9f"), multi)
		doc, actual := tt.TextInputState().Client.TextForRange(TextInputRange{End: 100})
		if doc != "�bad��" && doc != "�bad�" || actual.End < 5 {
			t.Fatalf("multi %v: read %q %+v", multi, doc, actual)
		}
	}
}
