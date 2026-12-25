//go:build !mygo_noinspector

package automation

import (
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/automationdiscovery"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

const desktop = runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows"

// Attach before any ready callback can open a window. A process that
// never runs the app leaves neither a socket nor a discovery record.
func init() {
	if !desktop && runtime.GOOS != "android" && os.Getenv("MYGO_AUTOMATION") == "" {
		return
	}
	a := newApp()
	surface.Automate = a.attached
	surface.TrayAutomate = a.trayAdded
	mygo.App.WhenReady(func() {
		// Listen on the next turn so the app's own WhenReady callbacks
		// finish creating initial windows before clients can connect.
		mygo.App.WhenReady(func() {
			// Read the address after main's checks. Android's host also
			// sets the environment only after the library loads.
			if path := os.Getenv("MYGO_AUTOMATION"); path != "" || desktop {
				a.listen(path)
			}
		})
	})
}

func newApp() *app {
	return &app{targets: map[*mygo.Window]target{}}
}

// listen serves an explicit socket, or advertises a desktop instance.
func (a *app) listen(path string) bool {
	var l net.Listener
	var err error
	if desktop && path == "" {
		l, err = a.discover()
	} else {
		l, err = listen(path)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "mygo: automation:", err)
		return false
	}
	mygo.App.OnQuit(func() { l.Close() })
	go serve(l, a)
	return true
}

// app drives the running app's windows.
type app struct {
	identity automationdiscovery.Identity
	// targets are the windows of native UI, by window. Main thread only.
	targets map[*mygo.Window]target
	// trays are the active tray icons, in creation order. Main thread only.
	trays []*tray
}

type tray struct {
	automation surface.TrayAutomation
}

// trayAdded registers a tray created after the automation plugin was linked.
// It is called on the main thread and returns the removal callback used by
// mygo.Tray.Destroy.
func (a *app) trayAdded(t surface.TrayAutomation) func() {
	entry := &tray{automation: t}
	a.trays = append(a.trays, entry)
	return func() {
		for i, current := range a.trays {
			if current == entry {
				a.trays = append(a.trays[:i], a.trays[i+1:]...)
				return
			}
		}
	}
}

// target is a window of native UI: its connection to its content, and
// the content.
type target struct {
	conn    *surface.Conn
	content surface.Automated
}

func wrapFailed(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*Error](err); ok {
		return err
	}
	return errorf(codeFailed, "%v", err)
}

// attached takes a window's content as it attaches (surface.Automate).
// Main thread only.
func (a *app) attached(conn *surface.Conn, content surface.Automated) {
	for w := range a.targets {
		if w.IsDestroyed() {
			delete(a.targets, w)
		}
	}
	if w, ok := conn.Window.(*mygo.Window); ok {
		a.targets[w] = target{conn, content}
		// A closed window's content goes, with what it showed (#1281).
		w.OnClosed(func() { delete(a.targets, w) })
	}
}

var errQuit = errors.New("the app quit")

// onMain runs fn on the main thread unless the app has quit.
func (a *app) onMain(fn func()) error {
	ran := false
	mygo.RunOnMain(func() {
		fn()
		ran = true
	})
	if !ran {
		return errQuit
	}
	return nil
}

// window returns the window of the ID, or for 0 the focused window, else
// the first.
func (a *app) window(id int) (*mygo.Window, error) {
	if id != 0 {
		if w := mygo.WindowByID(id); w != nil && !w.IsDestroyed() {
			return w, nil
		}
		return nil, errorf(codeNoWindow, "no window %d", id)
	}
	if w := mygo.FocusedWindow(); w != nil {
		return w, nil
	}
	if ws := mygo.Windows(); len(ws) > 0 {
		return ws[0], nil
	}
	return nil, errorf(codeNoWindow, "the app has no window")
}

// content runs fn on the main thread with the target of a window of
// native UI.
func (a *app) content(id int, fn func(w *mygo.Window, t target) error) error {
	w, err := a.window(id)
	if err != nil {
		return err
	}
	var ferr error
	if err := a.onMain(func() {
		t, ok := a.targets[w]
		switch {
		case w.IsDestroyed():
			ferr = errorf(codeNoWindow, "window %d closed", w.ID())
		case !ok:
			ferr = errorf(codeUnsupported, "window %d shows a web page: use eval", w.ID())
		default:
			ferr = fn(w, t)
		}
	}); err != nil {
		return err
	}
	return ferr
}

// instance answers without the UI thread, even if that thread is busy.
func (a *app) instance() automationdiscovery.Identity { return a.identity }

func (a *app) windows() ([]windowInfo, error) {
	var out []windowInfo
	err := a.onMain(func() {
		for _, w := range mygo.Windows() {
			if w.IsDestroyed() {
				continue
			}
			info := windowInfo{
				ID: w.ID(), Title: w.Title(), Kind: "page",
				Bounds: rectOf(w.Bounds()), ContentBounds: rectOf(w.ContentBounds()),
				Focused: w.IsFocused(), Visible: w.IsVisible(),
			}
			if _, ok := a.targets[w]; ok {
				info.Kind = "content"
			} else if p := w.Page(); p != nil {
				info.URL = p.URL()
			}
			out = append(out, info)
		}
	})
	return out, err
}

