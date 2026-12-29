package mobile

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/unsupported"
	"github.com/egoist/mygo/transfer"
)

type appController struct {
	unsupported.App
	b *Backend
}

func (a appController) IsActive() bool { return a.b.front() != nil }

// SetBadge shows the count label holds on the app's icon; "" clears it.
// The icon shows only numbers: other text is ignored. A push's badge sets
// the same number, so this also corrects one a missed push left behind.
func (a appController) SetBadge(label string) {
	n := 0
	if label != "" {
		v, err := strconv.Atoi(label)
		if err != nil || v < 0 {
			return
		}
		n = v
	}
	a.b.badge = n
	a.b.call(&wire.SetAppBadge{Count: n}, nil)
}

// Badge returns the label SetBadge last showed.
func (a appController) Badge() string {
	if a.b.badge > 0 {
		return strconv.Itoa(a.b.badge)
	}
	return ""
}

func (a appController) PreferredLanguages() []string {
	if l := a.b.appInfo().Languages; len(l) > 0 {
		return l
	}
	return []string{"en-US"}
}

func (a appController) Region() platform.Region {
	i := a.b.appInfo()
	return platform.Region{Locale: i.RegionLocale, FirstWeekday: i.FirstWeekday, HourCycle: i.HourCycle}
}

func (a appController) Package() (platform.PackageInfo, bool) {
	i := a.b.appInfo()
	if i.Identifier == "" {
		return platform.PackageInfo{}, false
	}
	return platform.PackageInfo{Name: i.Name, Version: i.Version, Identifier: i.Identifier}, true
}

// URL schemes are the bundle's (Info.plist) and the manifest's: the
// system knows them as the app is installed.
func (a appController) RegisterURLScheme(string, string, string) error    { return nil }
func (a appController) IsURLSchemeRegistered(string, string, string) bool { return true }

type dialogs struct {
	unsupported.Dialogs
	b *Backend
}

func (d dialogs) ShowMessageBox(_ platform.Window, o *platform.MessageBoxOptions, cb func(platform.MessageBoxResult, error)) {
	buttons := o.Buttons
	if len(buttons) == 0 {
		buttons = []string{"OK"}
	}
	req := d.b.request(func(r wire.Reader) {
		var e wire.MessageBoxResultEvent
		e.Decode(&r)
		cb(platform.MessageBoxResult{Response: e.Response, CheckboxChecked: o.CheckboxChecked}, nil)
	})
	d.b.call(&wire.MessageBox{Req: req, Type: o.Type, Title: o.Title, Message: o.Message, Detail: o.Detail,
		Buttons: buttons, DefaultID: o.DefaultID, CancelID: o.CancelID}, nil)
}

// ShowOpenDialog shows the system's picker of documents, which gives the
// app copies of the files chosen, in its temporary directory: phones give
// apps no paths of other apps' files.
func (d dialogs) ShowOpenDialog(_ platform.Window, o *platform.OpenDialogOptions, cb func([]string, error)) {
	exts, mimes := filterTypes(o.Filters)
	req := d.b.request(func(r wire.Reader) {
		var e wire.FilesResultEvent
		e.Decode(&r)
		cb(e.Paths, errorOf(e.Error))
	})
	d.b.call(&wire.OpenFiles{Req: req, Multiple: o.Multiple, Directories: o.OpenDirectories && !o.OpenFiles, Extensions: exts, MIMETypes: mimes}, nil)
}

// filterTypes gives the extensions and the MIME types of a dialog's
// filters, for the phones' pickers, which have no choice of filter: they
// offer the files of all of them, and none given is every file, as one
// filter that takes them all makes it.
func filterTypes(filters []platform.FileFilter) (exts, mimes []string) {
	for _, f := range filters {
		if slices.Contains(f.Extensions, "*") || slices.Contains(f.MIMETypes, "*") || slices.Contains(f.MIMETypes, "*/*") {
			return nil, nil
		}
		for _, e := range f.Extensions {
			exts = append(exts, strings.TrimPrefix(e, "."))
		}
		for _, m := range f.MIMETypes {
			mimes = append(mimes, strings.ToLower(m))
		}
	}
	return exts, mimes
}

