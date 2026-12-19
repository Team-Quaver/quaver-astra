package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestChat(t *testing.T) {
	app := newChat()
	tt := ui.NewTester(app.view, 820, 720)
	tt.Type("How do I cache?")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("How do I cache?") {
		t.Fatalf("no message in %q", tt.Texts())
	}
	// Without streaming, the reply comes whole.
	if !tt.HasText("A few things to note:") || !tt.HasText("Copy") {
		t.Errorf("no reply in %q", tt.Texts())
	}
	if len(tt.Untracked()) > 0 {
		t.Errorf("untracked reads at %v", tt.Untracked())
	}
}
