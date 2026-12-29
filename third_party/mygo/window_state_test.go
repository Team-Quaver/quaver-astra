//go:build !js

package mygo

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

func TestWindowState(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, windowStateFile)
	App.SetPath(PathUserData, dir)
	delay := windowStateDelay
	windowStateDelay = 20 * time.Millisecond
	forget := func() {
		windowStates.loaded, windowStates.byKey, windowStates.dirty, windowStates.cleared = false, nil, false, false
	}
	onMain(forget)
	// A new process: the states are written as when the app quits, and read
	// again.
	relaunch := func() { onMain(func() { saveWindowStates(); forget() }) }
	// Runs once the test's windows closed and wrote their states in dir.
	t.Cleanup(func() {
		onMain(forget)
		App.SetPath(PathUserData, "")
		windowStateDelay = delay
	})
	saved := func() map[string]WindowState {
		t.Helper()
		var m map[string]WindowState
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	captured := func(key string, want WindowState) {
		t.Helper()
		var got WindowState
		if !wait.Poll(func() bool {
			got = onMainValue(func() WindowState { return windowStates.byKey[key] })
			return got == want
		}) {
			t.Fatalf("%s captured as %+v, want %+v", key, got, want)
		}
	}

	// Nothing saved: the options apply. The window is remembered once it
	// settled, and written when it closes.
	w, fw := testWindow(t, WindowOptions{StateKey: "main", X: 100, Y: 120, Width: 700, Height: 500})
	if o := fw.Opts; o.X != 100 || o.Y != 120 || o.Width != 700 || o.Maximized {
		t.Errorf("first window options = %+v", o)
	}
	onMain(func() { fw.SetBounds(platform.Rect{X: 200, Y: 150, Width: 800, Height: 600}) })
	captured("main", WindowState{X: 200, Y: 150, Width: 800, Height: 600})
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("states written before a window closed: %v", err)
	}
	// Maximized, it keeps its normal bounds.
	onMain(func() {
		fw.Maximize()
		fw.SetBounds(platform.Rect{Y: 25, Width: 1440, Height: 875})
	})
	w.Destroy()
	if got, want := saved()["main"], (WindowState{X: 200, Y: 150, Width: 800, Height: 600, Maximized: true}); got != want {
		t.Errorf("saved %+v, want %+v", got, want)
	}

	// The next launch gets it back.
	relaunch()
	w, fw = testWindow(t, WindowOptions{StateKey: "main", Width: 400, Height: 300, UseContentSize: true, MinWidth: 320, MinHeight: 240})
	if o := fw.Opts; o.X != 200 || o.Y != 150 || o.Width != 800 || o.Height != 600 || !o.Maximized || o.Center || o.UseContentSize {
		t.Errorf("restored options = %+v", o)
	}
	// Its size is its frame's, its limits still its content's (#4271).
	if o := fw.Opts; !o.ContentLimits || o.MinSize != (platform.Size{Width: 320, Height: 240}) {
		t.Errorf("restored limits: of the content = %v, minimum = %+v", o.ContentLimits, o.MinSize)
	}
	w.Destroy()
	_, fw = testWindow(t, WindowOptions{StateKey: "main", MinWidth: 320})
	if fw.Opts.ContentLimits {
		t.Error("a window without UseContentSize has its content limited")
	}

	// Off every display: centered, with its size as far as it fits.
	onMain(func() { windowStates.byKey["gone"] = WindowState{X: 5000, Y: 100, Width: 2000, Height: 700} })
	_, fw = testWindow(t, WindowOptions{StateKey: "gone"})
	if o := fw.Opts; !o.Center || o.Width != 1440 || o.Height != 700 {
		t.Errorf("off screen options = %+v", o)
	}

	// Created maximized, the requested bounds are its normal ones.
	testWindow(t, WindowOptions{StateKey: "max", Maximized: true, Width: 1000, Height: 700})
	if got, want := onMainValue(func() WindowState { return windowStates.byKey["max"] }), (WindowState{X: 220, Y: 112, Width: 1000, Height: 700, Maximized: true}); got != want {
		t.Errorf("maximized at creation: %+v, want %+v", got, want)
	}

	// A damaged file is ignored.
	relaunch()
	if err := os.WriteFile(file, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, fw = testWindow(t, WindowOptions{StateKey: "main", X: 10, Y: 30})
	if o := fw.Opts; o.X != 10 || o.Y != 30 || o.Maximized {
		t.Errorf("options with a damaged file = %+v", o)
	}

	// A save that fails, as when Windows cannot replace a file that another
	// program has open, keeps the states for the next one.
	if err := os.Mkdir(file+".tmp", 0o755); err != nil { // no temporary file can be written
		t.Fatal(err)
	}
	want := WindowState{X: 1, Y: 2, Width: 300, Height: 200}
	kept := onMainValue(func() bool {
		windowStates.byKey["failed"] = want
		windowStates.dirty = true
		saveWindowStates()
		return windowStates.dirty
	})
	if !kept {
		t.Error("a failed save drops the states")
	}
	if err := os.Remove(file + ".tmp"); err != nil {
		t.Fatal(err)
	}
	onMain(saveWindowStates)
	if got := saved()["failed"]; got != want {
		t.Errorf("saved %+v after a failed save, want %+v", got, want)
	}
}

