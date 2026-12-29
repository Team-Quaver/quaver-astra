# Scroll view

<!-- preview scroll 280 -->

`ui.ScrollView` makes a container that scrolls its children vertically
(its base style is `s.Overflow(s.Scroll)` with role `ui.RoleScroll`): as high
as they are, scrolling them where its parent has less room. Give it
`s.Grow(1)` to fill the room its parent leaves:

```go
ui.ScrollView().Style(s.Grow(1), s.Padding(16), s.Gap(12)).Children(func() {
	ui.For(posts, func(p Post) int { return p.ID }, func(p Post) {
		post(p)
	})
})
```

To scroll horizontally or in both directions, set `s.Overflow(s.ScrollX)`
or `s.Overflow(s.ScrollBoth)` on a `ui.Row`, `ui.Column` or `ui.Box`:

```go
ui.Row().Style(s.Overflow(s.ScrollX), s.Gap(12), s.Padding(16)).Children(func() {
	ui.For(cards, func(c Card) int { return c.ID }, func(c Card) {
		cardView(c)
	})
})

ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.ScrollBoth)).Children(canvasContent)
```

Along the axis it scrolls, a scroll container has no size of its own
to give its children, so `s.Width(s.Fill)` there is the child's
content's width. To make a child at least as large as what the container
shows and larger as its content needs, give it a minimum in percent,
which is of the scrollport: a table that spans the view and scrolls
sideways only when its columns are wider, a page of a pager, or a page
whose footer sits at the bottom until its content pushes it down.

```go
ui.Column().Style(s.Overflow(s.ScrollX)).Children(func() {
	ui.Column().Style(s.MinWidth(s.Fill)).Children(table)
})

ui.Row().Style(s.Overflow(s.ScrollX)).Children(func() {
	ui.For(pages, func(p Page) int { return p.ID }, func(p Page) {
		ui.Column().Style(s.MinWidth(s.Fill)).Children(func() { pageView(p) })
	})
})

ui.ScrollView().Style(s.Grow(1)).Children(func() {
	ui.Column().Style(s.MinHeight(s.Fill)).Children(func() {
		content()
		ui.Box().Style(s.Grow(1))
		footer()
	})
})
```

A maximum in percent is of the scrollport too: `s.MaxHeight(s.Fill)`
keeps a picture no higher than the view on a page that scrolls down. A
minimum wins over a maximum, as everywhere. A picture zoomed in a view
that scrolls both ways, centered while it is smaller than the view and
scrolling once it is larger, is a child at least as large as the view:

```go
ui.ScrollView().Style(s.Grow(1), s.Overflow(s.ScrollBoth)).Children(func() {
	ui.Box().Style(s.MinWidth(s.Percent(100)), s.MinHeight(s.Percent(100)),
		s.Align(s.Center), s.Justify(s.Center), s.Padding(16)).Children(func() {
		ui.Image(photo).Style(s.Width(func() float32 { return w * zoom.Get() }),
			s.Height(func() float32 { return h * zoom.Get() }), s.NoShrink(true))
	})
})
```


A picture fitted to the room it is given, or zoomed in it and scrolling,
needs the room's size to fit it: one Placer on the scroll view's child,
at least as large as the view (`s.MinWidth(s.Percent(100))`), learns it
as it lays out, on the first frame and as the room changes, and says the
scale it shows at in a signal (see [Custom widgets](custom-widgets.md)
for `Placer`):

