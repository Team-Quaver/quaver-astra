//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"testing"
)

func TestExternalShellTarget(t *testing.T) {
	for _, tt := range []struct {
		target string
		want   string
	}{
		{`file://F:\Example Work\项目`, `F:\Example Work\项目`},
		{`FILE://c:\100%\#notes`, `c:\100%\#notes`},
		{`file://C:\report.html?view=1`, `file://C:\report.html?view=1`},
		{`file:///F:/Example%20Work/%E9%A1%B9%E7%9B%AE`, `F:\Example Work\项目`},
		{`file://LOCALHOST/C:/notes%23one`, `C:\notes#one`},
		{`file:///C:/`, `C:\`},
		{`https://example.com/a%20b`, `https://example.com/a%20b`},
		{`file://server/share/project`, `file://server/share/project`},
		{`file://C:relative`, `file://C:relative`},
		{`file:///1:/example`, `file:///1:/example`},
		{`file://1:\example`, `file://1:\example`},
		{`file://user@localhost/C:/project`, `file://user@localhost/C:/project`},
		{`file:///C:/index.html#section`, `file:///C:/index.html#section`},
		{`file:///C:/index.html?mode=view`, `file:///C:/index.html?mode=view`},
		{`file:///C:/bad%3Fname`, `file:///C:/bad%3Fname`},
		{`file:///C:/bad%00name`, `file:///C:/bad%00name`},
	} {
		if got := externalShellTarget(tt.target); got != tt.want {
			t.Errorf("externalShellTarget(%q) = %q, want %q", tt.target, got, tt.want)
		}
	}
}

// TestApplyThemeVisitsEmbeddedWebViews checks that applyTheme reaches web
// views embedded in a window of native UI, including when returning to the
// system appearance, while skipping the native UI host itself and closed or
// failed web views (#2791).
func TestApplyThemeVisitsEmbeddedWebViews(t *testing.T) {
	b := &Backend{windows: map[uintptr]*window{}}
	defer func() {
		b.themeSource = ""
		b.applyMenuTheme()
	}()
	top := &window{b: b}
	host := &window{b: b, surface: &surface{}}
	embedded := &window{b: b, host: host}
	closed := &window{b: b, host: host, closed: true}
	failed := &window{b: b, host: host, webViewErr: errors.New("boom")}
	host.webViews = []*window{embedded, closed, failed}
	b.windows[1] = top
	b.windows[2] = host

	b.themeSource = "dark"
	b.applyTheme()
	b.themeSource = "system"
	b.applyTheme()

	if len(top.pending) != 2 {
		t.Errorf("top-level page window pending calls = %d, want 2", len(top.pending))
	}
	if len(host.pending) != 0 {
		t.Errorf("native UI host pending calls = %d, want 0", len(host.pending))
	}
	if len(embedded.pending) != 2 {
		t.Errorf("embedded web view pending calls = %d, want 2", len(embedded.pending))
	}
	if len(closed.pending) != 0 {
		t.Errorf("closed embedded web view pending calls = %d, want 0", len(closed.pending))
	}
	if len(failed.pending) != 0 {
		t.Errorf("failed embedded web view pending calls = %d, want 0", len(failed.pending))
	}
}
