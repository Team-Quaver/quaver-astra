# Preview card

<!-- preview preview-card 260 -->

`ui.PreviewCard` shows a card by a trigger once the pointer rests on it,
or keyboard focus stays on it: a preview of what a link or a mention
points to, as a user's profile in a chat, an issue's summary in a
tracker, or a page in docs and notes. Its function receives `panel`, to
style, and makes the card's content each time it opens; its elements go
when it closes.

```go
ada := ui.Link("@ada", "https://example.com/ada")
ui.PreviewCard(ada, func(panel ui.Element) {
	ui.Text("Ada Lovelace").Style(s.FontWeight(s.Bold))
	ui.Text("Writes the notes on the Analytical Engine.").Style(s.TextColor(s.Palette.TextMuted))
	ui.Link("View profile", "https://example.com/ada")
})
```

The trigger is any element: a [link](link.md), an [avatar](avatar.md), a
button, or a link inside a [`RichText`](text.md), whose card shows by its
words.

## Behavior

- **Timing.** The card opens after the pointer rests on the trigger for
  `0.6` seconds, and closes `0.3` seconds after the pointer leaves the
  trigger and the card. The pointer passing over the trigger opens
  nothing, and coming back before the card closed keeps it.
- **Into the card.** The pointer can move from the trigger into the card:
  on its way across the gap between them, and across the triangle from
  where it left the trigger to the card's facing edge, the card waits
  for it, however long that takes while the pointer moves. In the card,
  the card stays, and its links and buttons take clicks; a click in it
  leaves keyboard focus where it is. Leaving the card closes it after
  the delay, unless the pointer goes back to the trigger.
- **Keyboard.** Focus coming to the trigger from the keyboard opens the
  card after the same delay; focus a click gives does not. The card
  stays while focus does, and closes at once as focus leaves the
  trigger. Opening it never moves focus, and Tab goes from the trigger
  to the element after it, passing the card by.
- **Dismissal.** Escape and a press outside the card close it; it opens
  again once the pointer leaves the trigger and comes back, or focus
  does. A press on the trigger goes to the trigger, as a link opening
  its page. If the trigger is hidden or removed, the card closes.
- **Touch.** A finger opens no card: on phones and tablets the trigger
  does what a tap does, and the card is not shown. Put nothing in the
  card that the trigger's destination does not show too.
- **Cards in cards.** A trigger inside a card opens its own card, and
  the outer card stays while the pointer is on the inner one.

## Options

`ui.PreviewCardOptions` changes when the card opens and where it shows:

```go
ui.PreviewCard(issue, func(panel ui.Element) {
	ui.Text(title).Style(s.FontWeight(s.Bold))
	ui.Text(summary)
}, ui.PreviewCardOptions{
	Placement:  ui.Placement{Side: ui.SideRight, Align: s.Start},
	Delay:      300 * time.Millisecond,
	CloseDelay: 150 * time.Millisecond,
})
```

- `Placement` places the card as a [popover](popover.md)'s panel:
  below the trigger by default, centered on it unless `Align` says
  otherwise, 8 DIPs from it when `Offset` is 0. Where the window has no
  room on its side, the card goes to the other side.
- `Delay` and `CloseDelay` are the waits before it opens and closes:
  `0.6` and `0.3` seconds when they are 0, none when they are negative.
- `Open`, a `*ui.Signal[bool]`, follows whether the card shows. Set it
  to `true` to open the card by its trigger, or to `false` to close it,
  as after a click in it.

`panel.Style` merges over the card's look: a popover's surface, border
and shadow, with more padding, at most 320 DIPs wide. The card fades in
as it grows from 96% from its trigger, and only fades while the system
asks for less motion.

## Without a look

`ui.PreviewCardBase` takes the same arguments and gives a panel without
a look, touching the trigger unless `Offset` keeps it away. The panel's
`AttachedPlacement()` tells which side the card went to, for an arrow
pointing at the trigger:

```go
ui.PreviewCardBase(avatar, func(panel ui.Element) {
	panel.Style(s.Width(280), s.Padding(16), s.Radius(16), s.Background(s.Palette.Surface))
	ui.Text(user.Name)
}, ui.PreviewCardOptions{Placement: ui.Placement{Side: ui.SideRight, Offset: 6}})
```

For a panel a click opens, use a [popover](popover.md); for a line of
text describing an element, a [tooltip](tooltip.md).

## Accessibility

The card is extra, a preview for the pointer and the keyboard's focus,
not the way to what it shows. The trigger stays what assistive
technology reads: a link stays a link, neither expanded nor described by
the card, and the card is hidden from assistive technology, so that
reading through a page is not interrupted by each preview. Show what
the card says where the trigger leads too.
