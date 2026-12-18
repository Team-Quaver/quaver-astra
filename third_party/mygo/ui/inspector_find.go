//go:build !mygo_noinspector

package ui

import (
	"fmt"
	"strconv"
	"strings"
)

// The tree's find bar (Cmd+F), its keys beyond the list's (Left and Right
// close and open, as Chrome's), and the copies of what the inspector shows
// as text: an element as markup, its Styles tab, the Performance and
// Issues tabs, for an issue, a chat or an editor.

// inspFind is the state of the tree's find bar.
type inspFind struct {
	open    *Signal[bool]
	query   *Signal[string]
	current *Signal[int]
	count   *Signal[int]
	matches []nodeID
}

// findBar makes the find bar above the tree, which chooses the elements
// whose tag, text, label or key holds what is typed, whatever their case,
// open or closed in the tree.
func (in *inspector) findBar() {
	f := &in.find
	FindBar(f.open, f.query, f.count.Get, f.current)
	Watch(f.query.Get, func(string, string) {
		f.matches = in.findMatches(f.query.Peek())
		f.count.Set(len(f.matches))
		if f.current.Peek() != 0 {
			f.current.Set(0) // which the watch below chooses
		} else {
			in.chooseMatch()
		}
	})
	Watch(f.current.Get, func(int, int) { in.chooseMatch() })
}

// chooseMatch chooses the match the find bar is at.
func (in *inspector) chooseMatch() {
	f := &in.find
	if i := f.current.Peek(); i >= 0 && i < len(f.matches) && in.e.alive(f.matches[i], in.e.n(f.matches[i]).gen) {
		in.choose(f.matches[i])
	}
}