```go
type fit struct {
	nw, nh, pad float32        // the picture's size, and the room around it
	zoom        func() float32 // 0: fitted, up to its own size
	shown       *ui.Signal[float32]
	pic         *ui.Element
}

// As large as the zoomed picture; fitted, the view's size.
func (f fit) ContentSize() (float32, float32) {
	if z := ui.Untrack(f.zoom); z > 0 {
		return f.nw*z + 2*f.pad, f.nh*z + 2*f.pad
	}
	return 0, 0
}

func (f fit) Place(w, h float32) {
	sc := ui.Untrack(f.zoom)
	if sc == 0 {
		sc = min(1, (w-2*f.pad)/f.nw, (h-2*f.pad)/f.nh)
	}
	pw, ph := f.nw*sc, f.nh*sc
	f.pic.Place((w-pw)/2, (h-ph)/2, pw, ph)
	f.shown.Set(sc)
}

ui.ScrollView().Style(s.Grow(1), s.Overflow(s.ScrollBoth)).Children(func() {
	content := ui.Box().Style(s.MinWidth(s.Percent(100)), s.MinHeight(s.Percent(100)))
	content.Placer(fit{nw: w, nh: h, pad: 16, zoom: zoom.Get, shown: shown, pic: &pic})
	content.Children(func() { pic = ui.Image(photo).Style(s.Width(s.Fill), s.Height(s.Fill)) })
	ui.Watch(zoom.Get, func(_, _ float32) { content.Relayout() })
})
```

Scroll containers respond to the mouse wheel (40 DIPs per notch; holding
Shift scrolls horizontally), touchpads (exact DIP deltas), and touch
screens (axis-locked panning, fling deceleration, and overscroll bounce
on iOS / yield on Android). Unchanged children that move by whole device
pixels during scrolling replay their painted ops translated rather than
repainting.

With `AlwaysBounce()`, a finger can pull a scroll container (vertical,
horizontal, or both) or a virtual [list](list.md) past its ends along
the axes it scrolls even when the content fits. The content bounces on
iOS and stretches on Android. On systems without overscroll, the option
has no effect and a short inner view still leaves the drag to its
parent.

The keyboard scrolls them as browsers scroll pages: the arrow keys by a
line (40 DIPs), Page Up, Page Down, Space and Shift+Space by a page less
a line, Home and End (and Cmd+Up and Cmd+Down on macOS) to the top and
the bottom. The keys go to the innermost container around the focus
that can go that way, once the focus and the shortcuts left them, or to
the one under the pointer when no container holds the focus. A text
input keeps them for its caret, and a link takes Enter alone, Space
scrolling.

Give a scroll container a bounded size or `s.Grow(1)` (the default on
`ui.ScrollView`). For long collections of rows or items, use a
virtualized [List](list.md), [Table](table.md), [Tree](tree.md) or
[GridView](grid-view.md), which only create elements for the items in
view.

## Scrolling into view

Moving keyboard focus scrolls ancestor scroll containers automatically to
show the focused element (and a focused `TextInput` or `TextInputClient`
reveals its caret).

To scroll an element or a sub-rectangle of it into view from a handler or
effect, call `Element.Reveal(r)`:

```go
var match ui.Element
ui.Text(line).Ref(&match)

// Scroll ancestor scroll containers just enough to show match's box:
b := match.Bounds()
match.Reveal(ui.Rect{W: b.W, H: b.H})
```

`r` is relative to the element's box, so a tall widget (such as a code
editor or document view) can reveal a specific line or caret rectangle.
Virtualized lists also provide `ListElement.ScrollTo`,
`ListElement.ScrollBy` and `ListElement.Reveal`. `ListElement.ScrollTo`
(and `GridElement.ScrollTo`) glides to the row given an `Animation`: to
where the heights known put it, rows not measured yet being estimated,
and the row lands in place as the glide ends:

```go
list.ScrollTo(0, s.Start, ui.Smooth) // back to the top
```

`Element.ScrollIntoView` scrolls the containers around an element to show
it where its pose shows it, at `Align` (`s.Start` at their top,
`s.Center` in their middle, `s.End` at their bottom, or as little as
shows it whole), smoothly with an `Animation`:

```go
row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &ui.Smooth})
```

`NearestContainer` scrolls only the innermost container around the
element, as the web's `container: "nearest"` does, so a search panel can
reveal a match without moving the page around it. The containers around
it stay where they are, even when the innermost one has nothing to
scroll, and may still clip the element:

```go
hit.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, NearestContainer: true})
```

## Scrolling from code

`Element.ScrollTo(x, y)` scrolls a scroll container to `(x, y)` in its
content, at once, or, given an animation, smoothly, in frames that only
paint. The wheel, a finger or another `ScrollTo` takes over from a scroll
on its way; while the desktop asks for less motion, it scrolls at once:

