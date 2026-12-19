package main

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What the probe (frames.m) records, times in nanoseconds of now().
type (
	// drawn is a command buffer that drew into a drawable, finished on the
	// GPU: commit and GPU end, the display link tick it was committed in
	// (0 outside one), and the hash of the region read back (0 without).
	drawn struct{ seq, commit, gpuEnd, tick, hash, arrived uint64 }
	// presented is when the display showed a drawable (0: dropped).
	presented struct{ seq, at uint64 }
	// tick is a display link callback.
	tick struct{ start, end uint64 }
	// handled is an event -[NSApplication sendEvent:] handled.
	handled struct {
		kind       int
		start, end uint64
	}
)

// app is a running app with the probe in it.
type app struct {
	fw      string
	cmd     *exec.Cmd
	started uint64
	ctl     *os.File
	stdout  chan string
	exited  chan struct{}

	mu       sync.Mutex
	drawns   []drawn
	shown    map[uint64]uint64 // drawable → presented time
	shows    []presented
	ticks    []tick
	events   []handled
	activity uint64 // when the last frame record arrived
	roiSince uint64 // when the region read back was last set
	notes    []string
	inputs   map[int]uint64 // the runner's input id → when the probe posted it
	geom     *geometry
	geomSeq  int
	keySeq   int
	key      bool // the app active and its window key, as the probe last told
	// refocused counts the times the runner made the app active again
	// after another app took the focus.
	refocused int
	// contentH is the height of the window's content, in points, which
	// AppKit may make shorter than asked for to fit the screen.
	contentH float64
}

// geometry is the window the probe posts input to.
type geometry struct {
	window int
	w, h   float64 // content size, points
	x, y   float64 // frame, global from the top left
	fw, fh float64
}

// launch starts an app's binary with the probe, readback asks it to read
// back the region the runner sets, and roi is the region from the start.
func launch(fw, bin, dylib string, args []string, readback bool, roi *rect) (*app, error) {
	framesR, framesW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	ctlR, ctlW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	// A Mac with AppKit's debug menu turned on (_NS_4445425547) spends some
	// 70 ms building it in each app that sets a main menu.
	cmd := exec.Command(bin, append(args, "-_NS_4445425547", "NO")...)
	cmd.Env = append(os.Environ(), "DYLD_INSERT_LIBRARIES="+dylib, "BENCH_FRAMES_FD=3", "BENCH_CTL_FD=4")
	if readback {
		cmd.Env = append(cmd.Env, "BENCH_READBACK=1")
	}
	cmd.ExtraFiles = []*os.File{framesW, ctlR}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := os.Create(logPath(fw))
	if err == nil {
		cmd.Stderr = stderr
	}
	a := &app{fw: fw, cmd: cmd, ctl: ctlW, stdout: make(chan string, 64), exited: make(chan struct{}), shown: map[uint64]uint64{}, inputs: map[int]uint64{}}
	if roi != nil {
		a.setROI(*roi)
	}
	a.started = now()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	framesW.Close()
	ctlR.Close()
	go func() {
		s := bufio.NewScanner(stdout)
		for s.Scan() {
			select {
			case a.stdout <- s.Text():
			default:
			}
		}
	}()
	go a.read(framesR)
	go func() {
		cmd.Wait()
		if stderr != nil {
			stderr.Close()
		}
		close(a.exited)
	}()
	return a, nil
}

var logDir string

func logPath(fw string) string {
	if logDir == "" {
		return os.DevNull
	}
	return fmt.Sprintf("%s/%s.log", logDir, fw)
}

