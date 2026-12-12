package main

import (
	"context"
	"errors"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// profiles are what the data demo fetches, by name.
var profiles = map[string]string{
	"Ada":   "Wrote the first program, for the Analytical Engine.",
	"Grace": "Made the first compiler, and found the first bug.",
	"Alan":  "Asked whether machines can think.",
}

// profileKey is what the data demo asks: a name, and whether the fetch
// fails.
type profileKey struct {
	name string
	fail bool
}

type profile struct{ name, bio string }

var profileCard = s.Of(s.Width(320), s.Gap(6), s.Padding(12), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border))

func init() {
	demo("data", func() {
		who, failing := ui.NewSignal("Ada"), ui.NewSignal(false)
		ui.Row().Style(row).Children(func() {
			for _, name := range []string{"Ada", "Grace", "Alan"} {
				ui.Button(name).OnClick(func() { who.Set(name) })
			}
			ui.Checkbox(failing, "Fail fetches")
		})
		ui.Errored(func(err error, reset func()) {
			ui.Column().Style(profileCard).Children(func() {
				ui.Text(err.Error()).Style(s.TextColor(s.Palette.Danger))
				ui.Button("Try again").Style(s.AlignSelf(s.Start)).OnClick(reset)
			})
		}, func() {
			ui.Loading(func() {
				ui.Row().Style(profileCard, row).Children(func() {
					ui.Spinner().Label("Loading")
					ui.Text("Loading the profile…").Style(muted)
				})
			}, func() {
				// A fetch at a network's pace, canceled as another name
				// is picked.
				p := ui.NewAsync(func() profileKey { return profileKey{who.Get(), failing.Get()} },
					func(ctx context.Context, k profileKey) (profile, error) {
						select {
						case <-time.After(700 * time.Millisecond):
						case <-ctx.Done():
							return profile{}, ctx.Err()
						}
						if k.fail {
							return profile{}, errors.New("The server did not answer.")
						}
						return profile{k.name, profiles[k.name]}, nil
					})
				ui.Column().Style(profileCard).Children(func() {
					ui.Row().Style(row).Children(func() {
						ui.Text(func() string { return p.Get().name }).Style(bold)
						ui.Text("Updating…").Style(small).Hidden(func() bool { return !ui.IsPending(func() { p.Get() }) })
					})
					ui.Text(func() string { return p.Get().bio }).Style(muted)
					ui.Button("Reload").Style(s.AlignSelf(s.Start)).OnClick(func() { ui.Refresh(p) })
				})
			})
		})
	})
}
