# Decimal input

<!-- preview decimal-input 160 -->

`ui.DecimalInput` is a [number input](number-input.md) for amounts of
money: it edits a `*ui.Signal[string]` holding an exact decimal between
two bounds, which Up and Down while focused, and the `−` and `+` buttons
beside it, step by a step. The value is written with exactly the decimals
of the step, as `"1234.50"`; the bounds are written the same way, `""` for
no limit. Inside, it counts in `math/big` integers of units of the step's
last decimal, so no amount is ever held in binary floating point.

```go
price := ui.NewSignal("1234.50")
discount := ui.NewSignal("0.00")

ui.DecimalInput(price, "0", "", "0.01").Label("Price")
ui.DecimalInput(discount, "0", "100", "0.25").Label("Discount")
```

`ui.DecimalInput` panics if `step` is not a positive decimal, or if a
non-empty bound is not a decimal with at most the decimals of `step`.

What is typed applies as soon as it is a number in range, with `.` before
its decimals, `,` between groups of three digits, and an optional `+` or
`-`: `"1,234.5"` sets `"1234.50"`, and shows so once the input loses the
focus. Amounts as strings convert cleanly to whatever decimal type the app
uses (`shopspring/decimal`, `apd`, `big.Rat`) and fit a database's `TEXT`
columns. To react to a change, read the signal in a binding, `ui.Watch` or
`ui.Effect`. Like `ui.NumberInput`, it returns a
`*ui.NumberInputElement`, exposing `Input()`, `Decrease()`, `Increase()`,
`Focus`, and `AutoFocus`.

## Nothing is rounded

At a step of `"0.01"`, `"1.500"` sets `"1.50"`, while `"1.005"` is not a
number the input accepts: rather than round it, it leaves the signal as it
was and draws the input's border in `s.Palette.Danger` until the text is
corrected. Text that is not a number, or out of range, is highlighted the
same way and stays when the input loses the focus, so a typo is never
silently replaced. Emptying the input leaves the signal as it was, without
an error border, and shows the value again once the focus goes.

A value the app sets on the signal replaces what was typed, including a
mistake. As with `NumberInput`, `.` and `,` are read the same way in every
language: `"1,50"` is not one and a half, but invalid text.

## Accessibility

Assistive technology sees a group (`ui.RoleGroup`) named by its `Label`,
holding a text field with its bounds and current value and `Decrease` and
`Increase` buttons.
