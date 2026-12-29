//go:build !js

package mygo

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/appbackend"
	"github.com/egoist/mygo/internal/platform"
)

// What OnSaveState gives is written where the next launch finds it: under
// mygo dev the file is written, read back whole, and left for a restart
// before the next write, and giving nothing removes it; a desktop writes
// nothing and reads nothing.
func TestRestoredState(t *testing.T) {
	old, had := App.paths[PathUserData]
	dir := t.TempDir()
	App.SetPath(PathUserData, dir)
	t.Cleanup(func() {
		if had {
			App.SetPath(PathUserData, old)
		} else {
			delete(App.paths, PathUserData)
		}
	})
	path := filepath.Join(dir, "restoration.state")

	// OnSaveState while the app is not under mygo dev starts no keeping;
	// the flag of it makes writeState and RestoredState act.
	var saved []byte
	App.OnSaveState(func() []byte { return saved })
	t.Cleanup(func() { App.OnSaveState(nil) })
	onMain(func() { devLaunched.Store(true) })
	t.Cleanup(func() { onMain(func() { devLaunched.Store(false) }) })

	saved = []byte("tab=3")
	onMain(func() { appHandler{}.PowerEvent("suspend") })
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, saved) {
		t.Fatalf("kept %q: %v", data, err)
	}
	if got := App.RestoredState(); !bytes.Equal(got, saved) {
		t.Fatalf("restored %q", got)
	}
	// mygo dev may end the app before it wrote anew: the file stays, as it
	// stays through a resume, which forgets it only off dev.
	if _, err := os.Stat(path); err != nil {
		t.Error("the kept state was removed with the read")
	}
	onMain(func() { appHandler{}.PowerEvent("resume") })
	if _, err := os.Stat(path); err != nil {
		t.Error("the kept state was removed with the resume")
	}

	// Giving nothing removes it.
	saved = nil
	onMain(func() { App.writeState() })
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("nothing given kept the state: %v", err)
	}

	// Not under mygo dev, a desktop writes nothing and reads nothing.
	onMain(func() { devLaunched.Store(false) })
	saved = []byte("tab=4")
	onMain(func() { App.writeState() })
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a desktop kept state: %v", err)
	}
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := App.RestoredState(); got != nil {
		t.Fatalf("a desktop restored %q", got)
	}
}

// OnSaveState is safe from any goroutine: registering the provider
// while writeState reads it on the main thread races nothing.
func TestOnSaveStateRace(t *testing.T) {
	stop := make(chan struct{})
	t.Cleanup(func() { App.OnSaveState(nil) })
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				App.OnSaveState(func() []byte { return nil })
				runtime.Gosched()
			}
		}
	})
	for range 200 {
		onMain(func() { App.writeState() })
	}
	close(stop)
	wg.Wait()
}

// KeepState writes the value down as it goes, and the next launch comes
// back with it.
func TestKeepState(t *testing.T) {
	old, had := App.paths[PathUserData]
	dir := t.TempDir()
	App.SetPath(PathUserData, dir)
	t.Cleanup(func() {
		if had {
			App.SetPath(PathUserData, old)
		} else {
			delete(App.paths, PathUserData)
		}
	})
	path := filepath.Join(dir, "restoration.state")
	t.Cleanup(func() {
		onMain(func() {
			App.mu.Lock()
			App.saveState, App.keepingState = nil, false
			App.mu.Unlock()
			devLaunched.Store(false)
		})
	})

	type kept struct {
		Tab   int
		Title string
	}
	// Off mygo dev, KeepState starts no keeping every second, which would
	// outlive the test: the flag of it is set only as the state is read back.
	v := &kept{Tab: 3, Title: "Docs"}
	KeepState(v)

	// The value is written down as it is when it is asked for, not as it
	// was when KeepState was called. KeepState reads it on the main thread.
	onMain(func() { v.Tab = 5 })
	data := onMainValue(func() []byte {
		App.mu.Lock()
		fn := App.saveState
		App.mu.Unlock()
		if fn == nil {
			return nil
		}
		return fn()
	})
	if data == nil {
		t.Fatal("KeepState gave nothing to keep")
	}

	// The next launch, under mygo dev, reads it back whole as the app is
	// ready, which runs after this call on the main thread.
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	back := &kept{}
	onMain(func() {
		KeepState(back)
		devLaunched.Store(true)
	})
	waitFor(t, "the kept state to come back", func() bool {
		return onMainValue(func() bool { return *back == kept{Tab: 5, Title: "Docs"} })
	})
	if onMainValue(func() bool {
		App.mu.Lock()
		defer App.mu.Unlock()
		return App.keepingState
	}) {
		t.Error("the test started keeping the state every second")
	}
}

