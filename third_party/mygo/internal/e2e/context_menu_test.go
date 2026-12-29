//go:build !js

package e2e

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/protocol"
)

const contextMenuPage = `<!doctype html><body style="margin:0;font:16px sans-serif">
<a id=link href="https://example.com/doc" style="position:absolute;left:0;top:0;width:200px;height:40px;display:block">Example link</a>
<input id=field value="hello" style="position:absolute;left:0;top:100px;width:200px;height:30px">
<p id=text style="position:absolute;left:0;top:180px;margin:0;font-size:24px">Some text</p>
</body>`

// contextMenuSeen is what a test's listener heard of a context menu.
type contextMenuSeen struct {
	link, linkText, selection string
	editable                  bool
	ids                       []string
}

func menuIDs(m *mygo.Menu) []string {
	var ids []string
	for _, it := range m.Items() {
		ids = append(ids, it.ID)
	}
	return ids
}

// A page's context menu tells its listeners what was right-clicked, and
// shows the menu they make of the web view's: without the items they
// removed, with those they renamed doing what they do, and with those
// they added, whose Click runs as one is chosen. PreventDefault shows
// none.
func TestPageContextMenu(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{Title: "Context menu", Width: 400, Height: 300})
	if !pageMenusHooked {
		t.Skip("right-clicking a page is not hooked here")
	}
	w.Page().LoadHTML(contextMenuPage, "")
	waitFor(t, w, "document.readyState === 'complete' && window.mygo")

	seen := make(chan contextMenuSeen, 4)
	clicked := make(chan *mygo.Window, 4)
	off := w.Page().OnContextMenu(func(e *mygo.ContextMenuEvent) {
		seen <- contextMenuSeen{e.LinkURL, e.LinkText, e.SelectionText, e.Editable, menuIDs(e.Menu)}
		e.Menu.Remove(mygo.ContextMenuReload, mygo.ContextMenuBack, mygo.ContextMenuForward, mygo.ContextMenuInspect)
		if it := e.Menu.ItemByID(mygo.ContextMenuSelectAll); it != nil {
			it.SetLabel("Select Everything")
		}
		e.Menu.Append(mygo.Separator(), &mygo.MenuItem{Label: "Open in Browser", Click: func(_ *mygo.MenuItem, w *mygo.Window) {
			clicked <- w
		}})
	})
	open := func(what string, x, y float64) (contextMenuSeen, []string) {
		t.Helper()
		if !rightClickPage(w, x, y) {
			t.Fatalf("%s: right-clicking the page failed", what)
		}
		var got contextMenuSeen
		select {
		case got = <-seen:
		case <-time.After(wait.Guard):
			t.Fatalf("%s: the listener never heard of the menu", what)
		}
		var labels []string
		wait.Until(t, what+": the menu shown", func() bool {
			var shown bool
			labels, shown = pageMenu()
			return shown
		})
		t.Logf("%s: %+v, shown %q", what, got, labels)
		return got, labels
	}

	got, labels := open("the link", 20, 20)
	if got.link != "https://example.com/doc" || got.linkText != "Example link" || got.editable {
		t.Errorf("the link: heard %+v", got)
	}
	if !slices.Contains(got.ids, mygo.ContextMenuCopyLink) {
		t.Errorf("the link: the web view's items %q have no %q", got.ids, mygo.ContextMenuCopyLink)
	}
	if !slices.Contains(labels, "Open in Browser") || slices.Contains(labels, "Reload") {
		t.Errorf("the link: the menu shows %q", labels)
	}
	if !choosePageMenuItem("Open in Browser") {
		t.Fatalf("the link: no item Open in Browser in %q", labels)
	}
	select {
	case cw := <-clicked:
		if cw != w {
			t.Errorf("Click got window %v, want the page's", cw)
		}
	case <-time.After(wait.Guard):
		t.Fatal("the app's item was chosen, and its Click never ran")
	}
	wait.Until(t, "the menu closed", func() bool { _, shown := pageMenu(); return !shown })

	got, _ = open("the field", 50, 115)
	if !got.editable || got.link != "" {
		t.Errorf("the field: heard %+v", got)
	}
	if !slices.Contains(got.ids, mygo.ContextMenuPaste) {
		t.Errorf("the field: the web view's items %q have no %q", got.ids, mygo.ContextMenuPaste)
	}
	// The web view's item, renamed, still does what it does. WebKit on
	// macOS has no Select All there.
	if slices.Contains(got.ids, mygo.ContextMenuSelectAll) {
		mustEval(t, w, "field.setSelectionRange(5, 5), true")
		if !choosePageMenuItem("Select Everything") {
			t.Fatal("the field: no item Select Everything")
		}
		waitFor(t, w, "field.selectionStart === 0 && field.selectionEnd === 5")
	} else {
		dismissPageMenu()
	}
	wait.Until(t, "the menu closed", func() bool { _, shown := pageMenu(); return !shown })

	// Pressing outside the field the menu focused would clear a selection
	// made while it has the focus.
	mustEval(t, w, `document.activeElement.blur(), getSelection().selectAllChildren(document.getElementById("text")), true`)
	got, _ = open("the selection", 30, 192)
	if got.selection != "Some text" || got.editable {
		t.Errorf("the selection: heard %+v", got)
	}
	if !slices.Contains(got.ids, mygo.ContextMenuCopy) {
		t.Errorf("the selection: the web view's items %q have no %q", got.ids, mygo.ContextMenuCopy)
	}
	dismissPageMenu()
	off()

	w.Page().OnContextMenu(func(e *mygo.ContextMenuEvent) {
		seen <- contextMenuSeen{link: e.LinkURL}
		e.PreventDefault()
	})
	wait.Until(t, "the menu closed", func() bool { _, shown := pageMenu(); return !shown })
	if !rightClickPage(w, 20, 20) {
		t.Fatal("right-clicking the page failed")
	}
	select {
	case <-seen:
	case <-time.After(wait.Guard):
		t.Fatal("the listener that prevents the menu never heard of it")
	}
	// A menu would show at once, as the listener returns.
	for range 10 {
		if labels, shown := pageMenu(); shown {
			dismissPageMenu()
			t.Fatalf("PreventDefault: a menu shows %q", labels)
		}
		time.Sleep(30 * time.Millisecond)
	}
}

