//go:build js

package web

import (
	"encoding/base64"
	"syscall/js"
)

// stateKey is the key of sessionStorage where restoration state is kept.
const stateKey = "mygo:state"

func sessionStorage() (storage js.Value, ok bool) {
	defer func() {
		if recover() != nil {
			storage, ok = js.Undefined(), false
		}
	}()
	// Go through Reflect.get via Call (not Get): syscall/js.Value.Get does not
	// catch JS exceptions from a throwing getter, such as window.sessionStorage
	// throwing SecurityError in a sandboxed iframe.
	s := js.Global().Get("Reflect").Call("get", js.Global(), "sessionStorage")
	if s.IsUndefined() || s.IsNull() {
		return js.Undefined(), false
	}
	return s, true
}

func getState(storage js.Value) (val string, ok bool) {
	defer func() {
		if recover() != nil {
			val, ok = "", false
		}
	}()
	v := storage.Call("getItem", stateKey)
	if v.Type() != js.TypeString || v.String() == "" {
		return "", false
	}
	return v.String(), true
}

func setState(storage js.Value, val string) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	storage.Call("setItem", stateKey, val)
	return true
}

func removeState(storage js.Value) {
	defer func() { recover() }()
	storage.Call("removeItem", stateKey)
}

// ReadState returns the restoration state kept in the tab's sessionStorage,
// or nil when none is stored or sessionStorage cannot be used.
func (b *Backend) ReadState() []byte {
	storage, ok := sessionStorage()
	if !ok {
		return nil
	}
	raw, ok := getState(storage)
	if !ok {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		removeState(storage)
		return nil
	}
	return data
}

// WriteState keeps data in the tab's sessionStorage, or removes it when data
// is empty. Failures (such as a blocked storage or exceeded quota) are ignored;
// a failed write removes any older state so a reload does not restore it.
func (b *Backend) WriteState(data []byte) {
	storage, ok := sessionStorage()
	if !ok {
		return
	}
	if len(data) == 0 {
		removeState(storage)
		return
	}
	if !setState(storage, base64.StdEncoding.EncodeToString(data)) {
		removeState(storage)
	}
}

// StartedHidden reports whether the page opened in the background and has not
// yet been shown.
func (b *Backend) StartedHidden() bool { return b.startedHidden }

// WatchState calls save on the main goroutine as the page hides or unloads
// (visibilitychange to hidden, pagehide), and forget as it returns to sight
// (visibilitychange to visible, or pageshow from the back/forward cache).
func (b *Backend) WatchState(save, forget func()) {
	if b.watchingState {
		return
	}
	b.watchingState = true
	doc := js.Global().Get("document")
	if doc.IsUndefined() || doc.IsNull() {
		return
	}
	b.stateHidden = doc.Get("hidden").Truthy()
	doc.Call("addEventListener", "visibilitychange", b.funcOf(func(js.Value, []js.Value) any {
		b.sync(func() {
			if doc.Get("hidden").Truthy() {
				if !b.stateHidden {
					b.stateHidden = true
					save()
				}
			} else {
				b.startedHidden = false
				if b.stateHidden {
					b.stateHidden = false
					forget()
				}
			}
		})
		return nil
	}))
	js.Global().Call("addEventListener", "pagehide", b.funcOf(func(js.Value, []js.Value) any {
		b.sync(func() {
			b.stateHidden = true
			save()
		})
		return nil
	}))
	js.Global().Call("addEventListener", "pageshow", b.funcOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 && args[0].Get("persisted").Truthy() {
			b.sync(func() {
				if !doc.Get("hidden").Truthy() {
					b.startedHidden = false
					if b.stateHidden {
						b.stateHidden = false
						forget()
					}
				}
			})
		}
		return nil
	}))
}
