# Form

<!-- preview form 340 -->

A `ui.Field` labels the control its function makes: the label names the
control for assistive technology, and a click on it focuses the control, or
clicks a check box, a switch or a radio button. `Description` and `Error`
add texts below the control, which assistive technology reads with it; an
error also marks the control's value invalid, and a text input draws its
border in the theme's `Danger` color. Both take a string, or a function,
signal or memo giving one, and an empty error leaves the control valid:

```go
email := ui.NewSignal("")
emailError := ui.NewMemo(func() string {
	if v := email.Get(); v != "" && !strings.Contains(v, "@") {
		return "Enter an email address."
	}
	return ""
})

ui.Field("Email", func() {
	ui.TextInput(email)
}).Description("For receipts.").Error(emailError)
```

The control is the first element the function makes that takes the focus,
or a group of them, such as a [time input](time-input.md) or a
[list](list.md). `Control` returns it. A control that checks what is typed
into it, as a [decimal input](decimal-input.md), shows its message below it
too.

## Forms

A field's label sits above its control, as on the web. In a `ui.Form`, the
labels of its fields sit in a column of their own beside the controls, as in
macOS's forms: aligned to the end, as wide as the widest, and centered on
their control. A field's description and error go below its control, in the
controls' column. Fields that come and go (`ui.Show`) move the column as
their labels do.

```go
ui.Form(func() {
	ui.Field("Name", func() { ui.TextInput(name) })
	ui.Field("Plan", func() { ui.Select(plan, plans) })
	ui.Field("Sound", func() { ui.Switch(sound, "") })
})
```

## Fieldsets

A `ui.Fieldset` groups fields under a legend, which names the group; their
labels line up with the form's others, and `Disabled` disables them all:
what is inside a disabled element takes no presses, and Tab passes it.

```go
ui.Form(func() {
	ui.Field("Name", func() { ui.TextInput(name) })
	ui.Fieldset("Notifications", func() {
		ui.Field("Email", func() { ui.Checkbox(mail, "Weekly summary") })
		ui.Field("Sound", func() { ui.Switch(sound, "") })
	}).Disabled(func() bool { return !signedIn.Get() })
})
```

A control with a name of its own, as a check box with its text, keeps it,
and the field's label names the group around them.

## Labels of your own

A view that draws a control's caption itself, as a text above an input in
a component's own layout, ties the two with `LabelledBy`, as a `<label
for>` does on the web: the text names the control for assistive
technology, in place of the control's `Label`, and a click on it focuses
the control, or clicks a check box, a switch or a radio button, as a
field's label does. The label can come before the control or after it:

```go
caption := ui.Text("Card number").Style(muted)
ui.TextInput(card).LabelledBy(caption)

ui.Row().Style(s.Gap(8)).Children(func() {
	agree := ui.Checkbox(agreed, "")
	agree.LabelledBy(ui.Text("I agree to the terms"))
})
```

## Hints and errors of your own

A hint or an error message the view draws as an element of its own, away
from the field's `Description` and `Error`, reaches assistive technology
with `DescribedBy` and `ErrorMessage`, as `aria-describedby` and
`aria-errormessage`. `Invalid` marks a value as not valid without a
message, as a required field the user left empty, whose message shows
once the form is submitted; `Description` describes an element with a
text that does not show:

```go
hint := ui.Text("As printed on the card").Style(muted)
ui.Field("Name", func() {
	ui.TextInput(name).Invalid(func() bool { return touched.Get() && name.Get() == "" })
}).DescribedBy(hint)
```

On a field, they go to its control, as `Description` and `Error` do; on
an element holding a control, as a [number input](number-input.md)'s row,
to the control. Each source of invalidity counts apart: `Invalid(false)`
leaves a field's `Error` and a control's own check of what is typed.

## Style

An invalid element shows its style's `Invalid` state, merged over the
others, as a text input's `Danger` border:

```go
ui.TextInput(code).Invalid(bad).Style(
	s.Invalid(s.BorderColor(s.Palette.Danger), s.Background(s.Palette.Surface)),
)
```

## Accessibility

Assistive technology reads a control by its field's label, with the
error first and the description after it, and the value invalid while
there is an error, or while `Invalid` says so; a fieldset is a group named
by its legend.
