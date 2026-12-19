//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// A download control for one page must not cancel another window's
// download of the same URL saved at the same path, as darwin and
// windows scope theirs: the entry's owner is known and compared.
func TestDownloadControlWrongWindow(t *testing.T) {
	oldCancel := webkitDownloadCancel
	oldDownloads := downloads
	oldProgress := downloadProgress
	t.Cleanup(func() {
		webkitDownloadCancel = oldCancel
		downloads = oldDownloads
		downloadProgress = oldProgress
	})

	const url = "https://example.com/file.zip"
	const path = "/tmp/file.zip"
	owner := &window{id: 2}
	other := &window{id: 1}
	downloads = map[ptr]*download{0xbeef: {w: owner, url: url, path: path}}

	var canceled ptr
	webkitDownloadCancel = func(d ptr) { canceled = d }

	control := LinkDownloadControls(func(h platform.WindowHandler, u, p string, received, total int64) {})
	if err := control(other, url, path, platform.DownloadCancel); err != platform.ErrNoDownload {
		t.Errorf("cancel through other window: err = %v, want %v", err, platform.ErrNoDownload)
	}
	if canceled != 0 {
		t.Errorf("cancel through other window canceled download %#x (owner window %d)", canceled, owner.id)
	}
	if err := control(owner, url, path, platform.DownloadCancel); err != nil || canceled != 0xbeef {
		t.Errorf("cancel through owner: err = %v, canceled = %#x, want its download canceled", err, canceled)
	}
}