func (a *app) read(f *os.File) {
	s := bufio.NewScanner(f)
	for s.Scan() {
		t := now()
		fs := strings.Fields(s.Text())
		if len(fs) == 0 {
			continue
		}
		n := make([]uint64, len(fs))
		for i := 1; i < len(fs); i++ {
			n[i], _ = strconv.ParseUint(fs[i], 10, 64)
		}
		a.mu.Lock()
		switch fs[0] {
		case "C":
			if len(n) >= 6 {
				a.drawns = append(a.drawns, drawn{n[1], n[2], n[3], n[4], n[5], t})
				a.activity = t
			}
		case "P":
			a.activity = t
		case "S":
			if len(n) >= 3 {
				if _, seen := a.shown[n[1]]; !seen || a.shown[n[1]] == 0 {
					if !seen {
						a.shows = append(a.shows, presented{n[1], n[2]})
					} else if n[2] != 0 {
						for i := range a.shows {
							if a.shows[i].seq == n[1] {
								a.shows[i].at = n[2]
							}
						}
					}
					a.shown[n[1]] = n[2]
				}
			}
		case "T":
			if len(n) >= 3 {
				a.ticks = append(a.ticks, tick{n[1], n[2]})
			}
		case "E":
			if len(n) >= 4 {
				a.events = append(a.events, handled{int(n[1]), n[2], n[3]})
			}
		case "I":
			if len(fs) >= 3 {
				id, _ := strconv.Atoi(fs[1])
				a.inputs[id] = n[2]
			}
		case "G":
			if len(fs) >= 8 {
				f := make([]float64, 8)
				for i := 1; i < 8; i++ {
					f[i], _ = strconv.ParseFloat(fs[i], 64)
				}
				a.geom = &geometry{int(f[1]), f[2], f[3], f[4], f[5], f[6], f[7]}
				a.geomSeq++
			}
		case "K":
			if len(n) >= 3 {
				a.key = n[1] == 1 && n[2] == 1
				a.keySeq++
			}
		case "N":
			a.notes = append(a.notes, s.Text())
		}
		a.mu.Unlock()
	}
}

func (a *app) pid() int { return a.cmd.Process.Pid }

func (a *app) stop() {
	a.cmd.Process.Kill()
	<-a.exited
	a.ctl.Close()
}

func (a *app) alive() bool {
	select {
	case <-a.exited:
		return false
	default:
		return true
	}
}

// rect is a region of the window's content, in points from its top left.
type rect struct{ X, Y, W, H float64 }

// setROI sets the region the probe reads back from each frame, or none for
// a zero rect.
func (a *app) setROI(r rect) {
	line := "off\n"
	a.mu.Lock()
	h := a.contentH
	a.mu.Unlock()
	if r.W > 0 {
		// Regions reaching the bottom of the spec's 800 points end at the
		// content's, once the probe told it.
		if h > 0 {
			r.H = min(r.H, h-r.Y)
		}
		line = fmt.Sprintf("roi %g %g %g %g %g\n", r.X, r.Y, r.W, r.H, h)
	}
	a.ctl.WriteString(line)
	a.mu.Lock()
	a.roiSince = now()
	a.mu.Unlock()
}

// inputTime waits for the time the probe posted the input with an id.
func (a *app) inputTime(id int, guard time.Duration) (uint64, bool) {
	end := now() + uint64(guard)
	for {
		a.mu.Lock()
		t, ok := a.inputs[id]
		a.mu.Unlock()
		if ok {
			return t, true
		}
		if now() > end || !a.alive() {
			return 0, false
		}
		time.Sleep(200 * time.Microsecond)
	}
}

// geometry asks the probe for the window it posts input to, and takes its
// content height as the app's.
func (a *app) geometry(guard time.Duration) (geometry, error) {
	a.mu.Lock()
	seq := a.geomSeq
	a.mu.Unlock()
	a.ctl.WriteString("geom\n")
	end := now() + uint64(guard)
	for {
		a.mu.Lock()
		g := a.geom
		done := a.geomSeq > seq
		if done && g.window != 0 {
			a.contentH = g.h
		}
		a.mu.Unlock()
		if done {
			if g.window == 0 {
				return geometry{}, errors.New("the probe found no window")
			}
			return *g, nil
		}
		if now() > end || !a.alive() {
			return geometry{}, errors.New("the probe did not tell the window")
		}
		time.Sleep(time.Millisecond)
	}
}

// askKey sends a command that the probe answers with a K record, and
// returns whether the app is active with its window key.
func (a *app) askKey(cmd string) bool {
	a.mu.Lock()
	seq := a.keySeq
	a.mu.Unlock()
	a.ctl.WriteString(cmd + "\n")
	end := now() + uint64(2*time.Second)
	for now() < end && a.alive() {
		a.mu.Lock()
		done, key := a.keySeq > seq, a.key
		a.mu.Unlock()
		if done {
			return key
		}
		time.Sleep(200 * time.Microsecond)
	}
	return false
}

