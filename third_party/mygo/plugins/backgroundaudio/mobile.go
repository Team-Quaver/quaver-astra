//go:build ios || android

package backgroundaudio

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/mobile"
	"github.com/egoist/mygo/internal/platform"
)

func init() {
	var listening bool
	// Called on the main thread, each time the core sets what plays.
	mobile.MediaControls = func(h platform.AppHandler, host platform.PluginBackend) platform.NowPlaying {
		if !listening {
			listening = true
			mygo.Native("backgroundaudio").On("command", func(data []byte) { command(h, data) })
		}
		return controls{host}
	}
}
