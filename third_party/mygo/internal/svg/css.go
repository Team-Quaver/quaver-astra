package svg

import (
	"maps"
	"math"
	"slices"
	"strings"
)

// maxRules bounds the rules of a document's style sheets.
const maxRules = 4096

// report collects what a document has that is not drawn, as Unsupported
// lists it.
type report struct{ items []string }

func (r *report) add(item string) {
	if r != nil && !slices.Contains(r.items, item) && len(r.items) < 256 {
		r.items = append(r.items, item)
	}
}

// Media a rule applies in: the light color scheme, the dark one, or both.
const (
	mediaLight uint8 = 1 << iota
	mediaDark
	mediaAll = mediaLight | mediaDark
)

// sheet is the rules of a document's style sheets.
type sheet struct {
	rules     []rule
	keyframes []keyframe
	// scheme is true when a rule depends on prefers-color-scheme.
	scheme bool
}

// keyframe holds the start and end declarations of an @keyframes rule.
type keyframe struct {
	name     string
	from, to []decl
	media    uint8
}

// parseSheets parses the style sheets of a document.
func parseSheets(root *elem, rep *report) *sheet {
	sh := &sheet{}
	walk(root, func(e *elem) {
		if t := e.attr("type"); e.name == "style" && (t == "" || t == "text/css") {
			sh.parse(e.text, mediaAll, rep)
		}
	})
	sh.rules = sh.rules[:min(len(sh.rules), maxRules)]
	return sh
}

// cascade gives every element the declarations of its properties, and
// its custom properties, in the dark color scheme or the light one.
func cascade(root *elem, sh *sheet, dark bool, rep *report) {
	want := mediaLight
	if dark {
		want = mediaDark
	}
	// Rules are filed under the id, first class or type of the element
	// they select, so that an element is matched against the rules it
	// may match only.
	var byID, byClass, byTag map[string][]int
	var anyElem []int
	for i := range sh.rules {
		r := &sh.rules[i]
		if r.media&want == 0 {
			continue
		}
		switch s := r.sel.subject(); {
		case s.id != "":
			if byID == nil {
				byID = map[string][]int{}
			}
			byID[s.id] = append(byID[s.id], i)
		case len(s.classes) > 0:
			if byClass == nil {
				byClass = map[string][]int{}
			}
			byClass[s.classes[0]] = append(byClass[s.classes[0]], i)
		case s.tag != "":
			if byTag == nil {
				byTag = map[string][]int{}
			}
			byTag[s.tag] = append(byTag[s.tag], i)
		default:
			anyElem = append(anyElem, i)
		}
	}
	hasRules := len(anyElem) > 0 || len(byTag) > 0 || len(byID) > 0 || len(byClass) > 0
	var kfByName map[string]*keyframe
	for i := range sh.keyframes {
		kf := &sh.keyframes[i]
		if kf.media&want == 0 {
			continue
		}
		if kfByName == nil {
			kfByName = map[string]*keyframe{}
		}
		kfByName[kf.name] = kf
	}
	var matched []int
	var decls []decl
	walk(root, func(e *elem) {
		e.props = nil
		e.vars = nil
		if e.parent != nil {
			e.vars = e.parent.vars
		}
		if e.name == "#text" {
			return
		}
		// Attributes, the marker shorthand before the properties it sets.
		decls = decls[:0]
		if v, ok := e.lookupAttr("marker"); ok {
			decls = append(decls, decl{"marker", strings.TrimSpace(v)})
		}
		for _, a := range e.attrs {
			if properties[a.name] && a.name != "marker" {
				decls = append(decls, decl{a.name, strings.TrimSpace(a.value)})
			} else if unsupportedProps[a.name] {
				reportProp(a.name, a.value, rep)
			}
		}
		if hasRules {
			matched = matched[:0]
			match := func(candidates []int) {
				for _, i := range candidates {
					if sh.rules[i].sel.match(e) {
						matched = append(matched, i)
					}
				}
			}
			match(anyElem)
			match(byTag[e.name])
			if id := e.attr("id"); id != "" {
				match(byID[id])
			}
			if cls := e.attr("class"); cls != "" {
				for c := range strings.FieldsSeq(cls) {
					match(byClass[c])
				}
			}
			if len(matched) > 1 {
				// By specificity, then in order.
				slices.SortFunc(matched, func(a, b int) int {
					if d := sh.rules[a].sel.spec - sh.rules[b].sel.spec; d != 0 {
						return d
					}
					return a - b
				})
				matched = slices.Compact(matched)
			}
			for _, i := range matched {
				decls = append(decls, sh.rules[i].decls...)
			}
		}
		if s, ok := e.lookupAttr("style"); ok {
			decls = append(decls, parseDecls(s, rep)...)
		}
		e.vars = customProps(e.vars, decls)
		if kfDecls := finalKeyframeDecls(decls, e.vars, kfByName, rep); len(kfDecls) > 0 {
			decls = append(decls, kfDecls...)
			e.vars = customProps(e.vars, decls)
		}
		for i, d := range decls {
			if strings.HasPrefix(d.name, "--") || isAnimationProp(d.name) {
				continue
			}
			if strings.Contains(d.value, "var(") {
				v, ok := substitute(d.value, e.vars, 0)
				if !ok {
					// Invalid at computed-value time: as if unset.
					v = "unset"
				}
				d.value = strings.TrimSpace(v)
			}
			if e.props == nil {
				e.props = make([]decl, 0, len(decls)-i)
			}
			e.props = append(e.props, d)
		}
	})
}

