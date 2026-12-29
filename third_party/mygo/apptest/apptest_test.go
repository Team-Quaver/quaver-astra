package apptest_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
)

// mainHelper, when set by a test file, handles subprocess helper modes
// before TestMain enters apptest.Run.
var mainHelper func() (int, bool)

// TestMain runs the tests inside the app, on the fake desktop.
func TestMain(m *testing.M) {
	if mainHelper != nil {
		if code, ok := mainHelper(); ok {
			os.Exit(code)
		}
	}
	os.Exit(apptest.Run(m))
}

// start resets what the fake desktop recorded and opens the app's inbox,
// which the test leaves behind closed.
func start(t *testing.T) *mail {
	t.Helper()
	apptest.Reset()
	mygo.ClearNotifications()
	a := newMail()
	t.Cleanup(func() {
		for _, w := range mygo.Windows() {
			w.Destroy()
		}
	})
	return a
}

// TestAnswerDialogs answers a picker and a question, which the app's
// own functions show over its window.
func TestAnswerDialogs(t *testing.T) {
	a := start(t)
	dir := t.TempDir()
	pdfs := []string{filepath.Join(dir, "a.pdf"), filepath.Join(dir, "b.pdf")}
	apptest.AnswerOpen(pdfs)
	apptest.AnswerMessage(mygo.MessageResult{Button: 1})
	if err := a.importFiles(); err != nil {
		t.Fatal(err)
	}
	if err := a.deleteSelected(); err != nil {
		t.Fatal(err)
	}

	got := apptest.Dialogs()
	if len(got) != 2 || got[0].Open == nil || got[1].Message == nil {
		t.Fatalf("dialogs = %+v; want the picker, then the question", got)
	}
	open, msg := got[0].Open, got[1].Message
	if !got[0].Answered || !open.Multiple || open.Directory || open.Parent != a.inbox ||
		len(open.Filters) != 1 || !slices.Equal(open.Filters[0].Extensions, []string{"pdf"}) {
		t.Errorf("picker %+v, answered %v", open, got[0].Answered)
	}
	if !got[1].Answered || msg.Parent != a.inbox || msg.Type != mygo.MessageWarning ||
		msg.Message != "Delete 2 attachments?" || !slices.Equal(msg.Buttons, []string{"Cancel", "Delete"}) ||
		!slices.Equal(msg.DestructiveButtons, []int{1}) || msg.CancelButton != 0 {
		t.Errorf("question %+v, answered %v", msg, got[1].Answered)
	}
	if got := apptest.Trashed(); !slices.Equal(got, pdfs) {
		t.Errorf("trashed %q", got)
	}
}

// TestUnansweredDialogs: a dialog no Answer call answered is canceled,
// the question by Escape, which chooses Cancel; answers are used in order
// and Reset drops those left.
func TestUnansweredDialogs(t *testing.T) {
	a := start(t)
	a.selected = []string{"a.pdf"}
	if err := a.deleteSelected(); err != nil {
		t.Fatal(err)
	}
	if got := apptest.Trashed(); len(got) != 0 {
		t.Errorf("trashed %q after Escape", got)
	}
	if err := a.importFiles(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.selected, []string{"a.pdf"}) {
		t.Errorf("a canceled picker added %q", a.selected)
	}
	got := apptest.Dialogs()
	if len(got) != 2 || got[0].Answered || got[1].Answered {
		t.Errorf("dialogs %+v; want two canceled", got)
	}

	apptest.AnswerOpen([]string{"first.pdf"})
	apptest.AnswerOpen([]string{"second.pdf"})
	a.importFiles()
	apptest.Reset()
	a.importFiles()
	if !slices.Equal(a.selected, []string{"a.pdf", "first.pdf"}) {
		t.Errorf("selected %q; want the first answer, and none after Reset", a.selected)
	}
	if got := apptest.Dialogs(); len(got) != 1 || got[0].Answered {
		t.Errorf("dialogs since Reset %+v", got)
	}
}

