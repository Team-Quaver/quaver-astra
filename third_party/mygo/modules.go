package mygo

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/accelerator"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/transfer"
)

var errLoopStopped = errors.New("mygo: the event loop has stopped")

// ShellModule integrates with the desktop environment.
type ShellModule struct{}

// Shell opens URLs and files with the default applications.
var Shell ShellModule

// OpenExternal opens a URL with the default application, e.g. a web page
// in the default browser.
func (ShellModule) OpenExternal(url string) error {
	needsApp("Shell.OpenExternal")
	return onMainValue(func() error { return backend().Shell().OpenExternal(url) })
}

// OpenPath opens a file or directory with the default application.
func (ShellModule) OpenPath(path string) error {
	needsApp("Shell.OpenPath")
	return onMainValue(func() error { return backend().Shell().OpenPath(path) })
}

// Desktop backends keep the file manager out of Shell so an app that
// never reveals an item links none of it. The fake desktop, phones and
// browsers implement it on the shell itself.
func fileManager() platform.FileManager {
	if m, ok := backend().Shell().(platform.FileManager); ok {
		return m
	}
	return systemFileManager()
}

// ShowItemInFolder asks the file manager to select a file or directory.
// Use [ShellModule.RevealItem] to learn of errors.
func (ShellModule) ShowItemInFolder(path string) {
	needsApp("Shell.ShowItemInFolder")
	if _, err := itemPath("show", path); err != nil {
		return
	}
	onMain(func() { fileManager().ShowItemInFolder(path) })
}

// itemPath returns the absolute path of the item to op. An empty path names
// none, though filepath.Abs makes the working directory of it, and a C
// string ends at a NUL, where the path would name another item.
func itemPath(op, path string) (string, error) {
	if path == "" || strings.IndexByte(path, 0) >= 0 {
		return "", &os.PathError{Op: op, Path: path, Err: os.ErrInvalid}
	}
	return filepath.Abs(path)
}

// RevealItem asks the file manager to select the file or directory at path
// in its parent folder. A relative path is relative to the working directory.
// On Linux, if the file manager does not support selection, it opens the
// parent folder instead. Phones and browsers return [errors.ErrUnsupported].
//
// A nil error means the system accepted the request. The file manager may
// still be opening its window when RevealItem returns.
func (ShellModule) RevealItem(path string) error {
	needsApp("Shell.RevealItem")
	abs, err := itemPath("reveal", path)
	if err != nil {
		return err
	}
	return nativeCall(func(done func(nativeResult)) {
		finish := func(err error) { done(nativeResult{err: err}) }
		m := fileManager()
		if runtime.GOOS != "darwin" && runtime.GOOS != "windows" && runtime.GOOS != "linux" {
			m.RevealItem(abs, finish)
			return
		}
		// A file manager can accept a request for a missing item. Check
		// the item itself, even when it is a symlink. A network share
		// can be slow, so keep the lookup off the main thread.
		go func() {
			_, err := os.Lstat(abs)
			postMain(func() {
				if nativeCalls.stopped {
					return // quitting already answered the call
				}
				if err != nil {
					finish(err)
					return
				}
				m.RevealItem(abs, finish)
			})
		}()
	}).err
}

// TrashItem moves a file or directory to the trash, the recycle bin on
// Windows. A relative path is relative to the working directory, and an
// empty one is an error. It fails, and leaves the item where it is, when
// the item cannot go to the trash and would be deleted permanently instead:
// on Windows one too big for the recycle bin, or on a drive without one, as
// network shares are. In the rare case Windows deletes it for good all the
// same, TrashItem fails and says it was deleted.
func (ShellModule) TrashItem(path string) error {
	needsApp("Shell.TrashItem")
	abs, err := itemPath("trash", path)
	if err != nil {
		return err
	}
	return onMainValue(func() error { return backend().Shell().TrashItem(abs) })
}

// TrashItemResult moves a file or directory to the trash and returns the
// path where it landed inside the trash directory, so an app can put it
// back exactly. A relative path is relative to the working directory, and
// an empty one is an error.
//
// It is supported on macOS, Windows and Linux; in browsers it returns
// ("", ErrUnsupported).
//
// The returned path is where the system left the item, which may not be
// the same name as the input: the trash renames an item that collides
// with one already there (Finder: "foo.txt" -> "foo 2.txt"; Windows: a
// $R file of the recycle bin; Linux: the name GIO picked in the trash's
// files directory).
func (ShellModule) TrashItemResult(path string) (string, error) {
	needsApp("Shell.TrashItemResult")
	abs, err := itemPath("trash", path)
	if err != nil {
		return "", err
	}
	var trashPath string
	err = onMainValue(func() error {
		trashPath, err = backend().Shell().TrashItemResult(abs)
		return err
	})
	return trashPath, err
}

// PreviewItem shows the item at path in the Quick Look panel, the preview
// Finder opens with the space bar. A relative path is relative to the
// working directory.
//
// It is supported on macOS only; all other platforms return ErrUnsupported.
func (ShellModule) PreviewItem(path string) error {
	needsApp("Shell.PreviewItem")
	abs, err := itemPath("preview", path)
	if err != nil {
		return err
	}
	return onMainValue(func() error { return backend().Shell().PreviewItem(abs) })
}

// FileIcon returns the icon the file manager shows for a file, a folder or
// an application, as a PNG image of size by size pixels: pass the size in
// DIPs times the display's scale factor for a sharp icon. On Windows path
// may also name a shell item, such as an app of the Start menu by its
// shell:AppsFolder\<AppUserModelID> path; on Linux, the icon of a desktop
// entry (.desktop) is its application's, from the icon theme. It fails
// in browsers.
func (ShellModule) FileIcon(path string, size int) ([]byte, error) {
	needsApp("Shell.FileIcon")
	if size <= 0 {
		return nil, errors.New("mygo: Shell.FileIcon: size must be positive")
	}
	var png []byte
	err := onMainValue(func() (err error) {
		png, err = backend().Shell().FileIcon(path, size)
		return err
	})
	return png, err
}

// TypeIcon returns the icon the file manager shows for files with the
// extension ext, such as "pdf" or ".pdf", as a PNG image of size by size
// pixels, as FileIcon does, though no such file needs to exist: the icon
// of an attachment not yet downloaded. It fails in browsers.
func (ShellModule) TypeIcon(ext string, size int) ([]byte, error) {
	needsApp("Shell.TypeIcon")
	if size <= 0 {
		return nil, errors.New("mygo: Shell.TypeIcon: size must be positive")
	}
	ext = strings.TrimPrefix(ext, ".")
	var png []byte
	err := onMainValue(func() (err error) {
		png, err = backend().Shell().TypeIcon(ext, size)
		return err
	})
	return png, err
}

// InstalledApp is an application installed on the computer, which
// Shell.InstalledApps lists.
type InstalledApp struct {
	// Name is the name the system shows for it, in the user's language.
	Name string
	// ID identifies it: its bundle identifier on macOS (or its path for a
	// bundle without one), its AppUserModelID on Windows (for a desktop
	// app without one, its path under a known folder), and its desktop
	// file ID on Linux, such as org.gnome.Nautilus.desktop.
	ID string
	// Path is where it is: its .app bundle on macOS, its item of the
	// Applications folder on Windows (shell:AppsFolder\<ID>), and its
	// desktop entry on Linux. Shell.FileIcon draws its icon.
	Path string
}

// InstalledApps lists the applications installed on the computer, sorted
// by name, as a launcher shows them:
//
//   - macOS: the .app bundles in /Applications, /System/Applications,
//     ~/Applications and CoreServices' Applications, and in their
//     folders (Utilities), plus Finder.
//   - Windows: the Start menu's All apps, desktop and packaged apps
//     alike (the shell's Applications folder).
//   - Linux: the applications of the desktop entries menus show.
//
// It reads the disk: call it from a goroutine of its own, which it does not
// block the main thread from. Browsers return an error.
func (ShellModule) InstalledApps() ([]InstalledApp, error) {
	needsApp("Shell.InstalledApps")
	if !isMainThread() {
		App.waitReady()
	}
	found, err := backend().Applications()
	if err != nil {
		return nil, err
	}
	apps := make([]InstalledApp, len(found))
	for i, a := range found {
		apps[i] = InstalledApp(a)
	}
	slices.SortStableFunc(apps, func(a, b InstalledApp) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Path, b.Path))
	})
	return apps, nil
}