func (a *app) traysList() ([]trayInfo, error) {
	var out []trayInfo
	err := a.onMain(func() {
		for i, t := range a.trays {
			out = append(out, trayInfoOf(i, t.automation))
		}
	})
	return out, wrapFailed(err)
}

func (a *app) trayMenu(p trayParams) (trayMenuResult, error) {
	var out trayMenuResult
	var ferr error
	err := a.onMain(func() {
		t, index, findErr := a.findTray(p)
		if findErr != nil {
			ferr = findErr
			return
		}
		out.Tray = trayInfoOf(index, t.automation)
		var m *platform.Menu
		if t.automation.Menu != nil {
			m = t.automation.Menu()
		}
		if m == nil {
			ferr = errorf(codeNoTrayMenu, "tray %d has no menu", index)
			return
		}
		out.Items = trayMenuItems(m.Items)
	})
	if err != nil {
		return out, wrapFailed(err)
	}
	return out, wrapFailed(ferr)
}

func (a *app) trayInvoke(p trayParams) error {
	var ferr error
	err := a.onMain(func() {
		t, _, findErr := a.findTray(p)
		if findErr != nil {
			ferr = findErr
			return
		}
		if len(p.Path) == 0 && p.Action != "menu" {
			if p.Action != "" && p.Action != "click" && p.Action != "icon" {
				ferr = errorf(codeInvalid, "tray action %q is not click or menu", p.Action)
				return
			}
			if t.automation.Click == nil {
				ferr = errors.New("the tray has no click handler")
			} else {
				ferr = t.automation.Click()
			}
			return
		}
		var m *platform.Menu
		if t.automation.Menu != nil {
			m = t.automation.Menu()
		}
		if m == nil {
			ferr = errorf(codeNoTrayMenu, "the tray has no menu")
			return
		}
		item := findTrayMenuItem(m, p.Path)
		if item == nil {
			ferr = errorf(codeNoTrayItem, "the tray has no menu item %q", strings.Join(p.Path, "/"))
			return
		}
		if t.automation.Invoke == nil {
			ferr = errors.New("the tray cannot invoke menu items")
		} else {
			ferr = t.automation.Invoke(item.ID)
		}
	})
	if err != nil {
		return wrapFailed(err)
	}
	return wrapFailed(ferr)
}

func (a *app) findTray(p trayParams) (*tray, int, error) {
	if len(a.trays) == 0 {
		return nil, 0, errorf(codeNoTray, "the app has no active trays")
	}
	selector := p.traySelector()
	if selector.kind == traySelectorInvalid {
		return nil, 0, errorf(codeInvalid, "tray must be an index or string selector")
	}
	if selector.kind == traySelectorNone {
		if len(a.trays) != 1 {
			return nil, 0, errorf(codeInvalid, "select a tray by index, id, title or tooltip")
		}
		return a.trays[0], 0, nil
	}
	matched := -1
	for i, t := range a.trays {
		match := false
		switch selector.kind {
		case traySelectorIndex:
			match = i == selector.index
		case traySelectorID:
			match = t.automation.ID() == selector.value
		case traySelectorTitle:
			match = t.automation.Title() == selector.value
		case traySelectorToolTip:
			match = t.automation.ToolTip() == selector.value
		case traySelectorValue:
			match = t.automation.ID() == selector.value || t.automation.Title() == selector.value || t.automation.ToolTip() == selector.value
		}
		if match {
			if matched >= 0 {
				return nil, 0, errorf(codeInvalid, "the tray selector matches multiple trays; use index")
			}
			matched = i
		}
	}
	if matched >= 0 {
		return a.trays[matched], matched, nil
	}
	return nil, 0, errorf(codeNoTray, "no active tray matches the selector")
}

func trayInfoOf(index int, t surface.TrayAutomation) trayInfo {
	var m *platform.Menu
	if t.Menu != nil {
		m = t.Menu()
	}
	hasClick := t.HasClick != nil && t.HasClick()
	var id, title, toolTip string
	if t.ID != nil {
		id = t.ID()
	}
	if t.Title != nil {
		title = t.Title()
	}
	if t.ToolTip != nil {
		toolTip = t.ToolTip()
	}
	return trayInfo{Index: index, ID: id, Title: title, ToolTip: toolTip, HasMenu: m != nil, HasClick: hasClick}
}

func findTrayMenuItem(m *platform.Menu, path []string) *platform.MenuItem {
	if m == nil || len(path) == 0 {
		return nil
	}
	enabled, disabled := findTrayMenuItems(m, path)
	if enabled != nil {
		return enabled
	}
	return disabled
}

