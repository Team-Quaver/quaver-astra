// Package ui is MyGo's native user interface: windows whose content MyGo
// draws itself, from Go, with the system's text and the GPU.
//
// A view is a tree of elements made once. Its look and layout are style
// attributes, with their values (lengths, alignments, colors, the
// theme's palette…), in package style, which apps import as s. State lives in signals, and
// what changes is bound to them: when a signal changes, only the
// properties that read it change, and only what they affect is laid out
// and painted again.
//
//	func counter() {
//		n := ui.NewSignal(0)
//		ui.Column().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
//			ui.Textf("%d", n).Style(s.FontSize(48))
//			ui.Button("Increment").OnClick(func() { n.Update(func(v int) int { return v + 1 }) })
//		})
//	}
//
// A component is a plain function making elements. It runs once, as its
// element is made: a plain if or for in it decides once. Elements go into
// the element whose Children, Show, For or Dynamic is being made, and
// making one elsewhere panics. Structure that changes is made with Show,
// For and Dynamic, and values that change with properties taking a
// signal, a memo or a function, as Text, Style and Disabled do. Reading a
// signal in a component's body, outside such a property, reads it once:
// development builds and Tester report it.
//
// The window's services (its theme, clock, clipboard, toasts…) are
// methods of the Context that Current returns while a view is made and
// while the window's handlers and effects run; a goroutine takes it
// before it starts.
//
// Everything in package ui runs on the main thread. Change signals from
// other goroutines through Context.Post or mygo's Window.Update.
package ui