// ShowSaveDialog answers with a temporary file for the app to write, as phones
// have no paths of other apps' folders; DialogModule.SaveData has the user
// choose where a copy of it goes.
func (d dialogs) ShowSaveDialog(_ platform.Window, o *platform.SaveDialogOptions, cb func(string, error)) {
	name := filepath.Base(o.DefaultPath)
	if name == "." || name == "/" || name == "" {
		name = "Untitled"
	}
	dir, err := os.MkdirTemp(d.b.appInfo().TempDir, "save")
	if err != nil {
		cb("", err)
		return
	}
	cb(filepath.Join(dir, name), nil)
}

type clipboard struct {
	unsupported.Clipboard
	b *Backend
}

func (c clipboard) ReadImage() []byte {
	var r wire.ClipboardImageReply
	c.b.call(&wire.ClipboardImage{}, &r)
	return r.PNG
}

func (c clipboard) WriteImage(png []byte) error {
	c.b.call(&wire.SetClipboardImage{PNG: png}, nil)
	return nil
}

func (c clipboard) ReadText() string {
	var r wire.ClipboardTextReply
	c.b.call(&wire.ClipboardText{}, &r)
	return r.Text
}

func (c clipboard) WriteText(s string) { c.b.call(&wire.SetClipboardText{Text: s}, nil) }

func (c clipboard) Clear() { c.WriteText("") }

func (c clipboard) AvailableFormats() []string {
	var out []string
	if _, ok := c.text(); ok {
		out = append(out, "text/plain")
	}
	if len(c.ReadImage()) > 0 {
		out = append(out, "image/png")
	}
	return out
}

func (c clipboard) text() (string, bool) {
	var r wire.ClipboardTextReply
	c.b.call(&wire.ClipboardText{}, &r)
	return r.Text, r.OK
}

func (c clipboard) Formats() []transfer.Format {
	var out []transfer.Format
	if _, ok := c.text(); ok {
		out = append(out, transfer.Text)
	}
	if len(c.ReadImage()) > 0 {
		out = append(out, transfer.PNG)
	}
	return out
}

func (c clipboard) ReadData(formats []transfer.Format) (transfer.Data, error) {
	var reps []transfer.Representation
	for _, f := range formats {
		switch f {
		case transfer.Text:
			if s, ok := c.text(); ok {
				reps = append(reps, transfer.Bytes(transfer.Text, []byte(s)))
			}
		case transfer.PNG:
			if png := c.ReadImage(); len(png) > 0 {
				reps = append(reps, transfer.Bytes(transfer.PNG, png))
			}
		}
	}
	if len(reps) == 0 {
		return transfer.Data{}, nil
	}
	return transfer.New(transfer.NewItem(reps...)), nil
}

// WatchChanges is unsupported: neither system tells an app in the
// background of the clipboard's changes.
func (c clipboard) WatchChanges(func()) (func(), error) { return nil, platform.ErrUnsupported }

// WriteData writes d. Phones keep no concealed flag the app can set
// through these calls, so concealed is ignored.
func (c clipboard) WriteData(d transfer.Data, _ bool, _ func()) error {
	wrote := false
	if b, err := d.Read(transfer.PNG); err == nil {
		c.WriteImage(b)
		wrote = true
	}
	// The system's clipboard holds one or the other through these calls:
	// text, what's pasted most, wins.
	if b, err := d.Read(transfer.Text); err == nil {
		c.WriteText(string(b))
		wrote = true
	}
	if !wrote {
		return errUnsupported
	}
	return nil
}

func (c clipboard) Flush() error { return nil }

type shell struct {
	unsupported.Shell
	b *Backend
}

func (s shell) OpenExternal(url string) error {
	var r wire.OpenURLReply
	s.b.call(&wire.OpenURL{URL: url}, &r)
	if !r.OK {
		return errors.New("mygo: no app opens " + url)
	}
	return nil
}

// OpenPath shares the file, as phones open another app's documents.
func (s shell) OpenPath(path string) error {
	s.b.call(&wire.ShareFile{Path: path}, nil)
	return nil
}