// A page whose own contextmenu handler cancels the event shows no menu,
// and its listeners hear of none.
func TestPageContextMenuCancelled(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{Title: "Cancelled context menu", Width: 400, Height: 300})
	if !pageMenusHooked {
		t.Skip("right-clicking a page is not hooked here")
	}
	w.Page().LoadHTML(contextMenuPage+`<script>addEventListener("contextmenu", (e) => { e.preventDefault(); window.cancelled = (window.cancelled || 0) + 1 })</script>`, "")
	waitFor(t, w, "document.readyState === 'complete' && window.mygo")
	heard := make(chan bool, 1)
	w.Page().OnContextMenu(func(*mygo.ContextMenuEvent) { heard <- true })
	if !rightClickPage(w, 20, 20) {
		t.Fatal("right-clicking the page failed")
	}
	waitFor(t, w, "window.cancelled === 1")
	select {
	case <-heard:
		t.Error("the listener heard of a menu the page cancelled")
	case <-time.After(300 * time.Millisecond):
	}
	if labels, shown := pageMenu(); shown {
		dismissPageMenu()
		t.Errorf("a menu shows %q", labels)
	}
}

// The items of the web view's own menu that download save an image and a
// linked file, from a server and from the app itself, whose URLs WebKit
// cannot download. On macOS all of them did nothing, as WebKit cancels a
// download of its menu that no delegate takes.
func TestPageContextMenuDownload(t *testing.T) {
	if !pageMenusHooked || !pageMenusDownload {
		t.Skip("no page's menu that downloads is hooked here")
	}
	const picture = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="80"><rect width="100" height="80" fill="red"/></svg>`
	mux := http.NewServeMux()
	for path, f := range map[string]struct{ mime, content string }{
		"/": {"text/html", `<!doctype html><title>menu downloads</title><body style="margin:0">
<img src="picture.svg" style="position:absolute;left:0;top:0;width:100px;height:80px">
<a href="notes.txt" style="position:absolute;left:0;top:100px;width:200px;height:40px;display:block">Notes</a>`},
		"/picture.svg": {"image/svg+xml", picture},
		"/notes.txt":   {"text/plain", "linked notes"},
	} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", f.mime)
			io.WriteString(w, f.content)
		})
	}
	const scheme = "menudownloads"
	if err := protocol.Handle(scheme, mux); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { protocol.Unhandle(scheme) })
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	for _, base := range []string{server.URL, scheme + "://localhost"} {
		w := newWindow(t, mygo.WindowOptions{Title: "Menu downloads", Width: 300, Height: 200})
		if err := w.Page().LoadURL(base + "/"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, w, "document.title === 'menu downloads' && document.readyState === 'complete'")
		dir := t.TempDir()
		w.Page().OnWillDownload(func(e *mygo.DownloadEvent) { e.Path = filepath.Join(dir, e.SuggestedName) })
		done := make(chan *mygo.Download, 1)
		w.Page().OnDownloadDone(func(d *mygo.Download) { done <- d })
		var id string // of the item to choose
		w.Page().OnContextMenu(func(e *mygo.ContextMenuEvent) {
			if it := e.Menu.ItemByID(id); it != nil {
				it.SetLabel("Save It") // WebKitGTK tells no label of its items
			} else {
				t.Errorf("%s: the menu has %q, not %s", base, menuIDs(e.Menu), id)
			}
		})
		for _, c := range []struct {
			id            string
			x, y          float64
			name, content string
		}{
			{mygo.ContextMenuDownloadImage, 50, 40, "picture.svg", picture},
			{mygo.ContextMenuDownloadLink, 20, 110, "notes.txt", "linked notes"},
		} {
			mygo.RunOnMain(func() { id = c.id })
			if !rightClickPage(w, c.x, c.y) {
				t.Fatal("right-clicking the page failed")
			}
			wait.Until(t, "the menu shown", func() bool { _, shown := pageMenu(); return shown })
			if !choosePageMenuItem("Save It") {
				dismissPageMenu()
				t.Fatalf("%s/%s: no item to choose", base, c.name)
			}
			select {
			case d := <-done:
				if b, err := os.ReadFile(d.Path); d.Err != nil || filepath.Base(d.Path) != c.name || string(b) != c.content {
					t.Errorf("%s/%s: saved %q as %s: %v, %v", base, c.name, b, d.Path, d.Err, err)
				}
			case <-time.After(wait.Guard):
				t.Fatalf("%s/%s: %s downloaded nothing", base, c.name, c.id)
			}
			wait.Until(t, "the menu closed", func() bool { _, shown := pageMenu(); return !shown })
		}
	}
}
