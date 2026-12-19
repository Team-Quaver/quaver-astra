package bridge

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestScript checks the bridge configured for one window: the source
// wrapped around the window's config as JSON.
func TestScript(t *testing.T) {
	script := Script(Config{Platform: "darwin", WindowID: 7, Version: "v0.8.0", Secret: "s3cret", Locale: "zh-Hans", Dir: "ltr"})
	if !strings.HasPrefix(script, "(function(__MYGO_CONFIG__){\n") || !strings.HasSuffix(script, ");") {
		t.Fatalf("the script does not wrap the config: %.40s…", script)
	}
	if !strings.Contains(script, source) {
		t.Error("the script is not the bridge's source")
	}
	config := script[strings.LastIndex(script, "})(")+3 : len(script)-2]
	var cfg Config
	if err := json.Unmarshal([]byte(config), &cfg); err != nil {
		t.Fatalf("the config is %q: %v", config, err)
	}
	if cfg.Platform != "darwin" || cfg.WindowID != 7 || cfg.Version != "v0.8.0" || cfg.Secret != "s3cret" || cfg.Locale != "zh-Hans" || cfg.Dir != "ltr" {
		t.Errorf("the config is %+v", cfg)
	}
	if cfg.Fit != nil {
		t.Errorf("a window of no limits takes %v", cfg.Fit)
	}

	// The limits of a window that takes its page's size go along.
	fit := FitContent{MinWidth: 100, MinHeight: 50, MaxWidth: 800, MaxHeight: 400}
	script = Script(Config{Platform: "web", WindowID: 1, Version: "v0.8.0", Secret: "s", Fit: &fit})
	config = script[strings.LastIndex(script, "})(")+3 : len(script)-2]
	if err := json.Unmarshal([]byte(config), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Fit == nil || *cfg.Fit != fit {
		t.Errorf("the limits are %+v", cfg.Fit)
	}
}

// TestNewTitleBar checks the room of the window controls as CSS pixels:
// the page's zoom divides it, and none is as one.
func TestNewTitleBar(t *testing.T) {
	tb := platform.TitleBar{Height: 28, Left: 16, Right: 80, Bottom: 4}
	want := TitleBar{Height: 14, Left: 8, Right: 40, Bottom: 2}
	if got := NewTitleBar(tb, 2); got != want {
		t.Errorf("at twice the zoom the room is %v", got)
	}
	want = TitleBar{Height: 28, Left: 16, Right: 80, Bottom: 4}
	if got := NewTitleBar(tb, 0); got != want {
		t.Errorf("at no zoom the room is %v", got)
	}
}

// TestNewFitContent checks the limits of a window's size as CSS pixels:
// the page's zoom divides them, and none is as one.
func TestNewFitContent(t *testing.T) {
	lo, hi := platform.Size{Width: 200, Height: 100}, platform.Size{Width: 1000, Height: 600}
	want := FitContent{MinWidth: 100, MinHeight: 50, MaxWidth: 500, MaxHeight: 300}
	if got := NewFitContent(lo, hi, 2); got != want {
		t.Errorf("at twice the zoom the limits are %v", got)
	}
	want = FitContent{MinWidth: 200, MinHeight: 100, MaxWidth: 1000, MaxHeight: 600}
	if got := NewFitContent(lo, hi, 0); got != want {
		t.Errorf("at no zoom the limits are %v", got)
	}
}

// TestTitleBarScript checks the event delivered at document start: the
// room of the controls as the bridge receives it.
func TestTitleBarScript(t *testing.T) {
	script := TitleBarScript(platform.TitleBar{Height: 28}, 2)
	want := `window.__mygo&&window.__mygo.receive({"t":"event","n":"` + TitleBarEvent + `","p":{"height":14,"left":0,"right":0,"bottom":0,"controlsLeft":0,"controlsRight":0}});`
	if script != want {
		t.Errorf("the script is %q", script)
	}
}

// TestPreferencesScript checks the preferences delivered at document
// start, as the bridge receives them.
func TestPreferencesScript(t *testing.T) {
	script := PreferencesScript([]byte(`{"accent":"#ff0000"}`))
	want := `window.__mygo&&window.__mygo.receive({"t":"event","n":"` + PreferencesEvent + `","p":{"accent":"#ff0000"}});`
	if script != want {
		t.Errorf("the script is %q", script)
	}
}