// TestAnswerSave saves where the answer says.
func TestAnswerSave(t *testing.T) {
	a := start(t)
	path := filepath.Join(t.TempDir(), "inbox.mbox")
	apptest.AnswerSave(path)
	if err := a.export(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("not exported: %v", err)
	}
	if got := apptest.Dialogs(); len(got) != 1 || got[0].Save == nil || got[0].Save.DefaultPath != "inbox.mbox" || got[0].Save.Parent != nil {
		t.Errorf("dialogs %+v", got)
	}
}

// TestNotifications: the app's notifications in the order shown, the
// badge counting them, and a click reaching the app's listener, which
// opens a window and closes the notification.
func TestNotifications(t *testing.T) {
	a := start(t)
	for _, m := range [][3]string{{"1", "Ada", "Notes"}, {"2", "Grace", "Compilers"}} {
		if err := a.receive(m[0], m[1], m[2]); err != nil {
			t.Fatal(err)
		}
	}
	if got := apptest.Badge(); got != "2" {
		t.Errorf("badge %q", got)
	}
	shown := apptest.Notifications()
	if len(shown) != 2 || shown[0].ID != "msg/1" || shown[0].Title != "Ada" || shown[1].Body != "Compilers" {
		t.Fatalf("notifications %+v", shown)
	}

	apptest.ClickNotification("msg/2")
	if got := apptest.Badge(); got != "1" {
		t.Errorf("badge %q after the click", got)
	}
	wins := apptest.Windows()
	if len(wins) != 2 || wins[0] != a.inbox || wins[1].Title() != "Compilers" || wins[1].Parent() != a.inbox {
		t.Errorf("windows %v", wins)
	}
	if got := apptest.Notifications(); len(got) != 1 || got[0].ID != "msg/1" {
		t.Errorf("notifications after the click %+v", got)
	}

	var clicked []string
	off := mygo.App.OnNotificationClick(func(id string) { clicked = append(clicked, id) })
	defer off()
	apptest.ClickNotification("msg/earlier-run")
	if !slices.Equal(clicked, []string{"msg/earlier-run"}) {
		t.Errorf("App.OnNotificationClick got %q", clicked)
	}
}

