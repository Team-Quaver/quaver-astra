// Piano is a piano in native UI that plays with package audio: click or
// drag across its keys, play it from the keyboard, or have it play a tune.
// Its sound is synthesized, a sound per key, decoded nowhere.
//
//	go run ./examples/piano
//	go run ./cmd/mygo dev -web examples/piano
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/internal/text"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The keyboard spans three octaves, C3 to C6, in MIDI note numbers.
const (
	lowest  = 48
	highest = 84
)

type piano struct {
	held     map[int]func() // keys down, by note: what damps their strings
	sources  map[int]int    // what holds each: a count of keys, pointer and tune
	pointer  int            // the note the pointer holds, or -1
	sustain  bool           // the pedal, Space
	octave   *ui.Signal[int]
	song     *ui.Signal[*song] // the tune playing, or nil
	songHeld []int             // the notes it holds
	timers   []func()          // the tune's events to come, to cancel
	keysDown map[ui.Key]int    // the computer's keys held, with the note each pressed
	scale    float32           // of the keyboard drawn, to its full size
	// strike sounds note until the function it returns damps it: the
	// synthesizer's, but in tests.
	strike func(note int) func()
	c      *ui.Context
	kb     ui.Element
	// shaped are the keys' labels, laid out for scale.
	shaped      map[string]*text.Layout
	shapedScale float32
}

func newPiano() *piano {
	p := &piano{held: map[int]func(){}, sources: map[int]int{}, pointer: -1, octave: ui.NewSignal(4),
		song: ui.NewSignal[*song](nil), keysDown: map[ui.Key]int{}, scale: 1, strike: strike}
	// Synthesize every key's sound ahead, so that none waits for it.
	go func() {
		for n := lowest; n <= highest; n++ {
			sound(n)
		}
	}()
	return p
}

// strike plays note's sound, and returns what damps it.
func strike(note int) func() {
	pl := sound(note).Play()
	return func() { damp(pl) }
}

// down presses note, which sounds until the last that holds it lets go.
func (p *piano) down(note int) {
	if note < lowest || note > highest {
		return
	}
	p.sources[note]++
	if p.sources[note] > 1 {
		return
	}
	if old := p.held[note]; old != nil {
		old()
	}
	p.held[note] = p.strike(note)
	p.kb.Repaint()
}

// up lets go of note: the damper stops it, unless the pedal is down.
func (p *piano) up(note int) {
	if p.sources[note] == 0 {
		return
	}
	if p.sources[note]--; p.sources[note] > 0 {
		return
	}
	delete(p.sources, note)
	p.kb.Repaint()
	if !p.sustain {
		if damp := p.held[note]; damp != nil {
			damp()
			delete(p.held, note)
		}
	}
}

// pedal presses or lifts the sustain pedal; lifting it damps the strings
// of the keys up.
func (p *piano) pedal(down bool) {
	p.sustain = down
	if down {
		return
	}
	for note, damp := range p.held {
		if p.sources[note] == 0 {
			damp()
			delete(p.held, note)
		}
	}
}

// damp fades a string out over 150 ms, as a damper does, and stops it.
func damp(pl *audio.Player) {
	go func() {
		v := pl.Volume()
		for i := 9; i >= 0; i-- {
			pl.SetVolume(v * float64(i) / 10)
			time.Sleep(15 * time.Millisecond)
		}
		pl.Close()
	}()
}

// Keys of a computer keyboard by position, for the notes of two octaves:
// the lower row and the one above it, as trackers lay them out.
var computerKeys = []struct {
	key   ui.Key
	label string
}{
	{ui.KeyZ, "Z"}, {ui.KeyS, "S"}, {ui.KeyX, "X"}, {ui.KeyD, "D"}, {ui.KeyC, "C"}, {ui.KeyV, "V"},
	{ui.KeyG, "G"}, {ui.KeyB, "B"}, {ui.KeyH, "H"}, {ui.KeyN, "N"}, {ui.KeyJ, "J"}, {ui.KeyM, "M"},
	{ui.KeyQ, "Q"}, {ui.Key2, "2"}, {ui.KeyW, "W"}, {ui.Key3, "3"}, {ui.KeyE, "E"}, {ui.KeyR, "R"},
	{ui.Key5, "5"}, {ui.KeyT, "T"}, {ui.Key6, "6"}, {ui.KeyY, "Y"}, {ui.Key7, "7"}, {ui.KeyU, "U"},
	{ui.KeyI, "I"},
}

