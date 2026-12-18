package mobile

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PageView shows one of count pages at a time, page, which a finger swipes
// between, as UIPageViewController and ViewPager do, one page a throw.
// Only the pages next to the one shown are made. The next page is on the
// right, or on the left right to left. It grows in its parent: size it
// with its Style.
//
//	mobile.PageView(app.page, 3, func(i int) { pages[i]() })
func PageView(page *ui.Signal[int], count int, build func(i int)) ui.Element {
	c := ui.Current()
	box := ui.Box().BaseStyle(style.Grow(1), style.Overflow(style.Clip)).Role(ui.RoleGroup)
	if count <= 0 {
		return box
	}
	at := func() int { return max(0, min(page.Get(), count-1)) }
	d := newDrag(c, style.Horizontal)
	// Made anew as the direction turns, which a binding run again reads
	// only of the window, not of an element given one.
	box.Children(func() {
		ui.Dynamic(func() {
			// side is which way the next page is: 1 for the right, -1 for the
			// left right to left, where the Row lays the pages out from the
			// right.
			side := float32(1)
			if c.Direction() == ui.RightToLeft {
				side = -1
			}
			track := ui.Row().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Direction(style.Horizontal), style.Position(style.Absolute), style.InsetStart(0), style.Top(0), style.Bottom(0),
					style.Width(style.Percent(float32(count)*100)),
					style.X(d.at.Get()), style.TranslatePercent(-100*side*float32(at())/float32(count), 0), style.Scale(1), ui.Animate(d.transition()))
			}))
			d.on(track)
			d.bounds = func() (float32, float32) {
				w, p := box.Bounds().W, float32(ui.Untrack(at))
				before, after := p*w, float32(count-1-int(p))*w
				if side < 0 {
					return -before, after
				}
				return -after, before
			}
			d.release = func(pos, velocity float32) {
				w := box.Bounds().W
				if w <= 0 {
					return
				}
				p := ui.Untrack(at)
				// As left to right: to the left is on to the next page.
				pos, velocity = pos*side, velocity*side
				switch {
				case abs(pos) > pageFlingDistance && abs(velocity) > pageFlingSpeed:
					// Thrown, as ViewPager's: the way it went, if it went
					// far enough.
					if velocity < 0 && pos < 0 {
						p++
					} else if velocity > 0 && pos > 0 {
						p--
					}
				case pos < -w/2:
					p++
				case pos > w/2:
					p--
				}
				page.Set(max(0, min(p, count-1)))
			}
			track.Children(func() {
				for i := range count {
					ui.Box().Style(style.Width(style.Percent(100/float32(count))), style.Height(style.Fill), style.NoShrink(true)).Children(func() {
						ui.Show(func() bool { p := at(); return i >= p-1 && i <= p+1 }, func() { build(i) })
					})
				}
			})
		})
	})
	return box
}

// pageFlingDistance is how far, in DIPs, and pageFlingSpeed how fast, in
// DIPs a second, a finger goes before it throws a page on, ViewPager's:
// slower, a page turns once it is half way.
const (
	pageFlingDistance = 25
	pageFlingSpeed    = 400
)

// PageDots shows which of count pages is chosen, as UIPageControl does.
func PageDots(page *ui.Signal[int], count int) ui.Element {
	return ui.Row().Style(style.Gap(8), style.Justify(style.Center), style.Padding(8)).Children(func() {
		for i := range count {
			ui.Box().Style(style.Dynamic(func() style.Attr {
				color := style.Palette.TextMuted.Alpha(0.35)
				if page.Get() == i {
					color = style.Palette.Text
				}
				return style.Of(style.Width(7), style.Height(7), style.Radius(3.5), style.Background(color))
			}))
		}
	})
}
