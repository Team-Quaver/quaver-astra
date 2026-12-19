package main

import (
	"fmt"
	"log"
	"path/filepath"
	"time"
)

// inspect opens one app, brings it to the front, captures it, hovers a nav
// item and clicks the compare switch, and prints what the probe saw: for
// checking an app and the probe before a run (-inspect).
func inspect(m *matrix, fw string, args []string) {
	a, err := launch(fw, m.paths[fw], m.dylib, args, true, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer a.stop()
	w, _, err := a.waitWindow(time.Minute)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("window %d at %+v on screen %v\n", w.id, w.bounds, w.onScreen)
	if err := front(a.pid()); err != nil {
		log.Print(err)
	}
	time.Sleep(time.Second)
	w, _ = windowOf(a.pid())
	fmt.Printf("window %d at %+v on screen %v\n", w.id, w.bounds, w.onScreen)
	g, err := a.geometry(5 * time.Second)
	fmt.Printf("probe's window %+v %v\n", g, err)
	p := &poster{a: a}
	count := func(label string) {
		a.mu.Lock()
		fmt.Printf("%s: %d drawn, %d shown, %d ticks, %d events, notes %v\n", label, len(a.drawns), len(a.shows), len(a.ticks), len(a.events), a.notes)
		if n := len(a.drawns); n > 0 {
			fmt.Printf("  last drawn %+v\n", a.drawns[n-1])
		}
		if n := len(a.shows); n > 0 {
			fmt.Printf("  last shown %+v\n", a.shows[n-1])
		}
		a.mu.Unlock()
	}
	count("after front")
	a.setROI(rect{12, navItem(3), 216, 40})
	for i := range 3 {
		p.move(navCenter(5)[0], navCenter(5)[1])
		time.Sleep(300 * time.Millisecond)
		p.move(navCenter(3)[0], navCenter(3)[1])
		time.Sleep(300 * time.Millisecond)
		count(fmt.Sprintf("hover %d", i))
	}
	capture(w.id, filepath.Join(m.shots, fw+"-inspect-hover.png"))
	p.move(1216, 426)
	p.click(1216, 426)
	time.Sleep(500 * time.Millisecond)
	count("click compare")
	capture(w.id, filepath.Join(m.shots, fw+"-inspect-compare.png"))
	p.move(760, 720)
	time.Sleep(300 * time.Millisecond)
	p.scroll(760, 720, 0, phaseBegan, 0)
	for range 30 {
		p.scroll(760, 720, 10, phaseChanged, 0)
		time.Sleep(4 * time.Millisecond)
	}
	p.scroll(760, 720, 0, phaseEnded, 0)
	time.Sleep(500 * time.Millisecond)
	count("scroll")
	capture(w.id, filepath.Join(m.shots, fw+"-inspect-scroll.png"))
	if inspectMore != nil {
		inspectMore(a, p, count)
	}
}

var inspectMore func(a *app, p *poster, count func(string))

func init() {
	inspectMore = func(a *app, p *poster, count func(string)) {
		toTop(p)
		time.Sleep(300 * time.Millisecond)
		p.move(1148, 32)
		p.click(1148, 32)
		time.Sleep(300 * time.Millisecond)
		p.click(1148, 32)
		time.Sleep(300 * time.Millisecond)
		capture(a.geom.window, logDir+"/"+a.fw+"-inspect-menu-closed.png")
		p.move(searchAt[0], searchAt[1])
		p.click(searchAt[0], searchAt[1])
		time.Sleep(300 * time.Millisecond)
		p.move(park[0], park[1])
		p.key(keyZ, 'z')
		time.Sleep(500 * time.Millisecond)
		count("typed z")
		capture(a.geom.window, logDir+"/"+a.fw+"-inspect-z.png")
	}
}
