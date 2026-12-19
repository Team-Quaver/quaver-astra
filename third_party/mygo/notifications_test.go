//go:build !js

package mygo

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

func TestNotificationShowContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	n := NewNotification(NotificationOptions{ID: "canceled-before-delivery"})
	if err := n.ShowContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("ShowContext = %v, want cancellation", err)
	}
	if fb.Notification(n.ID()) != nil {
		t.Fatal("a canceled request was delivered")
	}
}

func TestNotificationShowContextCancelsPendingAuthorization(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	var pending func(error)
	var delivered *platform.Notification
	onMain(func() {
		fb.OnNotification = func(note *platform.Notification, done func(error)) {
			delivered, pending = note, done
			close(started)
		}
	})
	t.Cleanup(func() { onMain(func() { fb.OnNotification = nil }) })
	n := NewNotification(NotificationOptions{ID: "pending-authorization"})
	result := make(chan error, 1)
	go func() { result <- n.ShowContext(ctx) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("notification did not request authorization")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("ShowContext = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation left the notification worker waiting")
	}
	// A late positive authorization answer must not display a canceled note.
	onMain(func() {
		fb.OnNotification = nil
		fb.Delivered(delivered)
		pending(nil)
	})
	onMain(func() {})
	if fb.Notification(n.ID()) != nil {
		t.Fatal("late authorization left the canceled notification showing")
	}
}

// showNotification shows a notification for a test. The fake backend
// records it by its id, which is how a test sees what the platform would
// still be showing.
func showNotification(t *testing.T, opts NotificationOptions) *Notification {
	t.Helper()
	n := NewNotification(opts)
	if err := n.Show(); err != nil {
		t.Fatalf("Show: %v", err)
	}
	t.Cleanup(n.Close)
	return n
}

// clickNotification reports a click on a notification as a backend does,
// on the main thread, where the platform's delegate reports it.
func clickNotification(t *testing.T, n *Notification) {
	t.Helper()
	onMain(func() { fb.ClickNotification(n.id) })
}

// A replaced notification's Close removes neither its replacement
// nor its backend entry: showing a second notification with the
// same ID replaces the first, and the first closing afterwards (or
// a never-shown notification with that ID) must leave the shown one
// and its clicks alone.
func TestNotificationStaleClose(t *testing.T) {
	first := showNotification(t, NotificationOptions{ID: "stale-close", Body: "first"})
	second := showNotification(t, NotificationOptions{ID: "stale-close", Body: "second"})
	clicked := 0
	second.OnClick(func() { clicked++ })
	// A never-shown notification with the shown ID closes nothing.
	NewNotification(NotificationOptions{ID: "stale-close", Body: "ghost"}).Close()
	first.Close()
	if got := fb.Notification("stale-close"); got == nil || got.Body != "second" {
		t.Fatalf("after the replaced notification closed, shown = %v, want the replacement", got)
	}
	clickNotification(t, second)
	if clicked != 1 {
		t.Errorf("replacement clicks after stale Close: %d", clicked)
	}
}

// A notification of an earlier run, which outlives it, is closed by a
// new notification with its ID: nothing of this run holds that ID.
func TestNotificationCloseEarlierRun(t *testing.T) {
	earlier := showNotification(t, NotificationOptions{ID: "earlier-run", Body: "earlier"})
	// The run that showed it has ended.
	notifications.Lock()
	delete(notifications.byID, earlier.id)
	notifications.Unlock()
	NewNotification(NotificationOptions{ID: "earlier-run"}).Close()
	if got := fb.Notification("earlier-run"); got != nil {
		t.Fatalf("the earlier run's notification is still shown: %v", got)
	}
}

// TestNotificationCloseOnClick: a click reaches the notification's
// listeners, which may Close it, as macOS keeps it otherwise, and show
// another, as answering a message does, which stays.
func TestNotificationCloseOnClick(t *testing.T) {
	first := showNotification(t, NotificationOptions{Title: "first"})
	other := showNotification(t, NotificationOptions{Title: "other"})
	clicks := 0
	var second *Notification
	first.OnClick(func() {
		clicks++
		first.Close()
		second = NewNotification(NotificationOptions{Title: "second"})
		if err := second.Show(); err != nil {
			t.Errorf("Show: %v", err)
		}
	})
	clickNotification(t, first)
	if second == nil {
		t.Fatal("the listener did not run")
	}
	t.Cleanup(second.Close)
	if fb.Notification(first.id) != nil {
		t.Error("the notification closed in its listener is still shown")
	}
	if fb.Notification(second.id) == nil || fb.Notification(other.id) == nil {
		t.Error("a notification the click did not close was removed")
	}
	// A click on one that was closed reaches nobody.
	clickNotification(t, first)
	if clicks != 1 {
		t.Errorf("%d clicks, want 1", clicks)
	}
}

