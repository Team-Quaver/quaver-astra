//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "testing"

// The files a page names in a drag of its own, as an iframe may without the
// bridge seeing it, are not read as files dropped on the page: those of
// other apps and of the app's native UI are.
func TestPagesOwnDragsHoldNoFiles(t *testing.T) {
	savedRef, savedUnref, savedDrag := gObjectRef, gObjectUnref, gdkDropGetDrag
	savedFormats, savedContain := gdkDropGetFormats, gdkContentFormatsContainMimeType
	t.Cleanup(func() {
		gObjectRef, gObjectUnref, gdkDropGetDrag = savedRef, savedUnref, savedDrag
		gdkDropGetFormats, gdkContentFormatsContainMimeType = savedFormats, savedContain
		delete(dragSources, 5)
	})
	var drag ptr
	asked := false
	gObjectRef = func(o ptr) ptr { return o }
	gObjectUnref = func(ptr) {}
	gdkDropGetDrag = func(ptr) ptr { return drag }
	gdkDropGetFormats = func(ptr) ptr { return 1 }
	gdkContentFormatsContainMimeType = func(ptr, *byte) bool { asked = true; return false }
	dragSources[5] = &surface{}

	for _, tc := range []struct {
		name string
		drag ptr
		want bool
	}{
		{"another app", 0, true},
		{"native UI", 5, true},
		{"a page", 6, false},
	} {
		drag, asked = tc.drag, false
		w := &window{dragged: []string{"/earlier"}}
		w.readDraggedFiles(1)
		if asked != tc.want {
			t.Errorf("drag of %s: looked for files %v, want %v", tc.name, asked, tc.want)
		}
		if w.dragged != nil {
			t.Errorf("drag of %s: holds the files of the last one", tc.name)
		}
	}
}
