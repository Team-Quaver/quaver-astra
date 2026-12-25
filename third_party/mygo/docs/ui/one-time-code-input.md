# One-time code input

<!-- preview one-time-code-input 160 -->

`ui.OneTimeCodeInput` makes a row of boxes for a one-time code, as a
sign-in, two-factor or email-verification screen asks for. It edits a
`*ui.Signal[string]`, six digits by default, and the boxes are one text
field: one caret, one selection, one history of edits, one field for the
system's input methods, autofill and assistive technology.

```go
code := ui.NewSignal("")

ui.OneTimeCodeInput(code).
	OnComplete(func(c string) { verify(c) }).
	Label("Verification code")
```

Typing fills the boxes from the left and moves to the next one; the box
the caret is in has the accent border, and an empty one shows the caret.
Backspace deletes the character before the caret, Delete the one in the
box, Left and Right move from box to box, and a click goes to the box
clicked, or after the last character. Typing over a box that holds a
character replaces it; once the code is full, typing replaces the last
one. Tab into the field puts the caret after what it holds.

A paste leaves out spaces, dashes and any character the code does not
take, so `123-456` and `Your code: 123 456` both fill `123456`. A paste
into a part-filled code goes over the boxes from the caret on, as many as
fit; a whole code, pasted, typed by an input method or filled in by the
system, replaces the value wherever the caret is.

`OnComplete` runs with the code as an edit of the user's fills the last
box, and again when a whole code replaces a full one; correcting one box
of a full code does not run it. A value the app sets on the signal does
not run it either, and is not cut to the length.

## Options

| Method | What it does |
|---|---|
| `Length(n)` | `n` boxes, 6 by default |
| `Groups(sizes...)` | boxes in groups with a dash between them, as `Groups(3, 3)`; the length is their sum |
| `Alphanumeric()` | letters as well as digits; the on-screen keyboard of a phone shows letters |
| `Accept(fn)` | the characters `fn` takes, mapped as it returns them |
| `Masked(v)` | a dot in each box in place of the character, while `v` is true |
| `OnComplete(fn)` | runs as the code is filled |
| `OnSubmit(fn)` | runs as Enter is pressed in it |

`Accept` makes a code of upper-case letters from what is typed in either
case:

```go
upper := func(r rune) (rune, bool) {
	r = unicode.ToUpper(r)
	return r, r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}
ui.OneTimeCodeInput(code).Accept(upper).Label("Recovery code")
```

Full-width digits and letters, as a Chinese or Japanese input method types
them, come in as ASCII.

The field is an element: `Disabled`, `Invalid`, `Label`, `AutoFocus` and
the rest apply to it. `Invalid` draws the boxes' borders in
`s.Palette.Danger`, as for a wrong code:

```go
wrong := ui.NewSignal(false)
ui.OneTimeCodeInput(code).
	OnComplete(func(c string) { wrong.Set(!check(c)) }).
	Label("Verification code").
	Invalid(wrong)
```

## Look

The boxes are as tall as the font makes them, about 1.75 lines, and nearly
as wide. The field's style sets their look: `s.FontSize` the size of the
characters and so of the boxes, `s.Gap` the room between them, `s.Radius`
their corners, `s.TextColor` the characters and `s.CaretColor` the caret.
The boxes keep their width in a column that stretches the field, at its
start; a `s.Width` or `s.Grow` makes them fill the field.

## Autofill

The field tells the system it holds a one-time code
(`ui.AutofillOneTimeCode`): iOS offers the code from a message above the
keyboard, Android's autofill the code of an SMS, a browser
`autocomplete="one-time-code"`, and macOS `NSTextContentTypeOneTimeCode`.
The code comes in as one insertion and fills every box. A phone shows its
number pad, or its letters with `Alphanumeric`.

A code no message holds, as a PIN the user chose, turns that off:

```go
ui.OneTimeCodeInput(pin).Length(4).Masked(true).
	Autofill(ui.AutofillNone).Label("PIN")
```

## Right to left

The boxes stay left to right in a right-to-left window, as codes are
written and read there, and Left still moves to the box before. The field
sits at the start of the window's direction when it is wider than its
boxes.

## Accessibility

Assistive technology sees one text field (`ui.RoleTextField`) named by its
`Label`, whose value is the code. While empty it reads "6-digit code" (or
"6-character code" with `Alphanumeric`), in the window's language, which
also names it while the app gives no `Label`. A masked code is a password
field, of which it reads nothing.