// TestClearNotifications: every notification of the app is removed,
// those of an earlier run that only the platform knows too, and a click
// reaches none of them afterwards.
func TestClearNotifications(t *testing.T) {
	one := showNotification(t, NotificationOptions{Title: "one"})
	two := showNotification(t, NotificationOptions{Title: "two"})
	closed := showNotification(t, NotificationOptions{Title: "closed"})
	closed.Close()
	earlier := &platform.Notification{ID: "earlier-run", Title: "earlier"}
	onMain(func() { fb.Delivered(earlier) })

	clicked := 0
	for _, n := range []*Notification{one, two, closed} {
		n.OnClick(func() { clicked++ })
	}

	ClearNotifications()

	if left := fb.Notifications(); len(left) != 0 {
		t.Errorf("%d notifications left after ClearNotifications", len(left))
	}
	clickNotification(t, one)
	clickNotification(t, two)
	if clicked != 0 {
		t.Errorf("%d listeners ran after ClearNotifications, want 0", clicked)
	}

	// Clearing again, with nothing shown, is not an error.
	ClearNotifications()
}

// TestNotificationOptionsReachTheBackend checks that Show passes the
// options on.
func TestNotificationOptionsReachTheBackend(t *testing.T) {
	n := showNotification(t, NotificationOptions{
		Title: "title", Subtitle: "subtitle", Body: "body",
		Silent: true, Group: "chat:ada",
	})
	got := fb.Notification(n.id)
	if got == nil {
		t.Fatal("the notification did not reach the backend")
	}
	if got.Title != "title" || got.Subtitle != "subtitle" || got.Body != "body" {
		t.Errorf("got %q/%q/%q, want title/subtitle/body", got.Title, got.Subtitle, got.Body)
	}
	if !got.Silent {
		t.Error("Silent = false, want true")
	}
	if got.Group != "chat:ada" {
		t.Errorf("Group = %q, want chat:ada", got.Group)
	}
	if got.Level != platform.NotificationActive {
		t.Errorf("Level = %v, want the default, active", got.Level)
	}
}

// TestNotificationLevelReachesTheBackend checks that each level reaches
// the backend as the platform's level of the same name.
func TestNotificationLevelReachesTheBackend(t *testing.T) {
	for _, tc := range []struct {
		level NotificationLevel
		want  platform.NotificationLevel
	}{
		{NotificationActive, platform.NotificationActive},
		{NotificationPassive, platform.NotificationPassive},
		{NotificationTimeSensitive, platform.NotificationTimeSensitive},
	} {
		n := showNotification(t, NotificationOptions{Title: "level", Level: tc.level})
		got := fb.Notification(n.id)
		if got == nil {
			t.Fatalf("level %v: the notification did not reach the backend", tc.level)
		}
		if got.Level != tc.want {
			t.Errorf("level %v reached the backend as %v, want %v", tc.level, got.Level, tc.want)
		}
	}
}

func TestNotificationSenderSnapshot(t *testing.T) {
	sender := &NotificationSender{ID: "ada@example.com", Name: "Ada", Avatar: []byte{1, 2, 3}}
	n := NewNotification(NotificationOptions{ID: "mail:7", Group: "thread:3", Title: "Ada", Body: "Hello", Sender: sender})
	t.Cleanup(n.Close)
	// An app may reuse its sender and image buffer after construction.
	sender.Name, sender.Avatar[0] = "Changed", 9
	if err := n.Show(); err != nil {
		t.Fatal(err)
	}
	got := fb.Notification("mail:7")
	if got == nil || got.Sender == nil || got.Sender.ID != "ada@example.com" || got.Sender.Name != "Ada" || !slices.Equal(got.Sender.Avatar, []byte{1, 2, 3}) {
		t.Fatalf("sender snapshot: %+v", got)
	}
	clicks := 0
	n.OnClick(func() { clicks++; n.Close() })
	clickNotification(t, n)
	if clicks != 1 || fb.Notification("mail:7") != nil {
		t.Fatal("sender notification did not use the normal click/close lifecycle")
	}
	fallback := showNotification(t, NotificationOptions{Title: "Ada", Sender: &NotificationSender{ID: "ada"}})
	if got := fb.Notification(fallback.ID()); got.Sender.Name != "Ada" {
		t.Fatal("an unnamed sender did not use the notification title")
	}
}