```go
var feed ui.Element
ui.ScrollView().Ref(&feed).Children(posts)

ui.Button("Back to top").OnClick(func() { feed.ScrollTo(0, 0, ui.Smooth) })
```

On a [List](list.md) or a [GridView](grid-view.md), `y` is as far down as
the heights of its rows known put it, and it glides there too: `0` shows
the first row at the top, and the end the last row at the bottom. On a
[TextArea](text-input.md#scrolling-the-text), it scrolls the text without
moving the caret.

## Keeping the place

A `ui.ScrollState` keeps where a scroll container (a `ScrollView`, a
`List`, a `GridView`, any element whose `Overflow` scrolls) shows its
content, bound with `Element.TrackScroll`. Its reads are reactive:
`X()`, `Y()`, `MaxX()` and `MaxY()` follow the user scrolling, once each
frame is shown, and `Scrolling()` tells whether a `ScrollTo` with an
animation is on its way. `ScrollTo(x, y, a...)` scrolls the container
once it is laid out; `math.MaxFloat32` is the end. Right to left, `X()`
counts from the start at the right.

```go
feed := ui.NewScrollState()

ui.ScrollView().TrackScroll(feed).Children(posts)
ui.Show(func() bool { return feed.Y() > 400 }, func() {
	ui.Button("Back to top").OnClick(func() { feed.ScrollTo(0, 0, ui.Smooth) })
})
```

`X()` and `Y()` read where the last frame showed the container. A
`ScrollTo` on its way, waiting for its container to lay out (as on a page
not shown) or gliding there, reads back with `Target()`, which returns
where it goes, as asked, and `ok` until the container is there. An app
that keeps where each view was, as a Back and Forward history does, saves
the target of one on its way:

```go
x, y, ok := feed.Target()
if !ok {
	x, y = feed.X(), feed.Y()
}
history.save(page, x, y)
```

A state outlives its container: bound to another, as a page shown again,
it scrolls it to where the last one was. Keep one per page:

```go
pages := map[string]*ui.ScrollState{}
ui.Dynamic(func() {
	name := current.Get()
	if pages[name] == nil {
		pages[name] = ui.NewScrollState()
	}
	ui.ScrollView().TrackScroll(pages[name]).Children(pageView(name))
})
```

## Following the end

`Element.FollowEnd` keeps the end of a scroll container in view as what it
holds grows or the container shrinks, while it shows its end, as a chat or
a log does: in the frame that grows it, so no frame shows the content
moved. It starts at its end; scrolling away from the end stops following
it, and scrolling back to it follows again. A [List](list.md) does the same
with `ListElement.FollowEnd`.

```go
ui.ScrollView().FollowEnd().Children(func() {
	ui.For(lines.Get, key, line)
})
```

## Sticky elements

An element with `s.Position(s.Sticky)` stays in the flow and is held inside
the scroll containers around it while its parent shows: a section's
header stays at the top while its rows scroll under it (see
[Layout](layout.md#positioning)).

## Snapping

`Element.ScrollSnap` makes a scroll container come to rest at the places
the elements in it mark with `s.SnapAlign` (`SnapAlignX` and
`SnapAlignY` for one axis), as CSS's `scroll-snap-type` and
`scroll-snap-align`: where their `s.Start`, `s.Center` or `s.End` lines
up with the container's content box, inside its padding.

- `s.SnapMandatory` always rests at a place: a notch of the wheel, a
  scrolling key and a press on a scroll bar's track go on to the next
  place that way, and a
  touchpad, a finger and a dragged thumb glide to the nearest once they
  settle or let go.
- `s.SnapProximity` rests at a place only where the scrolling stops
  within a third of the view of it.
- `s.SnapPaged` rests at a place as `s.SnapMandatory` does, and a
  finger goes one place at a time, as a pager's (UIScrollView's
  `isPagingEnabled`, Android's `PagerSnapHelper`): a flick, however
  fast, goes on to the next place its way, and a finger let go of still
  settles at the nearest. Use it for a carousel of photos or stories,
  one a swipe. Wheels and touchpads scroll it as `s.SnapMandatory`.

```go
ui.Row().ScrollSnap(s.SnapMandatory).Style(s.Overflow(s.ScrollX), s.Gap(12), s.Padding(16)).Children(func() {
	ui.For(cards, func(c Card) int { return c.ID }, func(c Card) {
		cardView(c).Style(s.SnapAlign(s.Start))
	})
})
```

An element larger than the view rests anywhere it fills it. Resting at an
element, the container stays at it as the layout moves it, as when the
window resizes; where the app scrolls it (`ScrollTo`, a `ScrollState`),
it stays. An element scrolled into view (`ScrollIntoView`, the focus
moving to it) lines up at its place, or at the place of the element
around it that marks one, whatever `Align` asked. A `List` snaps at its rows' places. While the
desktop asks for less motion, it rests at once.

`Element.InView` follows whether an element shows within the containers
around it, to load what it shows as it nears or bring it in as it
scrolls into view (see [Motion](motion.md#in-view-and-scrolling)).

## Pull to refresh

On touch screens, `Element.PullToRefresh` adds pull-to-refresh to a
vertical scroll container:

```go
refreshing := ui.NewSignal(false)
c := ui.Current()

ui.ScrollView().PullToRefresh(refreshing, func() {
	go func() {
		got := fetchFeed()
		c.Post(func() {
			items.Set(got)
			refreshing.Set(false)
		})
	}()
}).Children(feed)
```

Pulling past the top sets `refreshing` to true, shows a spinning
indicator and runs the callback; setting `refreshing` back to false
dismisses the indicator.

The indicator looks like the system's own. On iOS the content moves down
and a spinner with spokes, like `UIRefreshControl`'s, shows above it. On
Android the content stays where it is. A disc comes down over it with
Material's circular indicator, as in `SwipeRefreshLayout` and Compose's
`PullToRefreshBox`. The disc follows half of the finger's travel. Its arc
grows while it's pulled, and it refreshes once pulled 64 DIPs. The disc
then rests there and spins until `refreshing` is false, and then shrinks
away. Both draw in the theme's `Surface` and `TextMuted` colors.

## Custom scroll handling

An element that scrolls its own content — such as a terminal, code editor
or pannable chart — can intercept wheel and touchpad input, and a finger
panning on a touchscreen, before ancestor scroll containers with
`Element.OnScroll`:

```go
ui.Box().Style(s.Grow(1)).OnScroll(func(ev ui.ScrollEvent) bool {
	dx, dy := ev.Distance() // DIPs (converts wheel lines using 40 DIPs/line)
	pan(dx, dy)
	return true // consumed; return false to pass to ancestor scroll containers
})
```

`ui.ScrollEvent` carries `X`, `Y` (element-relative pointer coordinates),
`DX`, `DY`, `Precise`, `Momentum`, `Phase`, and `Mods`.

An element that has `OnPointer` too — unless it takes text input, which a
finger pans over and holds on to select — follows a finger where
`Element.DragWhere` says, along the axes `Element.DragAxis` claims, and,
claiming none, when nothing scrolls around it (see
[Touchscreens](input.md#touchscreens)).

### Following the fingers

`Phase` tells where a scroll is in the gesture of the fingers on a
touchpad, for a view that follows them and settles as they lift, as a
reader turning its pages or a carousel springing back:

- `ui.ScrollBegan`: the gesture's first scroll, which may move nothing.
  On macOS it comes as the fingers touch the touchpad, before they move:
  stop what the view animates there.
- `ui.ScrollMoved`: the fingers moving.
- `ui.ScrollEnded`: the fingers lifting. It moves nothing, and `Momentum`
  scrolls may follow.
- `ui.ScrollCanceled`: a gesture that did not complete, as fingers that
  rested on the touchpad and lifted without scrolling (macOS).
- `ui.ScrollNoPhase`: a wheel's scroll, the momentum after a gesture, and
  every scroll where the platform does not tell.

macOS tells the phases, Windows of a precision touchpad, and Linux on
Wayland. Elsewhere (X11, browsers, phones' wheels) scrolls have no
phase, and a view tells the lift by the scrolls stopping.

```go
var drag float32
ui.Box().OnScroll(func(ev ui.ScrollEvent) bool {
	switch ev.Phase {
	case ui.ScrollBegan, ui.ScrollMoved:
		drag += ev.DX
		follow(drag)
	case ui.ScrollEnded:
		settle(drag) // the next page, or back
		drag = 0
	case ui.ScrollCanceled:
		settle(0)
		drag = 0
	default:
		return false // a wheel, or momentum: the scroll containers'
	}
	return true
})
```

`Tester.SendScroll` plays such a gesture in tests.

For custom virtualized widgets placed inside a `ScrollView` (such as a
full-height editor), `Element.Placer` paired with `Element.Shown()`
re-places only the visible slice whenever an ancestor scroll view moves.

## Scroll bars

A scroll container whose content overflows shows its bars while the
pointer is over it, while it drags a thumb, or briefly while it scrolls
(fading out once idle, or hiding at once under `ReduceMotion`), and keeps
them showing at rest whenever the desktop prefers always-visible scroll
bars (`Preferences.AlwaysShowScrollbars`): a 6 DIP rounded thumb in a
12 DIP bar, 2 DIPs clear of its ends, in `Theme.Scrollbar`
(`s.Palette.Scrollbar`), which widens toward the view while dragged.
Dragging the thumb scrolls the content, and a press on the track pages
toward the press; over a bar the cursor is the arrow, and the bars take
no clicks elsewhere. On touch screens, thin indicators appear while
scrolling and fade out when idle.

`ui.ScrollbarStyle` styles them: the widths of the bar (`TrackWidth`) and
its thumb (`ThumbWidth`), `Radius` or `Square` corners, `Flush` ends, the
shortest thumb (`MinLength`), a cap on the thumb's share of the track
(`MaxLengthRatio`, in `(0, 1]`, with `0` uncapped and `1` overriding a
theme's cap to uncapped), and the colors of the `Track` and of the
`Thumb` at rest, `Hover`ed and `Active` while dragged. A zero field
follows the theme. Set it in a theme for every bar of the app
(`Theme.ScrollbarStyle`, with `Theme.ScrollbarWidth` the thumb's width),
or on a container:

```go
// As VS Code's editor: a 14 DIP square thumb in a 14 DIP bar, flush with
// its ends.
t.ScrollbarStyle = ui.ScrollbarStyle{
	TrackWidth: 14, ThumbWidth: 14, Square: true, Flush: true, MinLength: 20,
	Thumb:  s.RGBA(121, 121, 121, 0.4),
	Hover:  s.RGBA(100, 100, 100, 0.7),
	Active: s.RGBA(191, 191, 191, 0.4),
}
```

A container's own bars:

- `Element.ScrollbarStyle(st)` styles them.
- `Element.ScrollbarInsets(s.Pad(64, 0, 0, 0))` keeps them clear of what
  covers the container's edges, as a toolbar over its top.
- `Element.Scrollbars(false)` hides them, and
  `Element.ScrollbarAxes(horizontal, vertical)` shows one only; the
  container scrolls still.
- `Element.KeepScrollbars(true)` shows them while the content overflows,
  pointer or not.

Right to left, the vertical bar runs along the left edge. A container
clipped shorter than its own box, as a wide table or code block taller
than the viewport, keeps its horizontal bar at the bottom of what shows
of it, while dragging it still maps the whole track.

A view that scrolls itself, as a code editor or a terminal does, draws
the same bars with `ui.Scrollbar` and `Painter.Scrollbar`: the bar's box,
the lengths of the view and of the content and the offset, in any unit.
`Scrollbar.Thumb` and `OffsetAt` map a drag of the thumb to an offset:

```go
bar := ui.Scrollbar{Box: r, View: viewH, Content: contentH, Offset: scrollY}
if hovered || dragging {
	p.Scrollbar(bar, ui.ScrollbarState{Hovered: hovered, Dragging: dragging})
}
```

## Accessibility

`ui.ScrollView` has `ui.RoleScroll`; assistive technology sees a scroll
area and can scroll elements inside it into view.
