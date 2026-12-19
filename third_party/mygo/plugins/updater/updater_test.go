package updater

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/plugins/updater/internal/frontend"
	"github.com/egoist/mygo/plugins/updater/internal/markdown"
	"github.com/egoist/mygo/ui"
)

// harness runs the updater without windows: its open function records the sessions
// that would show one.
type harness struct {
	t          *testing.T
	u          *updater
	dir        string
	presented  chan *session
	relaunches atomic.Int32
	checks     atomic.Int32
	// result is what checks find.
	result func(ctx context.Context) (*release, error)
}

func newHarness(t *testing.T, opts Options) *harness {
	h := &harness{t: t, dir: t.TempDir(), presented: make(chan *session, 10)}
	saved := []func(){
		func(e func() bool) func() { return func() { enabled = e } }(enabled),
		func(c func(context.Context) (*release, error)) func() { return func() { check = c } }(check),
		func(r func(...string)) func() { return func() { relaunch = r } }(relaunch),
		func(v func() string) func() { return func() { appVersion = v } }(appVersion),
		func(l func() string) func() { return func() { locale = l } }(locale),
		func(d func() (string, error)) func() { return func() { stateDir = d } }(stateDir),
		func(r func(func())) func() { return func() { runOnMain = r } }(runOnMain),
	}
	t.Cleanup(func() {
		for _, restore := range saved {
			restore()
		}
	})
	enabled = func() bool { return true }
	h.result = func(context.Context) (*release, error) { return nil, nil }
	check = func(ctx context.Context) (*release, error) {
		h.checks.Add(1)
		return h.result(ctx)
	}
	relaunch = func(...string) { h.relaunches.Add(1) }
	appVersion = func() string { return "1.0.0" }
	locale = func() string { return "en-US" }
	stateDir = func() (string, error) { return h.dir, nil }
	runOnMain = func(fn func()) { fn() }
	h.u = newUpdater(opts, func(s *session) { h.presented <- s })
	return h
}

// begin starts a check and returns a channel closed when it ends.
func (h *harness) begin(user bool) chan struct{} {
	done := make(chan struct{})
	go func() {
		h.u.begin(user)
		close(done)
	}()
	return done
}

// shown returns the session that shows a window.
func (h *harness) shown() *session {
	h.t.Helper()
	select {
	case s := <-h.presented:
		return s
	case <-time.After(wait.Guard):
		h.t.Fatal("no window was shown")
		return nil
	}
}

func (h *harness) noWindow() {
	h.t.Helper()
	select {
	case s := <-h.presented:
		v, _ := s.Current()
		h.t.Fatalf("a window was shown: %q", v.Title)
	default:
	}
}

// waitView waits for s to show a view whose title starts with title.
func waitView(t *testing.T, s *session, title string) view {
	t.Helper()
	deadline := time.After(wait.Guard)
	for {
		v, changed := s.Current()
		if strings.HasPrefix(v.Title, title) {
			return v
		}
		select {
		case <-changed:
		case <-deadline:
			t.Fatalf("view %q, want %q", v.Title, title)
		}
	}
}

func waitDone(t *testing.T, done chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(wait.Guard):
		t.Fatal("the check did not end")
	}
}

func (h *harness) saved() state {
	h.t.Helper()
	var st state
	data, err := os.ReadFile(filepath.Join(h.dir, stateFile))
	if err != nil {
		h.t.Fatal(err)
	}
	if err := json.Unmarshal(data, &st); err != nil {
		h.t.Fatal(err)
	}
	return st
}

func newRelease(version string, install func(ctx context.Context, progress func(downloaded, total int64)) error) *release {
	if install == nil {
		install = func(context.Context, func(int64, int64)) error { return nil }
	}
	return &release{version: version, notes: "### Fixed\n\n- A **bug**", install: install}
}

func TestUpToDate(t *testing.T) {
	checked := time.Date(2026, 10, 16, 9, 30, 0, 0, time.UTC)
	t.Cleanup(func(n func() time.Time) func() { return func() { now = n } }(now))
	now = func() time.Time { return checked }
	h := newHarness(t, Options{})
	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "You’re up to date!")
	if !strings.Contains(v.Message, "1.0.0 is currently the newest version") {
		t.Errorf("message %q", v.Message)
	}
	s.Respond(v.Prompt, actionOK, false)
	waitDone(t, done)
	if h.u.session != nil {
		t.Error("the session was not cleared")
	}
	if st := h.saved(); !st.LastCheck.Equal(checked) {
		t.Errorf("last check %v, want %v", st.LastCheck, checked)
	}
}

