// Command run measures the dashboard comparison of benchmarks/README.md:
// gui-bench's app and list scenarios (https://github.com/zortax/gui-bench)
// in MyGo 1.0, MyGo before 1.0, zgui and GPUI, on this Mac's display and
// GPU. It builds the apps and the probe it injects into them (frames.m),
// launches each app at each size, sends input to its process alone, and
// writes what it measured as JSON. Windows open while it runs, and come to
// the front.
//
//	go run ./benchmarks/dashboard/run [-frameworks mygo,zgui] [-rows 30,300] [-out benchmarks/dashboard.json]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// The frameworks, in the order each size measures them.
var allFrameworks = []string{"mygo", "mygo-old", "zgui", "gpui"}

// Results is the file the runner writes.
type Results struct {
	Date       string                `json:"date"`
	Machine    Machine               `json:"machine"`
	RefreshHz  float64               `json:"refreshHz"`
	Versions   map[string]string     `json:"versions"`
	Method     map[string]string     `json:"method"`
	Frameworks map[string]*Framework `json:"frameworks"`
}

type Machine struct {
	OS      string `json:"os"`
	Model   string `json:"model"`
	CPU     string `json:"cpu"`
	CPUs    int    `json:"cpus"`
	Memory  uint64 `json:"memory"`
	Display string `json:"display"`
}

// Framework is what one framework's app measured.
type Framework struct {
	Size  uint64           `json:"size"`
	Flags []string         `json:"flags,omitempty"`
	App   map[string]*Cell `json:"app"`
	List  map[string]*Cell `json:"list"`
}

// Cell is one scenario at one size.
type Cell struct {
	Rows       int    `json:"rows"`
	Elements   int    `json:"elements,omitempty"`
	OverBudget bool   `json:"overBudget,omitempty"`
	Skipped    string `json:"skipped,omitempty"`
	// ContentHeight is the window's content height, in points, which
	// AppKit fit to the screen.
	ContentHeight float64 `json:"contentHeight,omitempty"`
	// Refocused counts the times another app took the focus during the
	// cell and the runner gave it back.
	Refocused int                  `json:"refocused,omitempty"`
	StartupMs Stat                 `json:"startupMs"`
	Idle      *Idle                `json:"idle,omitempty"`
	Responses map[string]*Response `json:"responses,omitempty"`
	Pacing    map[string]Pacing    `json:"pacing,omitempty"`
	Layout    *Layout              `json:"layout,omitempty"`
	Errors    []string             `json:"errors,omitempty"`
}

// Idle is the app at rest, visible, 3 seconds after it settled.
type Idle struct {
	Memory          uint64  `json:"memory"`
	CPUMsPerSec     float64 `json:"cpuMsPerSec"`
	WakeupsPerSec   float64 `json:"wakeupsPerSec"`
	FramesPerSecond float64 `json:"framesPerSecond"`
}

