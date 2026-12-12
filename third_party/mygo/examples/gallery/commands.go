package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

// commandPalette navigates the gallery from anywhere: Cmd+K (Ctrl+K)
// opens it, unless the rich text editor, which links with it, has the
// focus.
func (g *gallery) commandPalette() {
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { g.palette.Open.Set(true) })
	var items []command.Item
	for _, page := range pages {
		items = append(items, command.Item{ID: pagePath(page), Title: page, Detail: "Go to the " + page + " page", Keywords: "navigate go page"})
	}
	command.Palette(g.palette, items, g.router.Push)
}
