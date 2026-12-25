package backgroundaudio

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

type call struct{ method, args string }

type host struct{ calls []call }

func (h *host) PluginCall(plugin, method string, args []byte, done func([]byte, error)) {
	if plugin != "backgroundaudio" {
		panic(plugin)
	}
	h.calls = append(h.calls, call{method, string(args)})
	done(nil, nil)
}

func (h *host) OnPluginEvent(func(plugin, name string, data []byte)) {}

// Set sends the info as the Swift and Kotlin read it: durations in
// nanoseconds, the artwork in base64 and the commands as MediaCommand's bits;
// nil clears it.
func TestSet(t *testing.T) {
	h := &host{}
	c := controls{h}
	c.Set(&platform.NowPlayingInfo{
		Title: "Spring", Artist: "Vivaldi", Artwork: []byte{1, 2, 3},
		Duration: 3 * time.Second, Position: time.Second, Rate: 1, State: "playing",
		Commands: platform.MediaPlay | platform.MediaPause | platform.MediaSeek,
	})
	c.Set(nil)
	if len(h.calls) != 2 || h.calls[0].method != "set" || h.calls[1] != (call{"clear", "{}"}) {
		t.Fatalf("calls: %+v", h.calls)
	}
	var got struct {
		Title, Artist, State, Artwork string
		Duration, Position            int64
		Rate                          float64
		Commands                      int
	}
	if err := json.Unmarshal([]byte(h.calls[0].args), &got); err != nil {
		t.Fatal(err)
	}
	if got.Title != "Spring" || got.Artist != "Vivaldi" || got.State != "playing" ||
		got.Artwork != base64.StdEncoding.EncodeToString([]byte{1, 2, 3}) ||
		got.Duration != 3e9 || got.Position != 1e9 || got.Rate != 1 || got.Commands != 1|2|64 {
		t.Errorf("set: %+v", got)
	}
}

type handler struct {
	platform.AppHandler
	cmd platform.MediaCommand
	pos time.Duration
}

func (h *handler) MediaCommand(cmd platform.MediaCommand, pos time.Duration) { h.cmd, h.pos = cmd, pos }

// The native code's commands reach the core, a seek with its position.
func TestCommand(t *testing.T) {
	h := &handler{}
	command(h, []byte(`{"Command":64,"Milliseconds":1500}`))
	if h.cmd != platform.MediaSeek || h.pos != 1500*time.Millisecond {
		t.Errorf("seek: %v %v", h.cmd, h.pos)
	}
	command(h, []byte(`{"Command":4}`))
	if h.cmd != platform.MediaTogglePlayPause || h.pos != 0 {
		t.Errorf("toggle: %v %v", h.cmd, h.pos)
	}
}
