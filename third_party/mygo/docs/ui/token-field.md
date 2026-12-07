# Token field

<!-- preview token-field 260 -->

`ui.TokenField` makes a field of tokens, as of tags or the recipients of a
mail, editing a `*ui.Signal[[]string]`: the tokens show as chips, each with
a button taking it out, before an input where Enter or a comma adds what
was typed, and Backspace in it while empty takes out the last. The
suggestions containing what was typed show below it, those starting with it
first, leaving out those already tokens: Up and Down move among them, and
Enter or a click adds one.

```go
tags := ui.NewSignalFunc([]string{"go"}, slices.Equal[[]string])
ui.TokenField(tags, allTags).Label("Tags")
```

The suggestions are a slice, or a function, signal or memo giving one;
`[]string(nil)` suggests nothing. `Label` names the field's input and
`Placeholder` shows a text in it while it is empty, as "Add a tag…";
`Style` lays out the field. The chips wrap onto more lines as they fill
the field ([wrapping](layout.md#wrapping)), the input taking the room left
on the last line, or a line of its own when less than 80 DIPs are left;
adding a token makes its chip alone and lays out the field again.

## Suggestions as the user types

`Query` binds a `*ui.Signal[string]` to the text being typed, for
suggestions the app looks up for it, as a mail's recipients in an address
book on a server: the signal follows typing, and what an input method is
composing comes once committed, as in a text input's value; adding a token
clears it. Setting it sets the text in the input, as an app starting from
a draft does. The app passes what it finds as the field's suggestions, a
signal, and matches them itself: the field shows them as given, in their
order, leaving out only those already tokens, rather than those containing
the text, so that a lookup that folds accents can suggest Émile for
"emile".

To look up only once the user pauses in typing, wait for the pause with
`Context.After`, and post what a goroutine found back with `Context.Post`:

```go
const pause = 300 * time.Millisecond

c := ui.Current()
query := ui.NewSignal("")
found := ui.NewSignalFunc([]string(nil), slices.Equal[[]string])
ui.TokenField(app.to, found).Label("To").Query(query)

var cancel func()
ui.Watch(query.Get, func(q, _ string) {
	if cancel != nil {
		cancel()
	}
	cancel = c.After(pause, func() {
		go func() {
			hits := app.book.Suggest(q) // shown as given: "emile" finds Émile
			c.Post(func() {
				if q == query.Peek() { // no newer text since
					found.Set(hits)
				}
			})
		}()
	})
})
```

## Accessibility

Assistive technology sees the field's input named by its `Label`, as a
combo box whose suggestions complete what was typed
(`aria-autocomplete="list"`), expanded while they show, or as a text field
when it suggests nothing and has no `Query`; and each chip's button, named
"Remove" and its token, in the app's language.
