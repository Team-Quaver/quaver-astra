# Shortcut recorder

<!-- preview shortcut-recorder 160 -->

`ui.ShortcutRecorder` makes a field where the user sets a keyboard
shortcut, as an app's settings set the shortcut that shows a launcher, takes
a screenshot or runs a command of an editor. It edits a
`*ui.Signal[ui.KeyShortcut]`: a key with its modifiers, the zero value for
none. A click, or Enter or Space while it has the focus, starts recording,
and the next key pressed with a modifier other than Shift is the shortcut,
or a function key alone (F1 to F12).

```go
launcher := ui.NewSignal(ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeySpace})
ui.ShortcutRecorder(launcher).Label("Show launcher")
```

The field shows the shortcut as menus draw one, "⌘⇧K" on a Mac and
"Ctrl+Shift+K" elsewhere, or "Record Shortcut", in the app's language,
while it holds none, until `Placeholder` says otherwise. While it records,
it shows "Press Shortcut", then the modifiers held as they go down. There:

- Escape stops recording and keeps the shortcut;
- Backspace or Delete clears it;
- Tab and Shift+Tab move the focus on, which stops recording;
- a letter, a digit or Space alone, or with Shift only, records nothing,
  as such keys type;
- a click elsewhere, or another window coming in front, stops recording.

A button at the field's end clears the shortcut, or stops recording while
it records; like a search field's, it is no stop of Tab.

The keys pressed while it records reach neither the app's menus nor its
shortcuts (`ui.Shortcut`): on macOS the menus' key equivalents, which run
before a view sees the key, give way, as do the shortcuts of a Windows or
Linux menu bar and the keys the window keeps (Alt opening its menu bar,
F10, Alt+Space). What the system keeps for itself, as Cmd+Tab, Alt+Tab and
the shortcuts of other apps, it still takes. In a browser the page gets
every key the browser lets a page keep: Cmd+W and Cmd+T still close and
open tabs.

## Refusing a shortcut

A shortcut that an item of the window's menus, or of the app's menu,
already has is refused: the field says "Used by “New Window”", and goes on
recording. So is one that `Validate` refuses, with its error's message, as
a shortcut another command of the app has:

```go
ui.ShortcutRecorder(app.keys["palette"]).
	Validate(func(k ui.KeyShortcut) error {
		if cmd := app.commandOf(k); cmd != "" {
			return fmt.Errorf("Used by %s", cmd)
		}
		return nil
	}).
	Label("Command palette")
```

Pressing the shortcut the field already holds stops recording without a
change.

## Keeping and using it

`KeyShortcut.Accelerator` writes the shortcut as an accelerator,
"Super+Shift+K", which `ui.ParseKeyShortcut` reads back, to keep it in the
app's settings; a menu item's `Accelerator` and `mygo.GlobalShortcut` take
it, and `ui.Shortcut` its `Mods` and `Key`:

```go
saved, _ := ui.ParseKeyShortcut(settings.Launcher) // "" for none
launcher := ui.NewSignal(saved)
rec := ui.ShortcutRecorder(launcher).Label("Show launcher")
rec.OnRecording(func(on bool) {
	// The system runs a global shortcut before the window sees the keys:
	// pause it, so that the user can record it again.
	if on {
		mygo.GlobalShortcut.Unregister(settings.Launcher)
	} else if settings.Launcher != "" {
		mygo.GlobalShortcut.Register(settings.Launcher, showLauncher)
	}
})
rec.OnChange(func() {
	if !rec.Recording() {
		// The clear button, outside recording.
		mygo.GlobalShortcut.Unregister(settings.Launcher)
	}
	settings.Launcher = launcher.Peek().Accelerator()
})
```

`OnChange` runs as the user records a shortcut or clears one, by
Backspace, Delete or the clear button, before recording stops; not as the
app sets the signal. `OnRecording` runs as recording starts and stops;
`Record` starts it from code, as a Change button beside the field does.

## Accessibility

Assistive technology sees a button named by the field's `Label`, whose
value is the shortcut, which screen readers read as its keys ("Command
Shift K"); pressing it starts recording. Recording starting, the shortcut
recorded and why one was refused are announced. The clear button is a
button of its own, named "Clear", or "Cancel" while the field records.

On phones a hardware keyboard records shortcuts as on a desktop; the keys
the system keeps (an iPad's Globe and Cmd+Tab, Android's Home) never
reach the app.
