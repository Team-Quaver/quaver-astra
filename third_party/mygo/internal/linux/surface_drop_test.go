//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"slices"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// Hyprland says Move for whatever may move, and GDK tells no more: files of
// other apps can be copied still, and the drop finishes with none, so that
// no source deletes them (#3587). Elsewhere, and for drags of the app's
// own, Move alone is that.
func TestFilesHyprlandOffersToMove(t *testing.T) {
	savedActions, savedFormats, savedDrag := gdkDropGetActions, gdkDropGetFormats, gdkDropGetDrag
	savedTypes, savedBackend, savedHasFileList := gdkContentFormatsGetMimeTypes, theBackend, hasFileList
	t.Cleanup(func() {
		gdkDropGetActions, gdkDropGetFormats, gdkDropGetDrag = savedActions, savedFormats, savedDrag
		gdkContentFormatsGetMimeTypes, theBackend, hasFileList = savedTypes, savedBackend, savedHasFileList
		delete(dragSources, 5)
	})
	var actions int32
	var mimes [1]*byte
	var drag ptr
	gdkDropGetActions = func(ptr) int32 { return actions }
	gdkDropGetFormats = func(ptr) ptr { return 1 }
	gdkDropGetDrag = func(ptr) ptr { return drag }
	gdkContentFormatsGetMimeTypes = func(_ ptr, n *uintptr) ptr {
		*n = 1
		return ptr(unsafe.Pointer(&mimes[0]))
	}
	hasFileList = func(ptr) bool { return false }
	dragSources[5] = &surface{dragRequest: &platform.DragRequest{}}

	const both = gdkActionCopy | gdkActionMove
	for _, tc := range []struct {
		name            string
		hyprland, onX11 bool
		mime            string
		drag            ptr
		actions         int32
		want            transfer.Operation // for a target that copies
		finish          int32
	}{
		{"files on Hyprland", true, false, "text/uri-list", 0, gdkActionMove, transfer.Copy, 0},
		{"files that can be copied", true, false, "text/uri-list", 0, both, transfer.Copy, gdkActionCopy},
		{"files on another compositor", false, false, "text/uri-list", 0, gdkActionMove, transfer.None, 0},
		{"files through XWayland", true, true, "text/uri-list", 0, gdkActionMove, transfer.None, 0},
		{"files of the app", true, false, "text/uri-list", 5, gdkActionMove, transfer.None, 0},
		{"text", true, false, "text/plain", 0, gdkActionMove, transfer.None, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			signature := ""
			if tc.hyprland {
				signature = "abc_1"
			}
			t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", signature)
			theBackend = &Backend{onX11: tc.onX11}
			actions, drag, mimes[0] = tc.actions, tc.drag, cs(tc.mime)
			d, _, _, _ := gtkOffer(1, 0)
			got := transfer.Negotiate(d.Offer.Operations, transfer.Copy, d.Offer.Suggested)
			if got != tc.want {
				t.Errorf("offered %v, copying it is %v, want %v", d.Offer.Operations, got, tc.want)
			}
			if finish := dropAction(1, got != transfer.None, got, false); finish != tc.finish {
				t.Errorf("finishes with %d, want %d", finish, tc.finish)
			}
		})
	}
}

func TestOfferedLinuxFileFormats(t *testing.T) {
	cases := []struct {
		name     string
		mimes    []string
		wantMime string
	}{
		{
			name:     "uri_list",
			mimes:    []string{"text/uri-list"},
			wantMime: "text/uri-list",
		},
		{
			name:     "portal_filetransfer",
			mimes:    []string{portalFileTransferMIME},
			wantMime: portalFileTransferMIME,
		},
		{
			name:     "portal_files",
			mimes:    []string{portalFilesMIME},
			wantMime: portalFilesMIME,
		},
		{
			name:     "gnome_copied_files",
			mimes:    []string{gnomeCopiedFilesMIME},
			wantMime: gnomeCopiedFilesMIME,
		},
		{
			name:     "portal_and_uri_list_prefers_uri_list",
			mimes:    []string{portalFileTransferMIME, "text/uri-list", gnomeCopiedFilesMIME},
			wantMime: "text/uri-list",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			formats, from := offered(tc.mimes)
			if !slices.Contains(formats, transfer.FileList) {
				t.Fatalf("formats %v missing FileList", formats)
			}
			if !slices.Contains(formats, transfer.URIList) {
				t.Fatalf("formats %v missing URIList", formats)
			}
			if got := from[transfer.FileList]; got != tc.wantMime {
				t.Fatalf("from[FileList] = %q, want %q", got, tc.wantMime)
			}
		})
	}
}

func TestGTKURIFileListTrimsNULAndGnomeHeader(t *testing.T) {
	raw := []byte("copy\nfile:///tmp/a.mp4\r\nfile:///tmp/b%20c.mov\x00\n")
	got := string(gtkURIFileList(raw))
	want := "file:///tmp/a.mp4\r\nfile:///tmp/b%20c.mov"
	if got != want {
		t.Fatalf("gtkURIFileList = %q, want %q", got, want)
	}
}