// customProps returns the custom properties of an element that inherits
// inherited and declares those of decls.
func customProps(inherited map[string]string, decls []decl) map[string]string {
	var own map[string]string
	for _, d := range decls {
		if strings.HasPrefix(d.name, "--") {
			if own == nil {
				own = map[string]string{}
			}
			own[d.name] = d.value
		}
	}
	if own == nil {
		return inherited
	}
	raw := make(map[string]string, len(inherited)+len(own))
	maps.Copy(raw, inherited)
	maps.Copy(raw, own)
	// The element's own values may refer to each other: each is
	// substituted in full, and one that cannot be is left out, as CSS's
	// guaranteed-invalid value.
	vars := make(map[string]string, len(raw))
	for k, v := range raw {
		if _, mine := own[k]; !mine {
			vars[k] = v
			continue
		}
		if s, ok := substitute(v, raw, 0); ok {
			vars[k] = s
		}
	}
	return vars
}

// Limits on substituting custom properties: how deep var() functions
// nest, and how long a value they make may grow.
const (
	maxVarDepth = 32
	maxVarLen   = 1 << 14
)

// substitute replaces the var() functions of v with the custom
// properties of vars, or their fallbacks: ok is false when one names a
// property that is not there and has no fallback.
func substitute(v string, vars map[string]string, depth int) (string, bool) {
	if depth > maxVarDepth {
		return "", false
	}
	var b strings.Builder
	for {
		i := strings.Index(v, "var(")
		if i < 0 {
			b.WriteString(v)
			break
		}
		b.WriteString(v[:i])
		end := closeParen(v, i+3)
		if end < 0 {
			return "", false
		}
		args := v[i+4 : end]
		name, fallback, hasFallback := strings.Cut(args, ",")
		name = strings.TrimSpace(name)
		var sub string
		ok := false
		if val, found := vars[name]; found {
			sub, ok = substitute(val, vars, depth+1)
		}
		if !ok && hasFallback {
			sub, ok = substitute(strings.TrimSpace(fallback), vars, depth+1)
		}
		if !ok {
			return "", false
		}
		b.WriteString(sub)
		if b.Len() > maxVarLen {
			return "", false
		}
		v = v[end+1:]
	}
	return b.String(), true
}

