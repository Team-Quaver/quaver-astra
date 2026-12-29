package editor

import "github.com/egoist/mygo/ui"

// scrollbar is one of the editor's scroll bars: along the right edge of
// Box, or its bottom edge when Horizontal, showing View of Content
// scrolled by Offset.
type scrollbar struct {
	Box                   ui.Rect
	Horizontal            bool
	View, Content, Offset float32
	Style                 ScrollbarStyle
}

// scrollbarState is how a thumb paints: dragged, or under the pointer.
type scrollbarState struct {
	Dragging, Hovered bool
}

// Scrolls reports whether the bar has anywhere to scroll, and so shows.
func (s scrollbar) Scrolls() bool { return s.Content > s.View+0.5 }

func (s scrollbar) along() (pos, track float32) {
	if s.Horizontal {
		return s.Box.X, max(s.Box.W, 0)
	}
	return s.Box.Y, max(s.Box.H, 0)
}

func (s ScrollbarStyle) inset() float32 {
	if s.Flush {
		return 0
	}
	return 2
}

// Thumb returns where the thumb starts along the bar and how long it is.
func (s scrollbar) Thumb() (start, length float32) {
	pos, track := s.along()
	inset := s.Style.inset()
	room := max(track-2*inset, 0)
	content := max(s.Content, s.View)
	length = room
	if content > 0 {
		length = room * s.View / content
		if r := s.Style.MaxLengthRatio; r > 0 && r < 1 {
			length = min(length, room*r)
		}
		length = min(max(length, s.Style.MinLength), room)
	}
	start = pos + inset
	if reach := content - s.View; reach > 0 {
		start += (room - length) * max(0, min(s.Offset/reach, 1))
	}
	return start, length
}

// onThumb reports whether pos, along the bar, is on the thumb.
func (s scrollbar) onThumb(pos float32) bool {
	start, length := s.Thumb()
	return pos >= start && pos <= start+length
}

// OffsetAt returns the offset that brings the thumb's start to start.
func (s scrollbar) OffsetAt(start float32) float32 {
	pos, track := s.along()
	_, length := s.Thumb()
	inset := s.Style.inset()
	travel := track - 2*inset - length
	reach := s.Content - s.View
	if travel <= 0 || reach <= 0 {
		return 0
	}
	return max(0, min((start-pos-inset)/travel, 1)) * reach
}

func (s scrollbar) trackRect() ui.Rect {
	w := s.Style.TrackWidth
	if s.Horizontal {
		return ui.Rect{X: s.Box.X, Y: s.Box.Y + s.Box.H - w, W: s.Box.W, H: w}
	}
	return ui.Rect{X: s.Box.X + s.Box.W - w, Y: s.Box.Y, W: w, H: s.Box.H}
}

func (s scrollbar) thumbRect() ui.Rect {
	t0, n := s.Thumb()
	st := s.Style
	across := (st.TrackWidth - st.ThumbWidth) / 2
	if s.Horizontal {
		return ui.Rect{X: t0, Y: s.Box.Y + s.Box.H - st.TrackWidth + across, W: n, H: st.ThumbWidth}
	}
	return ui.Rect{X: s.Box.X + s.Box.W - st.TrackWidth + across, Y: t0, W: st.ThumbWidth, H: n}
}

// paintTrack paints the bar's track, under the marks on it.
func paintTrack(p *ui.Painter, s scrollbar) {
	if s.Scrolls() && s.Style.Track.A > 0 {
		p.Fill(s.trackRect(), s.Style.Track, 0)
	}
}

// paintThumb paints the bar's thumb, widened while dragged.
func paintThumb(p *ui.Painter, s scrollbar, st scrollbarState) {
	if !s.Scrolls() {
		return
	}
	c := s.Style.Thumb
	switch {
	case st.Dragging:
		c = s.Style.Active
	case st.Hovered:
		c = s.Style.Hover
	}
	r := s.thumbRect()
	if st.Dragging && s.Style.ThumbWidth+2 <= s.Style.TrackWidth {
		if s.Horizontal {
			r.Y, r.H = r.Y-2, r.H+2
		} else {
			r.X, r.W = r.X-2, r.W+2
		}
	}
	p.Fill(r, c, s.Style.Radius)
}