// memoryStates is a WindowStateStore in memory, such as an app's database.
// Main thread only.
type memoryStates struct {
	loads  int
	states map[string]WindowState
	err    error
}

func (m *memoryStates) LoadWindowStates() (map[string]WindowState, error) {
	m.loads++
	return maps.Clone(m.states), nil
}

func (m *memoryStates) SaveWindowStates(states map[string]WindowState) error {
	if m.err != nil {
		return m.err
	}
	m.states = states
	return nil
}

func TestWindowStateStore(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathUserData, dir)
	forget := func() {
		windowStates.loaded, windowStates.byKey, windowStates.dirty, windowStates.cleared = false, nil, false, false
	}
	onMain(forget)
	store := &memoryStates{states: map[string]WindowState{"main": {X: 30, Y: 40, Width: 640, Height: 480, Maximized: true}}}
	App.SetWindowStateStore(store)
	// Runs once the test's windows closed and saved their states.
	t.Cleanup(func() {
		onMain(forget)
		App.SetWindowStateStore(nil)
		App.SetPath(PathUserData, "")
		if _, err := os.Stat(filepath.Join(dir, windowStateFile)); !os.IsNotExist(err) {
			t.Errorf("%s written with a store: %v", windowStateFile, err)
		}
	})

	// The store's states apply, loaded once.
	_, fw := testWindow(t, WindowOptions{StateKey: "main", Width: 400, Height: 300})
	if o := fw.Opts; o.X != 30 || o.Y != 40 || o.Width != 640 || o.Height != 480 || !o.Maximized || o.Center {
		t.Errorf("restored options = %+v", o)
	}
	w, _ := testWindow(t, WindowOptions{StateKey: "other", X: 10, Y: 20, Width: 500, Height: 400})
	if loads := onMainValue(func() int { return store.loads }); loads != 1 {
		t.Errorf("states loaded %d times, want once", loads)
	}

	// A closing window saves all of them.
	w.Destroy()
	saved := onMainValue(func() map[string]WindowState { return store.states })
	if got, want := saved["other"], (WindowState{X: 10, Y: 20, Width: 500, Height: 400}); got != want {
		t.Errorf("saved %+v, want %+v", got, want)
	}
	if _, ok := saved["main"]; !ok {
		t.Errorf("saved %v without main", saved)
	}
	// The store may keep them.
	onMain(func() { windowStates.byKey["later"] = WindowState{Width: 1, Height: 1} })
	if _, ok := saved["later"]; ok {
		t.Error("the saved states change with the windows'")
	}

	// A save that fails keeps the states for the next one.
	want := WindowState{X: 1, Y: 2, Width: 300, Height: 200}
	kept := onMainValue(func() bool {
		store.err = errors.New("database is locked")
		windowStates.byKey["failed"] = want
		windowStates.dirty = true
		saveWindowStates()
		store.err = nil
		return windowStates.dirty
	})
	if !kept {
		t.Error("a failed save drops the states")
	}
	onMain(saveWindowStates)
	if got := onMainValue(func() WindowState { return store.states["failed"] }); got != want {
		t.Errorf("saved %+v after a failed save, want %+v", got, want)
	}
}