// LaunchApp starts an application of InstalledApps, or brings it to the
// front if it runs. See LaunchAppWithOptions to pass arguments.
func (ShellModule) LaunchApp(app InstalledApp) error {
	needsApp("Shell.LaunchApp")
	if app.Path == "" {
		return errors.New("mygo: Shell.LaunchApp: the app has no path")
	}
	return onMainValue(func() error { return backend().Shell().OpenApplication(app.Path) })
}

// LaunchOptions configures a new process started by Shell.
type LaunchOptions struct {
	// Args are the arguments after the executable name, passed without
	// shell expansion. Each entry is one argument, even an empty string.
	Args []string
	// Env is the environment as KEY=value pairs. The last value of a key
	// wins. A nil slice inherits the current environment. An empty slice
	// inherits nothing. As in os/exec, Windows adds SYSTEMROOT if missing.
	Env []string
	// Dir is the working directory. The default is the current directory.
	// With a nil Env, setting Dir also updates PWD on macOS and Linux.
	Dir string
}

// LaunchAppWithOptions calls [ShellModule.LaunchApp] when Args and Dir
// are empty and Env is nil. Otherwise it starts a new process with
// [ShellModule.LaunchExecutable] so the options take effect.
// For a Linux desktop entry or a Windows Start menu item or shortcut,
// passing options returns an error matching [errors.ErrUnsupported].
// Use the executable's path instead.
func (s ShellModule) LaunchAppWithOptions(app InstalledApp, options LaunchOptions) error {
	needsApp("Shell.LaunchAppWithOptions")
	if len(options.Args) == 0 && options.Env == nil && options.Dir == "" {
		if !validLaunchString(app.Path) {
			return errors.New("mygo: Shell.LaunchAppWithOptions: invalid application path")
		}
		return s.LaunchApp(app)
	}
	return s.LaunchExecutable(app.Path, options)
}

// LaunchExecutable starts a new process even with zero options. It returns
// as soon as the process starts, without waiting for it to exit. The app
// may itself hand off to another instance and quit.
//
// The path names an executable (.exe on Windows) or a .app bundle on
// macOS, which LaunchServices starts as a new instance: the call returns
// once the app has checked in, without holding the main thread, and Env
// adds to its environment. Relative paths are resolved
// from the caller's working directory, without searching PATH.
// Browsers and phones return an error matching [errors.ErrUnsupported].
func (ShellModule) LaunchExecutable(path string, options LaunchOptions) error {
	needsApp("Shell.LaunchExecutable")
	if path == "" || !validLaunchString(path) || !validLaunchString(options.Dir) {
		return errors.New("mygo: Shell.LaunchExecutable: invalid path or working directory")
	}
	for i, arg := range options.Args {
		if !validLaunchString(arg) {
			return fmt.Errorf("mygo: Shell.LaunchExecutable: invalid Args[%d]", i)
		}
	}
	for i, entry := range options.Env {
		key := entry
		if runtime.GOOS == "windows" {
			// os.Environ can include drive directories such as =C:=C:\work.
			key = strings.TrimPrefix(key, "=")
		}
		if strings.IndexByte(key, '=') <= 0 || !validLaunchString(entry) {
			return fmt.Errorf("mygo: Shell.LaunchExecutable: invalid Env[%d], want KEY=value", i)
		}
	}
	// Start on the main thread, but wait for the answer off it: macOS
	// answers for a bundle once the app has checked in.
	ch := make(chan error, 1)
	start := func() {
		if launcher, ok := backend().Shell().(platform.ProcessLauncher); ok {
			ch <- launcher.LaunchExecutable(path, platform.LaunchOptions(options))
			return
		}
		launchExecutable(path, platform.LaunchOptions(options), func(err error) { deliver(ch, err) })
	}
	if isMainThread() {
		start()
	} else if !postMain(start) {
		return errLoopStopped
	}
	return await(ch)
}

// Windows converts the command line and environment to UTF-16. Refuse
// strings it would change in the conversion.
func validLaunchString(s string) bool {
	return strings.IndexByte(s, 0) < 0 && (runtime.GOOS != "windows" || utf8.ValidString(s))
}

// DefaultApp returns the application the system would use to open url, the
// default handler for it: the browser for a web URL, the editor for a
// text file, and so on. url may be a web URL such as https://example.com,
// a file:// URL, or any URL whose scheme is registered with the system.
// It is supported on macOS, Linux and Windows; other platforms return
// ErrUnsupported. It reads system associations: call it from a goroutine of
// its own, which it does not block the main thread from.
func (ShellModule) DefaultApp(url string) (InstalledApp, error) {
	needsApp("Shell.DefaultApp")
	if !isMainThread() {
		App.waitReady()
	}
	app, err := backend().Shell().DefaultApp(url)
	return InstalledApp(app), err
}

// Beep plays the system alert sound.
func (ShellModule) Beep() {
	needsApp("Shell.Beep")
	onMain(func() { backend().Shell().Beep() })
}

// ClipboardModule reads and writes the system clipboard.
type ClipboardModule struct{}

// Clipboard is the system clipboard.
var Clipboard ClipboardModule

// ReadText returns the plain text on the clipboard.
// On Windows it converts CRLF line endings to LF. Read(transfer.Text)
// preserves the original bytes of a registered text/plain representation.
func (ClipboardModule) ReadText() string {
	needsApp("Clipboard.ReadText")
	return clipboardNativeValue(func() string { return backend().Clipboard().ReadText() })
}

// WriteText puts plain text on the clipboard.
func (c ClipboardModule) WriteText(text string) {
	needsApp("Clipboard.WriteText")
	_ = c.Write(transfer.TextData(text))
}

// ReadHTML returns the HTML on the clipboard.
func (ClipboardModule) ReadHTML() string {
	needsApp("Clipboard.ReadHTML")
	return clipboardNativeValue(func() string { return backend().Clipboard().ReadHTML() })
}

// WriteHTML puts HTML on the clipboard.
func (c ClipboardModule) WriteHTML(markup string) {
	needsApp("Clipboard.WriteHTML")
	_ = c.Write(transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte(markup)), transfer.Bytes(transfer.Text, []byte(markup)))))
}

// ReadImage returns the image on the clipboard as PNG, or nil.
func (ClipboardModule) ReadImage() []byte {
	needsApp("Clipboard.ReadImage")
	return clipboardNativeValue(func() []byte { return backend().Clipboard().ReadImage() })
}

// WriteImage puts a PNG image on the clipboard.
func (c ClipboardModule) WriteImage(data []byte) error {
	needsApp("Clipboard.WriteImage")
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return err
	}
	return c.Write(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, data))))
}

// Clear empties the clipboard.
func (ClipboardModule) Clear() {
	needsApp("Clipboard.Clear")
	onMain(func() {
		if !clipboardProviding && !clipboardStopped {
			withClipboardOperation(func() { backend().Clipboard().Clear() })
		}
	})
}

// AvailableFormats lists the formats (MIME types or platform types) on the
// clipboard.
func (ClipboardModule) AvailableFormats() []string {
	needsApp("Clipboard.AvailableFormats")
	return clipboardNativeValue(func() []string { return backend().Clipboard().AvailableFormats() })
}

// Display describes a monitor.
type Display struct {
	ID    int64
	Label string
	// Bounds is the area of the display in screen coordinates.
	Bounds Rectangle
	// WorkArea excludes the menu bar, Dock and taskbars.
	WorkArea    Rectangle
	ScaleFactor float64
	Rotation    int
	Internal    bool
	Primary     bool
}

// ScreenModule queries displays.
type ScreenModule struct {
	onChanged listeners[func()]
}

// Screen describes the connected displays.
var Screen = &ScreenModule{}

// Displays returns all displays; the primary one comes first.
func (s *ScreenModule) Displays() []Display {
	needsApp("Screen.Displays")
	return onMainValue(func() []Display {
		var out []Display
		for _, d := range backend().Screen().Displays() {
			out = append(out, Display{
				ID:          d.ID,
				Label:       d.Label,
				Bounds:      Rectangle(d.Bounds),
				WorkArea:    Rectangle(d.WorkArea),
				ScaleFactor: d.ScaleFactor,
				Rotation:    d.Rotation,
				Internal:    d.Internal,
				Primary:     d.Primary,
			})
		}
		return out
	})
}