func TestNotificationSendersSupported(t *testing.T) {
	t.Cleanup(func() { fb.NotificationSenders = false })
	fb.NotificationSenders = false
	if NotificationSendersSupported() {
		t.Fatal("NotificationSendersSupported = true when backend reports false")
	}
	fb.NotificationSenders = true
	if !NotificationSendersSupported() {
		t.Fatal("NotificationSendersSupported = false when backend reports true")
	}
}

// TestNotificationImage: the image reaches the backend as it was when the
// notification was made, as the app may reuse its buffer, and a
// notification without one gives the backend none.
func TestNotificationImage(t *testing.T) {
	cover := []byte{0xff, 0xd8, 0xff, 0xe0}
	n := NewNotification(NotificationOptions{ID: "now-playing", Title: "Spring", Image: cover})
	t.Cleanup(n.Close)
	cover[0] = 0
	if err := n.Show(); err != nil {
		t.Fatal(err)
	}
	if got := fb.Notification("now-playing"); got == nil || !slices.Equal(got.Image, []byte{0xff, 0xd8, 0xff, 0xe0}) {
		t.Fatalf("image: %+v", got)
	}
	plain := showNotification(t, NotificationOptions{Title: "plain"})
	if got := fb.Notification(plain.ID()); got.Image != nil {
		t.Errorf("a notification without an image gave the backend %v", got.Image)
	}
}

func TestNotificationImageConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_ = NewNotification(NotificationOptions{Title: "img", Image: []byte{0x89, 'P', 'N', 'G'}})
		})
	}
	wg.Wait()
}

// TestNotificationIDs: a notification has the ID the app gives it, or one
// of its own that no other has, in this run or another, and showing one
// with the ID of another replaces it, clicks included.
func TestNotificationIDs(t *testing.T) {
	a, b := NewNotification(NotificationOptions{}), NewNotification(NotificationOptions{})
	if a.ID() == b.ID() || !strings.HasPrefix(a.ID(), "mygo-") || len(a.ID()) < len("mygo-")+16 {
		t.Errorf("IDs %q and %q", a.ID(), b.ID())
	}
	first := showNotification(t, NotificationOptions{ID: "chat:ada", Body: "first"})
	second := showNotification(t, NotificationOptions{ID: "chat:ada", Body: "second"})
	if second.ID() != "chat:ada" {
		t.Errorf("ID = %q", second.ID())
	}
	if got := fb.Notification("chat:ada"); got == nil || got.Body != "second" {
		t.Errorf("shown: %+v", got)
	}
	var clicked []string
	first.OnClick(func() { clicked = append(clicked, "first") })
	second.OnClick(func() { clicked = append(clicked, "second") })
	clickNotification(t, second)
	if !slices.Equal(clicked, []string{"second"}) {
		t.Errorf("clicked %q", clicked)
	}
}

// TestAppNotificationClick: App.OnNotificationClick gets the ID of every
// click, after the notification's own listeners, and also of one that no
// notification of this run holds, as one of an earlier run that launched
// the app.
func TestAppNotificationClick(t *testing.T) {
	var got []string
	off := App.OnNotificationClick(func(id string) { got = append(got, "app "+id) })
	defer off()
	n := showNotification(t, NotificationOptions{ID: "chat:ada"})
	n.OnClick(func() { got = append(got, "notification") })
	clickNotification(t, n)
	onMain(func() { fb.ClickNotification("chat:grace") })
	if want := []string{"notification", "app chat:ada", "app chat:grace"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestNotificationsInOrder: the fake backend lists notifications in the
// order they were shown, one replaced by another of its ID last, as apptest
// reports them.
func TestNotificationsInOrder(t *testing.T) {
	ClearNotifications()
	t.Cleanup(ClearNotifications)
	for _, id := range []string{"a", "b", "c", "a"} {
		showNotification(t, NotificationOptions{ID: id})
	}
	var ids []string
	for _, n := range fb.Notifications() {
		ids = append(ids, n.ID)
	}
	if want := []string{"b", "c", "a"}; !slices.Equal(ids, want) {
		t.Errorf("notifications %q, want %q", ids, want)
	}
}
