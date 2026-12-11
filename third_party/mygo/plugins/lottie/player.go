package lottie

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PlayerOptions configures playback. Speed is a multiplier; non-positive or
// non-finite values use 1.
type PlayerOptions struct {
	// Loop plays the animation again from its start each time it ends.
	Loop bool
	// Speed is how fast the animation plays, 1 being its own pace.
	Speed float32
	// Paused makes the player start paused, on its first frame, until
	// Play.
	Paused bool
}

// Player is a playback clock for an Animation: where it is, and whether it
// plays. It plays on the painter's clock while an element draws it (View,
// or an element's Draw calling Draw): each frame paints it again, without
// running a binding or laying anything out, and none is asked for while it
// is paused, over or out of view. Like ui.Timeline, it is used on the main
// thread: Play, Pause, Reset and Seek control it from handlers, and the
// views that show it paint the change.
type Player struct {
	animation *Animation
	loop      bool
	speed     float64
	position  float64 // seconds in the composition
	paused    bool
	last      time.Time
	// views are the elements of View that show the player, painted
	// again when a control changes it.
	views []*ui.Element
}

// NewPlayer starts an independent player. At most one options value is used.
func (a *Animation) NewPlayer(options ...PlayerOptions) *Player {
	o := PlayerOptions{}
	if len(options) > 0 {
		o = options[0]
	}
	speed := float64(o.Speed)
	if !(speed > 0) || !finite(speed) {
		speed = 1
	}
	return &Player{animation: a, loop: o.Loop, speed: speed, paused: o.Paused}
}

// View returns an element that shows the player's animation, aspect-fit
// and centered in its box, which is the animation's size in DIPs unless
// the element's Style says otherwise. Assistive technology sees an image;
// name it with Label. The element paints again when Play, Pause, Reset or
// Seek change the player.
//
//	lottie.View(player).Label("Saved").Style(s.Width(120), s.Height(120))
func View(p *Player) ui.Element {
	var w, h float32
	if p.animation != nil {
		w, h = float32(p.animation.Width), float32(p.animation.Height)
	}
	e := ui.Box().BaseStyle(style.Width(w), style.Height(h)).
		Role(ui.RoleImage).Draw(p.Draw)
	ref := &e
	p.views = append(p.views, ref)
	ui.OnCleanup(func() {
		p.views = slices.DeleteFunc(p.views, func(v *ui.Element) bool { return v == ref })
	})
	return e
}

// changed paints the views of the player again.
func (p *Player) changed() {
	for _, v := range p.views {
		v.Repaint()
	}
}

// Duration returns the composition duration, independent of playback speed.
func (p *Player) Duration() time.Duration { return p.animation.Duration() }

// Position returns where the player is in the composition.
func (p *Player) Position() time.Duration {
	return time.Duration(math.Round(p.position * float64(time.Second)))
}

// Playing reports whether the player plays: it is not paused, and it loops
// or has not reached the end.
func (p *Player) Playing() bool {
	return !p.paused && (p.loop || p.position < float64(p.Duration())/float64(time.Second))
}

// Play resumes from the current position. At the end, Seek or Reset first to
// replay a non-looping composition.
func (p *Player) Play() {
	if p.paused {
		p.paused = false
		p.last = time.Time{}
		p.changed()
	}
}

// Pause holds the last painted position.
func (p *Player) Pause() {
	p.paused = true
	p.last = time.Time{}
	p.changed()
}

// Reset returns to the first frame, preserving the paused or playing state.
func (p *Player) Reset() { p.Seek(0) }

// Seek chooses a position, clamped to the composition duration. It preserves
// the paused or playing state and takes effect on the next Draw.
func (p *Player) Seek(at time.Duration) {
	p.position = float64(max(0, min(at, p.Duration()))) / float64(time.Second)
	p.last = time.Time{}
	p.changed()
}

// Draw aspect-fits the current frame into bounds, centered, as an
// element's Draw: View draws with it, and an element of the app's may too.
// Playback uses the painter's clock and asks for paint-only frames while
// active. Where the desktop asks for less motion the position holds
// without advancing or asking for frames: the first frame, until Seek or
// Reset choose another, which is a jump rather than motion.
func (p *Player) Draw(dst *ui.Painter, bounds ui.Rect) {
	if p == nil || dst == nil || p.animation.Duration() == 0 {
		return
	}
	a := p.animation
	now := dst.Now()
	reduced := dst.ReduceMotion()
	duration := float64(a.Duration()) / float64(time.Second)
	if !reduced && !p.paused && !p.last.IsZero() {
		elapsed := now.Sub(p.last).Seconds()
		if elapsed > 0 {
			p.position += elapsed * p.speed
		}
	}
	if !p.paused && !reduced {
		p.last = now
	} else {
		p.last = time.Time{}
	}
	if p.loop {
		p.position = math.Mod(p.position, duration)
	} else {
		p.position = min(p.position, duration)
	}
	frame := a.inPoint + float32(p.position)*a.frameRate
	active := !p.paused && !reduced && (p.loop || p.position < duration)
	frame = min(frame, math.Nextafter32(a.outPoint, float32(math.Inf(-1))))
	a.drawAt(dst, bounds, frame)
	if active {
		dst.AnimationFrame()
	}
}
