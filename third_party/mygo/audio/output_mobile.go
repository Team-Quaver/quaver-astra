//go:build ios || android

package audio

import (
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/mobile"
)

// Phones play through their hosts: AVAudioEngine on iOS, AudioTrack on Android.
// Writes block on this goroutine's thread, in the host, as the output fills.

type mobileDevice struct{}

func openDevice(ahead time.Duration, rate int) (device, int, int, error) {
	if err := mobile.AudioOpen(rate, int(ahead/time.Millisecond)); err != nil {
		return nil, 0, 0, err
	}
	return mobileDevice{}, max(2, rate/100), rate, nil
}

func (mobileDevice) write(samples []float32) error {
	if len(samples) == 0 {
		return nil
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(&samples[0])), len(samples)*4)
	return mobile.AudioWrite(b)
}

func (mobileDevice) close() { mobile.AudioClose() }