func TestGTKTargetAction(t *testing.T) {
	if got := gtkTargetAction(0, transfer.Copy, false); got != gdkActionCopy {
		t.Fatalf("rawActions=0 Copy => %d, want %d", got, gdkActionCopy)
	}
	if got := gtkTargetAction(gdkActionLink, transfer.Copy, false); got != gdkActionLink {
		t.Fatalf("rawActions=LINK Copy => %d, want %d", got, gdkActionLink)
	}
	if got := gtkTargetAction(gdkActionCopy|gdkActionMove, transfer.Copy, false); got != gdkActionCopy {
		t.Fatalf("rawActions=COPY|MOVE Copy => %d, want %d", got, gdkActionCopy)
	}
	if got := gtkTargetAction(gdkActionCopy|gdkActionMove, transfer.Move, false); got != gdkActionMove {
		t.Fatalf("rawActions=COPY|MOVE Move => %d, want %d", got, gdkActionMove)
	}
	if got := gtkTargetAction(gdkActionCopy, transfer.Move, true); got != gdkActionCopy {
		t.Fatalf("rawActions=COPY resolved Move => %d, want %d", got, gdkActionCopy)
	}
	if got := gtkTargetAction(gdkActionMove, transfer.Copy, true); got != gdkActionMove {
		t.Fatalf("rawActions=MOVE resolved Copy => %d, want %d", got, gdkActionMove)
	}
	if got := gtkTargetAction(gdkActionCopy, transfer.Move, false); got != 0 {
		t.Fatalf("rawActions=COPY external Move => %d, want 0", got)
	}
	if got := gtkTargetAction(gdkActionCopy, transfer.None, false); got != 0 {
		t.Fatalf("None => %d, want 0", got)
	}
}

func TestGTKOfferSuggestedAndResolvedDropAction(t *testing.T) {
	savedActions, savedFormats, savedDrag := gdkDropGetActions, gdkDropGetFormats, gdkDropGetDrag
	savedTypes, savedHasFileList := gdkContentFormatsGetMimeTypes, hasFileList
	t.Cleanup(func() {
		gdkDropGetActions, gdkDropGetFormats, gdkDropGetDrag = savedActions, savedFormats, savedDrag
		gdkContentFormatsGetMimeTypes, hasFileList = savedTypes, savedHasFileList
	})
	var mimes [1]*byte
	mimes[0] = cs("text/plain")
	actions := int32(gdkActionCopy)
	gdkDropGetActions = func(ptr) int32 { return actions }
	gdkDropGetFormats = func(ptr) ptr { return 1 }
	gdkDropGetDrag = func(ptr) ptr { return 0 }
	gdkContentFormatsGetMimeTypes = func(_ ptr, n *uintptr) ptr {
		*n = 1
		return ptr(unsafe.Pointer(&mimes[0]))
	}
	hasFileList = func(ptr) bool { return false }

	if d, _, _, _ := gtkOffer(1, 0); d.Offer.Suggested != transfer.None {
		t.Fatalf("no mods Suggested = %v; want None", d.Offer.Suggested)
	}
	if d, _, _, _ := gtkOffer(1, platform.ModCtrl); d.Offer.Suggested != transfer.Copy {
		t.Fatalf("Ctrl Suggested = %v; want Copy", d.Offer.Suggested)
	}
	if d, _, _, _ := gtkOffer(1, platform.ModShift); d.Offer.Suggested != transfer.Move {
		t.Fatalf("Shift Suggested = %v; want Move", d.Offer.Suggested)
	}
	if got := dropAction(1, true, transfer.Move, true); got != gdkActionCopy {
		t.Fatalf("resolved Move with Copy-only drop => %d; want Copy", got)
	}
	if got := dropAction(1, true, transfer.Move, false); got != 0 {
		t.Fatalf("external Move with Copy-only drop => %d; want 0", got)
	}
	// When GDK narrows the drag to Move alone, preserve Move as Suggested even if mods == 0.
	actions = gdkActionMove
	if d, _, _, _ := gtkOffer(1, 0); d.Offer.Suggested != transfer.Move {
		t.Fatalf("Move-only actions Suggested = %v; want Move", d.Offer.Suggested)
	}
	if got := dropAction(1, true, transfer.Copy, true); got != gdkActionMove {
		t.Fatalf("resolved Copy with Move-only drop => %d; want Move", got)
	}
}

func TestDropContentFormatsIncludeFileList(t *testing.T) {
	if err := load(); err != nil {
		t.Skip("GTK4 unavailable:", err)
	}
	if !gtkInitCheck() {
		t.Skip("no display for GTK4")
	}
	initContentCallbacks()
	loadDrops()

	f := newDropContentFormats([]transfer.Format{transfer.FileList, transfer.URIList})
	defer gdkContentFormatsUnref(f)
	if !formatsHaveFileList(f) {
		t.Fatal("newDropContentFormats(FileList) does not deserialize GdkFileList")
	}

	portal := newContentFormats([]string{portalFileTransferMIME})
	defer gdkContentFormatsUnref(portal)
	if !formatsHaveFileList(portal) {
		t.Fatal("application/vnd.portal.filetransfer does not deserialize GdkFileList")
	}

	uri := newContentFormats([]string{"text/uri-list"})
	defer gdkContentFormatsUnref(uri)
	if !formatsHaveFileList(uri) {
		t.Fatal("text/uri-list does not deserialize GdkFileList")
	}
}