// PrimaryDisplay returns the display with the menu bar or taskbar.
func (s *ScreenModule) PrimaryDisplay() Display {
	needsApp("Screen.PrimaryDisplay")
	ds := s.Displays()
	for _, d := range ds {
		if d.Primary {
			return d
		}
	}
	if len(ds) > 0 {
		return ds[0]
	}
	return Display{}
}

// CursorScreenPoint returns the mouse position in screen coordinates.
func (s *ScreenModule) CursorScreenPoint() Point {
	needsApp("Screen.CursorScreenPoint")
	return onMainValue(func() Point { return Point(backend().Screen().CursorPoint()) })
}

// DisplayNearestPoint returns the display closest to p.
func (s *ScreenModule) DisplayNearestPoint(p Point) Display {
	needsApp("Screen.DisplayNearestPoint")
	best, bestDist := Display{}, math.Inf(1)
	for _, d := range s.Displays() {
		b := d.Bounds
		dx := math.Max(math.Max(float64(b.X-p.X), 0), float64(p.X-(b.X+b.Width)))
		dy := math.Max(math.Max(float64(b.Y-p.Y), 0), float64(p.Y-(b.Y+b.Height)))
		if dist := dx*dx + dy*dy; dist < bestDist {
			best, bestDist = d, dist
		}
	}
	return best
}

// DisplayMatching returns the display that overlaps r the most.
func (s *ScreenModule) DisplayMatching(r Rectangle) Display {
	needsApp("Screen.DisplayMatching")
	best, bestArea := Display{}, -1
	for _, d := range s.Displays() {
		b := d.Bounds
		w := min(b.X+b.Width, r.X+r.Width) - max(b.X, r.X)
		h := min(b.Y+b.Height, r.Y+r.Height) - max(b.Y, r.Y)
		area := max(w, 0) * max(h, 0)
		if area > bestArea {
			best, bestArea = d, area
		}
	}
	return best
}

// OnDisplaysChanged is called when displays are added, removed or change
// resolution.
func (s *ScreenModule) OnDisplaysChanged(fn func()) (off func()) { return s.onChanged.add(fn, false) }

func (s *ScreenModule) changed() { fire(&s.onChanged) }

// ThemeSource selects the appearance of the app.
type ThemeSource string

// Theme sources.
const (
	ThemeSystem ThemeSource = "system"
	ThemeLight  ThemeSource = "light"
	ThemeDark   ThemeSource = "dark"
)

// ThemePreferences are the accent color and the accessibility settings of
// the desktop, which an app and its pages should follow. Pages get them
// as JSON, as mygo-runtime's ThemePreferences, which is also what they
// encode to: {"accent": "#rrggbb" or null, "reduceMotion": …,
// "reduceTransparency": …, "highContrast": …, "textScale": …}.
type ThemePreferences struct {
	// Accent is the color of the desktop's controls, 8-bit sRGB with
	// straight alpha, or the zero color (A 0) where the desktop has none,
	// as Linux desktops whose settings portal has no accent-color and
	// browsers. Package ui's default theme already follows it; elsewhere
	// style.RGB(Accent.R, Accent.G, Accent.B) makes it a style.Color.
	Accent color.NRGBA
	// ReduceMotion reports that the desktop asks for less motion: macOS's
	// Reduce Motion, Windows's animation effects and GNOME's animations
	// turned off.
	ReduceMotion bool
	// ReduceTransparency reports that the desktop asks for opaque
	// surfaces in place of translucent ones, such as vibrancy: macOS's
	// Reduce Transparency, Windows's transparency effects turned off, and
	// prefers-reduced-transparency in browsers. Linux desktops have no
	// such setting, so it is false there.
	ReduceTransparency bool
	// HighContrast reports that the desktop asks for more contrast:
	// macOS's Increase Contrast, Windows's contrast themes, the settings
	// portal's higher contrast or a HighContrast GTK theme on Linux.
	HighContrast bool
	// TextScale is how many times larger than usual text should be, as
	// Windows's and GNOME's text size settings say; 1 is usual, and what
	// macOS, which has no such setting, reports.
	TextScale float64
}

// ThemeModule reads and overrides the light/dark appearance.
type ThemeModule struct {
	mu        sync.Mutex
	source    ThemeSource
	onUpdated listeners[func()]

	// The preferences read last, until the next change. Main thread only.
	prefs   ThemePreferences
	prefsOK bool
}

// Theme is the system appearance. Pages follow it through the
// prefers-color-scheme media query, and the accent color and accessibility
// settings through the --mygo-accent and --mygo-text-scale CSS variables
// and preferences and onPreferences of mygo-runtime.
var Theme = &ThemeModule{}

// IsDark reports whether the app currently uses a dark appearance.
func (t *ThemeModule) IsDark() bool {
	needsApp("Theme.IsDark")
	return onMainValue(func() bool { return backend().Theme().IsDark() })
}

// Preferences returns the accent color and the accessibility settings of
// the desktop, all read at once. It is safe from any goroutine; like the
// other calls that need the running app, it panics on the main goroutine
// before App.Run, and waits for Run elsewhere.
func (t *ThemeModule) Preferences() ThemePreferences {
	needsApp("Theme.Preferences")
	prefs := onMainValue(t.preferences)
	// After the app has quit, onMain drops the call and the zero value is
	// left; 0 is not a text scale.
	if prefs.TextScale <= 0 {
		prefs.TextScale = 1
	}
	return prefs
}

// preferences returns the desktop's preferences, read once per change. The
// read can call out to the desktop (the settings portal on Linux), so it is
// kept until the next change, as package ui keeps it. Main thread only.
func (t *ThemeModule) preferences() ThemePreferences {
	if !t.prefsOK {
		t.prefs = themePreferences(backend().Theme().Preferences())
		t.prefsOK = true
	}
	return t.prefs
}

// themePreferences is the public view of a backend's preferences. Policy
// lives here, not in the backends.
func themePreferences(p platform.Preferences) ThemePreferences {
	prefs := ThemePreferences{
		Accent:             color.NRGBA{R: p.Accent.R, G: p.Accent.G, B: p.Accent.B, A: p.Accent.A},
		ReduceMotion:       p.ReduceMotion,
		ReduceTransparency: p.ReduceTransparency,
		HighContrast:       p.HighContrast,
		TextScale:          p.TextScale,
	}
	if prefs.TextScale <= 0 {
		prefs.TextScale = 1 // the usual size, as package ui normalizes it
	}
	return prefs
}

// themePreferencesJSON is ThemePreferences as pages see it, mygo-runtime's
// ThemePreferences: the accent as a CSS color, null where there is none.
type themePreferencesJSON struct {
	Accent             *string `json:"accent"`
	ReduceMotion       bool    `json:"reduceMotion"`
	ReduceTransparency bool    `json:"reduceTransparency"`
	HighContrast       bool    `json:"highContrast"`
	TextScale          float64 `json:"textScale"`
}

// MarshalJSON encodes the preferences as pages get them, mygo-runtime's
// ThemePreferences, with the accent as "#rrggbb" ("#rrggbbaa" when it is
// not opaque), or null where the desktop has none.
func (p ThemePreferences) MarshalJSON() ([]byte, error) {
	v := themePreferencesJSON{
		ReduceMotion:       p.ReduceMotion,
		ReduceTransparency: p.ReduceTransparency,
		HighContrast:       p.HighContrast,
		TextScale:          p.TextScale,
	}
	if c := p.Accent; c.A != 0 {
		s := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
		if c.A != 255 {
			s += fmt.Sprintf("%02x", c.A)
		}
		v.Accent = &s
	}
	return json.Marshal(v)
}

// UnmarshalJSON decodes what MarshalJSON encodes.
func (p *ThemePreferences) UnmarshalJSON(b []byte) error {
	var v themePreferencesJSON
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*p = ThemePreferences{
		ReduceMotion:       v.ReduceMotion,
		ReduceTransparency: v.ReduceTransparency,
		HighContrast:       v.HighContrast,
		TextScale:          v.TextScale,
	}
	if v.Accent != nil {
		c, err := parseColor(*v.Accent)
		if err != nil {
			return err
		}
		p.Accent = color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
	}
	return nil
}

// Source returns the appearance override.
func (t *ThemeModule) Source() ThemeSource {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.source == "" {
		return ThemeSystem
	}
	return t.source
}