func main() {
	fws := flag.String("frameworks", strings.Join(allFrameworks, ","), "the frameworks to measure")
	appRows := flag.String("rows", "30,300,1000,3000", "the sizes of the app scenario")
	listRows := flag.String("list-rows", "10000,1000000", "the sizes of the list scenario")
	scenarios := flag.String("scenarios", "app,list", "the scenarios")
	hoverN := flag.Int("hover", 20, "samples of a hover probe")
	opN := flag.Int("ops", 12, "samples of a click or key probe")
	launches := flag.Int("launches", 3, "launches of the startup measurement")
	out := flag.String("out", "", "the results file, or standard output")
	shots := flag.String("shots", "", "a directory for the windows' screenshots and the apps' logs (default: a temporary one)")
	skipBuild := flag.String("bin", "", "a directory of apps built before, instead of building them")
	inspectFw := flag.String("inspect", "", "open this framework's app, try it, and print what the probe saw, instead of measuring")
	flag.Parse()
	log.SetFlags(log.Ltime)
	log.SetPrefix("dashboard: ")

	root, err := moduleRoot()
	if err != nil {
		log.Fatal(err)
	}
	if *shots == "" {
		*shots, _ = os.MkdirTemp("", "mygo-dashboard-shots-*")
	}
	os.MkdirAll(*shots, 0o755)
	logDir = *shots
	bin := *skipBuild
	if bin == "" {
		bin = filepath.Join(*shots, "bin")
		os.MkdirAll(bin, 0o755)
	}
	frameworks := strings.Split(*fws, ",")
	refresh, hz := refreshPeriod()
	res := &Results{
		Date:       time.Now().UTC().Format(time.RFC3339),
		Machine:    machine(),
		RefreshHz:  hz,
		Versions:   versions(root),
		Method:     method,
		Frameworks: map[string]*Framework{},
	}
	dylib := filepath.Join(bin, "frames.dylib")
	if *skipBuild == "" {
		if err := buildProbe(root, dylib); err != nil {
			log.Fatalf("building the probe: %v", err)
		}
	}
	paths := map[string]string{}
	for _, f := range frameworks {
		path, size, err := build(root, bin, f, *skipBuild != "")
		if err != nil {
			log.Fatalf("building %s: %v", f, err)
		}
		paths[f] = path
		res.Frameworks[f] = &Framework{Size: size, Flags: flags[f], App: map[string]*Cell{}, List: map[string]*Cell{}}
		log.Printf("%s: %s, %.1f MB stripped", f, path, float64(size)/1e6)
	}
	if *inspectFw != "" {
		m := &matrix{dylib: dylib, paths: paths, refresh: refresh, shots: *shots}
		inspect(m, *inspectFw, []string{"--scenario", "app", "--rows", strings.Split(*appRows, ",")[0]})
		return
	}
	// The system checks a program the first time it starts, and its pages
	// are not in memory yet: one launch of each, not measured.
	for _, f := range frameworks {
		a, err := launch(f, paths[f], dylib, []string{"--scenario", "app", "--rows", "30"}, false, nil)
		if err != nil {
			log.Fatal(err)
		}
		if _, _, err := a.waitWindow(time.Minute); err != nil {
			log.Fatalf("%s: %v", f, err)
		}
		a.settle(300*time.Millisecond, 10*time.Second)
		a.stop()
	}

	save := func() {
		b, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			log.Fatal(err)
		}
		if *out == "" {
			return
		}
		if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	m := &matrix{dylib: dylib, paths: paths, refresh: refresh, hoverN: *hoverN, opN: *opN, launches: *launches, shots: *shots}
	for _, sc := range strings.Split(*scenarios, ",") {
		sizes := *appRows
		if sc == "list" {
			sizes = *listRows
		}
		over := map[string]bool{}
		for _, s := range strings.Split(sizes, ",") {
			rows, err := strconv.Atoi(s)
			if err != nil {
				log.Fatal(err)
			}
			for _, f := range frameworks {
				cells := res.Frameworks[f].App
				if sc == "list" {
					cells = res.Frameworks[f].List
				}
				c := &Cell{Rows: rows}
				if sc == "app" {
					c.Elements = elements(rows)
				}
				cells[s] = c
				if over[f] {
					c.Skipped = "a smaller size went over the budget"
					c.OverBudget = true
					continue
				}
				log.Printf("%s %s %d", f, sc, rows)
				m.cell(f, sc == "list", c)
				if c.OverBudget {
					over[f] = true
				}
				save()
			}
			// The captures of the same scenario and size, against each other.
			for _, f := range frameworks {
				c := cellOf(res, f, sc, s)
				if c.Layout == nil {
					continue
				}
				for _, g := range frameworks {
					d := cellOf(res, g, sc, s)
					if g == f || d.Layout == nil {
						continue
					}
					share, err := differ(m.shot(f, sc, rows, "layout"), m.shot(g, sc, rows, "layout"), c.ContentHeight, d.ContentHeight)
					if err != nil {
						continue
					}
					if c.Layout.DiffVs == nil {
						c.Layout.DiffVs = map[string]float64{}
					}
					c.Layout.DiffVs[g] = share
				}
			}
			save()
		}
	}
	b, _ := json.MarshalIndent(res, "", "  ")
	if *out == "" {
		fmt.Println(string(b))
	}
	save()
	log.Printf("screenshots and logs in %s", *shots)
}

func cellOf(res *Results, fw, sc, size string) *Cell {
	if sc == "list" {
		return res.Frameworks[fw].List[size]
	}
	return res.Frameworks[fw].App[size]
}

// shot is the path of a capture of a cell.
func (m *matrix) shot(fw, sc string, rows int, label string) string {
	return filepath.Join(m.shots, fmt.Sprintf("%s-%s-%d-%s.png", fw, sc, rows, label))
}

// matrix runs cells.
type matrix struct {
	dylib    string
	paths    map[string]string
	refresh  time.Duration
	hoverN   int
	opN      int
	launches int
	shots    string
}

// The budget of gui-bench: a framework whose hover takes longer, or any
// response, skips the larger sizes.
const (
	hoverBudgetMs = 250
	anyBudgetMs   = 1000
)