// TestClearWindowStates: ClearWindowStates empties the store, and no
// window saves its state again in the run, as one that moves and closes
// after it, the quit's last save, or one created then with options
// that would capture a state.
func TestClearWindowStates(t *testing.T) {
	forget := func() {
		windowStates.loaded, windowStates.byKey, windowStates.dirty, windowStates.cleared = false, nil, false, false
	}
	onMain(forget)
	store := &memoryStates{states: map[string]WindowState{"main": {X: 30, Y: 40, Width: 640, Height: 480}, "other": {Width: 300, Height: 200}}}
	App.SetWindowStateStore(store)
	t.Cleanup(func() {
		onMain(forget)
		App.SetWindowStateStore(nil)
	})
	saved := func() map[string]WindowState {
		return onMainValue(func() map[string]WindowState { return store.states })
	}

	w, fw := testWindow(t, WindowOptions{StateKey: "main", Width: 400, Height: 300})
	if o := fw.Opts; o.X != 30 || o.Width != 640 {
		t.Fatalf("restored options = %+v", o)
	}
	// A failed save is tried again by the next one.
	onMain(func() { store.err = errors.New("database is locked") })
	if err := App.ClearWindowStates(); err == nil || len(saved()) != 2 {
		t.Fatalf("ClearWindowStates with a failing store = %v, saved %v", err, saved())
	}
	onMain(func() { store.err = nil })

	onMain(func() {
		fw.SetBounds(platform.Rect{X: 200, Y: 150, Width: 800, Height: 600})
		w.captureState() // as once the move settled
	})
	w.Destroy()
	if s := saved(); len(s) != 0 {
		t.Errorf("saved %v after ClearWindowStates", s)
	}
	_, fw = testWindow(t, WindowOptions{StateKey: "other", Maximized: true, X: 5, Y: 6, Width: 500, Height: 400})
	if o := fw.Opts; o.Width != 500 || o.Height != 400 || o.X != 5 {
		t.Errorf("a window created after ClearWindowStates got %+v, want its options", o)
	}
	onMain(saveWindowStates) // as when the app quits
	if s := saved(); len(s) != 0 {
		t.Errorf("the quit saved %v after ClearWindowStates", s)
	}
	if loads := onMainValue(func() int { return store.loads }); loads != 1 {
		t.Errorf("states loaded %d times", loads)
	}
}

// TestClearWindowStatesOnQuit: states cleared in OnBeforeQuit stay
// cleared, while the windows close and the app finishes after it.
func TestClearWindowStatesOnQuit(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cmd := exec.Command(exe, "-test.run=^$")
	cmd.Env = append(os.Environ(), "MYGO_TEST_CLEAR_WINDOW_STATES="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, windowStateFile))
	if err != nil {
		t.Fatal(err)
	}
	var states map[string]WindowState
	if err := json.Unmarshal(data, &states); err != nil || len(states) != 0 {
		t.Errorf("%s after the quit: %s (%v)", windowStateFile, data, err)
	}
}

