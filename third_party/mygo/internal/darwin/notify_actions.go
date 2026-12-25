//go:build darwin && !ios

package darwin

import (
	"hash/fnv"
	"strconv"

	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/platform"
)

// A notification's actions are the actions of its category, which the app
// registers with the notification center before it adds the notification.
// MyGo makes a category of each set of actions, named for a hash of them,
// and registers it the first time a notification of the run has the set.
// setNotificationCategories: replaces all of the app's categories, so it
// is given those registered before, by MyGo, by an earlier run or by the
// app's own code, together with MyGo's.

// notificationCategory, awaitNotificationCategory and
// notificationActionResponse are setCategory, awaitCategory and
// actionResponse once LinkNotificationActions links them: the backend's
// methods and the notification center's delegate are linked into every
// app, and only call them.
var (
	notificationCategory       func(content id, actions []platform.NotificationAction)
	awaitNotificationCategory  func(b *Backend, n *platform.Notification, content id, done func(error)) bool
	notificationActionResponse func(ident, action string)
)

// LinkNotificationActions links the code of notifications' actions, when
// the app first makes a notification with any or listens for them, before
// Run for the action that launched it.
func LinkNotificationActions() {
	notificationCategory = setCategory
	awaitNotificationCategory = awaitCategory
	notificationActionResponse = actionResponse
}

// actionResponse reports the user's tap of an action of a notification.
// The system removes the notification as a rule; it makes sure.
func actionResponse(ident, action string) {
	theBackend.RemoveNotification(ident)
	theBackend.h.NotificationAction(ident, action)
}

// UNNotificationActionOptions' values.
const (
	unActionDestructive = 1 << 1
	unActionForeground  = 1 << 2
)

// categories are MyGo's categories of the run, by identifier, owned: all
// but those of pendingCategories are registered.
var (
	categories        map[string]id
	pendingCategories map[string]bool
	// registering reports that categories are being registered; the
	// notifications waiting for theirs are in categoryWaiting.
	registering     bool
	categoryWaiting []func()
)

// categoryIdentifier names the category of a set of actions: the same set
// gets the same name in every run, which keeps a category the system has
// from an earlier run, for the notifications that run delivered, the same.
func categoryIdentifier(actions []platform.NotificationAction) string {
	h := fnv.New64a()
	for _, a := range actions {
		h.Write([]byte(a.ID))
		h.Write([]byte{0})
		h.Write([]byte(a.Title))
		h.Write([]byte{0, byte(actionOptions(a))})
	}
	return "mygo.actions." + strconv.FormatUint(h.Sum64(), 36)
}

// actionOptions are the UNNotificationActionOptions of an action.
func actionOptions(a platform.NotificationAction) uintptr {
	var opts uintptr
	if a.Foreground {
		opts |= unActionForeground
	}
	if a.Destructive {
		opts |= unActionDestructive
	}
	return opts
}

// setCategory gives a notification's content the category of its
// actions, which it makes the first time the run needs it.
func setCategory(content id, actions []platform.NotificationAction) {
	ident := categoryIdentifier(actions)
	if categories == nil {
		categories = make(map[string]id)
		pendingCategories = make(map[string]bool)
	}
	if categories[ident] == 0 {
		buttons := make([]id, len(actions))
		for i, a := range actions {
			buttons[i] = send(class("UNNotificationAction"), "actionWithIdentifier:title:options:",
				uintptr(nsString(a.ID)), uintptr(nsString(a.Title)), actionOptions(a))
		}
		categories[ident] = retain(send(class("UNNotificationCategory"), "categoryWithIdentifier:actions:intentIdentifiers:options:",
			uintptr(nsString(ident)), uintptr(nsArray(buttons...)), uintptr(nsArray()), 0))
		pendingCategories[ident] = true
	}
	send(content, "setCategoryIdentifier:", uintptr(nsString(ident)))
}

// awaitCategory reports whether the category of a notification's content
// is still to be registered: then it adds the notification once it is,
// unless Close, Clear or a replacement cancel it meanwhile.
func awaitCategory(b *Backend, n *platform.Notification, content id, done func(error)) bool {
	if !pendingCategories[categoryIdentifier(n.Actions)] {
		return false
	}
	if b.notifyPreparing == nil {
		b.notifyPreparing = make(map[string]func())
	}
	p := &preparingNotification{done: done}
	b.notifyPreparing[n.ID] = func() { p.finish(nil) }
	retain(content)
	categoryWaiting = append(categoryWaiting, func() {
		defer release(content)
		if p.done == nil {
			return
		}
		delete(b.notifyPreparing, n.ID)
		b.submitNotification(n, content, p.finish)
	})
	if !registering {
		b.registerCategories()
	}
	return true
}

// registerCategories registers the pending categories, with those the app
// has, and then adds the notifications waiting for them. The center
// registers categories on a queue of its own: asking it for them after
// setting them waits for that, as a notification added before would show
// without its buttons.
func (b *Backend) registerCategories() {
	registering = true
	registered := make([]string, 0, len(pendingCategories))
	for ident := range pendingCategories {
		registered = append(registered, ident)
	}
	getCategories(b, func(have id) {
		set := send(class("NSMutableSet"), "set")
		for _, c := range setItems(have) {
			if categories[goString(send(c, "identifier"))] == 0 {
				send(set, "addObject:", uintptr(c))
			}
		}
		for _, c := range categories {
			send(set, "addObject:", uintptr(c))
		}
		send(notificationCenter(), "setNotificationCategories:", uintptr(set))
		getCategories(b, func(id) {
			for _, ident := range registered {
				delete(pendingCategories, ident)
			}
			registering = false
			waiting := categoryWaiting
			categoryWaiting = nil
			// One whose category was made meanwhile waits again, and
			// registers it.
			for _, add := range waiting {
				add()
			}
		})
	})
}

// getCategories calls fn with the app's categories on the main thread,
// in an autorelease pool.
func getCategories(b *Backend, fn func(categories id)) {
	blk := newBlock(func(_ objc.Block, set id) {
		retain(set)
		b.runOnMain(func() {
			defer release(set)
			withPool(func() { fn(set) })
		})
	})
	send(notificationCenter(), "getNotificationCategoriesWithCompletionHandler:", uintptr(blk))
	blk.Release()
}

// setItems returns the objects of an NSSet.
func setItems(set id) []id {
	if set == 0 {
		return nil
	}
	return arrayItems(send(set, "allObjects"))
}