func TestInstallAndRelaunch(t *testing.T) {
	h := newHarness(t, Options{})
	proceed := make(chan struct{})
	h.result = func(context.Context) (*release, error) {
		return newRelease("2.0.0", func(ctx context.Context, progress func(int64, int64)) error {
			progress(5e6, 20e6)
			<-proceed
			progress(20e6, 20e6)
			return nil
		}), nil
	}
	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "A new version of")
	if !v.Release || !v.Checkbox || v.Checked || !strings.Contains(markdown.HTML(v.Notes), "<li>A <strong>bug</strong></li>") {
		t.Errorf("available view: %+v", v)
	}
	if !strings.Contains(v.Message, "2.0.0 is now available—you have 1.0.0") {
		t.Errorf("message %q", v.Message)
	}
	if len(v.Buttons) != 3 || v.Buttons[0].Action != actionSkip || !v.Buttons[0].Aside || !v.Buttons[2].Default {
		t.Errorf("buttons %+v", v.Buttons)
	}
	s.Respond(v.Prompt, actionInstall, true)

	v = waitView(t, s, "Downloading update…")
	wait.Until(t, "a quarter downloaded", func() bool {
		v, _ = s.Current()
		return v.Progress == 0.25
	})
	if v.Message != "5.0 MB of 20.0 MB" || !v.Bar || v.Release {
		t.Errorf("downloading view: %+v", v)
	}
	close(proceed)
	v = waitView(t, s, "Ready to Relaunch")
	if !strings.Contains(v.Message, "2.0.0 is installed") {
		t.Errorf("message %q", v.Message)
	}
	s.Respond(v.Prompt, actionRelaunch, false)
	waitDone(t, done)
	if h.relaunches.Load() != 1 {
		t.Error("the app did not relaunch")
	}
	if !h.saved().AutomaticDownloads {
		t.Error("the checkbox was not saved")
	}

	// The update runs at the next launch: checks do not offer it again.
	checks := h.checks.Load()
	waitDone(t, h.begin(false))
	h.noWindow()
	done = h.begin(true)
	s = h.shown()
	v = waitView(t, s, "Ready to Relaunch")
	s.Respond(v.Prompt, actionLater, false)
	waitDone(t, done)
	if h.checks.Load() != checks {
		t.Error("checked again after installing")
	}
	if h.relaunches.Load() != 1 {
		t.Error("Later relaunched")
	}
}

// releaseInstalls returns a release whose install sends its version to
// installed.
func releaseInstalls(version string, installed chan<- string) *release {
	return newRelease(version, func(context.Context, func(int64, int64)) error {
		installed <- version
		return nil
	})
}

// A release that came out while the window offered an older one is the
// one Install installs.
func TestInstallNewerRelease(t *testing.T) {
	h := newHarness(t, Options{})
	installed := make(chan string, 2)
	h.result = func(context.Context) (*release, error) { return releaseInstalls("2.0.0", installed), nil }
	done := h.begin(false)
	s := h.shown()
	v := waitView(t, s, "A new version of")
	h.result = func(context.Context) (*release, error) { return releaseInstalls("2.1.0", installed), nil }
	s.Respond(v.Prompt, actionInstall, false)
	v = waitView(t, s, "Ready to Relaunch")
	if !strings.Contains(v.Message, "2.1.0 is installed") {
		t.Errorf("message %q", v.Message)
	}
	if got := wait.For(t, "the install", installed); got != "2.1.0" {
		t.Errorf("installed %s, want 2.1.0", got)
	}
	s.Respond(v.Prompt, actionLater, false)
	waitDone(t, done)
	if h.u.available != "2.1.0" || h.u.installed == nil || h.u.installed.version != "2.1.0" {
		t.Errorf("available %q, installed %+v", h.u.available, h.u.installed)
	}
	if n := h.checks.Load(); n != 2 {
		t.Errorf("%d checks, want 2", n)
	}
}

// When checking again before installing fails, Install installs the
// release the window shows.
func TestInstallRecheckFails(t *testing.T) {
	h := newHarness(t, Options{})
	installed := make(chan string, 2)
	h.result = func(context.Context) (*release, error) { return releaseInstalls("2.0.0", installed), nil }
	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "A new version of")
	h.result = func(context.Context) (*release, error) { return nil, errors.New("offline") }
	s.Respond(v.Prompt, actionInstall, false)
	v = waitView(t, s, "Ready to Relaunch")
	if !strings.Contains(v.Message, "2.0.0 is installed") {
		t.Errorf("message %q", v.Message)
	}
	if got := wait.For(t, "the install", installed); got != "2.0.0" {
		t.Errorf("installed %s, want 2.0.0", got)
	}
	s.Respond(v.Prompt, actionLater, false)
	waitDone(t, done)
	if h.u.available != "2.0.0" {
		t.Errorf("available %q", h.u.available)
	}
	if n := h.checks.Load(); n != 2 {
		t.Errorf("%d checks, want 2", n)
	}
}

