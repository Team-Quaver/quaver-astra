package mobile

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

// The phones' pickers have no choice of filter: they offer the files of all
// of a dialog's filters, and every file when one of them takes them all.
func TestOpenDialogFilters(t *testing.T) {
	images := platform.FileFilter{Name: "Images", Extensions: []string{".png", "jpg"}}
	for _, tt := range []struct {
		name        string
		filters     []platform.FileFilter
		exts, mimes []string
	}{
		{name: "none"},
		{name: "extensions", filters: []platform.FileFilter{images, {Name: "Text", Extensions: []string{"txt"}}}, exts: []string{"png", "jpg", "txt"}},
		{name: "all files too", filters: []platform.FileFilter{images, {Name: "All files", Extensions: []string{"*"}}}},
		{name: "types", filters: []platform.FileFilter{{Name: "Media", Extensions: []string{"gif"}, MIMETypes: []string{"Image/*", "application/pdf"}}},
			exts: []string{"gif"}, mimes: []string{"image/*", "application/pdf"}},
		{name: "every type", filters: []platform.FileFilter{images, {Name: "All files", MIMETypes: []string{"*/*"}}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, h := startBackend(t)
			onMain(b, func() {
				b.Dialogs().ShowOpenDialog(nil, &platform.OpenDialogOptions{OpenFiles: true, Filters: tt.filters}, func([]string, error) {})
			})
			wait.Until(t, "the picker", func() bool { return h.called(wire.CallOpenFiles) })
			h.mu.Lock()
			defer h.mu.Unlock()
			r := wire.Reader{Buf: h.msgs[slices.Index(h.calls, wire.CallOpenFiles)]}
			r.Uvarint() // the call
			r.Int()     // the request
			r.Bool()    // multiple
			r.Bool()    // directories
			if exts, mimes := r.Strings(), r.Strings(); !slices.Equal(exts, tt.exts) || !slices.Equal(mimes, tt.mimes) {
				t.Errorf("the host was given the extensions %q and the types %q, want %q and %q", exts, mimes, tt.exts, tt.mimes)
			}
		})
	}
}