// closeParen returns the index of the parenthesis closing the one at
// s[open], or -1.
func closeParen(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// rule is a rule of a style sheet with a single selector, which applies
// in media.
type rule struct {
	sel   selector
	decls []decl
	media uint8
}

// compound is a compound selector: a type, an id, classes and :root, any
// of which may be missing.
type compound struct {
	tag     string
	id      string
	classes []string
	root    bool
}

// selector is compound selectors joined by descendant and child
// combinators. Style sheets with other combinators, pseudo-classes but
// :root or attribute selectors are not matched.
type selector struct {
	parts []compound // the subject last
	// child[i] is true when parts[i+1] is a child of parts[i], rather
	// than a descendant.
	child []bool
	spec  int // specificity
}

func (s *selector) subject() *compound { return &s.parts[len(s.parts)-1] }

func (c *compound) match(e *elem) bool {
	if c.tag != "" && c.tag != e.name || c.id != "" && e.attr("id") != c.id || c.root && e.parent != nil {
		return false
	}
	if len(c.classes) > 0 {
		have := strings.Fields(e.attr("class"))
		for _, cl := range c.classes {
			if !slices.Contains(have, cl) {
				return false
			}
		}
	}
	return true
}

func (s *selector) match(e *elem) bool {
	n := len(s.parts)
	if !s.parts[n-1].match(e) {
		return false
	}
	if n == 1 {
		return true
	}
	// The parts before the subject match e's ancestors, each at its own
	// element. Going up from e, reach[j] is whether the parts from k on
	// match with parts[k] at chain[j], the j-th element up. Dynamic
	// programming keeps this parts times depth, where backtracking over
	// the choices of ancestors is exponential in both; it asks a part
	// only where the parts below it reach, and stops at the first match.
	depth := 0
	for p := e; p != nil; p = p.parent {
		depth++
	}
	if n > depth {
		return false // every part needs its own element
	}
	// Most documents are shallow: their chains fit on the stack.
	var chainBuf [32]*elem
	var reachBuf, nextBuf [32]bool
	chain, reach, next := chainBuf[:0], reachBuf[:0], nextBuf[:0]
	if depth > len(chainBuf) {
		chain, reach, next = make([]*elem, 0, depth), make([]bool, 0, depth), make([]bool, 0, depth)
	}
	chain, reach, next = chain[:depth], reach[:depth], next[:depth]
	j := 0
	for p := e; p != nil; p = p.parent {
		chain[j] = p
		j++
	}
	reach[0] = true
	for k := n - 2; k >= 0; k-- {
		clear(next)
		found, below := false, false
		// parts[k] needs an element for each part above it.
		for j := 1; j < depth-k; j++ {
			ok := reach[j-1]
			if !s.child[k] {
				below = below || ok
				ok = below
			}
			if ok && s.parts[k].match(chain[j]) {
				if k == 0 {
					return true
				}
				next[j], found = true, true
			}
		}
		if !found {
			return false
		}
		reach, next = next, reach
	}
	return false
}

// parse adds the rules of a style sheet, in media.
func (sh *sheet) parse(s string, media uint8, rep *report) {
	for {
		s = strings.TrimSpace(s)
		switch {
		case s == "":
			return
		case strings.HasPrefix(s, "/*"):
			end := strings.Index(s[2:], "*/")
			if end < 0 {
				return
			}
			s = s[end+4:]
			continue
		case strings.HasPrefix(s, "<!--"):
			s = s[4:]
			continue
		case strings.HasPrefix(s, "-->"):
			s = s[3:]
			continue
		case s[0] == '@':
			// An at-rule ends at a semicolon or with its block.
			i := strings.IndexAny(s, ";{")
			if i < 0 {
				return
			}
			name := strings.ToLower(s[1:nameEnd(s, 1)])
			if s[i] == ';' {
				if name == "import" {
					rep.add("@import")
				}
				s = s[i+1:]
				continue
			}
			end := blockEnd(s, i)
			switch name {
			case "media":
				if m := sh.media(stripComments(s[len("@media"):i]), rep); m&media != 0 {
					sh.parse(strings.TrimSuffix(s[i+1:end], "}"), m&media, rep)
				}
			case "keyframes", "-webkit-keyframes":
				kfName := strings.Trim(strings.TrimSpace(stripComments(s[1+len(name):i])), `"'`)
				if kfName != "" && len(sh.keyframes) < maxRules {
					sh.parseKeyframes(kfName, strings.TrimSuffix(s[i+1:end], "}"), media, rep)
				}
			case "font-face", "supports", "layer", "container", "property":
				rep.add("@" + name)
			}
			s = s[end:]
			continue
		}
		open := strings.IndexByte(s, '{')
		if open < 0 {
			return
		}
		end := blockEnd(s, open)
		body := strings.TrimSuffix(s[open+1:end], "}")
		decls := parseDecls(stripComments(body), rep)
		for part := range strings.SplitSeq(stripComments(s[:open]), ",") {
			part = strings.TrimSpace(part)
			if sel, ok := parseSelector(part); ok {
				sh.rules = append(sh.rules, rule{sel, decls, media})
			} else if part != "" && !dynamic(part) {
				rep.add("selector " + part)
			}
		}
		s = s[end:]
	}
}

// media evaluates a media query list: the media of mediaAll in which it
// is true. Media types but all and screen, and features but
// prefers-color-scheme, are false.
func (sh *sheet) media(q string, rep *report) uint8 {
	var out uint8
	for query := range strings.SplitSeq(q, ",") {
		m := mediaAll
		f := strings.Fields(strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(query, "(", " ( "), ")", " ) ")))
		not := len(f) > 0 && f[0] == "not"
		if len(f) > 0 && (f[0] == "not" || f[0] == "only") {
			f = f[1:]
		}
		for i := 0; i < len(f); i++ {
			switch t := f[i]; t {
			case "and":
			case "all", "screen":
			case "(":
				end := slices.Index(f[i:], ")")
				if end < 0 {
					return 0
				}
				feature := strings.Join(f[i+1:i+end], "")
				i += end
				switch feature {
				case "prefers-color-scheme:dark":
					m &= mediaDark
					sh.scheme = true
				case "prefers-color-scheme:light":
					m &= mediaLight
					sh.scheme = true
				default:
					rep.add("@media (" + strings.Join(f[i-end+1:i], " ") + ")")
					m = 0
				}
			default:
				m = 0 // print, and media types MyGo does not know
			}
		}
		if not {
			m = mediaAll &^ m
		}
		out |= m
	}
	return out
}

