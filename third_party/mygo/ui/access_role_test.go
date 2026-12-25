package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestTextKeepsItsRole checks that a text given a role, as a cell, a row
// header or a deletion, is read as that role, and one without as text.
func TestTextKeepsItsRole(t *testing.T) {
	tt := NewTester(func() {
		Text("Apples").Role(platform.RoleRowHeader)
		Text("$40").Role(RoleDeletion)
		Text("Plain")
	}, 200, 100)
	tt.Frame()
	want := map[string]platform.AccessRole{"Apples": platform.RoleRowHeader, "$40": RoleDeletion, "Plain": RoleText}
	for _, n := range tt.accessTree().Nodes {
		if r, ok := want[n.Label]; ok && n.Role != r {
			t.Errorf("%q is read as role %v, want %v", n.Label, n.Role, r)
		}
		delete(want, n.Label)
	}
	if len(want) != 0 {
		t.Errorf("not read: %v", want)
	}
}
