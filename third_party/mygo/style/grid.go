package style

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"weak"

	"github.com/egoist/mygo/internal/gridlayout"
)

// Track sizes a column or a row of a grid (Columns and Rows):
// Fixed, Fr or FitContent, and with Min or MinContent a least size.
type Track struct {
	kind TrackKind
	// minContent makes an Fr track no smaller than its items' content.
	minContent bool
	v, min     float32
}

// TrackKind is how a track is sized: as its content (TrackFit), by a
// number of DIPs (TrackFixed) or by a share of the room left (TrackFr).
type TrackKind uint8

// The kinds of tracks.
const (
	TrackFit TrackKind = iota
	TrackFixed
	TrackFr
)

// Fixed is a track of v DIPs.
func Fixed(v float32) Track { return Track{kind: TrackFixed, v: max(v, 0)} }

// Fr is a track taking a share f of the room the other tracks leave, as
// CSS's minmax(0, <f>fr): tracks of Fr(1) share it equally, even where
// their content is wider. Where the grid's size is not set, as the height
// of a grid that grows with its rows, they are as large as their content
// asks, in proportion to f. Min and MinContent give it a least size.
func Fr(f float32) Track { return Track{kind: TrackFr, v: max(f, 0)} }

// FitContent is a track as wide, or as high, as its content, within the
// room there is, as CSS's auto. The rows a grid adds beyond those it sets,
// for its children, fit their content.
func FitContent() Track { return Track{} }

// Min makes the track no smaller than v DIPs, as CSS's minmax(<v>px, …):
// a main pane beside a side column that keeps a readable width, the grid
// overflowing its box rather than squeezing it.
//
//	s.Columns(s.Tracks(s.Fr(1).Min(240), s.Fixed(320)))
//
// An Fr track whose share of the room would be less is sized by its
// minimum, and the other Fr tracks share the rest, as CSS finds the size
// of an fr.
func (t Track) Min(v float32) Track { t.min = max(v, 0); return t }

// MinContent makes an Fr track no smaller than the content of the items in
// it, their min-content widths (or heights, for a row), as CSS's
// minmax(auto, <f>fr), the automatic minimum CSS's plain 1fr has: a
// label's column that takes the room left but never cuts the label. Items
// spanning several tracks widen the MinContent Fr tracks among them, in
// proportion to their shares. Other tracks are unchanged by it.
func (t Track) MinContent() Track { t.minContent = t.kind == TrackFr; return t }

// Spec returns what the track is, for a layout engine: its kind, its size
// (DIPs of a Fixed track, the share of an Fr one), its least size, and
// whether it is no smaller than its content.
func (t Track) Spec() (kind TrackKind, size, min float32, minContent bool) {
	return t.kind, t.v, t.min, t.minContent
}

// TrackList is the columns or the rows of a grid, made with Tracks or
// Repeat: a value that compares as the other values of styles do, the
// same tracks making the same TrackList. The zero
// TrackList is not set.
type TrackList struct{ l *[]Track }

// trackLists holds the lists of tracks in use, by their tracks, so that
// the same tracks make the same TrackList. It holds them weakly: a list
// no style holds any more goes, and its entry with it.
var trackLists struct {
	sync.Mutex
	m map[string]weak.Pointer[[]Track]
}

// Tracks returns the tracks of a grid, its columns or its rows in order:
//
//	s.Columns(s.Tracks(s.Fixed(220), s.Fr(1))) // a sidebar and the rest
func Tracks(tracks ...Track) TrackList {
	gridlayout.Link()
	if len(tracks) == 0 {
		return TrackList{}
	}
	var b strings.Builder
	for _, t := range tracks {
		fmt.Fprintf(&b, "%d,%t,%g,%g;", t.kind, t.minContent, t.v, t.min)
	}
	key := b.String()
	trackLists.Lock()
	defer trackLists.Unlock()
	if l := trackLists.m[key].Value(); l != nil {
		return TrackList{l}
	}
	own := slices.Clone(tracks)
	if trackLists.m == nil {
		trackLists.m = map[string]weak.Pointer[[]Track]{}
	}
	trackLists.m[key] = weak.Make(&own)
	runtime.AddCleanup(&own, forgetTracks, key)
	return TrackList{&own}
}

// forgetTracks removes the entry of a list of tracks gone, unless the
// same tracks were made again since.
func forgetTracks(key string) {
	trackLists.Lock()
	defer trackLists.Unlock()
	if trackLists.m[key].Value() == nil {
		delete(trackLists.m, key)
	}
}

// Repeat returns n tracks t: Repeat(3, Fr(1)) is three columns of equal
// width.
func Repeat(n int, t Track) TrackList {
	tracks := make([]Track, max(n, 0))
	for i := range tracks {
		tracks[i] = t
	}
	return Tracks(tracks...)
}

// Len returns how many tracks there are.
func (l TrackList) Len() int {
	if l.l == nil {
		return 0
	}
	return len(*l.l)
}

// At returns track i.
func (l TrackList) At(i int) Track { return (*l.l)[i] }
