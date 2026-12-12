package ui

import (
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
)

// A run of a RichText with a Pose shows its words where the pose puts
// them, about the box around them, as an element's pose moves what it
// paints: the text paints in parts (paintText), the words of the runs
// without a pose first, then each posed run's under its pose, and the
// pointer finds a posed run's words where they show (linkAt).

// posedRun is a run of a text with a pose, as it paints: the run, and
// its pose about the box of its words.
type posedRun struct {
	id nodeID
	m  scene.Affine
}

// runRange returns the runes of run id's words in tn: from start to end,
// the same for none.
func (tn *textNode) runRange(id nodeID) (start, end int) {
	start, end = -1, -1
	for k, r := range tn.runs {
		if r != id {
			continue
		}
		if start < 0 {
			start = 0
			if k > 0 {
				start = tn.ends[k-1]
			}
		}
		end = tn.ends[k]
	}
	if start < 0 {
		return 0, 0
	}
	return start, end
}

// runPosed reports whether run id of tn may have a pose: its style's, or
// one its transitions show.
func (tn *textNode) runPosed(id nodeID) bool {
	return id != 0 && tn.e.n(id).flags&(flagPosed|flagMoving) != 0
}

// runPose returns the pose of run id of tn laid out as lay from (x, y),
// about the box of its words, and whether it has one.
func (tn *textNode) runPose(id nodeID, lay *text.Layout, x, y float32) (scene.Affine, bool) {
	if !tn.runPosed(id) {
		return scene.Affine{}, false
	}
	start, end := tn.runRange(id)
	if start == end {
		return scene.Affine{}, false
	}
	return tn.e.matrixOf(id, linkBox(lay, Rect{x, y, 0, 0}, 0, 0, start, end, false))
}

// posedRuns returns the runs of tn with a pose, laid out as lay from
// (x, y), in the order of their words, in buf.
func (tn *textNode) posedRuns(buf []posedRun, lay *text.Layout, x, y float32) []posedRun {
	if !tn.composed || tn.e.n(tn.id).flags&flagOverflows == 0 {
		return buf // a posed run reaches out of the text (noteOverflow)
	}
	for k, id := range tn.runs {
		if !tn.runPosed(id) || k > 0 && tn.runs[k-1] == id {
			continue
		}
		if m, ok := tn.runPose(id, lay, x, y); ok {
			buf = append(buf, posedRun{id, m})
		}
	}
	return buf
}

// skips reports whether span k of tn, past its spans for -1, paints in
// another part than the one painting (part).
func (tn *textNode) skips(k int) bool {
	if !tn.parted {
		return false
	}
	var id nodeID
	if k >= 0 && k < len(tn.runs) {
		id = tn.runs[k]
	}
	if tn.part != 0 {
		return id != tn.part
	}
	for _, r := range tn.posed {
		if r.id == id {
			return true
		}
	}
	return false
}

// paintParts paints tn, laid out as l from (x, y), in parts: the words
// of the runs without a pose, then those of each posed run in posed,
// under its pose.
func (tn *textNode) paintParts(p *Painter, l *text.Layout, x, y float32, ts *textStyle) {
	tn.parted, tn.part = true, 0
	defer func() { tn.parted, tn.part, tn.posed = false, 0, tn.posed[:0] }()
	tn.paintAll(p, l, x, y, ts)
	for _, r := range tn.posed {
		tn.part = r.id
		xf, clip := p.xf, p.clip
		p.xf = p.xf.Mul(r.m.Pixels(p.scale))
		p.clip = posedClip(p.clip, r.m)
		tn.paintAll(p, l, x, y, ts)
		p.xf, p.clip = xf, clip
	}
}

// selParts calls fn with the parts of the selection from a to b that
// paint in the part painting: within the posed run's words, or, for the
// rest, outside every posed run's.
func (tn *textNode) selParts(a, b int, fn func(a, b int)) {
	if !tn.parted {
		fn(a, b)
		return
	}
	if tn.part != 0 {
		s, e := tn.runRange(tn.part)
		if s, e = max(a, s), min(b, e); s < e {
			fn(s, e)
		}
		return
	}
	for _, r := range tn.posed {
		s, e := tn.runRange(r.id)
		if s > a {
			fn(a, min(s, b))
		}
		a = max(a, e)
		if a >= b {
			return
		}
	}
	fn(a, b)
}

// posedLinkAt returns the posed run of tn whose words show at (x, y),
// in its box, laid out as lay from (l, t), that the pointer interacts
// with: -1 for none, or the run's first span.
func (tn *textNode) posedLinkAt(lay *text.Layout, l, t, x, y float32) int {
	if !tn.composed || tn.e.n(tn.id).flags&flagOverflows == 0 {
		return -1
	}
	// The last painted over the others first.
	for k := len(tn.runs) - 1; k >= 0; k-- {
		id := tn.runs[k]
		if !tn.runPosed(id) || !tn.active(k) {
			continue
		}
		m, ok := tn.runPose(id, lay, l, t)
		if !ok {
			continue
		}
		inv, ok := m.Inverse()
		if !ok {
			continue // flattened to a line, it shows nothing to hit
		}
		px, py := inv.Point(x, y)
		start := 0
		if k > 0 {
			start = tn.ends[k-1]
		}
		for _, r := range lay.Selection(start, tn.ends[k]) {
			if px >= l+r.X && px < l+r.X+r.W && py >= t+r.Y && py < t+r.Y+r.H {
				return k
			}
		}
	}
	return -1
}

func (ic inlineCode) posed(id nodeID) bool {
	x := ic.e.ext[id]
	if x == nil {
		return false
	}
	tn, ok := x.widget.(*textNode)
	if !ok || !tn.composed {
		return false
	}
	for _, r := range tn.runs {
		if tn.runPosed(r) {
			return true
		}
	}
	return false
}

func (ic inlineCode) posedAt(id nodeID, p Point, r Rect) bool {
	x := ic.e.ext[id]
	if x == nil {
		return false
	}
	tn, ok := x.widget.(*textNode)
	if !ok {
		return false
	}
	lay, l, t := tn.layout()
	return tn.posedLinkAt(lay, l, t, p.X-r.X, p.Y-r.Y) >= 0
}
