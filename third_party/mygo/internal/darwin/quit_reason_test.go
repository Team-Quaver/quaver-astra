//go:build darwin && !ios

package darwin

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func fourCC(s string) uint32 {
	return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
}

// quitEvent makes a quit Apple Event (kAEQuitApplication) and an empty
// reply, in the caller's pool. reason, if any, is set as the 'why?'
// attribute as loginwindow sends it, or as a parameter if asParam.
func quitEvent(reason string, asParam bool) (event, reply id) {
	desc := class("NSAppleEventDescriptor")
	target := send(desc, "currentProcessDescriptor")
	const autoReturnID, anyTransaction = ^uintptr(0), 0 // kAutoGenerateReturnID (-1), kAnyTransactionID
	event = send(desc, "appleEventWithEventClass:eventID:targetDescriptor:returnID:transactionID:",
		kCoreEventClass, kAEQuitApplication, uintptr(target), autoReturnID, anyTransaction)
	if reason != "" {
		why := send(desc, "descriptorWithEnumCode:", uintptr(fourCC(reason)))
		if asParam {
			send(event, "setParamDescriptor:forKeyword:", uintptr(why), keyAEQuitReason)
		} else {
			send(event, "setAttributeDescriptor:forKeyword:", uintptr(why), keyAEQuitReason)
		}
	}
	reply = send(desc, "appleEventWithEventClass:eventID:targetDescriptor:returnID:transactionID:",
		kCoreEventClass, 0x616e7372 /* 'ansr' */, uintptr(target), autoReturnID, anyTransaction)
	return event, reply
}

// TestQuitReasonEndsSession tells the quit Apple Event of a logout, a
// restart or a shutdown from that of an ordinary quit (Dock > Quit,
// AppleScript), which carries no reason, and from Quit All.
func TestQuitReasonEndsSession(t *testing.T) {
	load()
	for _, c := range []struct {
		reason string
		want   bool
	}{
		{"", false},
		{"logo", true},  // kAELogOut
		{"rlgo", true},  // kAEReallyLogOut
		{"rrst", true},  // kAEShowRestartDialog
		{"rest", true},  // kAERestart
		{"rsdn", true},  // kAEShowShutdownDialog
		{"shut", true},  // kAEShutDown
		{"quia", false}, // kAEQuitAll
		{"xxxx", false},
	} {
		for _, asParam := range []bool{false, true} {
			var got bool
			withPool(func() {
				event, _ := quitEvent(c.reason, asParam)
				got = endsSession(event)
			})
			if got != c.want {
				t.Errorf("reason %q (param %v): endsSession = %v, want %v", c.reason, asParam, got, c.want)
			}
		}
	}
}

// quitHandler records what the quit Apple Event's handler asks of the
// app, whose OnBeforeQuit listeners prevent every quit they can.
type quitHandler struct {
	platform.AppHandler
	requested, terminating int
}

func (h *quitHandler) QuitRequested() bool { h.requested++; return false }
func (h *quitHandler) Terminating()        { h.terminating++ }

// TestQuitEventSessionEnd checks that an app preventing its quit cancels
// an ordinary quit, replying userCanceledErr, but not a logout, which
// runs the session-end sequence and is answered without an error (#3355).
func TestQuitEventSessionEnd(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	load()
	for _, c := range []struct {
		reason                 string
		requested, terminating int
		canceled               bool
	}{
		{"", 1, 0, true},
		{"quia", 1, 0, true},
		{"rlgo", 0, 1, false},
		{"shut", 0, 1, false},
	} {
		h := &quitHandler{}
		var errn id
		withPool(func() {
			b := &Backend{h: h, app: send(class("NSApplication"), "sharedApplication")}
			event, reply := quitEvent(c.reason, false)
			b.handleQuitEvent(event, reply)
			errn = send(reply, "paramDescriptorForKeyword:", keyErrorNumber)
			if errn != 0 && int32(send(errn, "int32Value")) != userCanceledErr {
				t.Errorf("reason %q: errn = %d, want userCanceledErr", c.reason, int32(send(errn, "int32Value")))
			}
		})
		if h.requested != c.requested || h.terminating != c.terminating || (errn != 0) != c.canceled {
			t.Errorf("reason %q: QuitRequested %d, Terminating %d, canceled %v; want %d, %d, %v",
				c.reason, h.requested, h.terminating, errn != 0, c.requested, c.terminating, c.canceled)
		}
	}
}
