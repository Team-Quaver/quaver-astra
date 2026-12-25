// Package threads uses the window and signals from goroutines.
package threads

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"
)

func load() ([]string, error) { return nil, nil }

func view() {
	items := ui.NewSignalFunc([]string(nil), nil)
	status := ui.NewSignal("")
	c := ui.Current()
	go func() {
		got, err := load()
		if err != nil {
			status.Set(err.Error()) // want `status.Set\(err.Error\(\)\) writes a signal in a goroutine`
			return
		}
		c.Post(func() { items.Set(got) })
	}()
	go func() {
		c := ui.Current() // want `ui.Current called in a goroutine panics`
		c.Post(func() {})
	}()
	go worker(status)
	go poll(status)
	was := status.Peek()
	go func() { send(was) }()
	ui.For(items, func(s string) string { return s }, func(s string) { ui.Text(s) })
	ui.Text(status)
}

// worker runs on a goroutine of its own.
func worker(status *ui.Signal[string]) {
	status.Update(func(s string) string { return s + "." }) // want `status.Update\(.*\) writes a signal in a goroutine`
	_ = ui.Current()                                        // want `ui.Current called in a goroutine panics`
}

// poll reads the signal where nothing may.
func poll(status *ui.Signal[string]) {
	for {
		send(status.Get())       // want `status.Get\(\) reads a signal in a goroutine`
		send(fmt.Sprint(status)) // want `fmt.Sprint formats signal status in a goroutine`
	}
}

func send(string) {}

func user(id *ui.Signal[int]) *ui.Async[string] {
	return ui.NewAsync(id.Get, func(ctx context.Context, key int) (string, error) {
		ui.Text("x") // want `ui.Text made in a goroutine panics`
		return "", nil
	})
}

func main() { ui.View(view) }
