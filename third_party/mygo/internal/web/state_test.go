//go:build js

package web

import (
	"bytes"
	"encoding/base64"
	"syscall/js"
	"testing"
)

// jsThrower returns a native JS function that throws a JS exception when
// called (without eval, new Function, or panicking inside a Go callback).
func jsThrower() js.Value {
	return js.Global().Get("JSON").Get("parse").Call("bind", js.Null(), "{")
}

// mockStorage installs an in-memory sessionStorage on globalThis and restores
// any prior property on cleanup.
func mockStorage(t *testing.T, setErr bool) map[string]string {
	t.Helper()
	g := js.Global()
	obj := g.Get("Object")
	origDesc := obj.Call("getOwnPropertyDescriptor", g, "sessionStorage")
	store := map[string]string{}

	getItem := js.FuncOf(func(_ js.Value, args []js.Value) any {
		v, ok := store[args[0].String()]
		if !ok {
			return js.Null()
		}
		return v
	})
	var setItem js.Func
	var setItemVal any
	if setErr {
		setItemVal = jsThrower()
	} else {
		setItem = js.FuncOf(func(_ js.Value, args []js.Value) any {
			store[args[0].String()] = args[1].String()
			return nil
		})
		setItemVal = setItem
	}
	removeItem := js.FuncOf(func(_ js.Value, args []js.Value) any {
		delete(store, args[0].String())
		return nil
	})
	obj.Call("defineProperty", g, "sessionStorage", map[string]any{
		"value": map[string]any{
			"getItem":    getItem,
			"setItem":    setItemVal,
			"removeItem": removeItem,
		},
		"configurable": true,
	})
	t.Cleanup(func() {
		if origDesc.IsUndefined() {
			g.Delete("sessionStorage")
		} else {
			obj.Call("defineProperty", g, "sessionStorage", origDesc)
		}
		getItem.Release()
		if !setErr {
			setItem.Release()
		}
		removeItem.Release()
	})
	return store
}

func TestStateReadWrite(t *testing.T) {
	store := mockStorage(t, false)
	b := New()

	if got := b.ReadState(); got != nil {
		t.Fatalf("empty ReadState = %q, want nil", got)
	}

	// Binary bytes (NUL and invalid UTF-8) survive base64 round-tripping.
	want := []byte{0x00, 0xff, 0xfe, 0x01, 'o', 'k'}
	b.WriteState(want)
	if got := store[stateKey]; got != base64.StdEncoding.EncodeToString(want) {
		t.Fatalf("stored = %q, want base64 of %x", got, want)
	}
	if got := b.ReadState(); !bytes.Equal(got, want) {
		t.Fatalf("ReadState = %x, want %x", got, want)
	}

	// Empty / nil write removes the stored entry.
	b.WriteState(nil)
	if _, exists := store[stateKey]; exists {
		t.Fatalf("WriteState(nil) left %q in sessionStorage", store[stateKey])
	}
	b.WriteState(want)
	b.WriteState([]byte{})
	if _, exists := store[stateKey]; exists {
		t.Fatalf("WriteState(empty) left %q in sessionStorage", store[stateKey])
	}

	// Corrupt base64 returns nil and removes the bad entry.
	store[stateKey] = "%%%not-base64%%%"
	if got := b.ReadState(); got != nil {
		t.Fatalf("corrupt ReadState = %x, want nil", got)
	}
	if _, exists := store[stateKey]; exists {
		t.Fatal("corrupt entry was not removed")
	}
}

func TestStateStorageErrors(t *testing.T) {
	// Blocked sessionStorage (getter throws, as in sandboxed iframes).
	g := js.Global()
	obj := g.Get("Object")
	origDesc := obj.Call("getOwnPropertyDescriptor", g, "sessionStorage")
	obj.Call("defineProperty", g, "sessionStorage", map[string]any{
		"get":          jsThrower(),
		"configurable": true,
	})
	t.Cleanup(func() {
		if origDesc.IsUndefined() {
			g.Delete("sessionStorage")
		} else {
			obj.Call("defineProperty", g, "sessionStorage", origDesc)
		}
	})

	b := New()
	if got := b.ReadState(); got != nil {
		t.Fatalf("blocked ReadState = %x, want nil", got)
	}
	b.WriteState([]byte("data")) // must not panic
}

