package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// keyAt presses the key at key's place on a layout that types no US key
// there, as a Cyrillic one, with mods held.
func keyAt(tt *Tester, mods Modifiers, key Key) {
	tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, PhysicalKey: platform.Key(key), Mods: platform.Modifiers(mods)})
	tt.send(platform.SurfaceEvent{Kind: platform.KeyReleased, PhysicalKey: platform.Key(key), Mods: platform.Modifiers(mods)})
}

func platformKeyEvent(key, physical Key) platform.SurfaceEvent {
	return platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(key), PhysicalKey: platform.Key(physical)}
}

func TestPhysicalKeyMatchesShortcutOnOtherLayout(t *testing.T) {
	hits := 0
	tt := NewTester(func() { Shortcut(Super, KeyS, func() { hits++ }) }, 200, 100)
	// Cmd+S on a Cyrillic layout: the layout types no US key.
	keyAt(tt, Super, KeyS)
	if hits != 1 {
		t.Fatalf("physical Super+S matched %d times, want 1", hits)
	}
	// Without a command modifier the physical key is ignored.
	keyAt(tt, 0, KeyS)
	keyAt(tt, Shift, KeyS)
	if hits != 1 {
		t.Fatalf("unmodified physical S matched a shortcut: %d", hits)
	}
}

func TestPhysicalPunctuationShortcutOnOtherLayout(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  Key
		mods Modifiers
	}{
		{"shifted exclamation at 1", Key1, Ctrl | Shift},
		{"shifted plus at equal", KeyEqual, Ctrl | Shift},
		{"German sharp S at minus", KeyMinus, Ctrl},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hits := 0
			tt := NewTester(func() { Shortcut(tc.mods, tc.key, func() { hits++ }) }, 200, 100)
			keyAt(tt, tc.mods, tc.key)
			if hits != 1 {
				t.Fatalf("physical %v at %v matched %d times, want 1", tc.mods, tc.key, hits)
			}
		})
	}
}

func TestPhysicalKeyKeepsCyrillicTyping(t *testing.T) {
	text := NewSignal("x")
	tt := NewTester(func() { TextInput(text) }, 300, 100)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnd)
	// A Cyrillic "ы" on the S key: KeyUnknown, physical S, text delivered.
	tt.send(platformKeyEvent(KeyUnknown, KeyS))
	tt.Type("ы")
	if text.Peek() != "xы" {
		t.Fatalf("text = %q, want %q", text.Peek(), "xы")
	}
}

func TestPhysicalKeyGeorgianShortcutAndTyping(t *testing.T) {
	text, hits := NewSignal("x"), 0
	tt := NewTester(func() {
		Shortcut(Super, KeyS, func() { hits++ })
		TextInput(text)
	}, 300, 100)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnd)
	// Georgian ს is on the physical S key, but has no US layout key.
	keyAt(tt, Super, KeyS)
	if hits != 1 {
		t.Fatalf("physical Super+S on Georgian layout matched %d times, want 1", hits)
	}
	tt.send(platformKeyEvent(KeyUnknown, KeyS))
	tt.Type("ს")
	tt.send(platform.SurfaceEvent{Kind: platform.KeyReleased, PhysicalKey: platform.KeyS})
	if text.Peek() != "xს" || hits != 1 {
		t.Fatalf("Georgian typing: text = %q, shortcut hits = %d; want %q and 1", text.Peek(), hits, "xს")
	}
}

func TestPhysicalKeyJapaneseComposition(t *testing.T) {
	text, hits := NewSignal("x"), 0
	var in *TextInputElement
	tt := NewTester(func() {
		Shortcut(Super, KeyS, func() { hits++ })
		in = TextInput(text)
		in.Label("name").Style(style.Width(100))
	}, 300, 100)
	tt.Click("name")
	tt.Key(0, KeyEnd)
	tt.send(platformKeyEvent(KeyUnknown, KeyS))
	tt.Compose("に", 1)
	if !(in.ed.composing != "") || text.Peek() != "x" || hits != 0 {
		t.Fatalf("during Japanese composition: composing = %v, text = %q, shortcuts = %d", (in.ed.composing != ""), text.Peek(), hits)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.KeyReleased, PhysicalKey: platform.KeyS})
	tt.Type("日本語")
	if (in.ed.composing != "") || text.Peek() != "x日本語" || hits != 0 {
		t.Fatalf("after Japanese commit: composing = %v, text = %q, shortcuts = %d", (in.ed.composing != ""), text.Peek(), hits)
	}
}

