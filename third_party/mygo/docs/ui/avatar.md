# Avatar

<!-- preview avatar 150 -->

`ui.Avatar` makes a picture of a person or a thing: its `*ui.Bitmap`
cropped to a circle, or, with a `nil` image, the initials of its name on a
color picked from the name so each person keeps theirs. By default it is a
little more than twice as high as the theme's font size.

```go
ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
	ui.Avatar(user.Name, user.Photo) // a *ui.Bitmap, or nil
	ui.Text(user.Name)
})
```

`Avatar` takes a plain `string` and `*ui.Bitmap`. To follow a signal, such
as a name being edited or a photo loaded with `ui/netimage`, put it in
`ui.Dynamic`:

```go
ui.Dynamic(func() {
	ui.Avatar(name.Get(), nil)
})
```

## Accessibility

Assistive technology sees an image named by the name.