func (m *matrix) cell(fw string, list bool, c *Cell) {
	args := []string{"--scenario", "app", "--rows", strconv.Itoa(c.Rows)}
	startROI := rect{0, 0, 520, 210}
	if list {
		args[1] = "list"
		startROI = rect{0, 0, windowW, 200}
	}
	fail := func(step string, err error) {
		msg := fmt.Sprintf("%s: %v", step, err)
		log.Printf("    %s", msg)
		c.Errors = append(c.Errors, msg)
	}
	name := fmt.Sprintf("%s-%s-%d", fw, args[1], c.Rows)

	// Startup, and the idle app.
	var startup []float64
	for i := range m.launches {
		ms, idle, err := m.startup(fw, args, startROI, i == 0)
		if err != nil {
			fail("startup", err)
			continue
		}
		startup = append(startup, ms)
		if idle != nil {
			c.Idle = idle
		}
	}
	c.StartupMs = statOf(startup)
	log.Printf("    startup %.0f ms, idle %v", c.StartupMs.Median, c.Idle)

	// The responses, reading back each frame's pixels.
	a, p, err := m.open(fw, args, true)
	if err != nil {
		fail("launch", err)
		return
	}
	c.Responses = map[string]*Response{}
	shot := func(label string) {
		path := filepath.Join(m.shots, name+"-"+label+".png")
		if err := capture(a.geom.window, path); err != nil {
			fail("screenshot", err)
		}
	}
	shot("layout")
	checks := appChecks
	if list {
		checks = listChecks
	}
	c.ContentHeight = a.contentH
	c.Layout = checkLayout(filepath.Join(m.shots, name+"-layout.png"), checks, a.contentH)
	run := func(pr probe) {
		n := m.opN
		if pr.hover {
			n = m.hoverN
		}
		r := runProbe(a, p, pr, n, m.refresh)
		c.Responses[pr.name] = &r
		log.Printf("    %-14s %s", pr.name, describe(r))
		if r.Samples == 0 || r.Ms.Median > anyBudgetMs || (pr.hover && r.Ms.Median > hoverBudgetMs) {
			c.OverBudget = true
		}
	}
	// The probe lets the app's text input take Roman input sources only,
	// so that an input method selected on the Mac does not compose.
	withKeys := func(pr probe) {
		run(pr)
		p.move(park[0], park[1])
	}
	if list {
		for _, pr := range listProbes() {
			run(pr)
		}
	} else {
		overview, messages := appProbes()
		for _, pr := range overview {
			if strings.HasPrefix(pr.name, "key-") {
				withKeys(pr)
				continue
			}
			run(pr)
			if pr.name == "click-menu" {
				p.move(1148, 32)
				p.click(1148, 32)
				a.settle(300*time.Millisecond, 3*time.Second)
				shot("menu")
				p.click(1148, 32)
				a.settle(300*time.Millisecond, 3*time.Second)
			}
		}
		p.move(park[0], park[1])
		a.settle(300*time.Millisecond, 3*time.Second)
		for _, pr := range messages {
			if strings.HasPrefix(pr.name, "key-") {
				withKeys(pr)
				continue
			}
			run(pr)
			if pr.name == "page-messages" {
				ms := navCenter(navMessages)
				p.move(ms[0], ms[1])
				p.click(ms[0], ms[1])
				p.move(park[0], park[1])
				a.settle(300*time.Millisecond, 5*time.Second)
				shot("messages")
			}
		}
	}
	c.Refocused += a.refocused
	a.stop()

	// Scrolling and the live updates, without reading back.
	a, p, err = m.open(fw, args, false)
	if err != nil {
		fail("launch", err)
		return
	}
	defer func() {
		c.Refocused += a.refocused
		a.stop()
	}()
	c.Pacing = map[string]Pacing{}
	// A scroll runs where the content can move as far as it travels.
	tall := func(travel float64) bool {
		top := float64(tableRowsTop)
		if list {
			top = listRowsTop
		}
		return top+float64(c.Rows*orderRowHeight)-a.contentH >= travel
	}
	p.move(scrollPointer[0], scrollPointer[1])
	a.settle(300*time.Millisecond, 3*time.Second)
	scroll := func(kind string, travel float64, do func() (uint64, uint64)) {
		if !tall(travel) {
			return
		}
		a.keepKey()
		p.move(scrollPointer[0], scrollPointer[1])
		a.settle(150*time.Millisecond, 3*time.Second)
		from, to := do()
		a.settle(300*time.Millisecond, 5*time.Second)
		pc := pacingOf(a.presentedIn(from, to), from, to, m.refresh)
		c.Pacing[kind] = pc
		log.Printf("    %-14s %d frames, %d missed, %.1f fps, p99 %.1f ms", kind, pc.Frames, pc.Missed, pc.Fps, pc.P99Ms)
		toTop(p)
		a.settle(300*time.Millisecond, 5*time.Second)
	}
	scroll("scroll", glideVelocity, func() (uint64, uint64) { return glide(p, m.refresh) })
	scroll("scroll-wheel", 200, func() (uint64, uint64) { return wheelScroll(p) })
	scroll("scroll-fling", flingTravel, func() (uint64, uint64) { return fling(p, m.refresh) })
	if !list {
		a.keepKey()
		p.move(liveAt[0], liveAt[1])
		p.click(liveAt[0], liveAt[1])
		time.Sleep(time.Second)
		from := now()
		time.Sleep(2 * time.Second)
		to := now()
		pc := pacingOf(a.presentedIn(from, to), from, to, m.refresh)
		pc.FirstMs = 0
		c.Pacing["live"] = pc
		log.Printf("    %-14s %d frames, %d missed, %.1f fps, p99 %.1f ms", "live", pc.Frames, pc.Missed, pc.Fps, pc.P99Ms)
		p.click(liveAt[0], liveAt[1])
		a.settle(300*time.Millisecond, 3*time.Second)
	}
}

