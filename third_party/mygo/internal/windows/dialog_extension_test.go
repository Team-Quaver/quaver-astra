//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

func TestSaveDialogDefaultExtension(t *testing.T) {
	for _, tc := range []struct {
		name      string
		filters   []platform.FileFilter
		want      string
		wantSpecs []string
	}{
		{name: "no filters"},
		{name: "extension", filters: []platform.FileFilter{{Extensions: []string{".txt", ".md"}}}, want: "txt", wantSpecs: []string{"*.txt;*.md"}},
		{name: "skip empty filter", filters: []platform.FileFilter{{}, {Extensions: []string{"*.png"}}}, want: "png", wantSpecs: []string{"*.png"}},
		{name: "initial filter is all files", filters: []platform.FileFilter{{Extensions: []string{"*"}}, {Extensions: []string{"txt"}}}, wantSpecs: []string{"*.*", "*.txt"}},
		{name: "mixed all files", filters: []platform.FileFilter{{Extensions: []string{"txt", "*.*"}}}, wantSpecs: []string{"*.txt;*.*"}},
		{name: "pattern before extension", filters: []platform.FileFilter{{Extensions: []string{"jp*g", "png"}}}, want: "png", wantSpecs: []string{"*.jp*g;*.png"}},
		{name: "empty extensions skipped", filters: []platform.FileFilter{{Extensions: []string{"", ".", "*."}}, {Extensions: []string{"json"}}}, want: "json", wantSpecs: []string{"*.json"}},
		{name: "mime all files", filters: []platform.FileFilter{{MIMETypes: []string{"*/*"}}}, wantSpecs: []string{"*.*"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			specs, ext := fileDialogFilters(tc.filters)
			if ext != tc.want {
				t.Errorf("default extension = %q, want %q", ext, tc.want)
			}
			var gotSpecs []string
			for _, s := range specs {
				gotSpecs = append(gotSpecs, wstr(uintptr(unsafe.Pointer(s.Spec))))
			}
			runtime.KeepAlive(specs)
			if !slices.Equal(gotSpecs, tc.wantSpecs) {
				t.Errorf("specs = %q, want %q", gotSpecs, tc.wantSpecs)
			}
		})
	}
}

func TestSaveDialogDefaultExtensionMIME(t *testing.T) {
	want := readMIMETypes().extensions("image/png")
	if len(want) == 0 {
		t.Fatal("registry has no image/png extension")
	}
	specs, ext := fileDialogFilters([]platform.FileFilter{{Name: "PNG", MIMETypes: []string{"image/png"}}})
	if len(specs) != 1 || ext != strings.TrimPrefix(want[0], ".") {
		t.Fatalf("specs=%d ext=%q, want 1 and %q", len(specs), ext, strings.TrimPrefix(want[0], "."))
	}
}

func TestSaveDialogSetDefaultExtension(t *testing.T) {
	comInit(t)
	dlg := createFileDialog(&clsidFileSaveDialog, &iidIFileSaveDialog)
	if dlg == 0 {
		t.Fatal("no IFileSaveDialog")
	}
	defer release(dlg)
	opts := dialogOptions(dlg) | fosForceFileSystem | fosOverwritePrompt | fosPathMustExist
	ext := setupFileDialog(dlg, opts, "Save", "", "", "", []platform.FileFilter{
		{Name: "Text", Extensions: []string{".txt", ".md"}},
		{Name: "All Files", Extensions: []string{"*"}},
	})
	if ext != "txt" {
		t.Fatalf("setupFileDialog default extension = %q, want %q", ext, "txt")
	}
	if hr := comCall(dlg, fdSetDefaultExtension, uintptr(unsafe.Pointer(u16(ext)))); failed(hr) {
		t.Fatalf("SetDefaultExtension(%q) = %#x, want S_OK", ext, hr)
	}
}
