package mobile

import (
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

// A progress indicator of unknown length, as ui.Spinner's (min 0, max 1,
// now -1), has no value to read: the desktop backends give none, and
// "-100%" is nonsense for the host to read out (#3321).
func TestAProgressOfUnknownLengthHasNoValue(t *testing.T) {
	s := &surface{accessOn: true, access: &platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleProgress, Label: "Loading", Min: 0, Max: 1, Now: -1},
	}}}
	r := wire.Reader{Buf: s.accessTree()}
	r.Int() // ID
	r.Int() // parent
	r.Int() // role
	_ = r.String()
	if value := r.String(); value != "" {
		t.Errorf("the value is %q, want none", value)
	}

	// A determinate one still reads its percentage.
	s.access.Nodes[0].Now = 0.25
	r = wire.Reader{Buf: s.accessTree()}
	r.Int()
	r.Int()
	r.Int()
	_ = r.String()
	if value := r.String(); value != "25%" {
		t.Errorf("the value is %q, want 25%%", value)
	}
}
