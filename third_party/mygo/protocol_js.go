//go:build js

package mygo

import "github.com/egoist/mygo/internal/platform"

// Builds for browsers serve no custom scheme: web pages, which browsers
// do not show, are the only pages that would load them.

func appSchemes() []string { return nil }

func isHandled(scheme string) bool { return false }

func (h *windowHandler) SchemeRequest(req *platform.SchemeRequest) {}

func (h *windowHandler) SchemeDownload(rawURL string) {}

// downloadWriter serves scheme downloads, which browsers have none of.
type downloadWriter struct{}

// write serves no scheme download.
func (c *DownloadControl) write(*downloadWriter, int) error { return nil }
