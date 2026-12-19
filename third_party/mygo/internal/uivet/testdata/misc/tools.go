package misc

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// An animated value's own signals take writes where the graph reports
// others (OwnedWrite): set in a view's body or an effect, it moves. An
// animated color counts its changes in a signal that does not.
func moving(on *ui.Signal[bool]) {
	x := ui.NewAnimated(0, ui.Animation{})
	x.Jump(10)
	ui.Effect(func() {
		if on.Get() {
			x.Set(100)
		} else {
			x.Jump(0)
		}
	})
	tint := ui.NewAnimatedColor(s.Palette.Accent, ui.Animation{})
	ui.Effect(func() {
		if on.Get() {
			tint.Set(s.Palette.Text) // want `tint.Set\(s.Palette.Text\) writes a signal in an Effect`
		}
	})
	ui.Box().Style(ui.LivePose(ui.AnimatedPose{X: x}))
}

// commands are a command line's, by name: each draws a view in a tester
// of its own, which is no view of a window's: it reads and writes as a
// handler does.
var commands = map[string]func(args []string) error{
	"shot": shot,
}

func shot(args []string) error {
	n := ui.NewSignal(len(args))
	n.Set(n.Get() + 1)
	tt := ui.NewTesterWith(func() { ui.Textf("%d", n) }, 200, 100, ui.TesterOptions{})
	tt.Frame()
	fmt.Println(n.Get())
	return nil
}