// keepKey makes the app active with its window key again should another
// app have taken the focus: mouse moves reach the key window only.
func (a *app) keepKey() {
	if a.askKey("key?") {
		return
	}
	a.refocused++
	front(a.pid())
	if !a.askKey("front") {
		log.Printf("    %s: the app did not become active again", a.fw)
	}
	a.settle(150*time.Millisecond, 3*time.Second)
}

// waitLine returns the next line of standard output with a prefix.
func (a *app) waitLine(prefix string, guard time.Duration) (string, error) {
	g := time.After(guard)
	for {
		select {
		case l := <-a.stdout:
			if strings.HasPrefix(l, prefix) {
				return l, nil
			}
		case <-a.exited:
			return "", errors.New("the app exited")
		case <-g:
			return "", fmt.Errorf("no %q", prefix)
		}
	}
}

// waitWindow waits for the app's window to be on screen.
func (a *app) waitWindow(guard time.Duration) (window, uint64, error) {
	end := time.Now().Add(guard)
	for time.Now().Before(end) {
		if !a.alive() {
			return window{}, 0, errors.New("the app exited")
		}
		if w, ok := windowOf(a.pid()); ok && w.onScreen && w.bounds.W > 100 {
			return w, now(), nil
		}
		time.Sleep(2 * time.Millisecond)
	}
	return window{}, 0, errors.New("no window came on screen")
}

// settle waits until no frame came for quiet, counted from the call at the
// earliest (input just posted may not have drawn yet), or guard passed; it
// reports whether frames stopped.
func (a *app) settle(quiet, guard time.Duration) bool {
	start := now()
	end := start + uint64(guard)
	for {
		a.mu.Lock()
		last := max(a.activity, start)
		a.mu.Unlock()
		t := now()
		if t-last >= uint64(quiet) && t > last {
			return true
		}
		if t > end {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// lastHash returns the hash of the last frame read back since the region
// was set, or 0.
func (a *app) lastHash() uint64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := len(a.drawns) - 1; i >= 0; i-- {
		d := a.drawns[i]
		if d.commit < a.roiSince {
			break
		}
		if d.hash != 0 {
			return d.hash
		}
	}
	return 0
}

// response waits for the first frame committed after t0 whose region
// differs from base, and returns it with the frames before it that showed
// the region unchanged.
func (a *app) response(t0, base uint64, guard time.Duration) (drawn, int, bool) {
	end := now() + uint64(guard)
	for {
		a.mu.Lock()
		same := 0
		for _, d := range a.drawns {
			if d.commit < t0 || d.hash == 0 {
				continue
			}
			if d.hash != base {
				a.mu.Unlock()
				return d, same, true
			}
			same++
		}
		a.mu.Unlock()
		if now() > end || !a.alive() {
			return drawn{}, same, false
		}
		time.Sleep(time.Millisecond)
	}
}

// idleWait is how long the app waited, after handling the input, for the
// display link tick that drew f: none for a frame drawn outside a tick.
func (a *app) idleWait(t0 uint64, f drawn) uint64 {
	if f.tick <= t0 {
		return 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	handledBy := t0
	for _, e := range a.events {
		if e.start+uint64(time.Millisecond) >= t0 && e.end <= f.tick && e.end > handledBy {
			handledBy = e.end
		}
	}
	if f.tick <= handledBy {
		return 0
	}
	return f.tick - handledBy
}

// presentedIn returns the times the display showed frames in [from, to],
// in order.
func (a *app) presentedIn(from, to uint64) []uint64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []uint64
	for _, s := range a.shows {
		if s.at >= from && s.at <= to {
			out = append(out, s.at)
		}
	}
	return out
}

func (a *app) drawnSince(from uint64) []drawn {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []drawn
	for _, d := range a.drawns {
		if d.commit >= from {
			out = append(out, d)
		}
	}
	return out
}

// front brings the app to the front, as clicking its Dock icon would,
// with System Events: a window started from a background process opens
// behind the active app, and an occluded MyGo window rightly holds its
// frames.
func front(pid int) error {
	script := fmt.Sprintf(`tell application "System Events" to set frontmost of (first process whose unix id is %d) to true`, pid)
	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}
