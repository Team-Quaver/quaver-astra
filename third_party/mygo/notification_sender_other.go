//go:build !(darwin && !ios)

package mygo

import "github.com/egoist/mygo/internal/platform"

func enableNotificationSenders() {}

func notificationSendersSupported(platform.Backend) bool { return false }