// TestClickNotificationAction: an action tapped on a notification reaches
// the app, and the notification is gone.
func TestClickNotificationAction(t *testing.T) {
	apptest.Reset()
	mygo.ClearNotifications()
	n := mygo.NewNotification(mygo.NotificationOptions{ID: "msg/3", Title: "Grace", Actions: []mygo.NotificationAction{
		{ID: "read", Title: "Mark as read"},
		{ID: "open", Title: "Open", Foreground: true},
	}})
	var got []string
	n.OnAction(func(action string) { got = append(got, "notification "+action) })
	off := mygo.App.OnNotificationAction(func(id, action string) { got = append(got, "app "+id+" "+action) })
	defer off()
	if err := n.Show(); err != nil {
		t.Fatal(err)
	}
	shown := apptest.Notifications()
	if len(shown) != 1 || !slices.Equal(shown[0].Actions, []mygo.NotificationAction{
		{ID: "read", Title: "Mark as read"},
		{ID: "open", Title: "Open", Foreground: true},
	}) {
		t.Fatalf("notifications %+v", shown)
	}
	apptest.ClickNotificationAction("msg/3", "read")
	if want := []string{"notification read", "app msg/3 read"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if shown := apptest.Notifications(); len(shown) != 0 {
		t.Errorf("notifications after the action %+v", shown)
	}
}

// TestFailNotifications: the app sees notifications refused.
func TestFailNotifications(t *testing.T) {
	a := start(t)
	apptest.FailNotifications(mygo.ErrNotificationsDenied)
	t.Cleanup(func() { apptest.FailNotifications(nil) })
	if err := a.receive("1", "Ada", "Notes"); !errors.Is(err, mygo.ErrNotificationsDenied) {
		t.Errorf("Show: %v", err)
	}
	if got := apptest.Notifications(); len(got) != 0 {
		t.Errorf("notifications %+v", got)
	}
}

// TestOpenedURLs reads the URLs opened since Reset.
func TestOpenedURLs(t *testing.T) {
	a := start(t)
	if err := a.help(); err != nil {
		t.Fatal(err)
	}
	if got := apptest.OpenedURLs(); !slices.Equal(got, []string{"https://example.com/help"}) {
		t.Errorf("opened %q", got)
	}
	apptest.Reset()
	if got := apptest.OpenedURLs(); len(got) != 0 {
		t.Errorf("opened %q after Reset", got)
	}
}

func TestRevealed(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	apptest.FailReveals(os.ErrPermission)
	t.Cleanup(func() { apptest.FailReveals(nil) })
	if err := mygo.Shell.RevealItem(dir); !errors.Is(err, os.ErrPermission) {
		t.Errorf("RevealItem = %v, want permission denied", err)
	}
	// The old call still takes a path as given and ignores errors.
	var show func(string) = mygo.Shell.ShowItemInFolder
	show("missing")
	want := []string{dir, "missing"}
	got := apptest.Revealed()
	if !slices.Equal(got, want) {
		t.Fatalf("revealed %q, want %q", got, want)
	}
	got[0] = "changed"
	if !slices.Equal(apptest.Revealed(), want) {
		t.Error("changing the returned paths changed the record")
	}
	apptest.Reset()
	if got := apptest.Revealed(); len(got) != 0 {
		t.Errorf("revealed %q after Reset", got)
	}
}

func TestLaunches(t *testing.T) {
	apptest.Reset()
	app := mygo.InstalledApp{Path: "editor"}
	if err := mygo.Shell.LaunchApp(app); err != nil {
		t.Fatal(err)
	}
	if err := mygo.Shell.LaunchAppWithOptions(app, mygo.LaunchOptions{}); err != nil {
		t.Fatal(err)
	}
	opts := mygo.LaunchOptions{Args: []string{"a b", ""}, Env: []string{"LANG=C"}, Dir: "docs"}
	if err := mygo.Shell.LaunchAppWithOptions(app, opts); err != nil {
		t.Fatal(err)
	}
	opts.Args[0], opts.Env[0] = "changed", "LANG=changed"
	if err := mygo.Shell.LaunchAppWithOptions(app, mygo.LaunchOptions{Env: []string{}}); err != nil {
		t.Fatal(err)
	}
	if err := mygo.Shell.LaunchExecutable("helper", mygo.LaunchOptions{}); err != nil {
		t.Fatal(err)
	}
	want := []apptest.Launch{
		{Path: app.Path},
		{Path: app.Path},
		{Path: app.Path, NewProcess: true, Options: mygo.LaunchOptions{Args: []string{"a b", ""}, Env: []string{"LANG=C"}, Dir: "docs"}},
		{Path: app.Path, NewProcess: true, Options: mygo.LaunchOptions{Env: []string{}}},
		{Path: "helper", NewProcess: true},
	}
	got := apptest.Launches()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("launches = %#v, want %#v", got, want)
	}
	got[2].Options.Args[0], got[2].Options.Env[0] = "changed", "LANG=changed"
	if !reflect.DeepEqual(apptest.Launches(), want) {
		t.Error("Launches shared its slices with the caller")
	}
	apptest.Reset()
	if got := apptest.Launches(); len(got) != 0 {
		t.Errorf("launches after Reset = %+v", got)
	}
}

// TestWindowsClosed: a window closed is still one the app created, and
// the app keeps running without windows.
func TestWindowsClosed(t *testing.T) {
	a := start(t)
	a.inbox.Close()
	if got := apptest.Windows(); len(got) != 1 || !got[0].IsDestroyed() {
		t.Errorf("windows %v", got)
	}
	b := newMail()
	if got := apptest.Windows(); len(got) != 2 || got[1] != b.inbox {
		t.Errorf("windows %v after the last closed", got)
	}
}

// TestInstallIdempotent verifies Install is a no-op once the fake desktop
// is already installed.
func TestInstallIdempotent(t *testing.T) {
	apptest.Install()
}

func TestResetTextFonts(t *testing.T) {
	if err := apptest.ResetTextFonts(); err != nil {
		t.Fatal(err)
	}
}
