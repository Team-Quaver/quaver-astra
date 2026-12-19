# Accordion

<!-- preview accordion 300 -->

`ui.Accordion` creates sections, one above the other in a bordered box,
made with `ui.AccordionItem`: a header showing a title beside an arrow,
which a click opens and closes, as do Enter and Space, and below it what
its function makes while its `*ui.Signal[bool]` is true. A section's
elements are made as it opens and go as it closes.

```go
general := ui.NewSignal(true)
privacy := ui.NewSignal(false)
advanced := ui.NewSignal(false)

ui.Accordion(func() {
	ui.AccordionItem("General", general, generalSettings)
	ui.AccordionItem("Privacy", privacy, privacySettings)
	ui.AccordionItem("Advanced", advanced, advancedSettings)
})
```

Each section opens and closes on its own. For one section open at a time,
close the others when one opens in an `Effect`:

```go
sections := []struct {
	title string
	open  *ui.Signal[bool]
	build func()
}{
	{"General", ui.NewSignal(true), generalSettings},
	{"Privacy", ui.NewSignal(false), privacySettings},
	{"Advanced", ui.NewSignal(false), advancedSettings},
}
for i, sec := range sections {
	ui.Effect(func() {
		if sec.open.Get() {
			for j, other := range sections {
				if j != i {
					other.open.Set(false)
				}
			}
		}
	})
}
ui.Accordion(func() {
	for _, sec := range sections {
		ui.AccordionItem(sec.title, sec.open, sec.build)
	}
})
```

## Keyboard and states

Up and Down move the focus between section headers, as do Home and End,
skipping disabled sections. Tab goes from a header into the content of
its section while it is open.

`Disabled` on an `AccordionItem` dims the section and disables its header:

```go
ui.AccordionItem("Advanced", advanced, advancedSettings).Disabled(locked)
```

`Accordion` returns its element, whose `Style` merges over its bordered
box. For an accordion of your own design, `ui.AccordionBase()` gives a
column (`Root`) whose `Item(open)` makes each section's `Trigger` and
`Panel` without a look, with the keys moving between triggers:

```go
acc := ui.AccordionBase()
acc.Root.Children(func() {
	sec := acc.Item(general)
	sec.Trigger.Style(headerStyle).Children(func() { ui.Text("General") })
	sec.Panel(func(panel ui.Element) { generalSettings() })
})
```

## Accessibility

Assistive technology sees each header as a disclosure, expanded or
collapsed, before the content of its section.
