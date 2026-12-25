package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// routerSnapshot is the persistent navigation state, separate from view,
// element, focus and animation state. Include forward history and the cursor
// so saving after Back does not change what Forward does after relaunch.
type routerSnapshot struct {
	Version int      `json:"version"`
	Entries []string `json:"entries"`
	Index   int      `json:"index"`
}

// MarshalJSON saves the full history and current index so a Router can be
// persisted across launches without manual history replay. View state and
// configuration are not serialized. Call on the UI thread, as with the other
// Router methods.
func (r *Router) MarshalJSON() ([]byte, error) {
	if r == nil {
		return []byte("null"), nil
	}
	r.track()
	r.current()
	s := routerSnapshot{Version: 1, Index: r.at, Entries: make([]string, len(r.entries))}
	for i, e := range r.entries {
		s.Entries[i] = e.loc
	}
	return json.Marshal(s)
}

// UnmarshalJSON restores navigation atomically, including forward history.
// A fresh Router uses NewRouter's defaults; an initialized Router keeps its
// configuration and window attachment. Editing and scroll values should be
// persisted separately. Legacy arrays from History() are also accepted, with
// the last location current. Invalid snapshots leave the Router unchanged.
// Shared layouts are rediscovered by Route.View on the first build, including
// for older snapshots; no layout registry or persisted element state is needed.
func (r *Router) UnmarshalJSON(data []byte) error {
	var s routerSnapshot
	if data = bytes.TrimSpace(data); len(data) > 0 && data[0] == '[' {
		if err := json.Unmarshal(data, &s.Entries); err != nil {
			return err
		}
		s.Version, s.Index = 1, len(s.Entries)-1
	} else if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s.Version != 1 {
		return fmt.Errorf("ui: unsupported router state version %d", s.Version)
	}
	if len(s.Entries) == 0 || len(s.Entries) > maxHistory || s.Index < 0 || s.Index >= len(s.Entries) {
		return fmt.Errorf("ui: invalid router history length %d or index %d", len(s.Entries), s.Index)
	}
	// Keep the router's configuration and attached views, but rebuild the
	// history in a separate slice so a failed restore cannot mutate it.
	next := *r
	next.entries = make([]*routeEntry, 0, len(s.Entries))
	next.at, next.step = 0, 0
	for _, location := range s.Entries {
		u, err := url.Parse(location)
		if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" || u.Fragment != "" || !strings.HasPrefix(location, "/") {
			return fmt.Errorf("ui: invalid router location %q", location)
		}
		loc, p, ok := next.resolve(location)
		if !ok || loc != location {
			return fmt.Errorf("ui: non-canonical router location %q", location)
		}
		e := &routeEntry{loc: loc, restoring: true}
		if len(next.entries) > 0 {
			e.pages, _ = next.shared(next.entries[len(next.entries)-1], p)
		}
		next.pageAt(e, 0)
		next.entries = append(next.entries, e)
	}
	next.at = s.Index
	*r = next
	r.changed()
	if h := getBrowserHistory(); h != nil {
		h.moved(r)
	}
	return nil
}

// restoreSharing reconstructs page identities from the views the app builds,
// so older location-only snapshots retain the same shared layouts as Push.
// A nonnegative layout is the path prefix consumed by Route.View; -1 shares
// only an identical full path (query changes). History branches remain
// separate: sharing stops at a different prefix or enclosing page identity.
func (r *Router) restoreSharing(e *routeEntry, level, layout int) {
	at := slices.Index(r.entries, e)
	if at < 0 {
		return // the restore loop has not inserted this entry yet
	}
	path := escapedPathOf(e.loc)
	parts := pathParts(path)
	if layout >= 0 && len(e.pages) > level {
		if r.layouts == nil {
			r.layouts = map[uint64]int{}
		}
		r.layouts[e.pages[level]] = layout
	}
	matches := func(n *routeEntry) bool {
		if level > 0 && (len(n.pages) < level || n.pages[level-1] != e.pages[level-1]) {
			return false
		}
		other := escapedPathOf(n.loc)
		if layout < 0 {
			return other == path
		}
		nparts := pathParts(other)
		return layout <= len(nparts) && slices.Equal(parts[:layout], nparts[:layout])
	}
	// When matching query variants (layout < 0), adopt any authoritative
	// already-built neighbor first so both directions receive the same page id.
	if layout < 0 {
	findBuilt:
		for _, step := range []int{-1, 1} {
			for i := at + step; i >= 0 && i < len(r.entries); i += step {
				n := r.entries[i]
				if !matches(n) {
					break
				}
				if !n.restoring && len(n.pages) > level {
					e.pages[level] = n.pages[level]
					break findBuilt
				}
			}
		}
	}
	for _, step := range []int{-1, 1} {
		for i := at + step; i >= 0 && i < len(r.entries); i += step {
			n := r.entries[i]
			if !matches(n) {
				break
			}
			if !n.restoring {
				// Already-built state is authoritative; a distinct built layout
				// must not be overwritten.
				if len(n.pages) <= level || n.pages[level] != e.pages[level] {
					break
				}
				continue
			}
			if len(n.pages) > level && n.pages[level] != e.pages[level] {
				n.pages = n.pages[:level]
			}
			if len(n.pages) == level {
				n.pages = append(n.pages, e.pages[level])
			}
		}
	}
}
