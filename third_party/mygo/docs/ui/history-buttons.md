# Back and forward buttons

<!-- preview history-buttons 240 -->

`ui.BackButton` and `ui.ForwardButton` make buttons that go back and
forward in a [router](navigation.md)'s history, as in the toolbar of
Finder or a browser. Each shows a chevron and disables itself at its end
of the history by following `Router.CanGoBack` and `Router.CanGoForward`:

```go
ui.Toolbar(func() {
	ui.BackButton(router)
	ui.ForwardButton(router)
	ui.Text(router.Title).Style(s.FontWeight(s.Bold))
})
```

In a [toolbar](toolbar.md), both buttons drop their resting background
and border until hovered.

The buttons complement the navigation shortcuts that `Router.View`
registers automatically: Cmd+[ and Cmd+] on macOS, Alt+Left and
Alt+Right elsewhere, and the back and forward buttons of a mouse or
keyboard; right to left, Alt+Right goes back.

A right-click on either button, or a long press on a phone, opens a menu
of the pages to go to, the nearest first, up to 15, each named by its
title (`r.Title`) or its path, as browsers' history buttons do.

## Accessibility

Assistive technology sees buttons named `"Back"` and `"Forward"`,
disabled at the ends of the history.