// keyNotes are the notes of computerKeys, in semitones above the lower
// row's C; the comma plays the C after M, as Q does.
var keyNotes = func() map[ui.Key]int {
	m := map[ui.Key]int{ui.KeyComma: 12}
	for i, k := range computerKeys {
		m[k.key] = i
	}
	return m
}()

// physical returns the key by its place on the keyboard, where the
// platform tells it.
func physical(ev ui.KeyEvent) ui.Key {
	if ev.Physical != ui.KeyUnknown {
		return ev.Physical
	}
	return ev.Key
}

// key plays the computer's keys: the notes, the pedal and the octaves.
func (p *piano) key(ev ui.KeyEvent, down bool) bool {
	if ev.Mods&(ui.Super|ui.Ctrl|ui.Alt) != 0 {
		return false
	}
	switch k := physical(ev); k {
	case ui.KeySpace:
		p.pedal(down)
	case ui.KeyLeft, ui.KeyRight:
		if down && !ev.Repeat {
			if k == ui.KeyLeft {
				p.octave.Set(max(p.octave.Peek()-1, 3))
			} else {
				p.octave.Set(min(p.octave.Peek()+1, 4))
			}
			p.kb.Repaint()
		}
	default:
		off, ok := keyNotes[k]
		if !ok {
			return false
		}
		if ev.Repeat {
			return true
		}
		if down {
			note := (p.octave.Peek()+1)*12 + off
			p.keysDown[k] = note
			p.down(note)
		} else if note, ok := p.keysDown[k]; ok {
			delete(p.keysDown, k)
			p.up(note)
		}
	}
	return true
}

// press plays the key under the pointer: dragging across the keys plays
// each it enters.
func (p *piano) press(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress, ui.PointerMove:
		note := keyAt(ev.X/p.scale, ev.Y/p.scale)
		if note != p.pointer {
			if p.pointer >= 0 {
				p.up(p.pointer)
			}
			p.pointer = note
			if note >= 0 {
				p.down(note)
			}
		}
	case ui.PointerRelease, ui.PointerCancel:
		if p.pointer >= 0 {
			p.up(p.pointer)
			p.pointer = -1
		}
	}
}

var (
	page    = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(18), s.Padding(20))
	buttons = s.Of(s.Direction(s.Horizontal), s.Gap(8))
	small   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	board   = s.Of(s.Width(s.Fill), s.MaxWidth(s.Length(keyboardWidth)), s.Radius(4), s.Focused())
)

func (p *piano) view() {
	c := ui.Current()
	p.c = c
	ui.Column().Style(page).Children(func() {
		ui.Row().Style(buttons).Children(func() {
			for _, s := range songs {
				ui.Button(s.name).OnClick(func() { p.play(s) })
			}
			ui.Button("Stop").Disabled(func() bool { return p.song.Get() == nil }).OnClick(p.stop)
		})
		// As wide as it can be up to its size, keeping its shape.
		p.kb = ui.Box().Style(board).Focusable().Label("Piano").
			Measure(func(maxW, _ float32) (float32, float32) {
				w := min(maxW, keyboardWidth)
				return w, w * keyboardHeight / keyboardWidth
			}).
			OnKey(func(ev ui.KeyEvent) bool { return p.key(ev, true) }).
			OnKeyUp(func(ev ui.KeyEvent) bool { return p.key(ev, false) }).
			OnPointer(p.press).
			Draw(p.draw)
		p.kb.Focus()
		ui.Text(func() string {
			return fmt.Sprintf("Keys Z–M and Q–I play from C%d · Space sustains · ← → change octaves", p.octave.Get())
		}).Style(small)
		if err := audio.Err(); err != nil {
			ui.Text(err.Error()).Style(small)
		}
	})
}

