//go:build windows && (amd64 || arm64)

package windows

import (
	"slices"
	"testing"
)

func TestParseFileInputNode(t *testing.T) {
	dirs, accept := parseFileInputNode(`{"node":{"attributes":["id","f","type","file","webkitdirectory","","accept","video/*,.mp4"]}}`)
	if !dirs {
		t.Error("expected directories=true")
	}
	if accept != "video/*,.mp4" {
		t.Errorf("accept = %q, want %q", accept, "video/*,.mp4")
	}

	dirs, accept = parseFileInputNode(`{"node":{"attributes":["type","file"]}}`)
	if dirs || accept != "" {
		t.Errorf("got dirs=%v accept=%q, want false, \"\"", dirs, accept)
	}
}

func TestAcceptFilters(t *testing.T) {
	if got := acceptFilters(""); got != nil {
		t.Errorf("empty accept = %+v, want nil", got)
	}
	got := acceptFilters("video/*, .mp4, .mkv")
	if len(got) != 2 {
		t.Fatalf("len(filters) = %d, want 2", len(got))
	}
	if !slices.Equal(got[0].Extensions, []string{"mp4", "mkv"}) {
		t.Errorf("extensions = %v", got[0].Extensions)
	}
	if !slices.Equal(got[0].MIMETypes, []string{"video/*"}) {
		t.Errorf("mime types = %v", got[0].MIMETypes)
	}
	if !slices.Equal(got[1].Extensions, []string{"*"}) {
		t.Errorf("fallback filter = %+v", got[1])
	}
}
