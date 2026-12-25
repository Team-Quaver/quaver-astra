//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"math"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// coastAll steps k at 60 frames a second from start until it rests,
// returning how far it went in all and the frames it took.
func coastAll(t *testing.T, k *kinetic, start int64) (x, y float64, frames int) {
	t.Helper()
	for now := start + 16667; ; now += 16667 {
		dx, dy, more := k.step(now)
		x, y = x+dx, y+dy
		frames++
		if !more {
			return x, y, frames
		}
		if frames > 1000 {
			t.Fatal("the coasting never came to rest")
		}
	}
}

// The speed is of the moves in the 150 ms before the lift, as GTK's
// scroll controller measures it: their sum over the time between the
// first and the last, the lift counting as a move of nothing.
func TestKineticVelocity(t *testing.T) {
	var k kinetic
	k.begin()
	k.move(0, 500, 1000) // older than 150 ms by the lift: left out
	k.move(0, 10, 1100)
	k.move(0, 10, 1150)
	k.move(0, 10, 1200)
	k.move(0, 0, 1250) // the lift
	if vx, vy := k.velocity(); vx != 0 || !near(vy, 30*1000/150.) {
		t.Errorf("velocity = %v, %v, want 0, 200", vx, vy)
	}
	// Fingers that rest before lifting leave no speed to coast with.
	k.begin()
	k.move(0, 10, 2000)
	k.move(0, 10, 2016)
	k.move(0, 0, 2300)
	if k.lift(1) {
		t.Error("coasted after the fingers rested 284 ms before lifting")
	}
}

// After the lift, the content coasts v/4 DIPs further, slowing down as
// exp(-4t), as a GtkScrolledWindow does; where it ends is exact, whatever
// the frames.
func TestKineticCoast(t *testing.T) {
	var k kinetic
	k.begin()
	for i := range uint32(10) {
		// 10 DIPs every 10 ms: 1000 DIPs a second down, 500 left.
		k.move(-5, 10, 1000+10*i)
	}
	k.move(0, 0, 1100)
	start := int64(5e6)
	if !k.lift(start) {
		t.Fatal("no coasting after a flick")
	}
	wantX, wantY := -5*10*1000/100./kineticFriction, 10*10*1000/100./kineticFriction
	// The first frame goes as far as the speed takes it in 1/60 s.
	dx, dy, more := k.step(start + 16667)
	if !more || !near(dy, wantY*(1-math.Exp(-kineticFriction*0.016667))) || dx >= 0 {
		t.Errorf("first frame: %v, %v, %v", dx, dy, more)
	}
	x, y, frames := coastAll(t, &k, start+16667)
	x, y = x+dx, y+dy
	if !near(x, wantX) || !near(y, wantY) {
		t.Errorf("coasted %v, %v, want %v, %v", x, y, wantX, wantY)
	}
	// It rests once within half a DIP of the end: ln(1000/4/0.5)/4 s.
	if want := int(math.Log(1000/kineticFriction/kineticRest)/kineticFriction*60) + 1; frames < want-2 || frames > want+2 {
		t.Errorf("came to rest after %d frames, want about %d", frames, want)
	}
	if _, _, more := k.step(start + 10e6); more {
		t.Error("still coasting after it came to rest")
	}
}

// A frame that comes late scrolls what the time added, not a frame's
// worth: the coasting keeps to its curve.
func TestKineticLateFrame(t *testing.T) {
	var k kinetic
	k.begin()
	k.move(0, 20, 1000)
	k.move(0, 20, 1020)
	k.move(0, 0, 1020)
	k.lift(1e6)
	_, dy, _ := k.step(1e6 + 500e3)
	if want := 2000 / kineticFriction * (1 - math.Exp(-kineticFriction*0.5)); !near(dy, want) {
		t.Errorf("half a second later: %v, want %v", dy, want)
	}
}

// Flicking again the same way while it coasts adds the speed it still
// has, as GTK accumulates it; the other way, or after a press, it does
// not.
func TestKineticAccumulates(t *testing.T) {
	flick := func(k *kinetic, at uint32) {
		k.begin()
		k.move(0, 10, at)
		k.move(0, 10, at+10)
		k.move(0, 0, at+10) // 2000 DIPs a second
	}
	var k kinetic
	flick(&k, 1000)
	k.lift(1e6)
	k.step(1e6 + 16667)
	flick(&k, 2000) // stops it, keeping its speed
	k.lift(1e6 + 100e3)
	last := 2000 * math.Exp(-kineticFriction*0.1)
	if want := accumulate(2000, last); !near(k.vy, want) || k.vy <= 2000 {
		t.Errorf("speed after a second flick = %v, want %v", k.vy, want)
	}
	// A press stops it for good.
	flick(&k, 3000)
	k.lift(2e6)
	k.stop()
	flick(&k, 4000)
	k.lift(2e6 + 100e3)
	if !near(k.vy, 2000) {
		t.Errorf("speed after a press and a flick = %v, want 2000", k.vy)
	}
	// The other way, or much slower, it starts over.
	if got := accumulate(-2000, 1000); got != -2000 {
		t.Errorf("accumulate(-2000, 1000) = %v", got)
	}
	if got := accumulate(300, 1000); got != 300 {
		t.Errorf("accumulate(300, 1000) = %v", got)
	}
	if got := accumulate(100, 0); got != 100 {
		t.Errorf("accumulate(100, 0) = %v", got)
	}
	// As fast as the last, it adds the last once; faster, up to six times.
	if got := accumulate(1000, 1000); got != 2000 {
		t.Errorf("accumulate(1000, 1000) = %v, want 2000", got)
	}
	if got := accumulate(10000, 1000); got != 16000 {
		t.Errorf("accumulate(10000, 1000) = %v, want 16000", got)
	}
}