// CheckForUpdates while the window offers an update checks again, and the
// window then offers the newer version that came out.
func TestCheckWhileOffering(t *testing.T) {
	h := activateAvailabilityHarness(t)
	installed := make(chan string, 2)
	h.result = func(context.Context) (*release, error) { return releaseInstalls("2.0.0", installed), nil }
	done := h.begin(false)
	s := h.shown()
	waitView(t, s, "A new version of")
	if AvailableVersion() != "2.0.0" {
		t.Fatalf("available %q", AvailableVersion())
	}
	h.result = func(context.Context) (*release, error) {
		r := releaseInstalls("2.1.0", installed)
		r.notes = "- Newer"
		return r, nil
	}
	waitDone(t, h.begin(true)) // returns at once
	wait.Until(t, "the window offers 2.1.0", func() bool {
		v, _ := s.Current()
		return strings.Contains(v.Message, "2.1.0 is now available")
	})
	v, _ := s.Current()
	if !strings.Contains(markdown.HTML(v.Notes), "Newer") {
		t.Errorf("notes %q", markdown.HTML(v.Notes))
	}
	if AvailableVersion() != "2.1.0" {
		t.Errorf("available %q", AvailableVersion())
	}
	wait.Until(t, "the window promoted", s.User)
	h.noWindow() // the same window, not another one
	s.Respond(v.Prompt, actionInstall, false)
	v = waitView(t, s, "Ready to Relaunch")
	if got := wait.For(t, "the install", installed); got != "2.1.0" {
		t.Errorf("installed %s, want 2.1.0", got)
	}
	s.Respond(v.Prompt, actionLater, false)
	waitDone(t, done)
}

// A window keeps the language it opened in; after the app's language
// changes, the next window and the menu item take the new one.
func TestLanguageChange(t *testing.T) {
	h := newHarness(t, Options{})
	proceed := make(chan struct{})
	h.result = func(context.Context) (*release, error) {
		return newRelease("2.0.0", func(ctx context.Context, progress func(int64, int64)) error {
			<-proceed
			return nil
		}), nil
	}
	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "A new version of")
	s.Respond(v.Prompt, actionInstall, false)
	waitView(t, s, "Downloading update…")
	locale = func() string { return "zh-Hans" }
	close(proceed)
	v = waitView(t, s, "Ready to Relaunch")
	if got := s.Texts(); got.Title != "Software Update" {
		t.Errorf("texts of the open window: %+v", got)
	}
	s.Respond(v.Prompt, actionLater, false)
	waitDone(t, done)

	done = h.begin(true)
	s = h.shown()
	v = waitView(t, s, "可以重新启动了")
	if got := s.Texts(); got.Title != "软件更新" {
		t.Errorf("texts of the next window: %+v", got)
	}
	s.Respond(v.Prompt, actionLater, false)
	waitDone(t, done)
	if got := h.u.text().MenuItem; got != "检查更新…" {
		t.Errorf("menu item %q", got)
	}
}

func TestSkipVersion(t *testing.T) {
	h := newHarness(t, Options{})
	h.result = func(context.Context) (*release, error) { return newRelease("2.0.0", nil), nil }
	done := h.begin(false)
	s := h.shown()
	if s.User() {
		t.Error("a background check counts as the user's")
	}
	v := waitView(t, s, "A new version of")
	s.Respond(v.Prompt, actionSkip, false)
	waitDone(t, done)
	if got := h.saved().SkippedVersion; got != "2.0.0" {
		t.Fatalf("skipped %q", got)
	}

	// Background checks leave it alone,
	waitDone(t, h.begin(false))
	h.noWindow()
	// the user still sees it,
	done = h.begin(true)
	s = h.shown()
	v = waitView(t, s, "A new version of")
	s.Respond(v.Prompt, actionLater, false)
	waitDone(t, done)
	// and a newer version is offered again.
	h.result = func(context.Context) (*release, error) { return newRelease("2.0.1", nil), nil }
	done = h.begin(false)
	s = h.shown()
	waitView(t, s, "A new version of")
	s.close()
	waitDone(t, done)
}

func TestAutomaticDownloads(t *testing.T) {
	h := newHarness(t, Options{})
	h.u.update(func(s *state) { s.AutomaticDownloads = true })
	installed := make(chan struct{})
	h.result = func(context.Context) (*release, error) {
		return newRelease("2.0.0", func(context.Context, func(int64, int64)) error {
			close(installed)
			return nil
		}), nil
	}
	waitDone(t, h.begin(false))
	<-installed
	h.noWindow()
	if h.u.installed == nil {
		t.Fatal("not installed")
	}
	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "Ready to Relaunch")
	s.Respond(v.Prompt, actionRelaunch, false)
	waitDone(t, done)
	if h.relaunches.Load() != 1 || h.checks.Load() != 1 {
		t.Errorf("relaunches %d, checks %d", h.relaunches.Load(), h.checks.Load())
	}
}

