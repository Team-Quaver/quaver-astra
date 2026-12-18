//go:build !(darwin && !ios) && !(linux && !android && (amd64 || arm64 || loong64)) && !(windows && (amd64 || arm64))

package mygo

import "github.com/egoist/mygo/internal/platform"

// linkDownloadControls returns no download controls: browsers and phones
// have none (ErrUnsupported).
func linkDownloadControls(platform.DownloadProgress) func(platform.Page, string, string, platform.DownloadAction) error {
	return nil
}
