// Package async fetches values with NewAsync, behind Loading and Errored.
package async

import (
	"context"
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"
)

type app struct {
	id    *ui.Signal[int]
	shown *ui.Signal[int]
	mark  *ui.Signal[bool]
}

func fetchUser(ctx context.Context, id int) (string, error) { return strconv.Itoa(id), nil }

func (a *app) view() {
	a.shown.Set(1) // want `a.shown.Set\(1\) writes a signal in a view's body`
	a.mark = ui.NewSignal(false).OwnedWrite()
	a.mark.Set(true)
	ui.Errored(func(err error, reset func()) {
		ui.Text(err.Error())
		ui.Button("Try again").OnClick(reset)
	}, func() {
		ui.Loading(func() { ui.Text("Loading…") }, func() {
			user := ui.NewAsync(func() int {
				a.shown.Set(2) // want `writes a signal while a binding runs`
				return a.id.Get()
			}, func(ctx context.Context, id int) (string, error) {
				a.id.Set(0) // want `writes a signal in a goroutine`
				return fetchUser(ctx, id)
			})
			_ = user.Get() // want `user.Get\(\) reads a signal in a view's body`
			ui.Text(user.Get)
			ui.Text("Updating…").Hidden(func() bool { return !ui.IsPending(func() { user.Get() }) })
			ui.Refresh(user) // want `ui.Refresh in a view's body fetches again`
			ui.Button("Reload").OnClick(func() { ui.Refresh(user) })
			ui.Watch(user.Get, func(v, _ string) { a.shown.Set(len(v)) })
			ui.Text(fmt.Sprintf("%v", user)) // want `fmt.Sprintf formats signal user`
			ui.Textf("%v", user)
			go func() {
				ui.Refresh(user) // want `ui.Refresh in a goroutine`
			}()
			ui.Button("Load").OnClick(func() {
				ui.NewAsync(a.id.Get, fetchUser) // want `ui.NewAsync made in an event handler panics`
			})
			ui.Text(func() string {
				return ui.NewAsync(a.id.Get, fetchUser).Get() // want `ui.NewAsync in a binding makes a new one`
			})
		})
	})
}

func main() {
	a := &app{id: ui.NewSignal(1), shown: ui.NewSignal(0)}
	ui.View(a.view)
}