// A background install failure retries after the failure backoff (at most an
// hour) instead of waiting a full interval, even though the check itself
// updated LastCheck.
func TestAutomaticDownloadFailureRetries(t *testing.T) {
	base := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	cur := base
	t.Cleanup(func(n func() time.Time) func() { return func() { now = n } }(now))
	t.Cleanup(func(a func(time.Duration, func()) *time.Timer) func() { return func() { afterFunc = a } }(afterFunc))
	now = func() time.Time { return cur }

	var scheduled []time.Duration
	afterFunc = func(d time.Duration, _ func()) *time.Timer {
		scheduled = append(scheduled, d)
		tm := time.NewTimer(time.Hour)
		tm.Stop()
		return tm
	}

	h := newHarness(t, Options{})
	h.u.running = true
	h.u.update(func(s *state) { s.AutomaticDownloads = true })
	h.result = func(context.Context) (*release, error) {
		return newRelease("2.0.0", func(context.Context, func(int64, int64)) error {
			return errors.New("network timeout")
		}), nil
	}
	waitDone(t, h.begin(false))
	h.noWindow()
	if len(scheduled) != 1 || scheduled[0] != time.Hour {
		t.Fatalf("scheduled after background install failure = %v, want [1h]", scheduled)
	}
	if got := h.saved().LastCheck; !got.Equal(base) {
		t.Errorf("last check = %v, want %v", got, base)
	}
	if h.u.available != "2.0.0" {
		t.Errorf("available = %q, want 2.0.0", h.u.available)
	}

	// If the retry check an hour later fails offline, it still retries in an
	// hour rather than falling back to the 24h interval from LastCheck.
	cur = base.Add(time.Hour)
	h.result = func(context.Context) (*release, error) { return nil, errors.New("offline") }
	waitDone(t, h.begin(false))
	h.noWindow()
	if len(scheduled) != 2 || scheduled[1] != time.Hour {
		t.Fatalf("scheduled after failed retry check = %v, want [1h 1h]", scheduled)
	}

	// Turning automatic downloads off clears the pending install retry and
	// reschedules for the remaining normal interval (23h).
	h.u.setAutomaticDownloads(false)
	if len(scheduled) != 3 || scheduled[2] != 23*time.Hour {
		t.Fatalf("scheduled after disabling automatic downloads = %v, want [1h 1h 23h]", scheduled)
	}
}

func TestCloseWindowKeepsAutomaticDownloads(t *testing.T) {
	base := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	cur := base
	t.Cleanup(func(n func() time.Time) func() { return func() { now = n } }(now))
	now = func() time.Time { return cur }

	h := newHarness(t, Options{})
	active.Store(h.u)
	t.Cleanup(func() { active.Store(nil) })
	changes := make(chan struct{}, 10)
	off := OnChange(func() { changes <- struct{}{} })
	defer off()

	h.result = func(context.Context) (*release, error) { return newRelease("2.0.0", nil), nil }
	done := h.begin(true)
	s := h.shown()
	waitView(t, s, "A new version of")
	wait.For(t, "initial check change", changes)

	w := newWindow(s)
	w.fitter = func(int, int) {}
	tt := ui.NewTester(w.view, frontend.ReleaseWidth, frontend.ReleaseHeight)
	tt.Frame()
	if err := tt.Click(s.Texts().AutomaticDownloads); err != nil {
		t.Fatal(err)
	}
	wait.For(t, "checkbox OnChange", changes)
	// Closing the window via its titlebar close button runs win.OnClosed(s.cancel).
	s.cancel()
	waitDone(t, done)

	if !h.saved().AutomaticDownloads {
		t.Fatal("AutomaticDownloads was discarded on window close")
	}

	// Opening again shows the checkbox checked; unchecking and closing saves false.
	cur = base.Add(time.Minute)
	done = h.begin(true)
	s = h.shown()
	v := waitView(t, s, "A new version of")
	wait.For(t, "second check change", changes)
	if !v.Checked {
		t.Fatal("checkbox did not start checked on reopening")
	}
	w = newWindow(s)
	w.fitter = func(int, int) {}
	tt = ui.NewTester(w.view, frontend.ReleaseWidth, frontend.ReleaseHeight)
	tt.Frame()
	if err := tt.Click(s.Texts().AutomaticDownloads); err != nil {
		t.Fatal(err)
	}
	wait.For(t, "uncheck OnChange", changes)
	s.cancel()
	waitDone(t, done)

	if h.saved().AutomaticDownloads {
		t.Fatal("unchecking AutomaticDownloads was discarded on window close")
	}
}

