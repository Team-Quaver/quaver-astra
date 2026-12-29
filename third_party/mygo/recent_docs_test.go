//go:build !js

package mygo

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// testRecent gives the test empty recent documents in its own user data,
// and the system's list in the fake backend.
func testRecent(t *testing.T) {
	App.SetPath(PathUserData, t.TempDir())
	reset := func() {
		recentDocs.Lock()
		recentDocs.loaded, recentDocs.paths = false, nil
		recentDocs.Unlock()
	}
	reset()
	t.Cleanup(func() { App.SetPath(PathUserData, ""); reset() })
	onMain(func() { fb.RecentDocuments = nil; fb.RecentCleared = 0 })
}

func TestAddRecentDocument(t *testing.T) {
	testRecent(t)
	system := func() []string { return onMainValue(func() []string { return slices.Clone(fb.RecentDocuments) }) }

	// A relative path is recorded as an absolute one, there and with the
	// system.
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("todo.txt", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := App.AddRecentDocument("todo.txt"); err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.Abs("todo.txt")
	if got := App.RecentDocuments(); !slices.Equal(got, []string{want}) {
		t.Errorf("RecentDocuments = %q, want [%q]", got, want)
	}
	if got := system(); !slices.Equal(got, []string{want}) {
		t.Errorf("the system's recent documents = %q, want [%q]", got, want)
	}
	// The newest comes first, once, and the list keeps ten.
	var paths []string
	for i := range 12 {
		p := filepath.Join(dir, fmt.Sprintf("%d.txt", i))
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
		if err := App.AddRecentDocument(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := App.AddRecentDocument(paths[5]); err != nil {
		t.Fatal(err)
	}
	got := App.RecentDocuments()
	if len(got) != maxRecentDocuments || got[0] != paths[5] || got[1] != paths[11] || slices.Contains(got[1:], paths[5]) {
		t.Errorf("RecentDocuments = %q", got)
	}
	// Files that no longer exist are left out.
	if err := os.Remove(paths[11]); err != nil {
		t.Fatal(err)
	}
	if got := App.RecentDocuments(); slices.Contains(got, paths[11]) || len(got) != maxRecentDocuments-1 {
		t.Errorf("RecentDocuments = %q, want no %s", got, paths[11])
	}
	// The list outlives the run.
	recentDocs.Lock()
	recentDocs.loaded, recentDocs.paths = false, nil
	recentDocs.Unlock()
	if got := App.RecentDocuments(); len(got) != maxRecentDocuments-1 || got[0] != paths[5] {
		t.Errorf("RecentDocuments read again = %q", got)
	}
	// An empty path is not recorded.
	if err := App.AddRecentDocument(""); err == nil {
		t.Error("AddRecentDocument(\"\") succeeded")
	}
}

// TestAddRecentDocumentNotUTF8 checks that a file whose name is not UTF-8 is
// kept, and keeps no other from being kept.
func TestAddRecentDocumentNotUTF8(t *testing.T) {
	testRecent(t)
	dir := t.TempDir()
	// Half an emoji, which Windows allows too: it would replace other bytes.
	want := []string{filepath.Join(dir, "a.txt"), filepath.Join(dir, "\xed\xa0\xbd.txt")}
	for _, p := range slices.Backward(want) {
		if err := App.AddRecentDocument(p); err != nil {
			t.Error(err)
		}
	}
	// As the next run reads it. RecentDocuments leaves out files that are
	// not there, and macOS has no such name.
	recentDocs.Lock()
	defer recentDocs.Unlock()
	recentDocs.loaded, recentDocs.paths = false, nil
	if err := loadRecentLocked(); err != nil || !slices.Equal(recentDocs.paths, want) {
		t.Errorf("the next run reads %q, %v, want %q", recentDocs.paths, err, want)
	}
}

func TestClearRecentDocuments(t *testing.T) {
	testRecent(t)
	p := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := App.AddRecentDocument(p); err != nil {
		t.Fatal(err)
	}
	if err := App.ClearRecentDocuments(); err != nil {
		t.Fatal(err)
	}
	if got := App.RecentDocuments(); len(got) != 0 {
		t.Errorf("RecentDocuments after clear = %q, want none", got)
	}
	if got := onMainValue(func() []string { return fb.RecentDocuments }); got != nil {
		t.Errorf("the system's recent documents after clear = %q, want none", got)
	}
	if n := onMainValue(func() int { return fb.RecentCleared }); n != 1 {
		t.Errorf("RecentCleared = %d, want 1", n)
	}
}

// TestOpenRecentWithoutDocuments checks that the Open Recent menu of an
// app without documents lists what it recorded, and gives the file it
// chooses to OnOpenFile.
func TestOpenRecentWithoutDocuments(t *testing.T) {
	testRecent(t)
	docRegistry.Lock()
	kinds := docRegistry.kinds
	docRegistry.kinds = nil
	docRegistry.Unlock()
	t.Cleanup(func() {
		docRegistry.Lock()
		docRegistry.kinds = kinds
		docRegistry.Unlock()
	})
	p := filepath.Join(t.TempDir(), "folder")
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := App.AddRecentDocument(p); err != nil {
		t.Fatal(err)
	}
	var opened []string
	var batches [][]string
	offBatch := App.OnOpenFiles(func(paths []string) { batches = append(batches, paths) })
	defer offBatch()
	off := App.OnOpenFile(func(path string) { opened = append(opened, path) })
	defer off()
	items := NewMenu([]*MenuItem{{Role: RoleOpenRecent}}).Items()[0].Submenu
	if len(items) != 3 || items[0].Label != "folder" || items[2].Label != "Clear Menu" {
		t.Fatalf("Open Recent = %v", items)
	}
	onMain(func() { items[0].Click(items[0], nil) })
	if !slices.Equal(opened, []string{p}) {
		t.Errorf("OnOpenFile got %q, want [%q]", opened, p)
	}
	if len(batches) != 1 || !slices.Equal(batches[0], []string{p}) {
		t.Errorf("OnOpenFiles got %q, want [[%q]]", batches, p)
	}
}

func TestJumpListSetTasks(t *testing.T) {
	list := func() (platform.JumpList, int) {
		return onMainValue(func() platform.JumpList { return fb.JumpList }), onMainValue(func() int { return fb.JumpListCommits })
	}
	_, commits := list()
	tasks := []JumpListTask{
		{Title: "New note", Description: "Write a note", Args: []string{"myapp://new", "two words"}},
		{Title: "Open", Path: `C:\Windows\notepad.exe`, WorkingDir: `C:\`, IconPath: "/icon.ico", IconIndex: 3},
	}
	if err := App.JumpList.SetTasks(tasks); err != nil {
		t.Fatal(err)
	}
	tasks[0].Args[0] = "changed" // the jump list keeps its own
	got, n := list()
	want := []platform.JumpListTask{
		{Title: "New note", Description: "Write a note", Args: []string{"myapp://new", "two words"}},
		{Title: "Open", Path: `C:\Windows\notepad.exe`, WorkingDir: `C:\`, IconPath: "/icon.ico", IconIndex: 3},
	}
	if n != commits+1 || !reflect.DeepEqual(got.Tasks, want) {
		t.Fatalf("JumpList = %+v after %d commits, want %+v", got, n-commits, want)
	}
	if kept := App.JumpList.Tasks(); len(kept) != 2 || kept[0].Args[0] != "myapp://new" {
		t.Errorf("Tasks = %+v", kept)
	}
	// No tasks removes them.
	if err := App.JumpList.SetTasks(nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := list(); len(got.Tasks) != 0 {
		t.Errorf("JumpList after SetTasks(nil) = %+v, want no tasks", got)
	}
	// A task without a title sets nothing.
	if err := App.JumpList.SetTasks([]JumpListTask{{Title: "A"}, {Args: []string{"--x"}}}); err == nil {
		t.Error("SetTasks with an untitled task succeeded")
	}
	if got, n := list(); len(got.Tasks) != 0 || n != commits+2 {
		t.Errorf("JumpList after an untitled task = %+v, %d commits", got, n-commits)
	}
}

// A recent-documents.json that is there and cannot be read is not one that
// holds nothing: an add says so and leaves the list it held, though the
// system still records the document. A clear, which drops the list
// anyway, writes over it.
func TestRecentDocumentsFileThatCannotBeReadIsNotReplaced(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a mode is no bar on Windows, and root reads every file")
	}
	testRecent(t)
	dir, err := App.Path(PathUserData)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "recent-documents.json")
	if err := os.WriteFile(f, []byte(`["/a","/b"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(f, 0o600) })

	if err := App.AddRecentDocument("/c"); err == nil {
		t.Fatal("an add over a list that could not be read said nothing")
	}
	if got := onMainValue(func() []string { return slices.Clone(fb.RecentDocuments) }); !slices.Equal(got, []string{"/c"}) {
		t.Errorf("the system's recent documents = %q, want [/c]", got)
	}
	if err := os.Chmod(f, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readString(t, f); got != `["/a","/b"]` {
		t.Errorf("the file was replaced: %q", got)
	}
	// Readable again, the list is back.
	if err := App.AddRecentDocument("/c"); err != nil {
		t.Fatal(err)
	}
	recentDocs.Lock()
	got := slices.Clone(recentDocs.paths)
	recentDocs.Unlock()
	if !slices.Equal(got, []string{"/c", "/a", "/b"}) {
		t.Errorf("the list once readable = %q, want [/c /a /b]", got)
	}

	if err := os.Chmod(f, 0o000); err != nil {
		t.Fatal(err)
	}
	recentDocs.Lock()
	recentDocs.loaded, recentDocs.paths = false, nil
	recentDocs.Unlock()
	if err := App.ClearRecentDocuments(); err != nil {
		t.Fatal(err)
	}
	if n := onMainValue(func() int { return fb.RecentCleared }); n != 1 {
		t.Errorf("the system's list was cleared %d times, want once", n)
	}
	if got := readString(t, f); got != "[]" && got != "null" {
		t.Errorf("the file after a clear = %q, want an empty list", got)
	}
}