type fakeStateBackend struct {
	platform.Backend
	data          []byte
	startedHidden bool
	save          func()
	forget        func()
}

func (b *fakeStateBackend) ReadState() []byte              { return bytes.Clone(b.data) }
func (b *fakeStateBackend) WriteState(data []byte)         { b.data = bytes.Clone(data) }
func (b *fakeStateBackend) StartedHidden() bool            { return b.startedHidden }
func (b *fakeStateBackend) WatchState(save, forget func()) { b.save, b.forget = save, forget }

// A backend implementing stateBackend (browsers) keeps state via ReadState /
// WriteState and triggers saves and forgets through WatchState.
func TestStateBackend(t *testing.T) {
	orig := appbackend.Backend
	sb := &fakeStateBackend{Backend: orig}
	onMain(func() {
		appbackend.Backend = sb
		App.mu.Lock()
		App.saveState = nil
		App.watchingState = false
		App.mu.Unlock()
	})
	t.Cleanup(func() {
		onMain(func() {
			App.mu.Lock()
			App.saveState = nil
			App.watchingState = false
			App.mu.Unlock()
			appbackend.Backend = orig
		})
	})

	var current []byte
	onMain(func() {
		App.OnSaveState(func() []byte { return current })
	})
	if sb.save == nil || sb.forget == nil {
		t.Fatal("OnSaveState did not register WatchState callbacks")
	}

	// Saving writes through WriteState.
	current = []byte("draft=42")
	onMain(sb.save)
	if !bytes.Equal(sb.data, current) {
		t.Fatalf("WriteState kept %q, want %q", sb.data, current)
	}

	// RestoredState reads once and clears the stored state.
	if got := App.RestoredState(); !bytes.Equal(got, current) {
		t.Fatalf("RestoredState = %q, want %q", got, current)
	}
	if sb.data != nil {
		t.Fatalf("RestoredState left %q in storage", sb.data)
	}
	if got := App.RestoredState(); got != nil {
		t.Fatalf("second RestoredState = %q, want nil", got)
	}

	// StartedHidden keeps the stored state until the page becomes visible.
	sb.startedHidden = true
	sb.data = []byte("hidden=1")
	if got := App.RestoredState(); !bytes.Equal(got, []byte("hidden=1")) {
		t.Fatalf("hidden RestoredState = %q, want hidden=1", got)
	}
	if !bytes.Equal(sb.data, []byte("hidden=1")) {
		t.Fatalf("StartedHidden cleared stored state too early: %q", sb.data)
	}
	sb.startedHidden = false
	onMain(sb.forget)
	if sb.data != nil {
		t.Fatalf("forget left %q in storage", sb.data)
	}

	// Returning nil/empty from OnSaveState clears stored state.
	sb.data = []byte("old")
	current = nil
	onMain(sb.save)
	if sb.data != nil {
		t.Fatalf("empty save left %q in storage", sb.data)
	}

	// Clearing OnSaveState(nil) makes later save callbacks a no-op.
	sb.data = []byte("keep")
	App.OnSaveState(nil)
	onMain(sb.save)
	if !bytes.Equal(sb.data, []byte("keep")) {
		t.Fatalf("save after OnSaveState(nil) changed storage to %q", sb.data)
	}

	// KeepState encodes v when WatchState's save fires and decodes it back
	// into a fresh struct when KeepState runs on the next launch.
	type kept struct {
		N    int
		Text string
	}
	v := &kept{N: 1, Text: "initial"}
	onMain(func() {
		sb.data = nil
		sb.save, sb.forget = nil, nil
		App.mu.Lock()
		App.saveState = nil
		App.watchingState = false
		App.mu.Unlock()
		KeepState(v)
	})
	// Drain KeepState(v)'s own WhenReady (RestoredState) before saving.
	onMain(func() {
		v.N = 7
		v.Text = "hello"
		sb.save()
	})
	if len(onMainValue(func() []byte { return sb.data })) == 0 {
		t.Fatal("KeepState wrote nothing to stateBackend")
	}
	back := &kept{}
	onMain(func() {
		KeepState(back)
	})
	waitFor(t, "KeepState to restore from stateBackend", func() bool {
		return onMainValue(func() bool { return *back == kept{N: 7, Text: "hello"} })
	})
	if got := onMainValue(func() []byte { return sb.data }); got != nil {
		t.Fatalf("KeepState left %q in stateBackend after restoring", got)
	}
}
