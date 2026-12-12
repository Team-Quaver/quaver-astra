//go:build linux && !android

package e2e

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/wait"
)

// TestTrayActivation checks that a panel's activation (Activate), a click
// on most panels and the double click on GNOME's AppIndicator extension,
// reaches Tray.OnClick, and that an icon whose clicks have nowhere to go
// answers no activation, so that a panel opens its menu on the first
// click.
func TestTrayActivation(t *testing.T) {
	tray, err := mygo.NewTray(mygo.TrayOptions{Icon: squarePNG(), ToolTip: "activation"})
	if err != nil {
		t.Skip("no tray: ", err)
	}
	defer tray.Destroy()

	var activated bool
	mygo.RunOnMain(func() { activated = linux.TestActivateTray() })
	if activated {
		t.Fatal("an icon with no click listener answered activation")
	}

	clicked := make(chan struct{}, 1)
	off := tray.OnClick(func() { clicked <- struct{}{} })
	mygo.RunOnMain(func() { activated = linux.TestActivateTray() })
	if !activated {
		t.Fatal("an icon with a click listener answered no activation")
	}
	wait.For(t, "OnClick to run when the icon was activated", clicked)

	off()
	mygo.RunOnMain(func() { activated = linux.TestActivateTray() })
	if activated {
		t.Fatal("an icon whose last click listener left answered activation")
	}
}

// TestTrayIconPixmap checks that the tray gives the panel its icon as
// pixels (IconPixmap), not as a name a panel would look up in its icon
// theme first, which showed a theme's icon on KDE (#1207): the image at
// its size, ARGB32 in network byte order, and the smaller sizes panels
// draw at.
func TestTrayIconPixmap(t *testing.T) {
	tray, err := mygo.NewTray(mygo.TrayOptions{Icon: squarePNG(), ToolTip: "icon pixmap"})
	if err != nil {
		t.Skip("no tray: ", err)
	}
	defer tray.Destroy()
	var pixmaps []linux.TrayPixmap
	mygo.RunOnMain(func() { pixmaps = linux.TestTrayPixmaps() })
	if len(pixmaps) == 0 {
		t.Fatal("the icon gives the panel no image")
	}
	full := pixmaps[len(pixmaps)-1]
	if full.Width != 32 || full.Height != 32 || len(full.ARGB) != 4*32*32 {
		t.Fatalf("the largest image is %d×%d of %d bytes, want 32×32", full.Width, full.Height, len(full.ARGB))
	}
	// squarePNG is transparent around a black square from (4, 4).
	at := func(x, y int) []byte { i := 4 * (y*32 + x); return full.ARGB[i : i+4] }
	if got := at(0, 0); got[0] != 0 {
		t.Errorf("the corner is % x, want transparent", got)
	}
	if got := at(16, 16); got[0] != 0xff || got[1] != 0 || got[2] != 0 || got[3] != 0 {
		t.Errorf("the middle is % x, want opaque black (ff 00 00 00)", got)
	}
}

// TestTrayID checks that an icon of an ID is given the panel under it,
// after the program's name, so that it is the same icon across launches
// (#1835), and that an icon of no ID is named after the program and its
// number, not after the process.
func TestTrayID(t *testing.T) {
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "e2e.icon", Icon: squarePNG(), ToolTip: "id"})
	if err != nil {
		t.Skip("no tray: ", err)
	}
	var id string
	mygo.RunOnMain(func() { id = linux.TestTrayID() })
	tray.Destroy()
	if want := linux.TestProgramName() + "-e2e.icon"; id != want {
		t.Errorf("the icon of ID e2e.icon is %q, want %q", id, want)
	}

	tray, err = mygo.NewTray(mygo.TrayOptions{Icon: squarePNG(), ToolTip: "no id"})
	if err != nil {
		t.Fatal(err)
	}
	defer tray.Destroy()
	mygo.RunOnMain(func() { id = linux.TestTrayID() })
	prefix := linux.TestProgramName() + "-"
	if n, ok := strings.CutPrefix(id, prefix); !ok || !isNumber(n) {
		t.Errorf("the icon of no ID is %q, want %s<number>", id, prefix)
	}
}

// isNumber tells whether s is a decimal number as strconv writes one.
func isNumber(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && strconv.Itoa(n) == s
}
