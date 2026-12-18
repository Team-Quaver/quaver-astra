// Package share connects the app's listener to Android's share events.
package share

import (
	"sync/atomic"

	"github.com/egoist/mygo/internal/mobile/wire"
)

var handler atomic.Pointer[func([]byte)]

// Listen registers the decoder before the app or its host needs to be ready.
// Apps that never listen don't link the decoder.
func Listen(fn func(text, url string)) {
	handle := func(buf []byte) {
		var e wire.OpenShareEvent
		e.Decode(&wire.Reader{Buf: buf})
		fn(e.Text, e.URL)
	}
	handler.Store(&handle)
}

// Handle delivers a share on the app's main thread.
func Handle(buf []byte) {
	if fn := handler.Load(); fn != nil {
		(*fn)(buf)
	}
}