// SetSource forces a light or dark appearance, or follows the system. It
// may be called before App.Run, e.g. with a saved preference, to start the
// app in that appearance.
func (t *ThemeModule) SetSource(s ThemeSource) {
	if s == "" {
		s = ThemeSystem
	}
	t.mu.Lock()
	t.source = s
	t.mu.Unlock()
	onMain(func() {
		if !App.initialized {
			return // Run applies it
		}
		t.apply()
		// Not every backend reports its own change.
		updateBackgrounds()
		contentThemeChanged()
	})
}

// apply gives the backend the source set last, if any: calls made on
// several goroutines may reach the main thread in another order. Main
// thread only.
func (t *ThemeModule) apply() {
	t.mu.Lock()
	s := t.source
	t.mu.Unlock()
	if s != "" {
		backend().Theme().SetSource(string(s))
	}
}

// SetGTKCSS styles the widgets GTK draws for the app on Linux with css, a
// GTK 4 style sheet: the decorations GTK draws around windows, the title
// buttons of hidden title bars (TitleBarStyle, windowcontrols buttons),
// menus and dialogs, for a frame that matches the rest of the desktop, as
// flat header bars and round title buttons. Pages and native UI, which
// MyGo draws, never see it. GTK takes the sheet at the user's priority
// (GTK_STYLE_PROVIDER_PRIORITY_USER), above the theme's rules and MyGo's
// own. A later call replaces the sheet, and "" removes it. A sheet that
// does not parse returns GTK's error, and the sheet set before stays. On
// other platforms it does nothing and returns nil.
//
// It is safe from any goroutine, and may be called before App.Run: other
// goroutines wait for Run to load the sheet, and the main goroutine keeps
// it for Run, which logs a parse error, as no call is left to return it.
func (t *ThemeModule) SetGTKCSS(css string) error {
	if _, ok := backend().(platform.StyleBackend); !ok {
		return nil
	}
	if isMainThread() && !App.initialized {
		pendingGTKCSS = func() {
			if err := setGTKCSS(css); err != nil {
				log.Print(err)
			}
		}
		return nil
	}
	return onMainValue(func() error { return setGTKCSS(css) })
}

// pendingGTKCSS loads the sheet main gave Theme.SetGTKCSS last before Run,
// which calls it once it has initialized the backend; nil without one.
// Main thread only.
var pendingGTKCSS func()

// setGTKCSS loads a sheet of Theme.SetGTKCSS. Main thread only.
func setGTKCSS(css string) error {
	if err := backend().(platform.StyleBackend).SetStyleSheet(css); err != nil {
		return fmt.Errorf("mygo: Theme.SetGTKCSS: %w", err)
	}
	return nil
}

// WindowButtons are the window controls the desktop puts in title bars, at
// their start and at their end: "minimize", "maximize" and "close", in the
// desktop's order. An app that hides the system's (HideWindowButtons) and
// draws its own can draw these, where the desktop wants them.
type WindowButtons struct {
	Start, End []string
}

// Has reports that the desktop puts button, "minimize", "maximize" or
// "close", in title bars.
func (b WindowButtons) Has(button string) bool {
	return slices.Contains(b.Start, button) || slices.Contains(b.End, button)
}

// Empty reports that the desktop puts no buttons in title bars.
func (b WindowButtons) Empty() bool { return len(b.Start) == 0 && len(b.End) == 0 }

// WindowButtons returns the window controls the desktop's title bars have.
// On macOS they are close, minimize and maximize at the start; on Windows
// minimize, maximize and close at the end. On Linux the desktop's button
// layout (gtk-decoration-layout) decides, as it does for the buttons of a
// hidden title bar (TitleBarStyle): none under a tiling Wayland compositor
// that decorates windows itself, as Hyprland and Sway, which draw no
// buttons (a stacking one that prefers server-side decorations, as xfwl4,
// has them once a window has shown, from GTK 4.20), and none where the
// user emptied the layout, as
// users of tiling window managers on X11 do. OnUpdated tells when it
// changes. It is safe from any goroutine; like the other calls that need
// the running app, it panics on the main goroutine before App.Run.
func (t *ThemeModule) WindowButtons() WindowButtons {
	needsApp("Theme.WindowButtons")
	if wb, ok := backend().(platform.WindowButtonsBackend); ok {
		return onMainValue(func() WindowButtons {
			start, end := wb.WindowButtons()
			return WindowButtons{Start: start, End: end}
		})
	}
	return defaultWindowButtons(runtime.GOOS)
}

// defaultWindowButtons are the title bars' buttons of a desktop whose
// backend does not tell them.
func defaultWindowButtons(goos string) WindowButtons {
	if goos == "darwin" {
		return WindowButtons{Start: []string{"close", "minimize", "maximize"}}
	}
	return WindowButtons{End: []string{"minimize", "maximize", "close"}}
}

// OnUpdated is called when the effective appearance, or the desktop's
// preferences (Preferences), change.
func (t *ThemeModule) OnUpdated(fn func()) (off func()) { return t.onUpdated.add(fn, false) }

// changed forgets the preferences read before and tells the listeners that
// the system appearance changed. Main thread only.
func (t *ThemeModule) changed() {
	t.prefs, t.prefsOK = ThemePreferences{}, false
	fire(&t.onUpdated)
}

// GlobalShortcutModule registers system wide keyboard shortcuts.
type GlobalShortcutModule struct {
	mu      sync.Mutex
	next    int
	byKey   map[string]int
	byID    map[int]func()
	keyByID map[int]string
	onKeys  map[int]func(string)
	keys    map[int]string // what onKeys last heard
	names   map[int]string // GlobalShortcutOptions.ID
}

// GlobalShortcutOptions describes a shortcut to GlobalShortcut.RegisterWith.
type GlobalShortcutOptions struct {
	// ID names the shortcut to desktops that bind shortcuts for apps (the
	// GlobalShortcuts portal on Wayland), which keep the keys a user gave
	// it by it, and which a user's configuration names it by, as
	// Hyprland's global, "<app>:<ID>". The accelerator when empty: give
	// one that says what the shortcut does ("toggle-window") and stays the
	// same as the app changes its keys. IDs of the app's shortcuts differ.
	ID string
	// Description says what the shortcut does, such as "Stop all". Desktops
	// that bind shortcuts for apps, as on Wayland, show it where they ask
	// the user to confirm the shortcut and in their settings; empty, they
	// show the accelerator there.
	Description string
	// OnKeys is called on the main thread with the keys the desktop bound
	// to the shortcut, written as the desktop writes them ("Ctrl+Alt+."),
	// and with "" when it bound none: on Wayland the user may decline a
	// shortcut, which then does nothing, or pick other keys for it. It is
	// called once the desktop answered, and again when the keys change.
	// Where the app takes the keys itself (macOS, Windows, X11) it is not
	// called: the shortcut has its accelerator's keys once Register
	// returned without an error.
	OnKeys func(keys string)
}

// GlobalShortcut registers keyboard shortcuts that work while the app is in
// the background.
var GlobalShortcut = &GlobalShortcutModule{}

// Register calls fn on the main thread whenever accelerator (e.g.
// "CmdOrCtrl+Shift+Space") is pressed, even when the app is not focused.
//
// On Wayland the desktop binds the shortcut, through the XDG desktop
// portal, shortly after Register returns: it may ask the user to confirm
// it, lets them pick other keys, and needs the app installed with its
// desktop entry. The window fn shows or focuses first gets the activation
// token of the key press, which lets it take the focus.
//
// Register claims the accelerator before the desktop binds it, so that
// calls arriving at once cannot bind it twice: IsRegistered reports it
// while the desktop binds it, and a second Register of the same
// accelerator fails.
func (g *GlobalShortcutModule) Register(acc string, fn func()) error {
	return g.RegisterWith(acc, GlobalShortcutOptions{}, fn)
}

