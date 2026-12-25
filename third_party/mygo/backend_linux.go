//go:build linux && !android && (amd64 || arm64 || loong64) && !android

package mygo

import (
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/platform"
)

func newBackend() platform.Backend { return linux.New() }

func systemFileManager() platform.FileManager { return linux.FileManager{} }

func linkContentRules() { linux.LinkContentRules() }

func linkDownloadControls(progress platform.DownloadProgress) func(platform.Page, string, string, platform.DownloadAction) error {
	return linux.LinkDownloadControls(progress)
}

func linkNowPlaying() { linux.LinkNowPlaying() }

func linkNotificationImages() { linux.LinkNotificationImages() }

func linkMenuIcons() { linux.LinkMenuIcons() }

func linkContextMenus() { linux.LinkContextMenus() }

func linkFileChoosers() { linux.LinkFileChoosers() }

func linkDMABUFProbe() { linux.LinkDMABUFProbe() }

func linkTrays() { linux.LinkTrays() }

var openProxyStore = linux.NewProxyDataStore

func launchExecutable(path string, options platform.LaunchOptions, done func(error)) {
	done(linux.LaunchExecutable(path, options))
}

func supportsSessionProxy() bool { return true }