func TestCheckboxPreservedAcrossRecheck(t *testing.T) {
	h := newHarness(t, Options{})
	h.result = func(context.Context) (*release, error) { return newRelease("2.0.0", nil), nil }
	done := h.begin(false)
	s := h.shown()
	waitView(t, s, "A new version of")
	s.SetAutomaticDownloads(true)

	h.result = func(context.Context) (*release, error) { return newRelease("2.1.0", nil), nil }
	waitDone(t, h.begin(true))
	wait.Until(t, "window offers 2.1.0", func() bool {
		v, _ := s.Current()
		return strings.Contains(v.Message, "2.1.0 is now available")
	})
	v, _ := s.Current()
	if !v.Checked {
		t.Errorf("checkbox was reset across recheck")
	}
	s.cancel()
	waitDone(t, done)
	if !h.saved().AutomaticDownloads {
		t.Errorf("AutomaticDownloads was not kept")
	}
}

// With OfferRelaunch, an update installed in the background shows the
// window offering to relaunch, as one the user installed does.
func TestAutomaticDownloadsOfferRelaunch(t *testing.T) {
	h := newHarness(t, Options{OfferRelaunch: true})
	h.u.update(func(s *state) { s.AutomaticDownloads = true })
	h.result = func(context.Context) (*release, error) { return newRelease("2.0.0", nil), nil }
	done := h.begin(false)
	s := h.shown()
	v := waitView(t, s, "Ready to Relaunch")
	if !strings.Contains(v.Message, "2.0.0 is installed") {
		t.Errorf("message %q", v.Message)
	}
	s.Respond(v.Prompt, actionLater, false)
	waitDone(t, done)
	if h.relaunches.Load() != 0 {
		t.Error("Later relaunched")
	}

	// Later leaves the update for the next launch: background checks do
	// not offer it again, and the user's check offers to relaunch.
	waitDone(t, h.begin(false))
	h.noWindow()
	done = h.begin(true)
	s = h.shown()
	v = waitView(t, s, "Ready to Relaunch")
	s.Respond(v.Prompt, actionRelaunch, false)
	waitDone(t, done)
	if h.relaunches.Load() != 1 || h.checks.Load() != 1 {
		t.Errorf("relaunches %d, checks %d", h.relaunches.Load(), h.checks.Load())
	}
}

func TestCancelDownload(t *testing.T) {
	h := newHarness(t, Options{})
	canceled := make(chan error, 1)
	h.result = func(context.Context) (*release, error) {
		return newRelease("2.0.0", func(ctx context.Context, progress func(int64, int64)) error {
			progress(1, 10)
			<-ctx.Done()
			canceled <- ctx.Err()
			return ctx.Err()
		}), nil
	}
	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "A new version of")
	s.Respond(v.Prompt, actionInstall, false)
	v = waitView(t, s, "Downloading update…")
	s.Respond(v.Prompt, actionCancel, false)
	waitDone(t, done)
	if err := wait.For(t, "the install to end", canceled); !errors.Is(err, context.Canceled) {
		t.Errorf("install ended with %v", err)
	}
	if h.u.installed != nil {
		t.Error("a canceled update counts as installed")
	}
}

func TestCheckErrors(t *testing.T) {
	h := newHarness(t, Options{})
	h.result = func(context.Context) (*release, error) { return nil, errors.New("offline") }
	waitDone(t, h.begin(false))
	h.noWindow()
	if h.u.failed.IsZero() {
		t.Error("the failure was not recorded")
	}

	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "Update Error!")
	if v.Detail != "offline" {
		t.Errorf("detail %q", v.Detail)
	}
	s.Respond(v.Prompt, actionOK, false)
	waitDone(t, done)

	h.result = func(context.Context) (*release, error) {
		return newRelease("2.0.0", func(context.Context, func(int64, int64)) error {
			return errors.New("bad signature")
		}), nil
	}
	done = h.begin(true)
	s = h.shown()
	v = waitView(t, s, "A new version of")
	s.Respond(v.Prompt, actionInstall, false)
	v = waitView(t, s, "Update Error!")
	if v.Detail != "bad signature" || !strings.Contains(v.Message, "installing") {
		t.Errorf("error view %+v", v)
	}
	s.Respond(v.Prompt, actionOK, false)
	waitDone(t, done)
}