// The keyboard's geometry, in DIPs.
const (
	whiteWidth     = 36
	blackWidth     = 22
	keyboardHeight = 180
	blackHeight    = 110
)

var keyboardWidth = float32(whites()) * whiteWidth

// black reports whether note is a black key.
func black(note int) bool { return "010100101010"[note%12] == '1' }

func whites() int {
	n := 0
	for note := lowest; note <= highest; note++ {
		if !black(note) {
			n++
		}
	}
	return n
}

// keyRect returns where note's key is on the keyboard.
func keyRect(note int) ui.Rect {
	w := 0
	for n := lowest; n < note; n++ {
		if !black(n) {
			w++
		}
	}
	if black(note) {
		return ui.Rect{X: float32(w)*whiteWidth - blackWidth/2, W: blackWidth, H: blackHeight}
	}
	return ui.Rect{X: float32(w) * whiteWidth, W: whiteWidth, H: keyboardHeight}
}

func inside(r ui.Rect, x, y float32) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// keyAt returns the note of the key at x, y, black keys over white, or -1.
func keyAt(x, y float32) int {
	for note := lowest; note <= highest; note++ {
		if black(note) && inside(keyRect(note), x, y) {
			return note
		}
	}
	for note := lowest; note <= highest; note++ {
		if !black(note) && inside(keyRect(note), x, y) {
			return note
		}
	}
	return -1
}

// labels are the computer keys that play each note.
func (p *piano) labels() map[int]string {
	m := map[int]string{}
	octave := p.octave.Peek()
	for i, k := range computerKeys {
		m[(octave+1)*12+i] = k.label
	}
	return m
}

// label paints str at (x, y) in size DIPs, shaped once per size.
func (p *piano) label(pt *ui.Painter, str string, x, y, size float32, c s.Color) {
	if p.shapedScale != p.scale || p.shaped == nil {
		p.shaped, p.shapedScale = map[string]*text.Layout{}, p.scale
	}
	k := fmt.Sprint(str, "/", size)
	l := p.shaped[k]
	if l == nil {
		l = ui.ShapeText(str, s.FontSize(size), 0)
		p.shaped[k] = l
	}
	pt.Text(l, x, y, c)
}

func (p *piano) draw(pt *ui.Painter, r ui.Rect) {
	t := pt.Theme()
	labels := p.labels()
	sounding := func(note int) bool { return p.sources[note] > 0 }
	// The keyboard shrinks with the window; input scales back.
	st := r.W / keyboardWidth
	p.scale = st
	at := func(k ui.Rect) ui.Rect {
		return ui.Rect{X: r.X + k.X*st, Y: r.Y + k.Y*st, W: k.W * st, H: k.H * st}
	}
	for note := lowest; note <= highest; note++ {
		if black(note) {
			continue
		}
		k := at(keyRect(note))
		face := s.Hex("#fbfbf8")
		if sounding(note) {
			face = t.Accent.Mix(face, 0.55)
		}
		pt.Fill(k, face, 4*st)
		pt.Border(k, s.Hex("#a1a1aa"), 1, 4*st)
		if l := labels[note]; l != "" {
			p.label(pt, l, k.X+k.W/2-4*st, k.Y+k.H-24*st, 11*st, s.Hex("#71717a"))
		}
		if note%12 == 0 {
			p.label(pt, fmt.Sprintf("C%d", note/12-1), k.X+4*st, k.Y+k.H-42*st, 10*st, s.Hex("#a1a1aa"))
		}
	}
	for note := lowest; note <= highest; note++ {
		if !black(note) {
			continue
		}
		k := at(keyRect(note))
		face := s.Hex("#18181b")
		if sounding(note) {
			face = t.Accent
		}
		pt.Fill(k, face, 3*st)
		if l := labels[note]; l != "" {
			p.label(pt, l, k.X+k.W/2-4*st, k.Y+k.H-20*st, 10*st, s.Hex("#d4d4d8"))
		}
	}
}

func main() {
	p := newPiano()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Piano",
			Width:   int(keyboardWidth) + 48,
			Height:  330,
			Content: ui.View(p.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