func (s shell) ShowItemInFolder(path string) { s.b.call(&wire.ShareFile{Path: path}, nil) }

// Phones have no trash, no Quick Look of the app's own and no default
// apps the app can ask for.
func (shell) TrashItemResult(string) (string, error) { return "", platform.ErrUnsupported }
func (shell) PreviewItem(string) error               { return platform.ErrUnsupported }
func (shell) DefaultApp(string) (platform.Application, error) {
	return platform.Application{}, platform.ErrUnsupported
}

func (s shell) Beep() { s.b.call(&wire.Haptic{Kind: "warning"}, nil) }

type screen struct {
	unsupported.Screen
	b *Backend
}

func (s screen) Displays() []platform.Display {
	var r wire.ScreenReply
	s.b.call(&wire.Screen{}, &r)
	rect := platform.Rect{Width: int(r.Width + 0.5), Height: int(r.Height + 0.5)}
	work := rect
	if w := s.b.front(); w != nil {
		work = platform.Rect{X: int(w.insets.Left), Y: int(w.insets.Top),
			Width: int(r.Width - w.insets.Left - w.insets.Right), Height: int(r.Height - w.insets.Top - w.insets.Bottom)}
	}
	return []platform.Display{{ID: 1, Label: s.b.appInfo().Model, Bounds: rect, WorkArea: work, ScaleFactor: r.Scale,
		Internal: true, Primary: true}}
}

type theme struct {
	unsupported.Theme
	b *Backend
}

func (t theme) IsDark() bool { return t.b.dark }

func (t theme) SetSource(source string) { t.b.call(&wire.SetAppearance{Source: source}, nil) }

func (t theme) Preferences() platform.Preferences {
	var r wire.ThemeReply
	t.b.call(&wire.Theme{}, &r)
	p := platform.Preferences{Accent: colorOf(r.Accent), ReduceMotion: r.ReduceMotion,
		ReduceTransparency: r.ReduceTransparency, HighContrast: r.IncreaseContrast, TextScale: r.TextScale,
		Touch: platform.TouchConfig{Slop: r.TouchSlop, PagingSlop: r.PagingTouchSlop, LongPress: int(r.LongPressTimeout),
			MinFling: r.MinimumFling, MaxFling: r.MaximumFling}}
	p.Pointer, p.AnyPointer, p.NoHover, p.NoAnyHover = pointingDevices(r.Touchscreen, r.Mouse)
	return p
}

// pointingDevices returns how accurate the primary pointing device is and
// the most accurate of all, and whether they cannot hover: the touch
// screen is the primary one where there is one, also with a mouse, a
// touchpad or a pen, which point finely and hover.
func pointingDevices(touchscreen, mouse bool) (primary, finest platform.PointerAccuracy, noHover, noneHover bool) {
	switch {
	case touchscreen && mouse:
		return platform.PointerCoarse, platform.PointerFine, true, false
	case touchscreen:
		return platform.PointerCoarse, platform.PointerCoarse, true, true
	case mouse:
		return platform.PointerFine, platform.PointerFine, false, false
	}
	return platform.PointerNone, platform.PointerNone, true, true
}

type power struct {
	unsupported.Power
	b *Backend
}

// KeepRunning keeps the app running a while once it goes to the
// background, for the work the user started finishing: iOS's background
// task (beginBackgroundTask), about 30 seconds, and Android's short
// foreground service, with reason in its notification, about 3 minutes.
// The host holds one for all of the app's holds, from the first to the
// last release. Work that must wait for the system goes to
// plugins/background.
func (p power) KeepRunning(reason string) func() {
	p.b.keepRunning++
	if p.b.keepRunning == 1 {
		p.b.call(&wire.KeepRunning{On: true, Reason: reason}, nil)
	}
	return func() {
		p.b.keepRunning--
		if p.b.keepRunning == 0 {
			p.b.call(&wire.KeepRunning{On: false}, nil)
		}
	}
}

// KeepAwake keeps the screen on, as phones keep apps running while their
// screens show them, until the last of the app's holds is released.
func (p power) KeepAwake(_ bool, _ string) func() {
	p.b.keepAwake++
	if p.b.keepAwake == 1 {
		p.b.call(&wire.KeepAwake{On: true}, nil)
	}
	return func() {
		p.b.keepAwake--
		if p.b.keepAwake == 0 {
			p.b.call(&wire.KeepAwake{On: false}, nil)
		}
	}
}

