//go:build !js

package mygo

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdaterChangelog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/legacy" {
			io.WriteString(w, `{"version":"1.10.0","url":"app.tar.gz","signature":"fixture","signature2":"fixture","notes":"- Target","changelog":"https://example.com/changes"}`)
			return
		}
		io.WriteString(w, `{
			"version":"1.10.0",
			"url":"app.tar.gz",
			"signature":"fixture",
			"signature2":"fixture",
			"notes":"- Target",
			"changelog":[
				{"version":"1.2.0","notes":"- Earlier"},
				{"version":"1.10.0-beta.1","notes":"- Preview"},
				{"version":"1.11.0","notes":"- Future"},
				{"version":"1.9.0","notes":"- Recent"},
				{"version":"v1.2.0+duplicate","notes":"- Duplicate"},
				{"version":"1.0.0","notes":"- Installed"}
			]
		}`)
	}))
	defer srv.Close()
	for _, tc := range []struct{ installed, notes string }{
		{"v1.0.0+build.1", "## 1.10.0\n\n- Target\n\n## 1.9.0\n\n- Recent\n\n## 1.2.0\n\n- Earlier"},
		{"1.9.0", "- Target"},
		{"1.10.0-beta.1", "- Target"},
	} {
		t.Run(tc.installed, func(t *testing.T) {
			up, err := checkUpdate(context.Background(), feedSource(srv.URL), "", tc.installed, false)
			if err != nil || up == nil {
				t.Fatalf("checkUpdate = %+v, %v", up, err)
			}
			if up.Notes != tc.notes {
				t.Errorf("notes = %q, want %q", up.Notes, tc.notes)
			}
		})
	}
	up, err := checkUpdate(context.Background(), feedSource(srv.URL+"/legacy"), "", "1.0.0", false)
	if err != nil || up == nil || up.Notes != "- Target" {
		t.Fatalf("legacy source with its own changelog field = %+v, %v", up, err)
	}
}