// coastSurface is a surface with no GTK behind it, whose frame clock
// reads *now.
func coastSurface(t *testing.T, now *int64) (*surface, *keySink) {
	t.Helper()
	frameTime, addTick, native, nativeSurface, clock := gdkFrameClockGetFrameTime, gtkWidgetAddTickCallback,
		gtkWidgetGetNative, gtkNativeGetSurface, gdkSurfaceGetFrameClock
	t.Cleanup(func() {
		gdkFrameClockGetFrameTime, gtkWidgetAddTickCallback = frameTime, addTick
		gtkWidgetGetNative, gtkNativeGetSurface, gdkSurfaceGetFrameClock = native, nativeSurface, clock
	})
	gdkFrameClockGetFrameTime = func(ptr) int64 { return *now }
	gtkWidgetAddTickCallback = func(_, _, _, _ ptr) uint32 { return 1 }
	gtkWidgetGetNative = func(ptr) ptr { return 1 }
	gtkNativeGetSurface = func(ptr) ptr { return 1 }
	gdkSurfaceGetFrameClock = func(ptr) ptr { return 1 }
	sink := &keySink{taken: func(platform.SurfaceEvent) bool { return true }}
	return &surface{w: &window{h: sink}, area: 1, drawn: true}, sink
}

// On Wayland the fingers lifting from a touchpad leave the content
// coasting, in Momentum scrolls where they lifted, each frame asking for
// the next until it rests; the scrolls of the gesture start it over.
func TestSurfaceCoasts(t *testing.T) {
	now := int64(0)
	s, sink := coastSurface(t, &now)
	scroll := func(phase platform.ScrollPhase, dy float64, time uint32) {
		s.coast(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 10, Y: 20, DY: dy, Precise: true,
			Phase: phase, Mods: platform.ModShift}, true, time)
	}
	scroll(platform.ScrollBegan, 25, 1000)
	scroll(platform.ScrollMoved, 25, 1010)
	scroll(platform.ScrollMoved, 25, 1020)
	scroll(platform.ScrollEnded, 0, 1020)
	if !s.kinetic.on || s.tick == 0 {
		t.Fatalf("no coasting after the lift (on %v, tick %d)", s.kinetic.on, s.tick)
	}
	var y float64
	for range 200 {
		now += 16667
		s.again = false
		s.coastStep(0)
		if !s.again {
			break
		}
	}
	for _, ev := range sink.got {
		if ev.Kind != platform.PointerScroll || !ev.Momentum || !ev.Precise || ev.Phase != platform.ScrollNoPhase ||
			ev.X != 10 || ev.Y != 20 || ev.Mods != platform.ModShift || ev.DX != 0 || ev.DY <= 0 {
			t.Fatalf("coasting sent %+v", ev)
		}
		y += ev.DY
	}
	if want := 75 * 1000 / 20. / kineticFriction; !near(y, want) || s.kinetic.on {
		t.Errorf("coasted %v DIPs in %d scrolls (still on %v), want %v", y, len(sink.got), s.kinetic.on, want)
	}

	// The end of the content, where nothing takes the scroll, stops it.
	sink.got = nil
	scroll(platform.ScrollBegan, 25, 2000)
	scroll(platform.ScrollMoved, 25, 2010)
	scroll(platform.ScrollEnded, 0, 2010)
	sink.taken = func(platform.SurfaceEvent) bool { return false }
	now += 16667
	s.again = false
	s.coastStep(0)
	if s.kinetic.on || s.again || len(sink.got) != 1 {
		t.Errorf("went on coasting past the end: on %v, again %v, %d scrolls", s.kinetic.on, s.again, len(sink.got))
	}

	// A wheel's notch, or the fingers scrolling again, stops it.
	sink.taken = func(platform.SurfaceEvent) bool { return true }
	scroll(platform.ScrollBegan, 25, 3000)
	scroll(platform.ScrollMoved, 25, 3010)
	scroll(platform.ScrollEnded, 0, 3010)
	s.coast(platform.SurfaceEvent{Kind: platform.PointerScroll, DY: 50}, false, 3100)
	if s.kinetic.on {
		t.Error("a wheel's notch left it coasting")
	}
	scroll(platform.ScrollBegan, 25, 4000)
	scroll(platform.ScrollMoved, 25, 4010)
	scroll(platform.ScrollEnded, 0, 4010)
	scroll(platform.ScrollBegan, 1, 4100)
	if s.kinetic.on {
		t.Error("the fingers scrolling again left it coasting")
	}
}
