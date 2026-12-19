package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func TestFrameStatsSetting(t *testing.T) {
	for _, tc := range []struct {
		v         string
		threshold time.Duration
		on        bool
	}{
		{"", 0, false},
		{"0", 0, false},
		{"off", 0, false},
		{"1", 8 * time.Millisecond, true},
		{"true", 8 * time.Millisecond, true},
		{"4", 4 * time.Millisecond, true},
		{"16.5", 16500 * time.Microsecond, true},
		{"all", 0, true},
		{"fast", 8 * time.Millisecond, true},
	} {
		threshold, on := frameStatsSetting(tc.v)
		if threshold != tc.threshold || on != tc.on {
			t.Errorf("MYGO_FRAME_STATS=%q: %v, %v; want %v, %v", tc.v, threshold, on, tc.threshold, tc.on)
		}
	}
}

// With MYGO_FRAME_STATS set, a frame logs how long its parts took, what
// it laid out and painted, how it was drawn and what the process
// allocated; frames under the threshold log nothing.
func TestFrameStats(t *testing.T) {
	var logged []string
	defer func(f func(...any)) { frameLog = f }(frameLog)
	frameLog = func(v ...any) { logged = append(logged, v[0].(string)) }

	count := NewSignal(0)
	tt := NewTester(func() {
		Button("Go").OnClick(func() { count.Set(count.Peek() + 1) })
		Text(func() string { return strings.Repeat("Hello ", count.Get()+1) }).Style(style.TextColor(style.Palette.Accent))
	}, 200, 100)
	tt.e.fstats = newFrameStats(0)
	if err := tt.Click("Go"); err != nil || count.Peek() != 1 {
		t.Fatal(err, count.Peek())
	}
	tt.Frame()
	if len(logged) == 0 {
		t.Fatal("no frame logged")
	}
	// The frame that showed the click: it shaped the text anew and painted.
	line := ""
	for _, l := range logged {
		if strings.Contains(l, " 1 shaped") && !strings.Contains(l, " 0 painted") {
			line = l
		}
	}
	if line == "" {
		t.Fatalf("no frame logged shaping the text: %q", logged)
	}
	for _, want := range []string{"animation ", "layout ", "measured", "paint ", "painted", "present ", "(drawn in memory)", "bindings ran", "allocations", "KB", "text layouts"} {
		if !strings.Contains(line, want) {
			t.Errorf("%q lacks %q", line, want)
		}
	}
	// Frames under the threshold are not logged.
	logged = nil
	tt.e.fstats = newFrameStats(time.Hour)
	count.Set(2)
	tt.Frame()
	if len(logged) > 0 {
		t.Errorf("a fast frame logged %q", logged)
	}
}