// clearWindowStatesOnQuit is a helper process for
// TestClearWindowStatesOnQuit: with a window whose state was saved in
// dir, it quits, clearing the states in OnBeforeQuit.
func clearWindowStatesOnQuit(dir string) {
	App.SetPath(PathUserData, dir)
	App.WhenReady(func() {
		w := NewWindow(WindowOptions{StateKey: "main", X: 10, Y: 20, Width: 500, Height: 400})
		w.closeState()
		if _, err := os.Stat(filepath.Join(dir, windowStateFile)); err != nil {
			fmt.Println("not saved:", err)
			os.Exit(1)
		}
		App.OnBeforeQuit(func(*QuitEvent) {
			if err := App.ClearWindowStates(); err != nil {
				fmt.Println(err)
				os.Exit(1)
			}
		})
		App.Quit()
	})
	if err := App.Run(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	os.Exit(0)
}

// pixelScreen, pixelBackend and pixelWindow stand for a backend that
// places windows in pixels, as Windows does.
type pixelScreen struct {
	platform.Screen
	displays []platform.Display
}

func (s pixelScreen) Displays() []platform.Display { return s.displays }

type pixelBackend struct {
	platform.Backend
	displays []platform.Display
	accept   bool
	pixels   platform.Rect // what RestoreWindowState was given
}

func (b *pixelBackend) Screen() platform.Screen { return pixelScreen{displays: b.displays} }

func (b *pixelBackend) RestoreWindowState(o *platform.WindowOptions, pixels platform.Rect) bool {
	b.pixels = pixels
	if !b.accept || pixels.Width <= 0 {
		return false
	}
	o.StateBounds, o.Center = &pixels, false
	return true
}

type pixelWindow struct {
	platform.Window
	bounds, pixels                   platform.Rect
	maximized, fullScreen, minimized bool
}

func (w *pixelWindow) Bounds() platform.Rect            { return w.bounds }
func (w *pixelWindow) WindowStateBounds() platform.Rect { return w.pixels }
func (w *pixelWindow) IsMaximized() bool                { return w.maximized }
func (w *pixelWindow) IsFullScreen() bool               { return w.fullScreen }
func (w *pixelWindow) IsMinimized() bool                { return w.minimized }

// TestWindowStatePixels restores a state's pixels, read back from JSON,
// through a backend that places windows in pixels, whatever its DIPs.
func TestWindowStatePixels(t *testing.T) {
	data, err := json.Marshal(WindowState{X: 2286, Y: 57, Width: 900, Height: 600, Maximized: true, PixelX: 4000, PixelY: 100, PixelWidth: 1575, PixelHeight: 1050})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"x":2286,"y":57,"width":900,"height":600,"maximized":true,"pixelX":4000,"pixelY":100,"pixelWidth":1575,"pixelHeight":1050}`; string(data) != want {
		t.Errorf("JSON = %s, want %s", data, want)
	}
	var st WindowState
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	b := &pixelBackend{accept: true, displays: []platform.Display{{Primary: true, WorkArea: platform.Rect{Width: 1920, Height: 1040}, ScaleFactor: 2}}}
	p := &platform.WindowOptions{Width: 1180, Height: 780, Center: true, UseContentSize: true}
	restoreWindowStateFrom(st, p, b)
	want := platform.Rect{X: 4000, Y: 100, Width: 1575, Height: 1050}
	if b.pixels != want || p.StateBounds == nil || *p.StateBounds != want {
		t.Fatalf("pixels = %+v, StateBounds = %+v, want %+v", b.pixels, p.StateBounds, want)
	}
	if p.Center || p.UseContentSize || !p.Maximized || p.Width != 900 || p.Height != 600 {
		t.Errorf("restored options = %+v", *p)
	}
}

// TestWindowStateWithoutPixels takes the DIPs of a state without pixels
// only where every display has the same scale, and centers the window
// whose pixels show on no display.
func TestWindowStateWithoutPixels(t *testing.T) {
	primary := platform.Display{Primary: true, WorkArea: platform.Rect{Width: 1920, Height: 1040}, ScaleFactor: 2}
	tests := []struct {
		name     string
		pixels   platform.Rect
		displays []platform.Display
		want     platform.WindowOptions
	}{
		{
			name:     "same scale",
			displays: []platform.Display{{Primary: true, WorkArea: platform.Rect{Width: 3840, Height: 2080}, ScaleFactor: 2}},
			want:     platform.WindowOptions{X: 100, Y: 100, Width: 2200, Height: 1200, FullScreen: true},
		},
		{
			name:     "different scales",
			displays: []platform.Display{primary, {WorkArea: platform.Rect{X: 1920, Width: 1280, Height: 720}, ScaleFactor: 1.25}},
			want:     platform.WindowOptions{Center: true, Width: 1920, Height: 1040, FullScreen: true},
		},
		{
			name:     "disconnected display",
			pixels:   platform.Rect{X: 8000, Y: 100, Width: 2200, Height: 1200},
			displays: []platform.Display{primary},
			want:     platform.WindowOptions{Center: true, Width: 1920, Height: 1040, FullScreen: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := WindowState{X: 100, Y: 100, Width: 2200, Height: 1200, FullScreen: true,
				PixelX: tt.pixels.X, PixelY: tt.pixels.Y, PixelWidth: tt.pixels.Width, PixelHeight: tt.pixels.Height}
			p := &platform.WindowOptions{}
			restoreWindowStateFrom(st, p, &pixelBackend{displays: tt.displays})
			if !reflect.DeepEqual(*p, tt.want) {
				t.Errorf("restored options = %+v, want %+v", *p, tt.want)
			}
		})
	}
	if !sameScale(nil) {
		t.Error("sameScale(nil) = false")
	}
}

// dipBackend places windows in DIPs, as macOS and Linux do.
type dipBackend struct {
	platform.Backend
	displays []platform.Display
}

func (b *dipBackend) Screen() platform.Screen { return pixelScreen{displays: b.displays} }

// TestWindowStateFitsDisplay fits a restored window to the work area of
// the display with the most of it (#2439): saved on a display that is no
// longer there, part of it on the built-in one, it would be taller than
// that one, with its title bar under the menu bar.
func TestWindowStateFitsDisplay(t *testing.T) {
	// A 1800 × 1125 built-in display with a notch, its menu bar 38 tall.
	builtIn := platform.Display{Primary: true, Bounds: platform.Rect{Width: 1800, Height: 1125}, WorkArea: platform.Rect{Y: 38, Width: 1800, Height: 1087}, ScaleFactor: 2}
	right := platform.Display{Bounds: platform.Rect{X: 1800, Width: 2560, Height: 1440}, WorkArea: platform.Rect{X: 1800, Y: 25, Width: 2560, Height: 1415}, ScaleFactor: 2}
	tests := []struct {
		name     string
		saved    Rectangle
		displays []platform.Display
		want     platform.Rect
	}{
		{
			name:  "external display gone",
			saved: Rectangle{-790, 266, 1296, 1410}, displays: []platform.Display{builtIn},
			want: platform.Rect{X: -790, Y: 38, Width: 1296, Height: 1087},
		},
		{
			name:  "title bar under the menu bar",
			saved: Rectangle{108, 30, 1543, 1095}, displays: []platform.Display{builtIn},
			want: platform.Rect{X: 108, Y: 38, Width: 1543, Height: 1087},
		},
		{
			name:  "wider and taller than the display",
			saved: Rectangle{-300, 0, 2400, 1300}, displays: []platform.Display{builtIn},
			want: platform.Rect{X: 0, Y: 38, Width: 1800, Height: 1087},
		},
		{
			name:  "fits: stays where it was",
			saved: Rectangle{200, 150, 800, 600}, displays: []platform.Display{builtIn, right},
			want: platform.Rect{X: 200, Y: 150, Width: 800, Height: 600},
		},
		{
			name:  "left partly off a side",
			saved: Rectangle{1500, 900, 800, 600}, displays: []platform.Display{builtIn},
			want: platform.Rect{X: 1500, Y: 900, Width: 800, Height: 600},
		},
		{
			name:  "on the larger display",
			saved: Rectangle{1900, 100, 2000, 1300}, displays: []platform.Display{builtIn, right},
			want: platform.Rect{X: 1900, Y: 100, Width: 2000, Height: 1300},
		},
		{
			name:  "fitted to the display with the most of it",
			saved: Rectangle{1700, 10, 2000, 1500}, displays: []platform.Display{builtIn, right},
			want: platform.Rect{X: 1700, Y: 25, Width: 2000, Height: 1415},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := tt.saved
			p := &platform.WindowOptions{Center: true}
			restoreWindowStateFrom(WindowState{X: r.X, Y: r.Y, Width: r.Width, Height: r.Height, FullScreen: true}, p, &dipBackend{displays: tt.displays})
			want := platform.WindowOptions{X: tt.want.X, Y: tt.want.Y, Width: tt.want.Width, Height: tt.want.Height, FullScreen: true}
			if !reflect.DeepEqual(*p, want) {
				t.Errorf("restored options = %+v, want %+v", *p, want)
			}
		})
	}
}

// TestWindowStatePixelCapture captures a window's DIPs and pixels
// together, and keeps both while the window is maximized, full screen or
// minimized, or the system gives no pixels.
func TestWindowStatePixelCapture(t *testing.T) {
	n := &pixelWindow{
		bounds: platform.Rect{X: 2286, Y: 57, Width: 900, Height: 600},
		pixels: platform.Rect{X: 4001, Y: 101, Width: 1575, Height: 1050},
	}
	saved := captureWindowState(WindowState{}, n)
	want := WindowState{X: 2286, Y: 57, Width: 900, Height: 600, PixelX: 4001, PixelY: 101, PixelWidth: 1575, PixelHeight: 1050}
	if saved != want {
		t.Fatalf("captured %+v, want %+v", saved, want)
	}
	n.bounds, n.pixels = platform.Rect{Width: 1920, Height: 1040}, platform.Rect{Width: 3840, Height: 2080}
	for _, state := range []string{"maximized", "full screen", "minimized"} {
		n.maximized, n.fullScreen, n.minimized = state == "maximized", state == "full screen", state == "minimized"
		st := captureWindowState(saved, n)
		st.Maximized, st.FullScreen = false, false
		if st != saved {
			t.Errorf("%s: captured %+v, want the normal bounds %+v", state, st, saved)
		}
	}
	n.maximized, n.fullScreen, n.minimized = false, false, false
	n.pixels = platform.Rect{}
	if st := captureWindowState(saved, n); st != saved {
		t.Errorf("without pixels: captured %+v, want %+v", st, saved)
	}
}

func TestFileDrop(t *testing.T) {
	w, fw := readyWindow(t, WindowOptions{})
	drops := make(chan *FileDropEvent, 1)
	w.OnFileDrop(func(e *FileDropEvent) { drops <- e })

	fw.Dropped = []string{"/tmp/a.txt", "/tmp/b"}
	page(fw, `{"t":"drop","x":10.4,"y":20}`)
	select {
	case e := <-drops:
		if len(e.Paths) != 2 || e.Paths[0] != "/tmp/a.txt" || e.X != 10 || e.Y != 20 {
			t.Errorf("drop = %+v", e)
		}
	case <-time.After(wait.Guard):
		t.Fatal("OnFileDrop was not called")
	}
	// about:blank is the app's own page: it gets the paths too.
	m := received(t, fw, func(m map[string]any) bool { return m["t"] == "event" && m["n"] == "mygo:file-drop" })
	if p := m["p"].(map[string]any); p["x"] != float64(10) || len(p["paths"].([]any)) != 2 {
		t.Errorf("page event = %v", m)
	}

	// A drop without files (text, or a page posting on its own) is ignored.
	page(fw, `{"t":"drop","x":1,"y":2}`)
	select {
	case e := <-drops:
		t.Errorf("unexpected drop %+v", e)
	case <-time.After(50 * time.Millisecond):
	}

	defer func() {
		if recover() == nil {
			t.Error("NewEvent accepted a reserved name")
		}
	}()
	NewEvent[int]("mygo:file-drop")
}

func TestWindowExtras(t *testing.T) {
	w, fw := testWindow(t, WindowOptions{SkipTaskbar: true, AutoHideMenuBar: true})
	if !fw.Opts.SkipTaskbar {
		t.Error("SkipTaskbar option not passed")
	}
	if !fw.Opts.AutoHideMenu {
		t.Error("AutoHideMenuBar option not passed")
	}
	for _, c := range []struct {
		p     ProgressBar
		state string
		value float64
	}{
		{ProgressBar{Value: 0.25}, "normal", 0.25},
		{ProgressBar{State: ProgressNormal}, "normal", 0},
		{ProgressBar{State: ProgressError, Value: 2}, "error", 1},
		{ProgressBar{State: ProgressIndeterminate}, "indeterminate", 0},
		{ProgressBar{Value: -1}, "", 0},
		{ProgressBar{State: ProgressNormal, Value: math.NaN()}, "normal", 0}, // 0 of 0 done
		{ProgressBar{Value: math.NaN()}, "", 0},
		{ProgressBar{}, "", 0},
	} {
		w.SetProgressBar(c.p)
		if st, v := onMainValue(func() string { return fw.Progress }), onMainValue(func() float64 { return fw.ProgressValue }); st != c.state || v != c.value {
			t.Errorf("SetProgressBar(%+v) = %q %v, want %q %v", c.p, st, v, c.state, c.value)
		}
	}
	w.FlashFrame(true)
	w.SetSkipTaskbar(false)
	w.SetVisibleOnAllWorkspaces(true)
	w.SetAutoHideMenuBar(true)
	if !onMainValue(func() bool { return fw.Flashing && !fw.SkipsTaskbar && fw.OnAllWorkspaces && fw.AutoHidesMenu }) {
		t.Error("window extras not applied")
	}
	w.SetAspectRatio(16.0 / 9.0)
	if v := onMainValue(func() float64 { return fw.AspectRatio }); v != 16.0/9.0 {
		t.Errorf("SetAspectRatio = %v, want %v", v, 16.0/9.0)
	}
	w.SetAspectRatio(0)
	if v := onMainValue(func() float64 { return fw.AspectRatio }); v != 0 {
		t.Errorf("SetAspectRatio(0) = %v, want 0", v)
	}
	for _, bad := range []float64{-1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("SetAspectRatio(%v) did not panic", bad)
				}
			}()
			w.SetAspectRatio(bad)
		}()
	}
	if err := w.SetIcon([]byte("not a png")); err == nil {
		t.Error("SetIcon accepted a bad image")
	}
}

func TestPrintToPDFOptions(t *testing.T) {
	w, fw := testWindow(t, WindowOptions{})
	pdf, err := w.Page().PrintToPDF(PDFOptions{})
	if err != nil || string(pdf) != "%PDF-1.4 fake" {
		t.Fatalf("PrintToPDF = %q, %v", pdf, err)
	}
	want := platform.PDFOptions{PageWidth: 8.5, PageHeight: 11, MarginTop: 0.4, MarginRight: 0.4, MarginBottom: 0.4, MarginLeft: 0.4}
	if got := onMainValue(func() platform.PDFOptions { return fw.PDF }); got != want {
		t.Errorf("defaults = %+v, want %+v", got, want)
	}
	w.Page().PrintToPDF(PDFOptions{PageSize: PageA4, Landscape: true, Margins: &Margins{}, Background: true})
	want = platform.PDFOptions{Landscape: true, PageWidth: 8.27, PageHeight: 11.69, Background: true}
	if got := onMainValue(func() platform.PDFOptions { return fw.PDF }); got != want {
		t.Errorf("options = %+v, want %+v", got, want)
	}
}

// After the event loop has stopped, PrintToPDF fails with
// errLoopStopped instead of waiting forever for a print that will
// never start.
func TestPrintToPDFAfterShutdown(t *testing.T) {
	w, _ := testWindow(t, WindowOptions{})
	loop.mu.Lock()
	loop.closed = true
	loop.mu.Unlock()
	defer func() {
		loop.mu.Lock()
		loop.closed = false
		loop.mu.Unlock()
	}()
	done := make(chan error, 1)
	go func() { _, err := w.Page().PrintToPDF(PDFOptions{}); done <- err }()
	if err := wait.For(t, "PrintToPDF to return", done); !errors.Is(err, errLoopStopped) {
		t.Errorf("PrintToPDF after shutdown = %v, want %v", err, errLoopStopped)
	}
}
