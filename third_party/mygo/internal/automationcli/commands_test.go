package automationcli

import (
	"slices"
	"strings"
	"testing"
)

// TestCommandNames checks the commands listed: every one, sorted, each
// with the flags it takes named in its spec.
func TestCommandNames(t *testing.T) {
	names := Commands()
	if len(names) == 0 {
		t.Fatal("no commands")
	}
	if !slices.IsSorted(names) {
		t.Errorf("the commands are %v", names)
	}
	for _, name := range names {
		if strings.ContainsAny(name, " \t/") {
			t.Errorf("the command %q is no name", name)
		}
		c, ok := commands[name]
		if !ok {
			t.Errorf("the command %q is not one", name)
			continue
		}
		if c.run == nil {
			t.Errorf("the command %q does nothing", name)
		}
	}
	if !slices.Contains(names, "open") || !slices.Contains(names, "snapshot") || !slices.Contains(names, "skills") {
		t.Errorf("open, snapshot and skills are among %v", names)
	}
	// The commands that need no session, and the flags open takes.
	if !commands["open"].noSession || !commands["close"].noSession || !commands["skills"].noSession {
		t.Error("open, close and skills need no session")
	}
	if commands["snapshot"].noSession {
		t.Error("snapshot ran without a session")
	}
	if !commands["open"].flags["socket"] {
		t.Error("open takes no --socket")
	}
}

// TestVersion checks the version the command reports: the module's, as
// the tests are built without one, or (devel).
func TestVersion(t *testing.T) {
	v := Version()
	if v == "" {
		t.Fatal("no version")
	}
	if v != "(devel)" && !strings.HasPrefix(v, "v") {
		t.Errorf("the version is %q", v)
	}
}