func TestErrorDetail(t *testing.T) {
	var seen []error
	h := newHarness(t, Options{ErrorDetail: func(err error) string {
		seen = append(seen, err)
		return "the update server is unreachable"
	}})
	h.result = func(context.Context) (*release, error) { return nil, errors.New("offline") }
	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "Update Error!")
	if v.Detail != "the update server is unreachable" {
		t.Errorf("detail %q", v.Detail)
	}
	s.Respond(v.Prompt, actionOK, false)
	waitDone(t, done)
	if len(seen) != 1 || seen[0].Error() != "offline" {
		t.Errorf("the errors %v", seen)
	}

	h.result = func(context.Context) (*release, error) {
		return newRelease("2.0.0", func(context.Context, func(int64, int64)) error {
			return errors.New("bad signature")
		}), nil
	}
	done = h.begin(true)
	s = h.shown()
	v = waitView(t, s, "A new version of")
	s.Respond(v.Prompt, actionInstall, false)
	v = waitView(t, s, "Update Error!")
	if v.Detail != "the update server is unreachable" {
		t.Errorf("detail %q", v.Detail)
	}
	s.Respond(v.Prompt, actionOK, false)
	waitDone(t, done)
}

func TestErrorDetailHidden(t *testing.T) {
	h := newHarness(t, Options{ErrorDetail: func(error) string { return "" }})
	h.result = func(context.Context) (*release, error) { return nil, errors.New("offline") }
	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "Update Error!")
	if v.Detail != "" {
		t.Errorf("detail %q", v.Detail)
	}
	s.Respond(v.Prompt, actionOK, false)
	waitDone(t, done)
}

func TestUnavailable(t *testing.T) {
	h := newHarness(t, Options{})
	enabled = func() bool { return false }
	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "Updates Unavailable")
	s.Respond(v.Prompt, actionOK, false)
	waitDone(t, done)
	if h.checks.Load() != 0 {
		t.Error("checked for updates")
	}
}

func TestResponses(t *testing.T) {
	h := newHarness(t, Options{})
	h.result = func(context.Context) (*release, error) { return newRelease("2.0.0", nil), nil }
	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "A new version of")
	s.Respond(v.Prompt-1, actionSkip, false)   // an earlier prompt
	s.Respond(v.Prompt, actionRelaunch, false) // no such button
	s.Respond(v.Prompt, actionLater, false)    // counts
	s.Respond(v.Prompt, actionSkip, false)     // a second response
	waitDone(t, done)
	if st := h.saved(); st.SkippedVersion != "" {
		t.Errorf("skipped %q", st.SkippedVersion)
	}
}

func TestPromote(t *testing.T) {
	h := newHarness(t, Options{})
	proceed := make(chan struct{})
	h.result = func(context.Context) (*release, error) {
		<-proceed
		return nil, nil
	}
	done := h.begin(false)
	for h.checks.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	h.noWindow()
	waitDone(t, h.begin(true)) // returns at once
	s := h.shown()
	waitView(t, s, "Checking for updates…")
	close(proceed)
	v := waitView(t, s, "You’re up to date!")
	s.Respond(v.Prompt, actionOK, false)
	waitDone(t, done)
	if h.checks.Load() != 1 {
		t.Errorf("%d checks", h.checks.Load())
	}
}

