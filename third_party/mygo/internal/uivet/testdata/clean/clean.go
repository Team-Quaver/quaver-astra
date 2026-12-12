// Package clean is a 1.0 app written as the docs say: nothing to report.
package clean

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Todo struct {
	ID    int
	Title string
	Done  *ui.Signal[bool]
}

type app struct {
	todos  *ui.Signal[[]*Todo]
	filter *ui.Signal[string]
	pages  map[string]func()
}

var (
	page  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(8))
	muted = s.TextColor(s.Palette.TextMuted)
)

func (a *app) shown() []*Todo {
	var out []*Todo
	for _, t := range a.todos.Get() {
		if strings.Contains(t.Title, a.filter.Get()) {
			out = append(out, t)
		}
	}
	return out
}

func (a *app) view() {
	c := ui.Current()
	draft := ui.NewSignal("")
	shown := ui.NewMemoFunc(a.shown, slices.Equal)
	left := ui.NewMemo(func() int {
		n := 0
		for _, t := range a.todos.Get() {
			if !t.Done.Get() {
				n++
			}
		}
		return n
	})
	add := func() {
		if text := draft.Peek(); text != "" {
			a.todos.Update(func(ts []*Todo) []*Todo {
				return append(ts, &Todo{ID: len(ts), Title: text, Done: ui.NewSignal(false)})
			})
			draft.Set("")
		}
	}
	copied := ui.NewSignal(false)
	ui.Column().Style(page).Children(func() {
		ui.TextInput(draft).Placeholder("New to-do").OnSubmit(add)
		ui.For(shown, func(t *Todo) int { return t.ID }, func(t *Todo) {
			ui.Checkbox(t.Done, t.Title)
		})
		ui.Show(func() bool { return len(shown.Get()) == 0 }, func() {
			ui.Text("Nothing to do").Style(muted)
		})
		ui.Textf("%d left", left)
		ui.Text(func() string { return fmt.Sprintf("%d shown", len(shown.Get())) })
		ui.Button(func() string {
			if copied.Get() {
				return "Copied"
			}
			return "Copy"
		}).OnClick(func() {
			copied.Set(true)
			c.After(2*time.Second, func() { copied.Set(false) })
		})
		ui.Button("Load").OnClick(func() {
			go func() {
				time.Sleep(0)
				c.Post(func() { a.filter.Set("") })
			}()
		})
		for name, view := range a.pages {
			ui.Column().Key(name).Children(view)
		}
		ui.Dynamic(func() {
			switch a.filter.Get() {
			case "":
				ui.Text("All")
			default:
				ui.Text("Filtered")
			}
		})
	})
}

func main() {
	a := &app{todos: ui.NewSignalFunc([]*Todo(nil), nil), filter: ui.NewSignal("")}
	ui.View(a.view)
}
