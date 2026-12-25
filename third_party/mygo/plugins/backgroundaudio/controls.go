package backgroundaudio

import (
	"encoding/json"
	"log"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// controls is NowPlaying on phones: the native code shows the info and sends
// the commands it enables back as events.
type controls struct{ host platform.PluginBackend }

func (c controls) Set(info *platform.NowPlayingInfo) {
	method, args := "clear", []byte("{}")
	if info != nil {
		var err error
		if args, err = json.Marshal(info); err != nil {
			log.Printf("background audio: %v", err)
			return
		}
		method = "set"
	}
	c.host.PluginCall("backgroundaudio", method, args, func(_ []byte, err error) {
		if err != nil {
			log.Printf("background audio: %v", err)
		}
	})
}

// command reports a command event of the native code to h.
func command(h platform.AppHandler, data []byte) {
	var c struct {
		Command      platform.MediaCommand
		Milliseconds int64
	}
	if json.Unmarshal(data, &c) == nil {
		h.MediaCommand(c.Command, time.Duration(c.Milliseconds)*time.Millisecond)
	}
}