func findTrayMenuItems(m *platform.Menu, path []string) (enabled, disabled *platform.MenuItem) {
	if m == nil || len(path) == 0 {
		return nil, nil
	}
	for _, item := range m.Items {
		if item == nil || item.Label != path[0] {
			continue
		}
		if len(path) == 1 {
			if item.Type == platform.MenuItemSeparator || item.Type == platform.MenuItemSubmenu || item.Submenu != nil {
				continue
			}
			if item.Enabled {
				return item, disabled
			}
			if disabled == nil {
				disabled = item
			}
			continue
		}
		if item.Submenu == nil {
			continue
		}
		childEnabled, childDisabled := findTrayMenuItems(item.Submenu, path[1:])
		if item.Enabled {
			if childEnabled != nil {
				return childEnabled, disabled
			}
			if disabled == nil {
				disabled = childDisabled
			}
		} else if childEnabled != nil || childDisabled != nil {
			if disabled == nil {
				disabled = item
			}
		}
	}
	return nil, disabled
}

func rectOf(r mygo.Rectangle) rect {
	return rect{float64(r.X), float64(r.Y), float64(r.Width), float64(r.Height)}
}

// tree reads the elements the window shows: in a window out of sight, of
// the frame waiting to build (Automated.Settle), built first.
func (a *app) tree(id int) (window int, tree *platform.AccessTree, keys map[uint64]any, err error) {
	err = a.content(id, func(w *mygo.Window, t target) error {
		window = w.ID()
		t.content.Settle()
		tree, keys = t.content.AutomationTree()
		return nil
	})
	return window, tree, keys, err
}

// act gives the content an action of assistive technology, as the
// backend gives it those of the system's. In a window out of sight, the
// frame that takes it builds at once (Automated.Settle).
func (a *app) act(id int, ev platform.SurfaceEvent, key []byte) error {
	return a.content(id, func(w *mygo.Window, t target) error {
		t.content.Settle()
		tree, keys := t.content.AutomationTree()
		if err := resolveAction(&ev, key, tree, keys); err != nil {
			return err
		}
		for _, n := range tree.Nodes {
			if n.ID == ev.ID {
				t.conn.Event(ev)
				t.content.Settle()
				return nil
			}
		}
		return errorf(codeNoElement, "window %d shows no element %d", w.ID(), ev.ID)
	})
}

// input gives the content events, as the backend gives it the system's,
// and in a window out of sight builds the frame that takes them.
func (a *app) input(id int, evs []platform.SurfaceEvent) error {
	return a.content(id, func(w *mygo.Window, t target) error {
		for _, ev := range evs {
			t.conn.Event(ev)
		}
		t.content.Settle()
		return nil
	})
}

func (a *app) menu(id int, path []string) error {
	w, err := a.window(id)
	if err != nil {
		return err
	}
	var merr error
	if err := a.onMain(func() { merr = chooseMenuItem(w, path) }); err != nil {
		return err
	}
	if merr != nil {
		if _, ok := errors.AsType[*Error](merr); !ok {
			merr = errorf(codeFailed, "%v", merr)
		}
	}
	return merr
}

func (a *app) capture(id int) ([]byte, error) {
	w, err := a.window(id)
	if err != nil {
		return nil, err
	}
	b, err := w.CapturePage()
	if err != nil {
		return nil, errorf(codeFailed, "%v", err)
	}
	return b, nil
}

func (a *app) eval(id int, script string) (any, error) {
	w, err := a.window(id)
	if err != nil {
		return nil, err
	}
	p := w.Page()
	if p == nil {
		return nil, errorf(codeUnsupported, "window %d shows native UI, not a web page: use tree", w.ID())
	}
	v, err := p.Eval(script)
	if err != nil {
		return nil, errorf(codeFailed, "%v", err)
	}
	return v, nil
}

// pollEvery is how often idle asks whether the window settled.
const pollEvery = 5 * time.Millisecond

// idle returns once the window has drawn the frames it asked for: for a
// window of native UI, once its content asks for no frame (as
// ui.Tester.FramePending tells); for a page, once it has loaded and
// answered a script.
func (a *app) idle(id int, timeout time.Duration) error {
	w, err := a.window(id)
	if err != nil {
		return err
	}
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	for {
		pending := false
		err := a.content(id, func(_ *mygo.Window, t target) error {
			t.content.Settle()
			pending = t.content.FramePending()
			return nil
		})
		var e *Error
		if errors.As(err, &e) && e.Code == codeUnsupported {
			// A page.
			p := w.Page()
			if p == nil {
				return errorf(codeNoWindow, "window %d closed", w.ID())
			}
			pending = p.IsLoading()
			if !pending {
				if _, err := p.Eval("true"); err != nil {
					return errorf(codeFailed, "%v", err)
				}
			}
		} else if err != nil {
			return err
		}
		if !pending {
			return nil
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			return errorf(codeTimeout, "window %d still draws after %v", w.ID(), timeout)
		}
		time.Sleep(pollEvery)
	}
}
