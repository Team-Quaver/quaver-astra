# Radio

<!-- preview radio 160 -->

`ui.Radio` makes a radio button that sets a `*ui.Signal[T]` to its value,
with a label: a click chooses it, as does Space while it has the keyboard
focus, and it shows the dot while the signal holds its value. The value can
be of any comparable type.

`ui.RadioGroup` holds radio buttons as one stop of Tab: Tab goes to the one
chosen (the first while none is), and the arrows choose among them, round
from the last to the first, as do Home and End. Another control in the
group, as a button beside a choice, is a stop of Tab of its own, which the
arrows pass over.

```go
size := ui.NewSignal("Medium")

ui.RadioGroup(func() {
	for _, s := range []string{"Small", "Medium", "Large"} {
		ui.Radio(size, s, s)
	}
}).Label("Size")
```

A radio group is a column; lay it out as a row with `Style`:

```go
align := ui.NewSignal(s.Center)

ui.RadioGroup(func() {
	ui.Radio(align, s.Start, "Left")
	ui.Radio(align, s.Center, "Center")
	ui.Radio(align, s.End, "Right")
}).Label("Alignment").Style(s.Direction(s.Horizontal), s.Gap(16))
```

Read the signal in a binding, `ui.Watch` or `ui.Effect` to follow the
choice. For a choice among many, use a [select](select.md) or a
[combobox](combobox.md); between views, a [segmented control](segmented.md).

## Check box groups

`ui.CheckboxGroup` is the check box of a group of check boxes, above them:
checked while all are, mixed while some are, and a click on it checks them
all, or none once all are.

```go
ui.CheckboxGroup("Notifications", func() {
	ui.Checkbox(mail, "Mail")
	ui.Checkbox(calendar, "Calendar")
})
```

## Without a look

`ui.RadioBase(selected, value)` is a radio button without a look: an
element that chooses its value when clicked, `Checked` while chosen, for
cards and rows of your own design inside a `RadioGroup`:

```go
ui.RadioGroup(func() {
	for _, p := range plans {
		ui.RadioBase(plan, p.Name).Label(p.Name).Style(planCard).Children(func() {
			ui.Text(p.Name).Style(bold)
			ui.Text(p.Price).Style(muted)
		})
	}
}).Label("Plan")
```

Give it a `Checked` look in its style (`s.Checked(…)`) to show
the one chosen; see [custom widgets](custom-widgets.md).

## Accessibility

Assistive technology sees a radio group named by its `Label`, of radio
buttons named by their labels, checked for the one chosen. A check box
group's check box reads mixed while some of its boxes are checked, and its
boxes are in a group of its name.
