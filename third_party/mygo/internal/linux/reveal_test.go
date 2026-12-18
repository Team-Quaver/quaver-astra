//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"errors"
	"net/url"
	"testing"
)

func TestRevealFileURI(t *testing.T) {
	if err := load(); err != nil {
		t.Skip(err)
	}
	const path = "/tmp/新 文件 #1?100%+&.txt"
	uri := fileURI(path)
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" || u.Host != "" || u.Path != path || u.RawQuery != "" || u.Fragment != "" {
		t.Errorf("fileURI(%q) = %q, parse error %v", path, uri, err)
	}
}

func TestShowItemsFallback(t *testing.T) {
	const path = "/tmp/新 文件/#1?.txt"
	refused := errors.New("ShowItems failed")
	noHandler := errors.New("no application opens folders")
	for _, tt := range []struct {
		name     string
		openErr  error
		fallback bool
	}{
		{"ServiceUnknown", nil, true},
		{"UnknownMethod", nil, true},
		{"NotSupported", noHandler, true},
		{"AccessDenied", nil, false},
		{"NoReply", nil, false},
		{"Failed", nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var opened string
			err := showItemsError(path, "org.freedesktop.DBus.Error."+tt.name, refused, func(dir string) error {
				opened = dir
				return tt.openErr
			})
			if !tt.fallback {
				if opened != "" || !errors.Is(err, refused) {
					t.Errorf("opened %q, error %v, want the original error alone", opened, err)
				}
				return
			}
			if opened != "/tmp/新 文件" || !errors.Is(err, tt.openErr) || tt.openErr != nil && !errors.Is(err, refused) {
				t.Errorf("opened %q, error %v, want the parent and %v", opened, err, tt.openErr)
			}
		})
	}
}