// dynamic reports whether a selector selects by a state that a picture
// does not have, as :hover, which leaving out draws right.
func dynamic(sel string) bool {
	for _, p := range []string{":hover", ":active", ":focus", ":visited", ":target"} {
		if strings.Contains(sel, p) {
			return true
		}
	}
	return false
}

// blockEnd returns the index after the block opening at s[open].
func blockEnd(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return len(s)
}

func stripComments(s string) string {
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i+2:], "*/")
		if j < 0 {
			return s[:i]
		}
		s = s[:i] + " " + s[i+2+j+2:]
	}
}

func isNameChar(c byte) bool {
	return c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func nameEnd(s string, i int) int {
	for i < len(s) && isNameChar(s[i]) {
		i++
	}
	return i
}

// parseSelector parses compound selectors joined by white space and >.
func parseSelector(s string) (selector, bool) {
	var sel selector
	s = strings.ReplaceAll(s, ">", " > ")
	child := false
	for f := range strings.FieldsSeq(s) {
		if f == ">" {
			if len(sel.parts) == 0 || child {
				return selector{}, false
			}
			child = true
			continue
		}
		c, spec, ok := parseCompound(f)
		if !ok {
			return selector{}, false
		}
		if len(sel.parts) > 0 {
			sel.child = append(sel.child, child)
		}
		child = false
		sel.parts = append(sel.parts, c)
		sel.spec += spec
	}
	if len(sel.parts) == 0 || child {
		return selector{}, false
	}
	return sel, true
}

// parseCompound parses a compound selector, and returns its specificity.
func parseCompound(s string) (compound, int, bool) {
	var c compound
	spec := 0
	i := 0
	if s[0] == '*' {
		i = 1
	} else if isNameChar(s[0]) {
		i = nameEnd(s, 0)
		c.tag = s[:i]
		spec++
	}
	for i < len(s) {
		ch := s[i]
		j := nameEnd(s, i+1)
		if j == i+1 {
			return compound{}, 0, false
		}
		switch ch {
		case '.':
			c.classes = append(c.classes, s[i+1:j])
			spec += 100
		case '#':
			c.id = s[i+1 : j]
			spec += 10000
		case ':':
			if strings.ToLower(s[i+1:j]) != "root" {
				return compound{}, 0, false
			}
			c.root = true
			spec += 100
		default:
			return compound{}, 0, false
		}
		i = j
	}
	return c, spec, true
}

// parseDecls parses declarations, such as those of a style attribute: of
// the properties MyGo draws, and custom ones.
func parseDecls(s string, rep *report) []decl {
	var out []decl
	for _, part := range splitDecls(s) {
		name, value, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		if i := indexImportant(value); i >= 0 {
			value = strings.TrimSpace(value[:i])
		}
		if strings.HasPrefix(name, "--") {
			out = append(out, decl{name, value})
			continue
		}
		name = strings.ToLower(name)
		if rest, ok := strings.CutPrefix(name, "-webkit-"); ok && isAnimationProp(rest) {
			name = rest
		}
		switch {
		case (properties[name] || isAnimationProp(name)) && value != "":
			out = append(out, decl{name, value})
		case unsupportedProps[name]:
			reportProp(name, value, rep)
		}
	}
	return out
}

// indexImportant returns the byte offset of ASCII case-insensitive "!important"
// in s without altering UTF-8 byte offsets.
func indexImportant(s string) int {
	const target = "!important"
	for i := 0; i+len(target) <= len(s); i++ {
		if s[i] != '!' {
			continue
		}
		match := true
		for j := 1; j < len(target); j++ {
			c := s[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != target[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// splitDecls splits declarations at the semicolons outside parentheses,
// which data URLs have in them.
func splitDecls(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := range len(s) {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth = max(depth-1, 0)
		case ';':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// unsupportedProps are the properties that change what a document looks
// like that MyGo does not draw.
var unsupportedProps = map[string]bool{
	"filter": true, "mix-blend-mode": true, "vector-effect": true,
	"text-decoration": true, "word-spacing": true, "writing-mode": true, "baseline-shift": true,
	"font-variant": true, "font-stretch": true, "textLength": true, "lengthAdjust": true,
}

// reportProp reports a property MyGo does not draw, unless its value is
// one that changes nothing.
func reportProp(name, value string, rep *report) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "none", "normal", "auto", "0", "baseline", "horizontal-tb", "lr", "lr-tb", "initial", "inherit", "unset":
		return
	}
	rep.add(name)
}

func isAnimationProp(name string) bool {
	switch name {
	case "animation", "animation-name", "animation-fill-mode", "animation-iteration-count", "animation-direction", "animation-play-state":
		return true
	}
	return false
}

// parseKeyframes parses the body of an @keyframes rule, keeping its start
// (from / 0%) and end (to / 100%) declarations for static resting-state
// rendering of forwards / both animations.
func (sh *sheet) parseKeyframes(name, s string, media uint8, rep *report) {
	kf := keyframe{name: name, media: media}
	for {
		s = strings.TrimSpace(s)
		if s == "" {
			break
		}
		if strings.HasPrefix(s, "/*") {
			end := strings.Index(s[2:], "*/")
			if end < 0 {
				break
			}
			s = s[end+4:]
			continue
		}
		open := strings.IndexByte(s, '{')
		if open < 0 {
			break
		}
		end := blockEnd(s, open)
		body := strings.TrimSuffix(s[open+1:end], "}")
		var isFrom, isTo bool
		for stop := range strings.SplitSeq(stripComments(s[:open]), ",") {
			switch p := strings.ToLower(strings.TrimSpace(stop)); p {
			case "from":
				isFrom = true
			case "to":
				isTo = true
			default:
				if before, ok := strings.CutSuffix(p, "%"); ok {
					if n, ok := parseNumber(before); ok {
						if n == 0 {
							isFrom = true
						} else if n == 100 {
							isTo = true
						}
					}
				}
			}
		}
		if isFrom || isTo {
			decls := parseDecls(stripComments(body), rep)
			if isFrom {
				kf.from = append(kf.from, decls...)
			}
			if isTo {
				kf.to = append(kf.to, decls...)
			}
		}
		s = s[end:]
	}
	sh.keyframes = append(sh.keyframes, kf)
}

type animSpec struct {
	name     string
	fill     string
	dir      string
	count    float64
	infinite bool
	paused   bool
}

// finalKeyframeDecls resolves an element's animation declarations and returns
// the resting-state declarations of any finite forwards/both animations (or
// start-state declarations when paused with backwards/both).
// Animations that cannot settle to a static end frame (such as infinite loops
// or animations without forwards/both) are reported as "@keyframes".
func finalKeyframeDecls(decls []decl, vars map[string]string, kfByName map[string]*keyframe, rep *report) []decl {
	hasAnim := false
	for _, d := range decls {
		if isAnimationProp(d.name) {
			hasAnim = true
			break
		}
	}
	if !hasAnim {
		return nil
	}
	var anims []animSpec
	var fillOv, dirOv, countOv, stateOv []string
	applyFill := func(vals []string) {
		for i := range anims {
			anims[i].fill = strings.ToLower(strings.TrimSpace(vals[i%len(vals)]))
		}
	}
	applyDir := func(vals []string) {
		for i := range anims {
			anims[i].dir = strings.ToLower(strings.TrimSpace(vals[i%len(vals)]))
		}
	}
	applyCount := func(vals []string) {
		for i := range anims {
			v := strings.ToLower(strings.TrimSpace(vals[i%len(vals)]))
			if v == "infinite" {
				anims[i].infinite = true
			} else if n, ok := parseNumber(v); ok && n >= 0 {
				anims[i].infinite, anims[i].count = false, n
			}
		}
	}
	applyState := func(vals []string) {
		for i := range anims {
			v := strings.ToLower(strings.TrimSpace(vals[i%len(vals)]))
			if v == "paused" || v == "running" {
				anims[i].paused = v == "paused"
			}
		}
	}
	for _, d := range decls {
		if !isAnimationProp(d.name) {
			continue
		}
		v := d.value
		if strings.Contains(v, "var(") {
			sub, ok := substitute(v, vars, 0)
			if !ok {
				continue
			}
			v = strings.TrimSpace(sub)
		}
		if lv := strings.ToLower(v); lv == "initial" || lv == "unset" {
			switch d.name {
			case "animation":
				anims, fillOv, dirOv, countOv, stateOv = anims[:0], nil, nil, nil, nil
			case "animation-name":
				anims = anims[:0]
			case "animation-fill-mode":
				fillOv = nil
				for i := range anims {
					anims[i].fill = "none"
				}
			case "animation-direction":
				dirOv = nil
				for i := range anims {
					anims[i].dir = "normal"
				}
			case "animation-iteration-count":
				countOv = nil
				for i := range anims {
					anims[i].infinite, anims[i].count = false, 1
				}
			case "animation-play-state":
				stateOv = nil
				for i := range anims {
					anims[i].paused = false
				}
			}
			continue
		}
		switch d.name {
		case "animation":
			anims = anims[:0]
			fillOv, dirOv, countOv, stateOv = nil, nil, nil, nil
			for _, item := range splitTopLevelComma(v) {
				anims = append(anims, parseAnimShorthand(item))
			}
		case "animation-name":
			names := splitTopLevelComma(v)
			next := make([]animSpec, len(names))
			for i, raw := range names {
				spec := animSpec{fill: "none", dir: "normal", count: 1}
				if i < len(anims) {
					spec = anims[i]
				}
				spec.name = strings.Trim(strings.TrimSpace(raw), `"'`)
				next[i] = spec
			}
			anims = next
			if len(fillOv) > 0 {
				applyFill(fillOv)
			}
			if len(dirOv) > 0 {
				applyDir(dirOv)
			}
			if len(countOv) > 0 {
				applyCount(countOv)
			}
			if len(stateOv) > 0 {
				applyState(stateOv)
			}
		case "animation-fill-mode":
			fillOv = splitTopLevelComma(v)
			if len(fillOv) > 0 {
				applyFill(fillOv)
			}
		case "animation-direction":
			dirOv = splitTopLevelComma(v)
			if len(dirOv) > 0 {
				applyDir(dirOv)
			}
		case "animation-iteration-count":
			countOv = splitTopLevelComma(v)
			if len(countOv) > 0 {
				applyCount(countOv)
			}
		case "animation-play-state":
			stateOv = splitTopLevelComma(v)
			if len(stateOv) > 0 {
				applyState(stateOv)
			}
		}
	}
	var out []decl
	for _, a := range anims {
		if a.name == "" || strings.EqualFold(a.name, "none") {
			continue
		}
		kf := kfByName[a.name]
		if kf == nil {
			rep.add("@keyframes")
			continue
		}
		if a.paused {
			if a.fill == "backwards" || a.fill == "both" {
				if a.dir == "reverse" || a.dir == "alternate-reverse" {
					out = append(out, kf.to...)
				} else {
					out = append(out, kf.from...)
				}
			} else {
				rep.add("@keyframes")
			}
			continue
		}
		if a.infinite || (a.fill != "forwards" && a.fill != "both") {
			rep.add("@keyframes")
			continue
		}
		if a.count <= 0 {
			continue
		}
		if a.count != math.Trunc(a.count) {
			rep.add("@keyframes")
			continue
		}
		useFrom := false
		even := math.Mod(a.count, 2) == 0
		switch a.dir {
		case "reverse":
			useFrom = true
		case "alternate":
			useFrom = even
		case "alternate-reverse":
			useFrom = !even
		}
		if useFrom {
			out = append(out, kf.from...)
		} else {
			out = append(out, kf.to...)
		}
	}
	return out
}

func parseAnimShorthand(s string) animSpec {
	a := animSpec{fill: "none", dir: "normal", count: 1}
	seenFill, seenDir, seenCount, seenState := false, false, false, false
	for _, tok := range splitTopLevelSpace(s) {
		lt := strings.ToLower(tok)
		if isCSSTime(lt) {
			continue
		}
		switch lt {
		case "ease", "linear", "ease-in", "ease-out", "ease-in-out", "step-start", "step-end":
			continue
		case "running", "paused":
			if !seenState {
				a.paused, seenState = lt == "paused", true
				continue
			}
		case "forwards", "backwards", "both":
			if !seenFill {
				a.fill, seenFill = lt, true
				continue
			}
		case "reverse", "alternate", "alternate-reverse":
			if !seenDir {
				a.dir, seenDir = lt, true
				continue
			}
		case "normal":
			if !seenDir {
				a.dir, seenDir = lt, true
				continue
			}
		case "none":
			if !seenFill {
				a.fill, seenFill = lt, true
			}
			continue
		case "infinite":
			if !seenCount {
				a.infinite, seenCount = true, true
				continue
			}
		}
		if strings.ContainsRune(lt, '(') {
			continue // cubic-bezier(...), steps(...), linear(...)
		}
		if !seenCount {
			if n, ok := parseNumber(lt); ok && n >= 0 {
				a.count, seenCount = n, true
				continue
			}
		}
		if a.name == "" {
			a.name = strings.Trim(tok, `"'`)
		}
	}
	return a
}

func isCSSTime(s string) bool {
	if num, ok := strings.CutSuffix(s, "ms"); ok {
		_, ok = parseNumber(num)
		return ok
	}
	if num, ok := strings.CutSuffix(s, "s"); ok {
		_, ok = parseNumber(num)
		return ok
	}
	return false
}

func splitTopLevelComma(s string) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := range len(s) {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '(':
			depth++
		case ')':
			depth = max(depth-1, 0)
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

func splitTopLevelSpace(s string) []string {
	var out []string
	depth, start := 0, -1
	var quote byte
	for i := range len(s) {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			if start < 0 {
				start = i
			}
			quote = c
		case '(':
			if start < 0 {
				start = i
			}
			depth++
		case ')':
			depth = max(depth-1, 0)
		case ' ', '\t', '\n', '\r', '\f':
			if depth == 0 && start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		default:
			if start < 0 {
				start = i
			}
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}
