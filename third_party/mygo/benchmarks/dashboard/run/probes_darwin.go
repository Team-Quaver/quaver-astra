package main

import (
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// The geometry of the probes, from gui-bench's runner/src/dashboard.rs:
// window points of the content before any scroll.
const (
	windowW, windowH = 1280, 800
	tableRowsTop     = 596
	listRowsTop      = 44
	orderRowHeight   = 52
	cardX, cardWidth = 264, 992
	contentTop       = 64
	navOverview      = 0
	navMessages      = 6
)

var (
	park          = [2]float64{500, 32}
	searchAt      = [2]float64{816, 32}
	liveAt        = [2]float64{996, 32}
	scrollPointer = [2]float64{760, 720}
)

func navItem(i int) float64      { return float64(80 + 44*i) }
func navCenter(i int) [2]float64 { return [2]float64{120, navItem(i) + 20} }
func ordersROI(first int) rect {
	top := float64(tableRowsTop + first*orderRowHeight)
	return rect{cardX, top, cardWidth, windowH - top}
}
func contentROI() rect      { return rect{240, contentTop, windowW - 240, windowH - contentTop} }
func scrollROI() rect       { return rect{cardX, 88, cardWidth, 552} }
func listScrollROI() rect   { return rect{0, listRowsTop, windowW, 596} }
func elements(rows int) int { return 228 + 11*rows }

// checks are the points of gui-bench's layout check and their colors.
var appChecks = [][3]float64{
	{120, 600, 0x111827}, {600, 10, 0xffffff}, {252, 400, 0xf3f4f6}, {700, 104, 0xffffff}, {500, 250, 0xffffff},
	{1100, 574, 0xf9fafb}, {1060, 674, 0xffffff}, {200, 232, 0x111827}, {200, 100, 0x1f2937},
}
var listChecks = [][3]float64{{1100, 22, 0xf9fafb}, {560, 70, 0xffffff}, {560, 122, 0xffffff}, {560, 95, 0xf3f4f6}}

// probe is one response measurement: prep brings the pointer where it
// starts, input is the measured input, whose response shows in roi, and
// restore brings the state back.
type probe struct {
	name    string
	roi     rect
	hover   bool
	setup   func(p *poster, a *app) // once, before the samples
	prep    func(p *poster)
	input   func(p *poster)
	restore func(p *poster)
}

func hoverProbe(name string, at, away [2]float64, roi rect) probe {
	return probe{name: name, roi: roi, hover: true,
		prep:  func(p *poster) { p.move(away[0], away[1]) },
		input: func(p *poster) { p.move(at[0], at[1]) },
	}
}

func clickProbe(name string, at [2]float64, undo *[2]float64, roi rect) probe {
	u := at
	if undo != nil {
		u = *undo
	}
	return probe{name: name, roi: roi,
		prep:  func(p *poster) { p.move(at[0], at[1]) },
		input: func(p *poster) { p.click(at[0], at[1]) },
		restore: func(p *poster) {
			p.move(u[0], u[1])
			p.click(u[0], u[1])
		},
	}
}

func keyProbe(name string, code uint16, char rune, roi rect) probe {
	return probe{name: name, roi: roi,
		setup: func(p *poster, a *app) {
			p.move(searchAt[0], searchAt[1])
			p.click(searchAt[0], searchAt[1])
			a.settle(150*time.Millisecond, 2*time.Second)
			p.move(park[0], park[1])
		},
		input: func(p *poster) { p.key(code, char) },
		// Backspace types DEL, as the keyboard's does.
		restore: func(p *poster) { p.key(keyBackspace, 0x7f) },
	}
}

func appProbes() (overview, messages []probe) {
	row := func(r int) float64 { return float64(tableRowsTop + r*orderRowHeight + orderRowHeight/2) }
	overview = []probe{
		hoverProbe("hover-nav", navCenter(3), navCenter(5), rect{12, navItem(3), 216, 40}),
		hoverProbe("hover-row", [2]float64{760, row(1)}, [2]float64{760, row(3)}, rect{cardX, float64(tableRowsTop + orderRowHeight), cardWidth, orderRowHeight}),
		clickProbe("click-compare", [2]float64{1216, 426}, nil, rect{284, 288, 600, 228}),
		clickProbe("click-filter", [2]float64{949, 384}, nil, ordersROI(1)),
		clickProbe("click-sort", [2]float64{cardX + 848 + 90, 552 + 22}, nil, ordersROI(0)),
		clickProbe("click-menu", [2]float64{1148, 32}, nil, rect{1100, contentTop - 10, 160, 126}),
		keyProbe("key-search", keyZ, 'z', ordersROI(0)),
	}
	ov := navCenter(navOverview)
	ms := navCenter(navMessages)
	messages = []probe{
		clickProbe("page-messages", ms, &ov, contentROI()),
		clickProbe("page-overview", ov, &ms, contentROI()),
		keyProbe("key-type", keyA, 'a', rect{676, 14, 280, 36}),
	}
	return
}

func listProbes() []probe {
	row := func(r int) float64 { return float64(listRowsTop + r*orderRowHeight + orderRowHeight/2) }
	return []probe{
		hoverProbe("hover-row", [2]float64{760, row(1)}, [2]float64{760, row(3)}, rect{0, float64(listRowsTop + orderRowHeight), windowW, orderRowHeight}),
		clickProbe("click-sort", [2]float64{windowW - 24 - 30, 22}, nil, rect{0, listRowsTop, windowW, windowH - listRowsTop}),
	}
}

// Response is a probe's samples, in milliseconds.
type Response struct {
	// Ms is input to the frame showing the response done on the GPU,
	// without the app's wait for a display link tick after it handled the
	// input; RawMs with it.
	Ms    Stat `json:"ms"`
	RawMs Stat `json:"rawMs"`
	// Samples measured, and those whose response never showed.
	Samples  int `json:"samples"`
	Timeouts int `json:"timeouts"`
	// Unchanged is the median count of frames the app presented after the
	// input before the one with the response, which showed the region as
	// it was; Invisible counts samples whose state, once settled, looked
	// as before the input.
	Unchanged float64 `json:"unchanged"`
	Invisible int     `json:"invisible,omitempty"`
	TickShare float64 `json:"tickShare"` // share of responses drawn in a display link tick
}

// Stat is a median with the spread.
type Stat struct {
	Median float64 `json:"median"`
	P10    float64 `json:"p10"`
	P90    float64 `json:"p90"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
}

func statOf(v []float64) Stat {
	if len(v) == 0 {
		return Stat{}
	}
	s := slices.Clone(v)
	slices.Sort(s)
	q := func(f float64) float64 { return s[int(math.Round(f*float64(len(s)-1)))] }
	return Stat{Median: q(0.5), P10: q(0.1), P90: q(0.9), Min: s[0], Max: s[len(s)-1]}
}

// runProbe measures one probe n times.
func runProbe(a *app, p *poster, pr probe, n int, refresh time.Duration) Response {
	quiet := 150 * time.Millisecond
	settle := func() {
		if !a.settle(quiet, 5*time.Second) {
			log.Printf("    %s: frames kept coming", pr.name)
		}
	}
	a.keepKey()
	a.setROI(pr.roi)
	if pr.setup != nil {
		pr.setup(p, a)
	}
	// Once unmeasured, which also leaves a frame showing the region as it
	// starts.
	if pr.prep != nil {
		pr.prep(p)
		settle()
	}
	pr.input(p)
	settle()
	if pr.restore != nil {
		pr.restore(p)
		settle()
	}
	var ms, raw, unchanged []float64
	res := Response{}
	ticks := 0
	timeouts := 0
	for range n {
		a.keepKey()
		if pr.prep != nil {
			pr.prep(p)
		}
		settle()
		base := a.lastHash()
		if base == 0 {
			// No frame since the region was set: the state cannot have
			// changed, but a frame is needed to compare with.
			a.mu.Lock()
			var hs []string
			for _, d := range a.drawns {
				if d.commit >= a.roiSince {
					hs = append(hs, fmt.Sprintf("%x", d.hash))
				}
			}
			a.mu.Unlock()
			log.Printf("    %s: no frame to compare with (%d drawn of %d since the region: %v)", pr.name, len(hs), len(a.drawns), hs)
		}
		// At any phase of the refresh.
		time.Sleep(time.Duration(rand.Int64N(int64(refresh))))
		pr.input(p)
		t0, ok := p.posted()
		if !ok {
			log.Printf("    %s: the probe did not post the input", pr.name)
			timeouts++
			continue
		}
		guard := 5 * time.Second
		if pr.hover {
			guard = 2 * time.Second
		}
		f, same, ok := a.response(t0, base, guard)
		settle()
		if ok {
			r := float64(f.gpuEnd-t0) / 1e6
			idle := float64(a.idleWait(t0, f)) / 1e6
			raw = append(raw, r)
			ms = append(ms, r-idle)
			unchanged = append(unchanged, float64(same))
			if f.tick > t0 {
				ticks++
			}
			if a.lastHash() == base {
				res.Invisible++
			}
		} else {
			timeouts++
			// What the window showed, for finding out why.
			if a.geom != nil && logDir != "" {
				capture(a.geom.window, fmt.Sprintf("%s/%s-%s-timeout-%d.png", logDir, a.fw, pr.name, timeouts))
			}
		}
		if pr.restore != nil {
			pr.restore(p)
			settle()
		}
		if timeouts >= 2 {
			break
		}
	}
	res.Samples = len(ms)
	res.Timeouts = timeouts
	res.Ms = statOf(ms)
	res.RawMs = statOf(raw)
	res.Unchanged = statOf(unchanged).Median
	if len(ms) > 0 {
		res.TickShare = float64(ticks) / float64(len(ms))
	}
	return res
}

// Pacing is how a scroll or an animation was paced.
type Pacing struct {
	// Frames the display showed while the input came (or the animation
	// ran), and the refreshes in that time without a new frame.
	Frames int     `json:"frames"`
	Missed int     `json:"missed"`
	Fps    float64 `json:"fps"`
	// The time between frames shown, in milliseconds.
	P50Ms float64 `json:"p50Ms"`
	P99Ms float64 `json:"p99Ms"`
	MaxMs float64 `json:"maxMs"`
	// FirstMs is the input to the first frame shown.
	FirstMs float64 `json:"firstMs"`
	Seconds float64 `json:"seconds"`
}

// pacingOf reads the frames the display showed between from and to.
func pacingOf(shown []uint64, from, to uint64, refresh time.Duration) Pacing {
	pc := Pacing{Seconds: float64(to-from) / 1e9}
	if len(shown) == 0 {
		pc.Missed = int(float64(to-from) / float64(refresh))
		return pc
	}
	pc.Frames = len(shown)
	pc.FirstMs = float64(shown[0]-from) / 1e6
	var gaps []float64
	period := float64(refresh)
	for i := 1; i < len(shown); i++ {
		g := float64(shown[i] - shown[i-1])
		gaps = append(gaps, g/1e6)
		if n := int(math.Round(g/period)) - 1; n > 0 {
			pc.Missed += n
		}
	}
	if tail := float64(to - shown[len(shown)-1]); tail > 1.5*period {
		pc.Missed += int(tail/period) - 1
	}
	st := statOf(gaps)
	pc.P50Ms, pc.MaxMs = st.Median, st.Max
	if len(gaps) > 0 {
		s := slices.Clone(gaps)
		slices.Sort(s)
		pc.P99Ms = s[int(float64(len(s)-1)*0.99)]
	}
	if span := float64(shown[len(shown)-1] - shown[0]); span > 0 {
		pc.Fps = float64(len(shown)-1) / (span / 1e9)
	}
	return pc
}

// Scroll speeds of gui-bench's steps.rs.
const (
	glideVelocity  = 800.0  // DIPs per second, for a second
	flingVelocity  = 8000.0 // DIPs per second, decaying
	flingTravel    = 2600.0
	wheelNotches   = 13 // in a second
	eventsPerFrame = 4
)

// every calls f at n even times over d, from now.
func every(n int, d time.Duration, f func(i int)) {
	start := time.Now()
	for i := range n {
		if wait := time.Until(start.Add(d * time.Duration(i) / time.Duration(n))); wait > 0 {
			time.Sleep(wait)
		}
		f(i)
	}
}

// glide scrolls as a finger on a touchpad at glideVelocity for a second,
// with no momentum, four events a refresh.
func glide(p *poster, refresh time.Duration) (from, to uint64) {
	x, y := scrollPointer[0], scrollPointer[1]
	n := int(time.Second / refresh * eventsPerFrame)
	step := glideVelocity / float64(n)
	from = now()
	p.scroll(x, y, 0, phaseBegan, 0)
	every(n, time.Second, func(int) { p.scroll(x, y, step, phaseChanged, 0) })
	p.scroll(x, y, 0, phaseEnded, 0)
	return from, now()
}

// fling flicks the content: a short fast stroke, then the momentum macOS
// sends after it, decaying from flingVelocity so that it travels about
// flingTravel in a second.
func fling(p *poster, refresh time.Duration) (from, to uint64) {
	x, y := scrollPointer[0], scrollPointer[1]
	rate := float64(time.Second/refresh) * eventsPerFrame
	dt := 1 / rate
	tau := flingTravel / flingVelocity
	from = now()
	p.scroll(x, y, 0, phaseBegan, 0)
	every(4, time.Duration(4*dt*float64(time.Second)), func(int) { p.scroll(x, y, flingVelocity*dt, phaseChanged, 0) })
	p.scroll(x, y, 0, phaseEnded, 0)
	n := int(rate)
	t := 0.0
	every(n, time.Second, func(i int) {
		v := flingVelocity * math.Exp(-t/tau)
		t += dt
		phase := int64(momentumContinue)
		if i == 0 {
			phase = momentumBegin
		}
		p.scroll(x, y, v*dt, 0, phase)
	})
	p.scroll(x, y, 0, 0, momentumEnd)
	return from, now()
}

// wheelScroll turns a mouse wheel wheelNotches notches in a second.
func wheelScroll(p *poster) (from, to uint64) {
	x, y := scrollPointer[0], scrollPointer[1]
	from = now()
	every(wheelNotches, time.Second, func(int) { p.wheel(x, y, 1) })
	return from, now()
}

// toTop scrolls the content back to its top, far past what any scroll moved
// it.
func toTop(p *poster) {
	for range 20 {
		p.wheel(scrollPointer[0], scrollPointer[1], -400)
		time.Sleep(10 * time.Millisecond)
	}
}

func describe(r Response) string {
	if r.Samples == 0 {
		return fmt.Sprintf("no response (%d timeouts)", r.Timeouts)
	}
	return fmt.Sprintf("%.2f ms (raw %.2f, p90 %.2f, n %d, ticks %.0f%%, unchanged %.0f)", r.Ms.Median, r.RawMs.Median, r.Ms.P90, r.Samples, 100*r.TickShare, r.Unchanged)
}
