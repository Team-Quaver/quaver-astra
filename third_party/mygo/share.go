package mygo

import (
	"errors"
	"math"
	"net/url"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/internal/platform"
)

// ShareOptions is what Share and Window.Share offer: text, a link, files,
// or any of them together. At least one is required.
type ShareOptions struct {
	// Text is text to share, such as a message or a quote.
	Text string
	// URL is a link to share. It must be absolute, as
	// "https://example.com/post/1".
	URL string
	// Files are the files and folders to share, by path; a relative path
	// is resolved against the working directory. Each must exist.
	Files []string
	// Title names what is shared, as Windows's share window shows it at
	// its top. Empty is the name of the first file, else the URL, else the
	// text. macOS's picker and phones' sheets show no title.
	Title string
	// X and Y are where in the window's content the sheet comes from, in
	// DIPs from its top left, as the button that shares: macOS's picker and
	// an iPad's sheet point at it. Width and Height give that button's
	// size, for the sheet to point at its edge rather than into it. All
	// zero is the middle of the content on macOS. Windows and phones other
	// than iPads place the sheet themselves.
	X, Y, Width, Height float64
}

// Share shows the system's share sheet over the focused window, as
// Window.Share does for a window of the app's choosing: on phones the
// window in front, UIActivityViewController on iOS and the chooser of
// ACTION_SEND on Android. It returns once the sheet shows, or with why it
// could not; on a desktop with no window focused, ErrNoWindow.
func Share(o ShareOptions) error {
	needsApp("Share")
	if _, phone := device(); phone {
		return shareOnDevice(o)
	}
	w := FocusedWindow()
	if w == nil {
		return ErrNoWindow
	}
	return w.Share(o)
}

// ErrNoWindow is Share's error on a desktop with no window focused, which
// the sheet would show over: Window.Share names one.
var ErrNoWindow = errors.New("mygo: Share has no focused window to show the sheet over")

// shareOnDevice shows a phone's share sheet.
func shareOnDevice(o ShareOptions) error {
	ch := make(chan error, 1)
	if !postMain(func() {
		d, ok := device()
		if !ok {
			deliver(ch, error(errors.ErrUnsupported))
			return
		}
		x, y := o.X, o.Y
		if o.Width > 0 || o.Height > 0 {
			x, y = x+o.Width/2, y+o.Height/2
		}
		d.Share(platform.ShareRequest{Text: o.Text, URL: o.URL, Paths: o.Files, X: x, Y: y}, func(err error) { deliver(ch, err) })
	}) {
		return errLoopStopped
	}
	return await(ch)
}

// Share shows the system's share sheet for the window, which offers the
// apps and services that can take what opts holds: Mail, Messages,
// AirDrop and Notes on macOS (NSSharingServicePicker), Nearby Share,
// Mail and the apps that are share targets on Windows (the share window
// of DataTransferManager), and the phones' sheets, as Share. It returns
// once the sheet shows, or with why it could not; the user then picks
// where to share or dismisses it, which the system does not tell the app
// on Windows, so neither does Share.
//
//	b := shareButton.Bounds()
//	err := win.Share(mygo.ShareOptions{
//		URL: "https://example.com/post/1",
//		X:   b.X, Y: b.Y, Width: b.Width, Height: b.Height,
//	})
//	if errors.Is(err, errors.ErrUnsupported) {
//		// Linux has no share sheet: copy the link instead.
//	}
//
// Linux desktops and browsers have no share sheet: there Share fails with
// an error that errors.Is(err, errors.ErrUnsupported) holds for. The window
// must be showing. Share may be called from any goroutine.
func (w *Window) Share(opts ShareOptions) error {
	if _, phone := device(); phone {
		return shareOnDevice(opts)
	}
	items, err := shareItems(opts)
	if err != nil {
		return err
	}
	ch := make(chan error, 1)
	shown := false
	w.do(func(n platform.Window) {
		shown = true
		s, ok := n.(platform.Sharer)
		if !ok {
			deliver(ch, platform.ErrUnsupported)
			return
		}
		r := func(v float64) int { return int(math.Round(v)) }
		anchor := platform.Rect{X: r(opts.X), Y: r(opts.Y), Width: r(opts.Width), Height: r(opts.Height)}
		switch {
		case anchor == (platform.Rect{}):
			c := n.ContentBounds()
			anchor = platform.Rect{X: c.Width / 2, Y: c.Height / 2, Width: 1, Height: 1}
		case anchor.Width <= 0 || anchor.Height <= 0:
			anchor.Width, anchor.Height = max(anchor.Width, 1), max(anchor.Height, 1)
		}
		s.Share(items, anchor, func(err error) { deliver(ch, err) })
	})
	if !shown {
		return errDestroyed
	}
	return await(ch)
}

// shareItems validates opts and returns what the backend shares, with
// absolute paths and the default title.
func shareItems(opts ShareOptions) (*platform.ShareItems, error) {
	if opts.Text == "" && opts.URL == "" && len(opts.Files) == 0 {
		return nil, errors.New("mygo: Share needs text, a URL or files")
	}
	items := &platform.ShareItems{Title: opts.Title, Text: opts.Text, URL: opts.URL}
	if opts.URL != "" {
		if u, err := url.Parse(opts.URL); err != nil || !u.IsAbs() {
			return nil, errors.New("mygo: Share needs an absolute URL, got " + opts.URL)
		}
	}
	for _, f := range opts.Files {
		abs, err := itemPath("share", f)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(abs); err != nil {
			return nil, err
		}
		items.Files = append(items.Files, abs)
	}
	if items.Title == "" {
		switch {
		case len(items.Files) > 0:
			items.Title = filepath.Base(items.Files[0])
		case items.URL != "":
			items.Title = items.URL
		default:
			items.Title = items.Text
		}
	}
	return items, nil
}