func TestCancelCheck(t *testing.T) {
	h := newHarness(t, Options{})
	h.result = func(ctx context.Context) (*release, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	done := h.begin(true)
	s := h.shown()
	v := waitView(t, s, "Checking for updates…")
	s.Respond(v.Prompt, actionCancel, false)
	waitDone(t, done)
	if !h.u.failed.IsZero() {
		t.Error("canceling counts as a failure")
	}
}

func TestPreferences(t *testing.T) {
	h := newHarness(t, Options{DisableAutomaticChecks: true})
	active.Store(h.u)
	t.Cleanup(func() { active.Store(nil) })
	if AutomaticChecks() || AutomaticDownloads() || !LastCheck().IsZero() {
		t.Fatal("wrong defaults")
	}
	SetAutomaticChecks(true)
	SetAutomaticDownloads(true)
	if !AutomaticChecks() || !AutomaticDownloads() {
		t.Fatal("not set")
	}
	// Another run reads them back.
	u := newUpdater(Options{DisableAutomaticChecks: true}, nil)
	u.load()
	if !u.automaticChecks() || !u.state.AutomaticDownloads {
		t.Errorf("state %+v", u.state)
	}
	if u := newUpdater(Options{}, nil); u.opts.Interval != 24*time.Hour {
		t.Errorf("interval %v", u.opts.Interval)
	}
}

func TestOnChange(t *testing.T) {
	h := newHarness(t, Options{})
	active.Store(h.u)
	t.Cleanup(func() { active.Store(nil) })
	changes := make(chan struct{}, 10)
	off := OnChange(func() { changes <- struct{}{} })
	told := func(want bool, what string) {
		t.Helper()
		wait := 50 * time.Millisecond
		if want {
			wait = 5 * time.Second
		}
		select {
		case <-changes:
			if !want {
				t.Errorf("%s: told of a change", what)
			}
		case <-time.After(wait):
			if want {
				t.Errorf("%s: not told", what)
			}
		}
	}

	SetAutomaticDownloads(true)
	told(true, "SetAutomaticDownloads")
	SetAutomaticDownloads(true)
	told(false, "the same value")

	waitDone(t, h.begin(false))
	told(true, "a check")
	h.result = func(context.Context) (*release, error) { return nil, errors.New("offline") }
	waitDone(t, h.begin(false))
	told(false, "a failed check")

	h.result = func(context.Context) (*release, error) { return newRelease("2.0.0", nil), nil }
	done := h.begin(true)
	s := h.shown()
	told(true, "the user's check")
	v := waitView(t, s, "A new version of")
	s.Respond(v.Prompt, actionSkip, true)
	waitDone(t, done)
	told(true, "Skip This Version")

	off()
	SetAutomaticDownloads(false)
	told(false, "a function removed")
}

func TestOnInstalled(t *testing.T) {
	h := newHarness(t, Options{})
	active.Store(h.u)
	t.Cleanup(func() { active.Store(nil) })
	installs := make(chan struct{}, 10)
	off := OnInstalled(func() { installs <- struct{}{} })
	told := func(want int, what string) {
		t.Helper()
		for range want {
			select {
			case <-installs:
			case <-time.After(wait.Guard):
				t.Fatalf("%s: not told", what)
			}
		}
		// The calls run in a goroutine of their own: a call that should
		// not happen may come later, and then the next count sees it.
		if len(installs) > 0 {
			t.Errorf("%s: told %d more times", what, len(installs))
		}
	}

	// A failed install does not count.
	h.result = func(context.Context) (*release, error) {
		return newRelease("2.0.0", func(context.Context, func(int64, int64)) error { return errors.New("disk full") }), nil
	}
	done := h.begin(true)
	s := h.shown()
	s.Respond(waitView(t, s, "A new version of").Prompt, actionInstall, false)
	s.Respond(waitView(t, s, "Update Error").Prompt, actionOK, false)
	waitDone(t, done)
	told(0, "a failed install")

	// Installed in the background.
	h.result = func(context.Context) (*release, error) { return newRelease("2.0.0", nil), nil }
	h.u.update(func(s *state) { s.AutomaticDownloads = true })
	waitDone(t, h.begin(false))
	told(1, "an automatic install")

	// Only once: the update installed runs at the next launch.
	done = h.begin(true)
	s = h.shown()
	s.Respond(waitView(t, s, "Ready to Relaunch").Prompt, actionLater, false)
	waitDone(t, done)
	told(0, "Ready to Relaunch again")

	// Installed by the user, after a function was removed.
	h.u.installed = nil
	off2 := OnInstalled(func() { installs <- struct{}{} })
	off()
	done = h.begin(true)
	s = h.shown()
	s.Respond(waitView(t, s, "A new version of").Prompt, actionInstall, false)
	s.Respond(waitView(t, s, "Ready to Relaunch").Prompt, actionLater, false)
	waitDone(t, done)
	told(1, "the user's install")
	off2()
}

func TestSchedule(t *testing.T) {
	h := newHarness(t, Options{})
	h.u.running = true
	h.u.schedule()
	if h.u.timer == nil {
		t.Fatal("no check scheduled")
	}
	h.u.update(func(s *state) { f := false; s.AutomaticChecks = &f })
	h.u.schedule()
	if h.u.timer != nil {
		t.Error("scheduled with automatic checks off")
	}
}

func TestCheckAtLaunch(t *testing.T) {
	h := newHarness(t, Options{})
	defer func(w time.Duration) { firstCheckWait = w }(firstCheckWait)
	firstCheckWait = time.Millisecond
	// The last launch checked an hour ago; a version came out since.
	h.u.update(func(s *state) { s.LastCheck = now().Add(-time.Hour) })
	h.result = func(context.Context) (*release, error) { return newRelease("2.0.0", nil), nil }
	h.u.running = true
	h.u.schedule()
	s := h.shown()
	v := waitView(t, s, "A new version of")
	s.Respond(v.Prompt, actionLater, false)
	wait.Until(t, "the next check scheduled", func() bool {
		h.u.mu.Lock()
		defer h.u.mu.Unlock()
		return h.u.session == nil && h.u.timer != nil
	})
	// Then an interval after it, not at once again.
	time.Sleep(20 * time.Millisecond)
	if n := h.checks.Load(); n != 1 {
		t.Errorf("%d checks, want 1", n)
	}
}

func TestNextCheck(t *testing.T) {
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	for _, tc := range []struct {
		name                        string
		last, failed, installFailed time.Time
		interval                    time.Duration
		want                        time.Time
	}{
		{"never checked", time.Time{}, time.Time{}, time.Time{}, day, time.Time{}.Add(day)},
		{"checked an hour ago", now.Add(-time.Hour), time.Time{}, time.Time{}, day, now.Add(23 * time.Hour)},
		{"due check failed", now.Add(-2 * day), now.Add(-time.Minute), time.Time{}, day, now.Add(59 * time.Minute)},
		{"a check of the user failed", now.Add(-time.Hour), now.Add(-time.Minute), time.Time{}, day, now.Add(23 * time.Hour)},
		{"short interval", now.Add(-time.Hour), now, time.Time{}, 10 * time.Minute, now.Add(10 * time.Minute)},
		{"clock set back", now.Add(time.Hour), time.Time{}, time.Time{}, day, now.Add(day)},
		{"background install failed", now, time.Time{}, now, day, now.Add(time.Hour)},
		{"background install failed short interval", now, time.Time{}, now, 10 * time.Minute, now.Add(10 * time.Minute)},
		{"retry check failed after background install failed", now.Add(-time.Hour), now, now.Add(-time.Hour), day, now.Add(time.Hour)},
		{"clock set back after background install failed", now.Add(time.Hour), time.Time{}, now.Add(time.Hour), day, now.Add(time.Hour)},
	} {
		if got := nextCheck(tc.last, tc.failed, tc.installFailed, tc.interval, now); !got.Equal(tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A state file that cannot be read is not one that is not there: the
// version the user skipped and the last check stay in it, and are not
// replaced by a fresh state on the next save.
func TestUnreadableStateIsKept(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a file its owner cannot read")
	}
	h := newHarness(t, Options{})
	path := filepath.Join(h.dir, stateFile)
	kept := []byte(`{"skippedVersion":"2.0.0"}`)
	if err := os.WriteFile(path, kept, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0o644) })
	waitDone(t, h.begin(false))
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(kept) {
		t.Fatalf("state file %q, %v; want it kept as %q", got, err, kept)
	}
}

// Answering a prompt must keep Prompt unchanged until the view transitions
// to different buttons, and must not allow a second response before then,
// even if a caller re-reads Current() or a view with the same buttons is set.
func TestPromptCannotBeAnsweredTwiceBeforeViewChanges(t *testing.T) {
	h := newHarness(t, Options{})
	s := newSession(h.u, h.u.text(), false)
	defer s.close()

	s.set(h.u.text().availableView(newRelease("2.0.0", nil), false))
	v, _ := s.Current()
	s.Respond(v.Prompt, actionInstall, false)
	if got := s.wait(); got.action != actionInstall {
		t.Fatalf("first response = %+v, want actionInstall", got)
	}

	// Before the next view is set, Prompt must stay unchanged (so a window
	// reading Current() still sees the prompt as answered) and a second
	// response must be rejected.
	fresh, _ := s.Current()
	if fresh.Prompt != v.Prompt {
		t.Fatalf("Prompt changed on Respond: got %d, want %d", fresh.Prompt, v.Prompt)
	}
	s.Respond(fresh.Prompt, actionInstall, false)
	if len(s.responses) != 0 {
		t.Fatalf("second response to unchanged prompt was accepted (%d queued)", len(s.responses))
	}

	// A view with the same buttons (e.g. a concurrent recheck) keeps the
	// prompt answered and its Prompt counter unchanged.
	s.set(h.u.text().availableView(newRelease("2.1.0", nil), false))
	sameButtons, _ := s.Current()
	if sameButtons.Prompt != v.Prompt {
		t.Fatalf("Prompt changed with same buttons: got %d, want %d", sameButtons.Prompt, v.Prompt)
	}
	s.Respond(sameButtons.Prompt, actionSkip, false)
	if len(s.responses) != 0 {
		t.Fatalf("second response after same-button view was accepted (%d queued)", len(s.responses))
	}

	// Transitioning to different buttons advances Prompt and accepts an answer.
	s.set(h.u.text().readyView(newRelease("2.1.0", nil)))
	next, _ := s.Current()
	if next.Prompt == v.Prompt {
		t.Fatalf("Prompt did not advance on new buttons: still %d", next.Prompt)
	}
	s.Respond(v.Prompt, actionRelaunch, false)
	if len(s.responses) != 0 {
		t.Fatalf("stale prompt response was accepted (%d queued)", len(s.responses))
	}
	s.Respond(next.Prompt, actionRelaunch, false)
	if got := s.wait(); got.action != actionRelaunch {
		t.Fatalf("next prompt response = %+v, want actionRelaunch", got)
	}
}
