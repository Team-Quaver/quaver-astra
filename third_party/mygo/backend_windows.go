//go:build windows && (amd64 || arm64)

package mygo

import (
	"github.com/egoist/mygo/internal/platform"
	win "github.com/egoist/mygo/internal/windows"
)

func newBackend() platform.Backend { return win.New() }

func systemFileManager() platform.FileManager { return win.FileManager{Post: postMain} }

func linkContentRules() { win.LinkContentRules() }

func linkDownloadControls(progress platform.DownloadProgress) func(platform.Page, string, string, platform.DownloadAction) error {
	return win.LinkDownloadControls(progress)
}

func linkNowPlaying() { win.LinkNowPlaying() }

func linkNotificationImages() { win.LinkNotificationImages() }

func linkMenuIcons() { win.LinkMenuIcons() }

func linkContextMenus() { win.LinkContextMenus() }

func linkFileChoosers() { win.LinkFileChoosers() }

func linkThumbBars() { win.LinkThumbBars() }

func linkBadges() { win.LinkBadges() }

var openProxyStore = win.NewProxyDataStore

func launchExecutable(path string, options platform.LaunchOptions, done func(error)) {
	done(win.LaunchExecutable(path, options))
}

func supportsSessionProxy() bool { return win.SessionProxySupported() }

var fileDragStarter = win.FileDragStarter
