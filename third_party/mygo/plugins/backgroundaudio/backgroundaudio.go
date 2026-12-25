// Package backgroundaudio brings system media controls and background playback
// to NowPlaying on phones. Importing it opts the app into the native hosts:
// iOS's audio background mode, a playback audio session and
// MPNowPlayingInfoCenter, and Android's MediaSession with a media playback
// foreground service. Elsewhere NowPlaying works without it, and OnEvent
// reports nothing.
package backgroundaudio

import (
	"encoding/json"

	"github.com/egoist/mygo"
)

// EventKind says what happened to the app's audio.
type EventKind string

const (
	// Interrupted: iOS interrupted the audio session (a call, an alarm, an
	// app that took the audio). Playback has stopped.
	Interrupted EventKind = "interrupted"
	// InterruptionEnded: the interruption is over; Event.ResumeAllowed says
	// whether iOS suggests resuming.
	InterruptionEnded EventKind = "resume"
	// FocusLost: on Android another app took the audio focus for good.
	FocusLost EventKind = "focusLoss"
	// FocusLostTransient: on Android another app took the audio focus for a
	// while, as a call does.
	FocusLostTransient EventKind = "focusTransient"
	// Duck: on Android another app plays over this one for a while, as
	// navigation prompts do; lower the volume or pause.
	Duck EventKind = "duck"
	// FocusGained: on Android the app has the audio focus again.
	FocusGained EventKind = "focusGain"
	// OutputChanged: an output was added or the route changed.
	OutputChanged EventKind = "outputChanged"
	// OutputRemoved: the output in use went away, as unplugged headphones
	// do. Platforms expect playback to pause.
	OutputRemoved EventKind = "outputRemoved"
)

// Event reports an interruption, a change of audio focus or a change of
// output.
type Event struct {
	Kind EventKind
	// ResumeAllowed is iOS's hint with InterruptionEnded that playback may
	// resume.
	ResumeAllowed bool
}

// OnEvent calls fn on the main thread for each event, until off is called.
// The app owns its playback policy: whether to pause, duck or resume.
func OnEvent(fn func(Event)) (off func()) {
	return mygo.Native("backgroundaudio").On("lifecycle", func(data []byte) {
		var e Event
		if json.Unmarshal(data, &e) == nil {
			fn(e)
		}
	})
}