// keyLog is a key pressed or let go of, as an element taking every key
// hears it.
type keyLog struct {
	up  bool
	key Key
}

// terminalKeys makes an element with the focus that takes every key and
// hears their releases, as a terminal, logging them in got.
func terminalKeys(got *[]keyLog) func() {
	return func() {
		Box().Style(style.Width(100), style.Height(100)).Label("Terminal").TextClient(releasesClient{got}).AutoFocus().
			OnKey(func(k KeyEvent) bool {
				*got = append(*got, keyLog{false, k.Key})
				return true
			})
	}
}

// releasesClient is a TextClient that logs the keys let go of.
type releasesClient struct{ got *[]keyLog }

func (releasesClient) InsertText(string, bool, int, int)   {}
func (releasesClient) Compose(string, int, bool, int, int) {}
func (releasesClient) EndComposition()                     {}
func (releasesClient) TextInputState() TextInputState {
	return TextInputState{Caret: Rect{W: 1, H: 16}}
}
func (c releasesClient) KeyReleased(k KeyEvent) bool {
	*c.got = append(*c.got, keyLog{true, k.Key})
	return true
}

func TestPhysicalKeyReleaseMatchesItsPress(t *testing.T) {
	var got []keyLog
	tt := NewTester(terminalKeys(&got), 200, 100)
	press := func(kind platform.SurfaceEventKind, mods platform.Modifiers) {
		tt.send(platform.SurfaceEvent{Kind: kind, PhysicalKey: platform.KeyS, Mods: mods})
	}
	// Ctrl+ы, then Ctrl is let go of first: the release still stands for S.
	press(platform.KeyPressed, platform.ModCtrl)
	tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, PhysicalKey: platform.KeyS, Repeat: true})
	press(platform.KeyReleased, 0)
	// Plain typing of ы: the release is not turned into S.
	press(platform.KeyPressed, 0)
	press(platform.KeyReleased, 0)
	want := []keyLog{{false, KeyS}, {false, KeyUnknown}, {true, KeyS}, {false, KeyUnknown}, {true, KeyUnknown}}
	if !equalKeyLogs(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
}

func TestPhysicalKeyReleaseAfterInterruptedPress(t *testing.T) {
	for _, tc := range []struct {
		name     string
		blur     bool
		newPress bool
	}{
		{"blur and refocus before new press", true, true},
		{"missing release then new press", false, true},
		{"blur and refocus before late release", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []keyLog
			tt := NewTester(terminalKeys(&got), 200, 100)
			tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, PhysicalKey: platform.KeyS, Mods: platform.ModCtrl})
			if tc.blur {
				tt.SetFocused(false)
				tt.SetFocused(true)
			}
			if tc.newPress {
				tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, PhysicalKey: platform.KeyS})
			}
			tt.send(platform.SurfaceEvent{Kind: platform.KeyReleased, PhysicalKey: platform.KeyS})
			want := []keyLog{{false, KeyS}, {true, KeyUnknown}}
			if tc.newPress {
				want = []keyLog{{false, KeyS}, {false, KeyUnknown}, {true, KeyUnknown}}
			}
			if !equalKeyLogs(got, want) {
				t.Fatalf("events = %v, want %v", got, want)
			}
		})
	}
}

func equalKeyLogs(a, b []keyLog) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// pasteClient is a TextClient whose commands know Paste alone.
type pasteClient struct{ got *[]string }

func (pasteClient) InsertText(string, bool, int, int)   {}
func (pasteClient) Compose(string, int, bool, int, int) {}
func (pasteClient) EndComposition()                     {}
func (pasteClient) TextInputState() TextInputState      { return TextInputState{Caret: Rect{W: 1, H: 16}} }
func (c pasteClient) Command(name string, run bool) bool {
	if run {
		*c.got = append(*c.got, name)
	}
	return name == "paste"
}

// TestPasteAndMatchStyleFallsBack checks that an editor whose commands
// know only Paste gets Paste and Match Style as Paste, as before it was a
// command of its own.
func TestPasteAndMatchStyleFallsBack(t *testing.T) {
	var got []string
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).Label("Terminal").TextClient(pasteClient{&got}).AutoFocus()
	}, 200, 200)
	tt.Command("pasteAndMatchStyle")
	if strings.Join(got, ",") != "pasteAndMatchStyle,paste" {
		t.Fatalf("commands %q", got)
	}
}