func (p power) OnBattery() bool {
	var r wire.BatteryReply
	p.b.call(&wire.Battery{}, &r)
	return !r.Charging
}

type network struct {
	unsupported.Network
	b *Backend
}

func (n network) Watch() { n.b.call(&wire.WatchNetwork{}, nil) }

func (n network) Status() platform.NetworkStatus {
	var r wire.NetworkStatusReply
	n.b.call(&wire.NetworkStatus{}, &r)
	return platform.NetworkStatus{Online: r.Online, Metered: r.Metered}
}

type secrets struct {
	unsupported.Secrets
	b *Backend
}

// SetSecret stores the secret, and when the host says it does that off
// its UI thread (Android, making a keystore key), waits for its
// SecretResult.
func (s secrets) SetSecret(service, account string, value []byte, options platform.SecretOptions) error {
	req, ch := s.b.secretRequest()
	var r wire.SecretSetReply
	s.b.call(&wire.SecretSet{Service: service, Account: account, Value: value,
		ThisDeviceOnly: options.ThisDeviceOnly, Presence: int(options.Presence), Req: req}, &r)
	if r.Pending {
		e := <-ch
		return secretError(e.Error, e.Code)
	}
	s.b.secretForget(req)
	return secretError(r.Error, r.Code)
}

// Secret reads the secret, and when the host says that takes the user,
// waits for its SecretResult: the host asks them off its UI thread (iOS)
// or with the system's prompt (Android).
func (s secrets) Secret(service, account, prompt string) ([]byte, error) {
	req, ch := s.b.secretRequest()
	var r wire.SecretGetReply
	s.b.call(&wire.SecretGet{Service: service, Account: account, Req: req, Prompt: prompt}, &r)
	e := wire.SecretResultEvent{Value: r.Value, Found: r.Found, Error: r.Error, Code: r.Code}
	if r.Pending {
		e = <-ch
	} else {
		s.b.secretForget(req)
	}
	if err := secretError(e.Error, e.Code); err != nil {
		return nil, err
	}
	if !e.Found {
		return nil, platform.ErrSecretNotFound
	}
	return e.Value, nil
}

// secretRequest returns a request of a SecretGet or SecretSet, and where
// its SecretResult comes if the host answers Pending.
func (b *Backend) secretRequest() (int, chan wire.SecretResultEvent) {
	ch := make(chan wire.SecretResultEvent, 1)
	b.secretMu.Lock()
	defer b.secretMu.Unlock()
	if b.secretReads == nil {
		b.secretReads = map[int]chan wire.SecretResultEvent{}
	}
	b.nextSecretReq++
	b.secretReads[b.nextSecretReq] = ch
	return b.nextSecretReq, ch
}

// secretForget forgets a request the host answered at once.
func (b *Backend) secretForget(req int) {
	b.secretMu.Lock()
	delete(b.secretReads, req)
	b.secretMu.Unlock()
}

// secretAnswered hands a SecretResult to the call waiting for it.
func (b *Backend) secretAnswered(msg []byte) {
	r := wire.Reader{Buf: msg}
	r.Uvarint()
	var e wire.SecretResultEvent
	e.Decode(&r)
	b.secretMu.Lock()
	ch := b.secretReads[e.Req]
	delete(b.secretReads, e.Req)
	b.secretMu.Unlock()
	if ch != nil {
		ch <- e
	}
}

// secretError is the error of a host's answer about a secret: its
// message, and its code (SecretGet).
func secretError(msg string, code int) error {
	switch code {
	case 1:
		return platform.ErrSecretCanceled
	case 2:
		return platform.ErrSecretInvalidated
	case 3:
		return platform.Unsupported(msg)
	}
	return errorOf(msg)
}

func (s secrets) DeleteSecret(service, account string) error {
	var r wire.SecretDeleteReply
	s.b.call(&wire.SecretDelete{Service: service, Account: account}, &r)
	return errorOf(r.Error)
}