// open launches an app for measuring, waits for its window, brings it to
// the front and waits for it to settle.
func (m *matrix) open(fw string, args []string, readback bool) (*app, *poster, error) {
	a, err := launch(fw, m.paths[fw], m.dylib, args, readback, nil)
	if err != nil {
		return nil, nil, err
	}
	if _, _, err := a.waitWindow(time.Minute); err != nil {
		a.stop()
		return nil, nil, err
	}
	if err := front(a.pid()); err != nil {
		a.stop()
		return nil, nil, fmt.Errorf("bringing it to the front: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	a.settle(300*time.Millisecond, 10*time.Second)
	g, err := a.geometry(5 * time.Second)
	if err != nil {
		a.stop()
		return nil, nil, err
	}
	// AppKit fits a window to the screen's visible frame: on a screen
	// shorter than the title bar and 800 points, the content is shorter
	// (the probes' points all lie within 760).
	if g.w != windowW || g.h < 760 {
		a.stop()
		return nil, nil, fmt.Errorf("the content is %gx%g, not %dx%d", g.w, g.h, windowW, windowH)
	}
	p := &poster{a: a}
	p.move(park[0], park[1])
	a.settle(300*time.Millisecond, 5*time.Second)
	return a, p, nil
}

// startup launches an app and returns the time until the first frame
// showing the content it settles on was done on the GPU and its window was
// on screen, whichever came last; withIdle also measures the app at rest.
func (m *matrix) startup(fw string, args []string, roi rect, withIdle bool) (float64, *Idle, error) {
	a, err := launch(fw, m.paths[fw], m.dylib, args, true, &roi)
	if err != nil {
		return 0, nil, err
	}
	defer a.stop()
	_, onScreen, err := a.waitWindow(time.Minute)
	if err != nil {
		return 0, nil, err
	}
	a.settle(500*time.Millisecond, 20*time.Second)
	final := a.lastHash()
	var content uint64
	for _, d := range a.drawnSince(a.started) {
		if d.hash == final {
			content = d.gpuEnd
			break
		}
	}
	if content == 0 {
		return 0, nil, fmt.Errorf("no frame showed the content (hash %x)", final)
	}
	ms := float64(max(content, onScreen)-a.started) / 1e6
	if !withIdle {
		return ms, nil, nil
	}
	if err := front(a.pid()); err != nil {
		return ms, nil, err
	}
	time.Sleep(500 * time.Millisecond)
	a.settle(500*time.Millisecond, 10*time.Second)
	time.Sleep(time.Second)
	frames0 := len(a.drawnSince(0))
	u0, err := usageOf(a.pid())
	if err != nil {
		return ms, nil, err
	}
	w0, _ := wakeups(a.pid())
	const idleFor = 3 * time.Second
	time.Sleep(idleFor)
	u1, err := usageOf(a.pid())
	if err != nil {
		return ms, nil, err
	}
	w1, _ := wakeups(a.pid())
	return ms, &Idle{
		Memory:          u1.footprint,
		CPUMsPerSec:     float64(u1.cpu-u0.cpu) / float64(time.Millisecond) / idleFor.Seconds(),
		WakeupsPerSec:   float64(w1-w0) / idleFor.Seconds(),
		FramesPerSecond: float64(len(a.drawnSince(0))-frames0) / idleFor.Seconds(),
	}, nil
}

func moduleRoot() (string, error) {
	b, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		return "", err
	}
	return filepath.Dir(strings.TrimSpace(string(b))), nil
}

// refreshPeriod is the main display's refresh, as AppKit tells.
func refreshPeriod() (time.Duration, float64) {
	b, err := exec.Command("osascript", "-l", "JavaScript", "-e",
		`ObjC.import("AppKit"); String($.NSScreen.mainScreen.maximumFramesPerSecond)`).Output()
	hz := 60.0
	if err == nil {
		if v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil && v > 0 {
			hz = v
		}
	}
	return time.Duration(float64(time.Second) / hz), hz
}

func output(dir, name string, args ...string) string {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func machine() Machine {
	mem, _ := strconv.ParseUint(output("", "sysctl", "-n", "hw.memsize"), 10, 64)
	display := ""
	for _, line := range strings.Split(output("", "system_profiler", "SPDisplaysDataType"), "\n") {
		if s := strings.TrimSpace(line); strings.HasPrefix(s, "Resolution:") {
			display = strings.TrimSpace(strings.TrimPrefix(s, "Resolution:"))
			break
		}
	}
	return Machine{
		OS:      output("", "sw_vers", "-productName") + " " + output("", "sw_vers", "-productVersion"),
		Model:   output("", "sysctl", "-n", "hw.model"),
		CPU:     output("", "sysctl", "-n", "machdep.cpu.brand_string"),
		CPUs:    runtime.NumCPU(),
		Memory:  mem,
		Display: display,
	}
}

// versions are the exact versions of the frameworks and the compilers.
func versions(root string) map[string]string {
	dir := filepath.Join(root, "benchmarks", "dashboard")
	v := map[string]string{
		"mygo":  output(root, "git", "rev-parse", "HEAD"),
		"go":    strings.TrimPrefix(strings.Fields(output(root, "go", "version"))[2], "go"),
		"rustc": output(root, "rustc", "--version"),
	}
	if b, err := os.ReadFile(filepath.Join(dir, "mygo-old", "go.mod")); err == nil {
		if m := regexp.MustCompile(`github.com/egoist/mygo v[^ ]+-([0-9a-f]{12})`).FindSubmatch(b); m != nil {
			v["mygo-old"] = output(root, "git", "rev-parse", string(m[1]))
			if v["mygo-old"] == "" {
				v["mygo-old"] = string(m[1])
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "zgui", "Cargo.lock")); err == nil {
		if m := regexp.MustCompile(`zortax/zgui\?branch=main#([0-9a-f]+)`).FindSubmatch(b); m != nil {
			v["zgui"] = string(m[1])
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "gpui-kit", "Cargo.lock")); err == nil {
		for _, crate := range []string{"gpui-kit", "gpui-component", "gpui-pre"} {
			if m := regexp.MustCompile(`name = "` + crate + `"\nversion = "([^"]+)"`).FindSubmatch(b); m != nil {
				v[crate] = string(m[1])
			}
		}
	}
	return v
}

// flags are the parts each app builds by hand, as gui-bench's IDIOMS.md
// lists them (see benchmarks/README.md).
// flags are the parts each app builds by hand (IDIOMS.md of gui-bench).
var flags = map[string][]string{
	"gpui":     {"spinner"},
	"mygo":     {"spinner"},
	"mygo-old": {"spinner"},
}

var method = map[string]string{
	"response":  "input (posted by the probe into the app's own event queue, stamped with mach_absolute_time at the post) to GPUEndTime of the first frame whose region, read back from the app's drawable, differs from before; minus the time the app sat idle between handling the input and the display link tick that drew that frame",
	"rawMs":     "the same without subtracting the wait for the display link",
	"pacing":    "presentedTime of each drawable shown (MTLDrawable addPresentedHandler) while the input came; missed = refreshes without a new frame",
	"startup":   "exec to the first frame showing the content the app settles on done on the GPU, or the window on screen, whichever is later; median of the launches",
	"idle":      "the app frontmost and settled, then 3 s: phys_footprint, CPU time and wakeups of the process (proc_pid_rusage)",
	"budget":    "a hover over 250 ms, or any response over 1 s or missing, skips the larger sizes",
	"sizeBytes": "the app's binary as it ships, stripped",
}
