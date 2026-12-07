// Package early has watches and effects returning on a plain value before
// they read a signal.
package early

import "github.com/egoist/mygo/ui"

type player struct {
	dragging bool
	pos      *ui.Signal[float64]
}

func (p *player) view() {
	dragging := false
	cupertino := true
	n := 0
	ui.Watch(func() float64 {
		if !dragging { // want `ui.Watch returns on dragging before reading any signal`
			return 0
		}
		return p.pos.Get()
	}, func(float64, float64) {})
	ui.Effect(func() {
		if !p.dragging { // want `ui.Effect returns on p.dragging before reading any signal`
			return
		}
		_ = p.pos.Get()
	})
	ui.WatchFunc(func() float64 {
		if n > 3 && !dragging { // want `ui.WatchFunc returns on n before`
			return 0
		}
		return p.pos.Get()
	}, func(float64, float64) {}, nil)
	// Fine: cupertino never changes, so the first run's answer stands.
	ui.Watch(func() float64 {
		if cupertino {
			return 0
		}
		return p.pos.Get()
	}, func(float64, float64) {})
	// Fine: the signal is read first.
	ui.Watch(func() float64 {
		v := p.pos.Get()
		if !dragging {
			return 0
		}
		return v
	}, func(float64, float64) {})
	// Fine: the condition calls something, which may read a signal.
	ui.Watch(func() float64 {
		if !p.isDragging() {
			return 0
		}
		return p.pos.Get()
	}, func(float64, float64) {})
	ui.Button("Drag").OnClick(func() {
		dragging = true
		p.dragging = true
		n++
	})
}

func (p *player) isDragging() bool { return p.dragging }