// RegisterWith is Register for a shortcut the desktop may show to the
// user, or bind to other keys than the accelerator's.
func (g *GlobalShortcutModule) RegisterWith(acc string, opts GlobalShortcutOptions, fn func()) error {
	needsApp("GlobalShortcut.Register")
	a, err := accelerator.Parse(acc, runtime.GOOS)
	if err != nil {
		return err
	}
	key := a.String()
	g.mu.Lock()
	if g.byKey == nil {
		g.byKey, g.byID, g.keyByID = map[string]int{}, map[int]func(){}, map[int]string{}
		g.onKeys, g.keys = map[int]func(string){}, map[int]string{}
	}
	if _, ok := g.byKey[key]; ok {
		g.mu.Unlock()
		return errors.New("mygo: shortcut " + key + " is already registered")
	}
	if opts.ID != "" {
		for _, name := range g.names {
			if name == opts.ID {
				g.mu.Unlock()
				return errors.New("mygo: another shortcut has the ID " + opts.ID)
			}
		}
	}
	g.next++
	id := g.next
	g.byKey[key] = id
	if opts.ID != "" {
		if g.names == nil {
			g.names = map[int]string{}
		}
		g.names[id] = opts.ID
	}
	if opts.OnKeys != nil {
		// Before the desktop hears of the shortcut: its answer may come
		// while this call is on its way back.
		g.onKeys[id] = opts.OnKeys
	}
	g.mu.Unlock()
	if err := onMainValue(func() error {
		return backend().RegisterHotkey(id, acc, platform.HotkeyOptions{Name: opts.ID, Description: opts.Description})
	}); err != nil {
		g.mu.Lock()
		if g.byKey[key] == id {
			delete(g.byKey, key)
		}
		g.forgetKeys(id)
		g.mu.Unlock()
		return err
	}
	g.mu.Lock()
	if g.byKey[key] != id {
		// Unregistered, or registered again, while the desktop bound it:
		// give the desktop back the shortcut this call made.
		g.forgetKeys(id)
		g.mu.Unlock()
		onMain(func() { backend().UnregisterHotkey(id) })
		return errors.New("mygo: shortcut " + key + " was unregistered while it was being registered")
	}
	g.byID[id], g.keyByID[id] = fn, key
	g.mu.Unlock()
	return nil
}

// IsRegistered reports whether accelerator is registered by this app.
func (g *GlobalShortcutModule) IsRegistered(acc string) bool {
	a, err := accelerator.Parse(acc, runtime.GOOS)
	if err != nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.byKey[a.String()]
	return ok
}

// Unregister removes a shortcut.
func (g *GlobalShortcutModule) Unregister(acc string) {
	a, err := accelerator.Parse(acc, runtime.GOOS)
	if err != nil {
		return
	}
	g.mu.Lock()
	id, ok := g.byKey[a.String()]
	if ok {
		delete(g.byKey, a.String())
		delete(g.byID, id)
		delete(g.keyByID, id)
		g.forgetKeys(id)
	}
	g.mu.Unlock()
	if ok {
		onMain(func() { backend().UnregisterHotkey(id) })
	}
}

// UnregisterAll removes all shortcuts registered by this app.
func (g *GlobalShortcutModule) UnregisterAll() {
	g.mu.Lock()
	var ids []int
	for id := range g.byID {
		ids = append(ids, id)
	}
	g.byKey, g.byID, g.keyByID = map[string]int{}, map[int]func(){}, map[int]string{}
	g.onKeys, g.keys, g.names = map[int]func(string){}, map[int]string{}, nil
	g.mu.Unlock()
	onMain(func() {
		for _, id := range ids {
			backend().UnregisterHotkey(id)
		}
	})
}