func TestStateQuotaExceededClearsStale(t *testing.T) {
	store := mockStorage(t, true)
	store[stateKey] = base64.StdEncoding.EncodeToString([]byte("stale"))

	b := New()
	b.WriteState([]byte("too large"))
	if _, exists := store[stateKey]; exists {
		t.Fatal("failed WriteState left stale state in sessionStorage")
	}
}

func TestWatchStateLifecycle(t *testing.T) {
	g := js.Global()
	docListeners := map[string][]js.Value{}
	winListeners := map[string][]js.Value{}

	docAdd := js.FuncOf(func(_ js.Value, args []js.Value) any {
		ev := args[0].String()
		docListeners[ev] = append(docListeners[ev], args[1])
		return nil
	})
	winAdd := js.FuncOf(func(_ js.Value, args []js.Value) any {
		ev := args[0].String()
		winListeners[ev] = append(winListeners[ev], args[1])
		return nil
	})
	defer docAdd.Release()
	defer winAdd.Release()

	doc := js.ValueOf(map[string]any{
		"hidden":           true,
		"addEventListener": docAdd,
	})
	origDoc := g.Get("document")
	origWinAdd := g.Get("addEventListener")
	g.Set("document", doc)
	g.Set("addEventListener", winAdd)
	t.Cleanup(func() {
		if origDoc.IsUndefined() {
			g.Delete("document")
		} else {
			g.Set("document", origDoc)
		}
		if origWinAdd.IsUndefined() {
			g.Delete("addEventListener")
		} else {
			g.Set("addEventListener", origWinAdd)
		}
	})

	b := New()
	b.mainID = goroutineID()
	b.startedHidden = doc.Get("hidden").Truthy()
	t.Cleanup(func() {
		for _, f := range b.funcs {
			f.Release()
		}
	})

	var saves, forgets int
	b.WatchState(func() { saves++ }, func() { forgets++ })
	// Second call is a no-op.
	b.WatchState(func() { saves++ }, func() { forgets++ })

	if !b.StartedHidden() {
		t.Fatal("StartedHidden = false when page opened hidden")
	}

	fire := func(m map[string][]js.Value, name string, ev any) {
		for _, fn := range m[name] {
			if ev == nil {
				fn.Invoke()
			} else {
				fn.Invoke(ev)
			}
		}
	}

	// Becoming visible clears StartedHidden and calls forget.
	doc.Set("hidden", false)
	fire(docListeners, "visibilitychange", nil)
	if b.StartedHidden() {
		t.Fatal("StartedHidden stayed true after becoming visible")
	}
	if saves != 0 || forgets != 1 {
		t.Fatalf("after visible: saves=%d forgets=%d, want 0, 1", saves, forgets)
	}

	// Hiding calls save once; a duplicate hidden event does not repeat it.
	doc.Set("hidden", true)
	fire(docListeners, "visibilitychange", nil)
	fire(docListeners, "visibilitychange", nil)
	if saves != 1 || forgets != 1 {
		t.Fatalf("after hide: saves=%d forgets=%d, want 1, 1", saves, forgets)
	}

	// Returning to visible calls forget once.
	doc.Set("hidden", false)
	fire(docListeners, "visibilitychange", nil)
	if saves != 1 || forgets != 2 {
		t.Fatalf("after return: saves=%d forgets=%d, want 1, 2", saves, forgets)
	}

	// Reload while visible: pagehide saves once, and a following
	// visibilitychange to hidden does not duplicate the save.
	fire(winListeners, "pagehide", map[string]any{"persisted": false})
	doc.Set("hidden", true)
	fire(docListeners, "visibilitychange", nil)
	if saves != 2 || forgets != 2 {
		t.Fatalf("after pagehide+hidden: saves=%d forgets=%d, want 2, 2", saves, forgets)
	}

	// Back/forward cache restore (pageshow with persisted=true) forgets.
	doc.Set("hidden", false)
	fire(winListeners, "pageshow", map[string]any{"persisted": true})
	if saves != 2 || forgets != 3 {
		t.Fatalf("after persisted pageshow: saves=%d forgets=%d, want 2, 3", saves, forgets)
	}
}