// findMatches returns the elements of the view and its layers whose tag,
// text, label or key holds q, in the tree's order.
func (in *inspector) findMatches(q string) []nodeID {
	if q == "" {
		return nil
	}
	q = strings.ToLower(q)
	e := in.e
	var out []nodeID
	var walk func(id nodeID)
	walk = func(id nodeID) {
		n := e.n(id)
		hit := strings.Contains(strings.ToLower(in.tagOf(id)), q) ||
			n.kind == kindText && strings.Contains(strings.ToLower(e.texts[id]), q)
		if !hit {
			if k := e.namedKey(id); k != nil {
				hit = strings.Contains(strings.ToLower(fmt.Sprint(k)), q)
			}
		}
		if x := e.ext[id]; !hit && x != nil {
			hit = strings.Contains(strings.ToLower(x.label), q)
		}
		if hit {
			out = append(out, id)
		}
		for c := n.first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(e.root)
	for _, l := range e.layers {
		if !in.ours(l) && !l.ghost {
			walk(l.root)
		}
	}
	return out
}

// treeKey takes the tree's keys beyond the list's: Left closes the
// element chosen, else goes to the one around it; Right opens it, else
// goes into it; Cmd+C copies it as markup.
func (in *inspector) treeKey(k KeyEvent) bool {
	id := in.selected()
	if id == 0 {
		return false
	}
	e := in.e
	switch {
	case k.Key == KeyC && k.Mods == Cmd:
		in.copyText(in.elementText(id))
		return true
	case k.Mods != 0 || k.Key != KeyLeft && k.Key != KeyRight:
		return false
	}
	var row inspRow
	found := false
	for _, r := range in.rows.Peek() {
		if r.key == (inspKey{id: id}) {
			row, found = r, true
			break
		}
	}
	if !found {
		return false
	}
	switch {
	case k.Key == KeyLeft && row.kids && row.open:
		in.setOpen(id, false, false)
	case k.Key == KeyLeft:
		for p := e.n(id).parent; p != 0; p = e.n(p).parent {
			if e.n(p).kind != kindGroup || p == e.root {
				in.choose(p)
				break
			}
		}
	case !row.kids:
	case !row.open:
		in.setOpen(id, true, false)
	default:
		if c := e.n(id).first; c != 0 {
			in.choose(c)
		}
	}
	return true
}

// copyText puts s on the clipboard.
func (in *inspector) copyText(s string) {
	if cb := in.e.host.clipboard(); cb != nil {
		cb.WriteText(s)
	}
}

// rowMenu fills the context menu of the tree's row of id, which opening
// chooses, as Chrome does, for its styles to be those copied.
func (in *inspector) rowMenu(m *Menu, id nodeID) {
	in.choose(id)
	m.Item("Copy element").OnClick(func() { in.copyText(in.elementText(id)) })
	m.Item("Copy styles").OnClick(func() {
		if in.selected() == id {
			in.copyText(in.stylesText())
		}
	})
}

// elementText returns id and what is inside it as the tree's markup,
// every element open, each indented by two spaces from the one around it,
// without cutting texts and attributes short.
func (in *inspector) elementText(id nodeID) string {
	e := in.e
	var b strings.Builder
	var write func(id nodeID, depth int)
	write = func(id nodeID, depth int) {
		n := e.n(id)
		name := in.tagOf(id)
		ind := strings.Repeat("  ", depth)
		var attrs strings.Builder
		if k := e.namedKey(id); k != nil {
			fmt.Fprintf(&attrs, " key=%q", fmt.Sprint(k))
		}
		if x := e.ext[id]; x != nil {
			if x.label != "" && n.kind != kindText && !in.labelShown(id, x.label) {
				fmt.Fprintf(&attrs, " label=%q", x.label)
			}
		}
		if n.flags&flagHidden != 0 {
			attrs.WriteString(" hidden")
		}
		switch {
		case n.kind == kindText:
			b.WriteString(ind + "<" + name + attrs.String() + ">" + e.texts[id] + "</" + name + ">\n")
		case n.first == 0:
			b.WriteString(ind + "<" + name + attrs.String() + " />\n")
		case e.n(n.first).next == 0 && e.n(n.first).kind == kindText:
			b.WriteString(ind + "<" + name + attrs.String() + ">" + e.texts[n.first] + "</" + name + ">\n")
		default:
			b.WriteString(ind + "<" + name + attrs.String() + ">\n")
			for c := n.first; c != 0; c = e.n(c).next {
				write(c, depth+1)
			}
			b.WriteString(ind + "</" + name + ">\n")
		}
	}
	write(id, 0)
	return strings.TrimSuffix(b.String(), "\n")
}

// stylesText returns the Styles tab of the element chosen as text: its
// tag and where it was made, its style and its states' as Go, fields the
// inspector turned off as comments, then what it inherits, its box and
// its properties.
func (in *inspector) stylesText() string {
	d := &in.details
	if d.id == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("// " + d.tag)
	if d.source != "" {
		b.WriteString(" (" + shortSource(d.source) + ")")
	}
	b.WriteByte('\n')
	// The attributes of the element's style, and of each state's, one a
	// line; those the Styles tab turned off commented out.
	rule := func(title string, decls []inspDecl) {
		b.WriteString(title + "(\n")
		for _, x := range decls {
			if x.off {
				b.WriteString("\t// " + attrCall(x.name, x.value) + ",\n")
			} else {
				b.WriteString("\t" + attrCall(x.name, x.value) + ",\n")
			}
		}
		b.WriteString(")\n")
	}
	rule(valuePkg+"Of", d.own)
	for _, s := range d.subs {
		rule(valuePkg+subStyleNames[s.sub], s.decls)
	}
	if len(d.inherited) > 0 {
		b.WriteString("// Inherited\n")
		for _, x := range d.inherited {
			b.WriteString("// " + x.name + ": " + x.value + " from " + x.inherited + "\n")
		}
	}
	if d.box != (Rect{}) {
		fmt.Fprintf(&b, "// Box: %s × %s at %s, %s\n", fmtNum(d.box.W), fmtNum(d.box.H), fmtNum(d.box.X), fmtNum(d.box.Y))
	}
	for _, p := range d.props {
		b.WriteString("// " + p + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// perfText returns the Performance tab as text: the counts of the last
// frame, their average and most, in columns.
func (in *inspector) perfText() string {
	frames := in.recent()
	if len(frames) == 0 {
		return "No frame of the view yet."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d frames of the view\n", in.frames)
	fmt.Fprintf(&b, "%-14s %8s %8s %8s\n", "", "Last", "Average", "Most")
	last := frames[len(frames)-1]
	for _, k := range inspCounters {
		sum, most := 0, 0
		for i := range frames {
			v := k.get(&frames[i])
			sum += v
			most = max(most, v)
		}
		fmt.Fprintf(&b, "%-14s %8s %8s %8s\n", k.name, strconv.Itoa(k.get(&last)), fmtNum(float32(sum)/float32(len(frames))), strconv.Itoa(most))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// issuesText returns the Issues tab as text, an issue a line.
func (in *inspector) issuesText() string {
	issues := in.issues.Peek()
	if len(issues) == 0 {
		return "No issues."
	}
	return strings.Join(issues, "\n")
}
