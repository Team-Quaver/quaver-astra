package ui

import "testing"

// TestButtonLabelDynamicText checks that a Button whose text changes keeps
// the name the app gave it with Label, as with a constant text (#3080).
func TestButtonLabelDynamicText(t *testing.T) {
	n := NewSignal("one")
	tt := NewTester(func() {
		Button(n.Get).Label("Counter")
	}, 300, 200)
	tt.Frame()
	if _, ok := tt.Find("Counter"); !ok {
		t.Fatalf("no label to begin with: %q", tt.Texts())
	}
	n.Set("two")
	tt.Frame()
	if _, ok := tt.Find("Counter"); !ok {
		t.Errorf("label lost as the text changed: %q", tt.Texts())
	}
	if err := tt.Click("Counter"); err != nil {
		t.Error(err)
	}
	if !tt.HasText("two") {
		t.Errorf("the button shows %q", tt.Texts())
	}
}

// TestLabelLastCallNames checks that the last Label call names an
// element: a value an earlier call bound no longer does as it changes,
// and one the last call bound does.
func TestLabelLastCallNames(t *testing.T) {
	first, last := NewSignal("first"), NewSignal("last")
	tt := NewTester(func() {
		Box().Label(first.Get).Label(last.Get)
		Box().Label(first).Label("plain")
	}, 300, 200)
	tt.Frame()
	first.Set("first again")
	tt.Frame()
	if _, ok := tt.Find("first again"); ok {
		t.Error("an earlier Label's binding renamed the element")
	}
	if _, ok := tt.Find("plain"); !ok {
		t.Error("a plain label after a bound one was lost")
	}
	last.Set("last again")
	tt.Frame()
	if _, ok := tt.Find("last again"); !ok {
		t.Error("the last Label's binding does not rename the element")
	}
}