func (g *GlobalShortcutModule) pressed(id int) {
	g.mu.Lock()
	fn := g.byID[id]
	g.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// forgetKeys drops what a shortcut that is gone heard of its keys. The
// caller holds g.mu.
func (g *GlobalShortcutModule) forgetKeys(id int) {
	delete(g.onKeys, id)
	delete(g.keys, id)
	delete(g.names, id)
}

// bound tells a shortcut the keys the desktop has for it, when it has not
// heard of them yet: desktops answer for every shortcut whenever one of
// the app's shortcuts changes.
func (g *GlobalShortcutModule) bound(id int, keys string) {
	g.mu.Lock()
	fn := g.onKeys[id]
	last, heard := g.keys[id]
	if fn != nil {
		g.keys[id] = keys
	}
	g.mu.Unlock()
	if fn != nil && (!heard || last != keys) {
		fn(keys)
	}
}

// TrayOptions configures NewTray.
type TrayOptions struct {
	// ID names the icon across launches, unique among the app's icons: on
	// macOS, where the user moves menu bar items by dragging them with ⌘
	// held, the icon goes back where the user put it, as an app's several
	// items each keep their place. Empty, a new icon goes left of those
	// already there. On Windows, which places icons itself, the icon keeps
	// whether the user shows it on the taskbar or in its overflow, as the
	// app makes it again or makes its icons in another order. On Linux it
	// is the icon's StatusNotifierItem ID, after the program's name, by
	// which a panel keeps its settings for the icon, as KDE Plasma keeps
	// whether it shows the icon or hides it; empty, it is the program's
	// name and the icon's number among the app's icons.
	ID string
	// Icon is a PNG image, ideally 16x16 points (32x32 pixels for Retina).
	Icon []byte
	// IconIsTemplate lets macOS tint a black-and-transparent icon to match
	// the menu bar; Windows shows it white on a dark taskbar, and Linux
	// while the desktop prefers dark.
	IconIsTemplate bool
	// Title is shown next to the icon (macOS).
	Title string
	// MonospacedTitle draws the title in the system's monospaced font
	// (macOS), where every character is as wide as the others: a title of
	// a fixed number of characters keeps its width whatever they are, as a
	// rate whose unit changes ("60K", then "1.3M"). Otherwise only its
	// digits share a width.
	MonospacedTitle bool
	ToolTip         string
	// Removable allows the user to remove the icon from the menu bar by
	// dragging it out while holding ⌘ (macOS). Removal hides the icon
	// without quitting the app (Visible becomes false and OnVisibleChange
	// fires); SetVisible(true) brings it back. Ignored on other platforms.
	Removable bool
	// Menu is shown when the icon is clicked.
	Menu *Menu
}

// Tray is an icon in the menu bar (macOS) or notification area.
type Tray struct {
	native platform.Tray
	// menu is the menu set last, which only the main thread reads and
	// writes: calls of SetMenu reach it in the order they set menus.
	menu                 *Menu
	id                   string
	title                string
	toolTip              string
	removeFromAutomation func()
	onClick              listeners[func()]
	onRight              listeners[func()]
	onMenuOpen           listeners[func()]
	onAppearance         listeners[func()]
	onFileDrag           listeners[func(bool)]
	onFileDrop           listeners[func([]string)]
	onVisible            listeners[func(bool)]
}

type trayHandler struct{ t *Tray }

func (h trayHandler) Clicked()                    { fire(&h.t.onClick) }
func (h trayHandler) RightClicked()               { fire(&h.t.onRight) }
func (h trayHandler) MenuWillOpen()               { fire(&h.t.onMenuOpen) }
func (h trayHandler) AppearanceChanged()          { fire(&h.t.onAppearance) }
func (h trayHandler) FileDragOver(over bool)      { fire1(&h.t.onFileDrag, over) }
func (h trayHandler) FilesDropped(paths []string) { fire1(&h.t.onFileDrop, paths) }
func (h trayHandler) VisibleChanged(visible bool) { fire1(&h.t.onVisible, visible) }

// NewTray adds an icon to the menu bar or notification area. It must be
// called after the application is ready.
func NewTray(opts TrayOptions) (*Tray, error) {
	if !isMainThread() {
		App.waitReady()
	} else if !App.IsReady() {
		panic("mygo: NewTray called before the application is ready; create trays in App.WhenReady")
	}
	t := &Tray{id: opts.ID, title: opts.Title, toolTip: opts.ToolTip, menu: opts.Menu}
	var err error
	onMain(func() {
		linkTrays()
		t.native, err = backend().NewTray(opts.ID, trayHandler{t})
		if err != nil {
			return
		}
		if opts.ID != "" {
			t.native.SetID(opts.ID)
		}
		if opts.Removable {
			t.native.SetRemovable(true)
		}
		if len(opts.Icon) > 0 {
			if err = t.native.SetImage(opts.Icon, opts.IconIsTemplate); err != nil {
				// The icon is not returned, so nothing could remove it.
				t.native.Destroy()
				t.native = nil
				return
			}
		}
		if opts.MonospacedTitle {
			t.native.SetTitleMonospaced(true)
		}
		if opts.Title != "" {
			t.native.SetTitle(opts.Title)
		}
		if opts.ToolTip != "" {
			t.native.SetToolTip(opts.ToolTip)
		}
		if opts.Menu != nil {
			t.native.SetMenu(opts.Menu.snapshot())
		}
		if surface.TrayAutomate != nil {
			tr := surface.TrayAutomation{
				ID:      func() string { return t.id },
				Title:   func() string { return t.title },
				ToolTip: func() string { return t.toolTip },
				Menu: func() *platform.Menu {
					if t.menu == nil {
						return nil
					}
					return t.menu.snapshot()
				},
				HasClick: func() bool { return t.onClick.len() > 0 },
				Click: func() error {
					if t.native == nil {
						return errors.New("the tray is closed")
					}
					if t.onClick.len() == 0 {
						return errors.New("the tray has no click handler")
					}
					fire(&t.onClick)
					return nil
				},
				Invoke: func(id int) error { return t.invokeMenuItem(id) },
			}
			t.removeFromAutomation = surface.TrayAutomate(tr)
		}
	})
	if err != nil {
		return nil, err
	}
	if t.native == nil {
		return nil, errLoopStopped
	}
	return t, nil
}

func (t *Tray) do(fn func(n platform.Tray)) {
	onMain(func() {
		if t.native != nil {
			fn(t.native)
		}
	})
}

// SetIcon replaces the icon with a PNG image.
func (t *Tray) SetIcon(png []byte, template bool) error {
	var err error
	t.do(func(n platform.Tray) { err = n.SetImage(png, template) })
	return err
}

// SetIconSize replaces the icon with a PNG image drawn at width × height
// points (macOS), where SetIcon scales the image to 18 points tall: for
// icons of another size, or of a width that changes, such as a sparkline.
// The image's pixels may be at any density: a 2x PNG of 64 × 22 points is
// 128 × 44 pixels. An empty png removes the image, leaving the title alone.
// On Windows and Linux, which size tray icons themselves, it is SetIcon.
func (t *Tray) SetIconSize(png []byte, template bool, width, height int) error {
	if width < 1 || height < 1 {
		return errors.New("mygo: Tray.SetIconSize: size must be positive")
	}
	var err error
	t.do(func(n platform.Tray) { err = n.SetImageSize(png, template, width, height) })
	return err
}

// SetAccessibilityLabel sets the accessibility label describing an image-only
// status item (macOS). Other platforms ignore it.
func (t *Tray) SetAccessibilityLabel(label string) {
	t.do(func(n platform.Tray) { n.SetAccessibilityLabel(label) })
}

var trayFileDropOnce sync.Once

// SetFileDropEnabled opts this status icon into native file drops (macOS).
// Other platforms leave the icon unchanged.
func (t *Tray) SetFileDropEnabled(enabled bool) {
	t.do(func(n platform.Tray) {
		if enabled {
			trayFileDropOnce.Do(linkTrayFileDrop)
		}
		n.SetFileDropEnabled(enabled)
	})
}

// OnFileDragOver observes file drag entry and exit over this status icon
// when file drops are enabled (macOS).
func (t *Tray) OnFileDragOver(fn func(bool)) func() { return t.onFileDrag.add(fn, false) }

// OnFileDrop receives local file paths dropped onto this status icon when
// file drops are enabled (macOS).
func (t *Tray) OnFileDrop(fn func([]string)) func() { return t.onFileDrop.add(fn, false) }

// SetTitle sets the text next to the icon (macOS). Its digits all have
// the same width, so a number that changes, such as a rate, keeps the
// item's width as long as the text keeps its length: pad the value to a
// fixed number of characters with figure spaces (U+2007), as wide as a
// digit, rather than ordinary spaces. Letters and punctuation keep their
// own widths, so text that changes them changes the item's width, unless
// the tray was made with TrayOptions.MonospacedTitle.
func (t *Tray) SetTitle(title string) {
	t.do(func(n platform.Tray) {
		t.title = title
		n.SetTitle(title)
	})
}

// SetToolTip sets the hover text.
func (t *Tray) SetToolTip(tip string) {
	t.do(func(n platform.Tray) {
		t.toolTip = tip
		n.SetToolTip(tip)
	})
}

// SetMenu sets the menu shown when the icon is clicked; nil removes it so
// clicks reach OnClick.
func (t *Tray) SetMenu(m *Menu) {
	snap := m.snapshot()
	onMain(func() {
		t.menu = m
		if t.native != nil {
			t.native.SetMenu(snap)
		}
	})
}

// PopUpMenu shows the tray menu programmatically.
func (t *Tray) PopUpMenu() {
	t.do(func(n platform.Tray) { n.PopUpMenu(t.menu.snapshot()) })
}

// Bounds returns the position of the icon on screen. macOS shows a menu bar
// item on each display: Bounds is the one the user last clicked, so a window
// placed against it, as a flyout, goes on the display the user clicked.
//
// Bounds is empty where the icon has no place on screen to report: on
// Linux, whose panels never say where their icons are, and on Windows for
// an icon the user keeps in the notification area's overflow while that
// flyout is closed. An empty Bounds does not mean the icon is gone: MyGo
// adds every icon again when the notification area restarts, so don't
// rebuild the tray on it.
func (t *Tray) Bounds() Rectangle {
	return onMainValue(func() Rectangle {
		if t.native == nil {
			return Rectangle{}
		}
		return Rectangle(t.native.Bounds())
	})
}

// Destroy removes the icon.
func (t *Tray) Destroy() {
	onMain(func() {
		if t.native != nil {
			if t.removeFromAutomation != nil {
				t.removeFromAutomation()
				t.removeFromAutomation = nil
			}
			t.native.Destroy()
			t.native = nil
		}
	})
}

func (t *Tray) invokeMenuItem(id int) error {
	if t.native == nil {
		return errors.New("the tray is closed")
	}
	m := t.menu.snapshot()
	var item *platform.MenuItem
	var find func(*platform.Menu)
	find = func(menu *platform.Menu) {
		if menu == nil || item != nil {
			return
		}
		for _, it := range menu.Items {
			if it.ID == id {
				item = it
				return
			}
			find(it.Submenu)
		}
	}
	find(m)
	if item == nil {
		return fmt.Errorf("the tray has no menu item %d", id)
	}
	if !item.Enabled {
		return errors.New("the tray menu item is disabled")
	}
	if item.Type == platform.MenuItemSeparator {
		return errors.New("the tray menu item is a separator")
	}
	if item.Type == platform.MenuItemSubmenu || item.Submenu != nil {
		return errors.New("the tray menu item is a submenu")
	}
	menuItemClicked(id, nil)
	return nil
}

// OnClick is called when the icon is clicked and it has no menu. On Linux
// it is the panel's activation (StatusNotifierItem's Activate): KDE
// Plasma, waybar and quickshell send it for a click, GNOME's AppIndicator
// extension for a double click, opening the menu for a single one after
// the double click time. While nothing listens the icon answers no
// activation, so its menu still opens on the first click.
func (t *Tray) OnClick(fn func()) func() {
	off := t.onClick.add(fn, false)
	t.activatable()
	return func() {
		off()
		t.activatable()
	}
}

// activatable tells the native tray whether a click has anywhere to go. It
// reads the listeners on the main thread, so that the last call wins
// whichever goroutines add and remove them.
func (t *Tray) activatable() {
	t.do(func(n platform.Tray) { n.SetActivatable(t.onClick.len() > 0) })
}

// OnRightClick is called when the icon is right-clicked, or Control-clicked
// on macOS.
func (t *Tray) OnRightClick(fn func()) (off func()) { return t.onRight.add(fn, false) }

// OnMenuWillOpen is called on the main thread as the icon's menu opens,
// for a menu that shows live state, as latencies or a sorted list, built
// as it opens rather than pushed with SetMenu while it is closed: a SetMenu
// or an item's Set method in fn changes the menu that opens. On macOS and
// Windows the menu waits for fn; on Linux the panel asks as it opens the
// menu (dbusmenu's AboutToShow) and shows the changes as they come. Give
// the items of a menu made again the same MenuItem.ID: on Linux they keep
// their places, so a menu that is open stays open. It is not called for an
// icon with no menu (SetMenu(nil)).
func (t *Tray) OnMenuWillOpen(fn func()) (off func()) { return t.onMenuOpen.add(fn, false) }

// Dark reports whether the bar the icon shows on is dark: the macOS menu
// bar, as AppKit tints its items (by the system's appearance, or the
// wallpaper under a translucent menu bar), or the Windows taskbar, in
// the system's mode, which may differ from the apps'. On Linux, where
// panels tell nothing of their theme, it is the desktop's color scheme
// (the settings portal's color-scheme), false without a portal.
//
// A template icon (TrayOptions.IconIsTemplate) follows the bar by itself:
// Dark is for an icon in color, as one drawing its measures in theirs,
// which draws its ink light on a dark bar, and dark on a light one. With
// several displays, it is the bar of the display with the menu bar.
func (t *Tray) Dark() bool {
	return onMainValue(func() bool { return t.native != nil && t.native.Dark() })
}

// OnAppearanceChange is called when the bar the icon shows on turns dark
// or light (see Dark), on the main thread: set the icon drawn for it
// again.
func (t *Tray) OnAppearanceChange(fn func()) (off func()) { return t.onAppearance.add(fn, false) }

// Visible reports whether the icon is currently shown. On macOS, it becomes
// false when the user removes a Removable icon by dragging it out of the
// menu bar while holding ⌘, or after SetVisible(false).
func (t *Tray) Visible() bool {
	return onMainValue(func() bool { return t.native != nil && t.native.Visible() })
}

// SetVisible shows or hides the icon. Calling SetVisible(true) restores an
// icon that the user removed from the macOS menu bar with ⌘-drag.
func (t *Tray) SetVisible(visible bool) { t.do(func(n platform.Tray) { n.SetVisible(visible) }) }

// OnVisibleChange is called on the main thread when the icon's visibility
// changes, such as when the user removes a Removable icon from the macOS
// menu bar by dragging it out while holding ⌘.
func (t *Tray) OnVisibleChange(fn func(visible bool)) (off func()) {
	return t.onVisible.add(fn, false)
}

// NotificationOptions configures a desktop notification.
type NotificationOptions struct {
	// ID identifies the notification: App.OnNotificationClick and
	// App.OnNotificationAction receive it, also after the app has quit and
	// been launched again, and showing a notification with the ID of one
	// still shown replaces that one.
	// Empty gives it an ID of its own.
	ID       string
	Title    string
	Subtitle string
	Body     string
	// Silent suppresses the notification sound.
	Silent bool
	// Level is how much the notification interrupts the user: the default,
	// NotificationActive, shows a banner and plays the sound;
	// NotificationPassive puts it straight into the system's notification
	// history, with no banner and no sound, where the platform has such a
	// mode. See NotificationLevel for what each platform does.
	Level NotificationLevel
	// Group gathers the notifications that share it in one stack of
	// Notification Center (macOS), such as the messages of a conversation.
	// Empty leaves them in the app's.
	Group string
	// Image is an encoded image, PNG or JPEG, that the notification shows
	// with its text, such as the cover of the track that started playing:
	// an attachment on macOS, whose thumbnail grows as the notification
	// expands, the notification's image on Linux, and the balloon's large
	// icon on Windows. An image the system cannot decode leaves the
	// notification without one. MyGo does not fetch remote images.
	// NewNotification copies it.
	Image []byte
	// Sender describes the sender of an incoming direct message. macOS 12+
	// can show its avatar with the app's small icon when the signed app has
	// the Communication Notifications capability. Otherwise, or if preparing
	// the communication fails, it shows the ordinary notification.
	// Other platforms ignore Sender. NewNotification copies it and Avatar.
	Sender *NotificationSender
	// Actions are buttons on the notification, such as "Mark as read",
	// in their order. The user's tap of one reaches the notification's
	// OnAction and App.OnNotificationAction with the action's ID, removes
	// the notification, and is no click: OnClick does not hear it. macOS
	// shows them as the notification's buttons, through a category that
	// MyGo registers for each set of actions before it adds the first
	// notification with the set. Linux gives them to the desktop's
	// notification service, which shows them as buttons where it can.
	// iOS shows them as macOS does, with categories of the same names.
	// Android adds them to the notification as its action buttons.
	// Windows, whose notification-area balloons have no buttons, and
	// browsers ignore them.
	//
	// NewNotification copies them, leaves out an action whose ID or Title
	// is empty or whose ID an earlier one has, and keeps the first 3 of
	// the rest, as phones show no more.
	Actions []NotificationAction
}

// maxNotificationActions is the number of actions a notification keeps,
// Android's limit.
const maxNotificationActions = 3

// NotificationAction is a button on a notification
// (NotificationOptions.Actions).
type NotificationAction struct {
	// ID is what Notification.OnAction and App.OnNotificationAction
	// receive when the user taps the action.
	ID string
	// Title is the button's label.
	Title string
	// Foreground marks an action that opens the app, as a click does.
	// Without it the action is for the app to do in the background, such
	// as marking a message read. macOS activates the app for it, and
	// launches an app that is not running for any action. On Linux the
	// app's listener presents its window, as for a click, with the
	// activation token the notification service gave the tap, which the
	// listener of a background action does not get. iOS and Android open
	// the app for a Foreground action; for another one they start an app
	// that is not running in the background, without showing it, and may
	// end it soon after the listeners ran: work that takes longer holds
	// Power.KeepRunning, from the listener, as Android lets an app start
	// its foreground service right after the user tapped its notification.
	Foreground bool
	// Destructive marks an action that deletes or cannot be undone, for
	// the systems that show such buttons apart: macOS and iOS show its
	// title in red. Linux and Android ignore it.
	Destructive bool
}

// NotificationLevel is how much a notification interrupts the user, as
// macOS's interruption levels.
//
// macOS 12+ and iOS 15+ give it to the notification as its
// interruptionLevel, and older versions ignore it. Android posts a passive
// notification to a channel of minimum importance, in the notification
// shade only, with no icon in the status bar, no sound and no pop-up, and
// a time-sensitive one as an active one. Windows has no history-only mode
// for its notification-area balloons, which it shows as toasts: a passive
// notification is shown as an ordinary one without sound (as Silent), its
// toast still pops up, and a time-sensitive one is shown as an active one.
// Linux ignores the level.
type NotificationLevel int

const (
	// NotificationActive is the default: the notification shows a banner
	// and plays its sound (unless Silent), and waits in the system's
	// notification history.
	NotificationActive NotificationLevel = iota
	// NotificationPassive puts the notification straight into the
	// notification history, with no banner and no sound, also while the
	// app is in the foreground: Notification Center on macOS and iOS, the
	// notification shade on Android. It suits an app that already alerted
	// the user in its own window, as a tray app's panel, and keeps the
	// event for a user who was away. Windows still shows it, silent (see
	// NotificationLevel).
	NotificationPassive
	// NotificationTimeSensitive asks macOS and iOS to show the
	// notification at once, through a Focus that allows time-sensitive
	// notifications, and keep it on screen longer. The app needs the
	// com.apple.developer.usernotifications.time-sensitive entitlement
	// (Time Sensitive Notifications in Xcode's capabilities); without it
	// the system does not treat the notification as time-sensitive. Other
	// platforms show it as an active one.
	NotificationTimeSensitive
)

// NotificationSender is the sender of an incoming direct message.
type NotificationSender struct {
	// ID is a stable identifier for the person in the app.
	ID string
	// Name is the display name; empty uses the notification's Title.
	Name string
	// Avatar is an encoded image, such as PNG or JPEG. An empty ID or Avatar
	// leaves the notification ordinary. MyGo does not fetch remote images.
	Avatar []byte
}

// Notification is a desktop notification.
type Notification struct {
	id       string
	opts     NotificationOptions
	onClick  listeners[func()]
	onAction listeners[func(string)]
}

var notifications struct {
	sync.Mutex
	byID map[string]*Notification
}

// NotificationsSupported reports whether desktop notifications can be
// shown. On macOS they require a packaged app, which `mygo dev` and
// `mygo build` produce.
func NotificationsSupported() bool {
	needsApp("NotificationsSupported")
	return onMainValue(func() bool { return backend().NotificationsSupported() })
}

// NotificationSendersSupported reports whether the running app can display
// sender avatars via NotificationOptions.Sender (macOS communication
// notifications). It is read-only and never requests permission or shows a
// notification. On platforms without communication notifications it returns
// false.
func NotificationSendersSupported() bool {
	needsApp("NotificationSendersSupported")
	return onMainValue(func() bool {
		b := backend()
		if sb, ok := b.(interface{ NotificationSendersSupported() bool }); ok {
			return sb.NotificationSendersSupported()
		}
		return notificationSendersSupported(b)
	})
}

// WebViewAvailable reports whether the system webview is there, and so
// whether a window showing a web page can work: WKWebView on macOS,
// WebKitGTK on Linux, the WebView2 Runtime on Windows. A window showing
// native UI (WindowOptions.Content) needs none, so an app whose windows all
// do runs without one, and this reports false in browsers, which show
// native UI only.
//
// Ask before creating the first window showing a page, as NewWindow panics
// when the platform has no webview. It may be called from any goroutine,
// also in main before App.Run:
//
//	mygo.App.WhenReady(func() {
//		if mygo.WebViewAvailable() {
//			mygo.NewWindow(mygo.WindowOptions{URL: "/"})
//		} else {
//			mygo.NewWindow(mygo.WindowOptions{Content: ui.View(offlineView)})
//		}
//	})
//
// It looks for the runtime without starting it: on Windows for the
// WebView2 Runtime or a WebView2Loader.dll next to the executable, on
// Linux by loading WebKitGTK. A runtime that is there but broken still
// reports true; the window then reports calls that need its page as
// failed. Once a window showing a page started the runtime, it reports
// whether that worked. A Windows app built with the tag mygo_nowebview,
// which leaves WebView2 out, reports false.
func WebViewAvailable() bool { return backend().WebViewAvailable() }

var notificationImagesOnce, notificationActionsOnce sync.Once

// NewNotification creates a notification; call Show to display it.
func NewNotification(opts NotificationOptions) *Notification {
	id := opts.ID
	if id == "" {
		// Unique across runs too, as notifications outlive them.
		id = "mygo-" + randomText()
	}
	opts.Image = slices.Clone(opts.Image)
	if len(opts.Image) > 0 {
		notificationImagesOnce.Do(linkNotificationImages)
	}
	if opts.Sender != nil {
		sender := *opts.Sender
		sender.Name = cmp.Or(sender.Name, opts.Title)
		sender.Avatar = slices.Clone(sender.Avatar)
		opts.Sender = &sender
		enableNotificationSenders()
	}
	opts.Actions = notificationActions(opts.Actions)
	if len(opts.Actions) > 0 {
		notificationActionsOnce.Do(linkNotificationActions)
	}
	return &Notification{id: id, opts: opts}
}

// notificationActions returns a copy of actions without those whose ID or
// Title is empty or whose ID an earlier one has, the first
// maxNotificationActions of them.
func notificationActions(actions []NotificationAction) []NotificationAction {
	var out []NotificationAction
	for _, a := range actions {
		if len(out) == maxNotificationActions {
			break
		}
		if a.ID == "" || a.Title == "" || slices.ContainsFunc(out, func(b NotificationAction) bool { return b.ID == a.ID }) {
			continue
		}
		out = append(out, a)
	}
	return out
}

// ID returns the notification's ID: NotificationOptions.ID, or the one it
// was given.
func (n *Notification) ID() string { return n.id }

// ErrNotificationsDenied is returned by Notification.Show when the user has
// not allowed the app to show notifications (macOS).
var ErrNotificationsDenied = platform.ErrNotificationsDenied

// Show displays the notification, and returns once the system has it. On
// macOS the first notification asks the user whether to allow them, and
// Show waits for the answer; it returns ErrNotificationsDenied when they
// are not allowed.
func (n *Notification) Show() error {
	return n.ShowContext(context.Background())
}

// ShowContext is Show with a cancellable delivery wait. Cancellation stops
// waiting for authorization and removes an undelivered notification. The
// context governs delivery only; a successfully shown notification stays.
func (n *Notification) ShowContext(ctx context.Context) error {
	needsApp("Notification.Show")
	if err := ctx.Err(); err != nil {
		return err
	}
	notifications.Lock()
	if notifications.byID == nil {
		notifications.byID = map[string]*Notification{}
	}
	previous, shown := notifications.byID[n.id]
	notifications.byID[n.id] = n
	notifications.Unlock()
	ch := make(chan error, 1)
	var completeOnce sync.Once
	canceled := false
	complete := func(err error, fromContext bool) {
		completeOnce.Do(func() {
			canceled = fromContext
			deliver(ch, err)
		})
	}
	stop := context.AfterFunc(ctx, func() { complete(ctx.Err(), true) })
	defer stop()
	show := func() {
		if ctx.Err() != nil {
			complete(ctx.Err(), true)
			return
		}
		note := &platform.Notification{
			ID:       n.id,
			Title:    n.opts.Title,
			Subtitle: n.opts.Subtitle,
			Body:     n.opts.Body,
			Silent:   n.opts.Silent,
			Level:    platform.NotificationLevel(n.opts.Level),
			Group:    n.opts.Group,
			Image:    n.opts.Image,
		}
		if s := n.opts.Sender; s != nil {
			note.Sender = &platform.NotificationSender{ID: s.ID, Name: s.Name, Avatar: s.Avatar}
		}
		for _, a := range n.opts.Actions {
			note.Actions = append(note.Actions, platform.NotificationAction(a))
		}
		backend().ShowNotification(note, func(err error) {
			complete(err, false)
			if canceled {
				// An authorization answer can arrive after cancellation.
				// Do not remove a newer notification sharing this ID.
				postMain(func() {
					notifications.Lock()
					current := notifications.byID[n.id]
					notifications.Unlock()
					if current == nil || current == n || current == previous {
						backend().RemoveNotification(n.id)
					}
				})
			}
		})
	}
	if isMainThread() {
		show()
	} else if !postMain(show) {
		complete(errLoopStopped, false)
	}
	err := await(ch)
	if err != nil {
		// Nothing will be clicked.
		notifications.Lock()
		if notifications.byID[n.id] == n {
			if shown {
				notifications.byID[n.id] = previous
			} else {
				delete(notifications.byID, n.id)
			}
		}
		notifications.Unlock()
	}
	return err
}

// Close removes the notification, unless another one sharing its ID is
// shown: then that one replaced this one, which is already gone, and
// closing must not remove the replacement. A notification with the ID of
// one an earlier run showed, which no notification of this run holds,
// removes that one.
func (n *Notification) Close() {
	notifications.Lock()
	if current := notifications.byID[n.id]; current != nil && current != n {
		notifications.Unlock()
		return
	}
	delete(notifications.byID, n.id)
	notifications.Unlock()
	onMain(func() {
		// A replacement shown since this Close posted may own the
		// ID by now: remove only if none does, as the cancellation
		// cleanup in Show does.
		notifications.Lock()
		replaced := notifications.byID[n.id] != nil
		notifications.Unlock()
		if !replaced {
			backend().RemoveNotification(n.id)
		}
	})
}

// ClearNotifications removes the app's notifications, on macOS those of
// earlier runs left in Notification Center too. An app calls it as it
// comes to the front, so that what the user has seen in the app does not
// wait there:
//
//	mygo.App.OnDidBecomeActive(func() { mygo.ClearNotifications() })
func ClearNotifications() {
	notifications.Lock()
	clear(notifications.byID)
	notifications.Unlock()
	onMain(func() { backend().RemoveAllNotifications() })
}

// OnClick is called when the user clicks the notification.
func (n *Notification) OnClick(fn func()) (off func()) { return n.onClick.add(fn, false) }

// OnAction is called with the ID of the action
// (NotificationOptions.Actions) the user taps on the notification, which
// is gone then: the system removed it, or MyGo did.
func (n *Notification) OnAction(fn func(action string)) (off func()) {
	return n.onAction.add(fn, false)
}

// notificationAction reports the user's tap of an action: the
// notification is gone, and a Notification showing its ID again is a new
// one, which Close of this one must not remove.
func notificationAction(id, action string) {
	notifications.Lock()
	n := notifications.byID[id]
	delete(notifications.byID, id)
	notifications.Unlock()
	if n != nil {
		fire1(&n.onAction, action)
	}
	for _, fn := range App.onNotificationAction.snapshot() {
		fn(id, action)
	}
}

func notificationClicked(id string) {
	notifications.Lock()
	n := notifications.byID[id]
	notifications.Unlock()
	if n != nil {
		fire(&n.onClick)
	}
	fire1(&App.onNotificationClick, id)
}
