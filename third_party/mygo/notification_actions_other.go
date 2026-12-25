//go:build !(darwin && !ios)

package mygo

// linkNotificationActions links a backend's code of notifications'
// actions, which NewNotification and App.OnNotificationAction call, where
// it is not linked into every app: macOS's alone.
func linkNotificationActions() {}
