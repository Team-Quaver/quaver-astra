//go:build !mygo_noinspector

package ui

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/internal/gamut"
	"github.com/egoist/mygo/style"
)

// The values of a Style's fields as the inspector writes them, in Go, and
// reads them back as they are typed into its Styles tab. Everything that
// names the package of the values is here: they are written qualified by
// valuePkg (lengths, colors, alignments, the palette's tokens…), package
// style as apps import it, and the attributes of package ui by stylePkg
// (ui.TextStroke, ui.Animate…). The parser takes
// either qualifier.

const (
	// stylePkg qualifies ui's attributes; valuePkg style's attributes and
	// values.
	stylePkg = "ui."
	valuePkg = "s."
)

// valueQualifiers are the package names typed values may start with.
var valueQualifiers = []string{"ui", "style", "s"}

// fmtNum formats a number: whole, or with up to 2 decimals.
func fmtNum(v float32) string {
	if v == float32(math.Round(float64(v))) {
		return strconv.Itoa(int(v))
	}
	s := strconv.FormatFloat(float64(v), 'f', 2, 32)
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}

func fmtLength(l style.Length) string {
	switch {
	case l == style.Fill:
		return valuePkg + "Fill"
	case l == style.Auto:
		return valuePkg + "Auto"
	case l == style.MinContent:
		return valuePkg + "MinContent"
	case l == style.MaxContent:
		return valuePkg + "MaxContent"
	case l == style.Fit:
		return valuePkg + "Fit"
	case l == style.Px(0):
		return valuePkg + "Px(0)"
	}
	if p, ok := l.Percent(); ok {
		return valuePkg + "Percent(" + fmtNum(p) + ")"
	}
	if v, ok := l.Resolve(0); ok {
		return fmtNum(v) // DIPs, an inset's below 0 too (Offset)
	}
	return fmtNum(float32(l))
}

func fmtEdges(e style.Edges) string {
	switch {
	case e.Top == e.Right && e.Right == e.Bottom && e.Bottom == e.Left:
		return valuePkg + "Pad(" + fmtNum(e.Top) + ")"
	case e.Top == e.Bottom && e.Left == e.Right:
		return valuePkg + "Pad(" + fmtNum(e.Top) + ", " + fmtNum(e.Right) + ")"
	}
	return valuePkg + "Pad(" + fmtNum(e.Top) + ", " + fmtNum(e.Right) + ", " + fmtNum(e.Bottom) + ", " + fmtNum(e.Left) + ")"
}

// paletteNames are the names of Palette's colors, by token.
var paletteNames = [...]string{"", "Background", "Surface", "SurfaceHover", "SurfacePressed", "Border", "Text",
	"TextMuted", "Accent", "AccentHover", "AccentPressed", "AccentText", "Danger", "Warning", "Success",
	"Selection", "Focus", "Scrollbar"}

func fmtColor(c style.Color) string {
	switch {
	case c.Token() != 0 && c.Token() < len(paletteNames):
		s := valuePkg + "Palette." + paletteNames[c.Token()]
		if c.A != 255 {
			s += ".Alpha(" + fmtNum(float32(c.A)/255) + ")"
		}
		return s
	case isPair(c):
		light, dark, _ := c.Pair()
		s := valuePkg + "LightDark(" + fmtColor(light) + ", " + fmtColor(dark) + ")"
		if c.A != 255 {
			s += ".Alpha(" + fmtNum(float32(c.A)/255) + ")"
		}
		return s
	case c == style.Transparent:
		return valuePkg + "Transparent"
	case wideColor(c) != "":
		s := wideColor(c)
		if c.A != 255 {
			s += ".Alpha(" + fmtNum(float32(c.A)/255) + ")"
		}
		return s
	case c.A == 255:
		return fmt.Sprintf(valuePkg+`Hex("#%02x%02x%02x")`, c.R, c.G, c.B)
	}
	return fmt.Sprintf(valuePkg+`Hex("#%02x%02x%02x%02x")`, c.R, c.G, c.B, c.A)
}

// wideColor writes a color outside the sRGB gamut as the call of Oklch
// making it, whose hex would be its nearest sRGB color and not the wide
// color a window drawing a wide gamut shows; "" for another color.
func wideColor(c style.Color) string {
	r, g, b, ok := c.Wide()
	if !ok {
		return ""
	}
	l, ch, h := gamut.Oklch(gamut.Oklab(gamut.Decode(float64(r)), gamut.Decode(float64(g)), gamut.Decode(float64(b))))
	dec := func(v float64, n int) string {
		s := strconv.FormatFloat(v, 'f', n, 64)
		return strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return valuePkg + "Oklch(" + dec(l, 3) + ", " + dec(ch, 3) + ", " + dec(h, 1) + ")"
}

// fmtAttach writes an attachment as the call making it.
func fmtAttach(a style.Attachment) string {
	at, self, _ := a.Anchors()
	return valuePkg + "Attach(" + valuePkg + anchorNames[at] + ", " + valuePkg + anchorNames[self] + ")"
}

func isPair(c style.Color) bool { _, _, ok := c.Pair(); return ok }

func fmtFraction(f style.Fraction) string {
	v, _ := f.Value()
	return valuePkg + "Frac(" + fmtNum(v) + ")"
}

func fmtWeight(w style.Weight) string {
	if i := indexOf(weightValues[:], w); i >= 0 {
		return valuePkg + weightNames[i]
	}
	return valuePkg + "Weight(" + strconv.Itoa(int(w)) + ")"
}

func fmtShadow(s style.BoxShadow) string {
	var parts []string
	add := func(name string, v float32) {
		if v != 0 {
			parts = append(parts, name+": "+fmtNum(v))
		}
	}
	add("X", s.X)
	add("Y", s.Y)
	add("Blur", s.Blur)
	add("Spread", s.Spread)
	if s.Color.IsSet() {
		parts = append(parts, "Color: "+fmtColor(s.Color))
	}
	if s.Inset {
		parts = append(parts, "Inset: true")
	}
	return valuePkg + "BoxShadow{" + strings.Join(parts, ", ") + "}"
}

// fmtTextStroke and fmtTextShadow write a text's stroke and shadow as the
// calls making them.
func fmtTextStroke(t textStroke) string {
	return stylePkg + "TextStroke(" + fmtNum(t.width) + ", " + fmtColor(t.color) + ")"
}

func fmtTextShadow(t textShadow) string {
	return stylePkg + "TextShadow(" + fmtNum(t.x) + ", " + fmtNum(t.y) + ", " + fmtNum(t.blur) + ", " + fmtColor(t.color) + ")"
}

func fmtShadows(s *[]style.BoxShadow) string {
	parts := make([]string, len(*s))
	for i, sh := range *s {
		parts[i] = fmtShadow(sh)
	}
	return strings.Join(parts, ", ")
}

func fmtCorners(c style.Corners) string {
	r := c.Radii()
	if r[0] == r[1] && r[1] == r[2] && r[2] == r[3] {
		return valuePkg + "Round(" + fmtNum(r[0]) + ")"
	}
	return valuePkg + "Round(" + fmtNum(r[0]) + ", " + fmtNum(r[1]) + ", " + fmtNum(r[2]) + ", " + fmtNum(r[3]) + ")"
}

func fmtInset(i style.Inset) string {
	var parts []string
	add := func(name string, v float32) {
		if v != 0 {
			parts = append(parts, name+": "+fmtNum(v))
		}
	}
	add("Top", i.Top)
	add("Right", i.Right)
	add("Bottom", i.Bottom)
	add("Left", i.Left)
	if i.Percent {
		parts = append(parts, "Percent: true")
	}
	add("Radius", i.Radius)
	return valuePkg + "Inset{" + strings.Join(parts, ", ") + "}"
}

// fmtGradient names the type of a gradient: its value is the app's.
func fmtGradient(g Gradient) string {
	switch g.(type) {
	case LinearGradient:
		return "ui.LinearGradient{…}"
	case RadialGradient:
		return "ui.RadialGradient{…}"
	case ConicGradient:
		return "ui.ConicGradient{…}"
	case Stripes:
		return "ui.Stripes{…}"
	}
	return "nil"
}

func fmtPose(p style.Transform) string {
	var parts []string
	add := func(name string, v float32) {
		if v != 0 {
			parts = append(parts, name+": "+fmtNum(v))
		}
	}
	add("X", p.X)
	add("Y", p.Y)
	add("XPercent", p.XPercent)
	add("YPercent", p.YPercent)
	add("Scale", p.Scale)
	add("Rotate", p.Rotate)
	add("ScaleX", p.ScaleX)
	add("ScaleY", p.ScaleY)
	add("SkewX", p.SkewX)
	add("SkewY", p.SkewY)
	add("RotateX", p.RotateX)
	add("RotateY", p.RotateY)
	add("Z", p.Z)
	add("Perspective", p.Perspective)
	if _, ok := p.OriginX.Value(); ok {
		parts = append(parts, "OriginX: "+fmtFraction(p.OriginX))
	}
	if _, ok := p.OriginY.Value(); ok {
		parts = append(parts, "OriginY: "+fmtFraction(p.OriginY))
	}
	return valuePkg + "Transform{" + strings.Join(parts, ", ") + "}"
}

func fmtTransforms(l []style.Transform) string {
	parts := make([]string, len(l))
	for i, t := range l {
		parts[i] = fmtPose(t)
	}
	return "[]" + valuePkg + "Transform{" + strings.Join(parts, ", ") + "}"
}

func fmtTrack(t style.Track) string {
	kind, v, mn, mc := t.Spec()
	var b string
	switch kind {
	case style.TrackFixed:
		b = valuePkg + "Fixed(" + fmtNum(v) + ")"
	case style.TrackFr:
		b = valuePkg + "Fr(" + fmtNum(v) + ")"
	case style.TrackPercent:
		b = valuePkg + "PercentTrack(" + fmtNum(v) + ")"
	default:
		b = valuePkg + "FitContent()"
	}
	if mn != 0 {
		b += ".Min(" + fmtNum(mn) + ")"
	}
	if mx := t.MaxSize(); mx != 0 {
		b += ".Max(" + fmtNum(mx) + ")"
	}
	if mc {
		b += ".MinContent()"
	}
	return b
}

func fmtTracks(l style.TrackList) string {
	n := l.Len()
	if n == 1 {
		switch l.AutoRepeat() {
		case style.RepeatFill:
			return valuePkg + "RepeatAutoFill(" + fmtTrack(l.At(0)) + ")"
		case style.RepeatFit:
			return valuePkg + "RepeatAutoFit(" + fmtTrack(l.At(0)) + ")"
		}
	}
	same := n > 1
	for i := 1; i < n && same; i++ {
		same = l.At(i) == l.At(0)
	}
	if same {
		return valuePkg + "Repeat(" + strconv.Itoa(n) + ", " + fmtTrack(l.At(0)) + ")"
	}
	parts := make([]string, n)
	for i := range n {
		parts[i] = fmtTrack(l.At(i))
	}
	return valuePkg + "Tracks(" + strings.Join(parts, ", ") + ")"
}

// The names of the values of the enumerations, from their value 1.
var (
	directionNames   = []string{"Vertical", "Horizontal", "Stacked"}
	gridFlowNames    = []string{"FlowRow", "FlowColumn", "FlowRowDense", "FlowColumnDense"}
	alignNames       = []string{"Start", "Center", "End", "Stretch", "SpaceBetween", "SpaceAround", "SpaceEvenly", "Baseline"}
	positionNames    = []string{"Relative", "Absolute", "Sticky"}
	borderStyleNames = []string{"Solid", "Dashed"}
	textTrimNames    = []string{"TrimNone", "TrimStart", "TrimEnd", "TrimBoth"}
	textEdgeNames    = []string{"EdgeText", "EdgeCap", "EdgeEx", "EdgeAlphabetic", "EdgeIdeographic"}
	anchorNames      = []string{"AnchorTopLeft", "AnchorTop", "AnchorTopRight", "AnchorLeft", "AnchorCenter", "AnchorRight",
		"AnchorBottomLeft", "AnchorBottom", "AnchorBottomRight", "AnchorTopStart", "AnchorStart", "AnchorBottomStart",
		"AnchorTopEnd", "AnchorEnd", "AnchorBottomEnd"}
	overflowNames = []string{"Visible", "Clip", "Scroll", "ScrollX", "ScrollBoth", "ClipX", "ClipY"}
	weightNames   = [...]string{"Thin", "Light", "Regular", "Medium", "Semibold", "Bold", "Black"}
	weightValues  = [...]style.Weight{style.Thin, style.Light, style.Regular, style.Medium, style.Semibold, style.Bold, style.Black}
)

// cursorNames names the cursors by value.
var cursorNames = map[style.CursorShape]string{
	style.CursorDefault: "CursorDefault", style.CursorPointer: "CursorPointer", style.CursorText: "CursorText",
	style.CursorMove: "CursorMove", style.CursorResizeEW: "CursorResizeEW", style.CursorResizeNS: "CursorResizeNS",
	style.CursorResizeNWSE: "CursorResizeNWSE", style.CursorResizeNESW: "CursorResizeNESW",
	style.CursorNotAllowed: "CursorNotAllowed", style.CursorCrosshair: "CursorCrosshair", style.CursorGrab: "CursorGrab",
	style.CursorGrabbing: "CursorGrabbing", style.CursorResizeN: "CursorResizeN", style.CursorResizeE: "CursorResizeE",
	style.CursorResizeS: "CursorResizeS", style.CursorResizeW: "CursorResizeW",
}

func fmtEnum(v uint8, names []string) string {
	if v >= 1 && int(v) <= len(names) {
		return valuePkg + names[v-1]
	}
	return strconv.Itoa(int(v))
}

func fmtCursor(c style.CursorShape) string {
	if n, ok := cursorNames[c]; ok {
		return valuePkg + n
	}
	return valuePkg + "Cursor(" + strconv.Itoa(int(c)) + ")"
}

func indexOf[T comparable](s []T, v T) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}

// valExpr is a value as typed: a number (with % or px), a string, a #hex
// color, or a name (its package dropped) with arguments when it is a
// call, and calls of methods after it (.Alpha(0.5)).
type valExpr struct {
	num            float64
	isNum, percent bool
	str            string
	isStr          bool
	name           string
	call           bool
	args           []valExpr
	methods        []valExpr
	// dur says num is a time.Duration (200 * time.Millisecond); lit
	// that the name is of a composite literal of fields
	// (s.Shadow{Y: 2, Blur: 8}), possibly taken the address of.
	dur    bool
	lit    bool
	fields []valField
}

// valField is a field of a composite literal as typed.
type valField struct {
	name string
	x    valExpr
}

var errValue = errors.New("not a value of this field")

// parseValues parses what was typed: one value, or several separated by
// spaces or commas (padding's 8 16).
func parseValues(s string) ([]valExpr, error) {
	p := valParser{s: strings.TrimSpace(s)}
	var out []valExpr
	for {
		p.space()
		if p.i >= len(p.s) {
			break
		}
		x, err := p.expr()
		if err != nil {
			return nil, err
		}
		out = append(out, x)
		p.space()
		if p.i < len(p.s) && p.s[p.i] == ',' {
			p.i++
		}
	}
	if len(out) == 0 {
		return nil, errValue
	}
	return out, nil
}

type valParser struct {
	s string
	i int
}

func (p *valParser) space() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

func (p *valParser) expr() (valExpr, error) {
	p.space()
	if p.i >= len(p.s) {
		return valExpr{}, errValue
	}
	c := p.s[p.i]
	if c == '&' {
		// &ui.Transition{...}: the address of a literal.
		p.i++
		x, err := p.expr()
		if err != nil || !x.lit {
			return valExpr{}, errValue
		}
		return x, nil
	}
	switch {
	case c == '"' || c == '`':
		end := strings.IndexByte(p.s[p.i+1:], c)
		if end < 0 {
			return valExpr{}, errValue
		}
		raw := p.s[p.i : p.i+end+2]
		p.i += end + 2
		str, err := strconv.Unquote(raw)
		if err != nil {
			return valExpr{}, errValue
		}
		return valExpr{str: str, isStr: true}, nil
	case c == '#':
		j := p.i + 1
		for j < len(p.s) && isHex(p.s[j]) {
			j++
		}
		x := valExpr{str: p.s[p.i:j], isStr: true}
		p.i = j
		return x, nil
	case c == '-' || c == '+' || c == '.' || '0' <= c && c <= '9':
		j := p.i + 1
		for j < len(p.s) && (p.s[j] == '.' || '0' <= p.s[j] && p.s[j] <= '9') {
			j++
		}
		v, err := strconv.ParseFloat(p.s[p.i:j], 64)
		if err != nil {
			return valExpr{}, errValue
		}
		p.i = j
		x := valExpr{num: v, isNum: true}
		switch {
		case strings.HasPrefix(p.s[p.i:], "%"):
			p.i++
			x.percent = true
		case strings.HasPrefix(p.s[p.i:], "px"):
			p.i += 2
		}
		// A duration: 200 * time.Millisecond.
		at := p.i
		p.space()
		if p.i < len(p.s) && p.s[p.i] == '*' && !x.percent {
			p.i++
			p.space()
			j := p.i
			for j < len(p.s) && (isIdent(p.s[j]) || p.s[j] == '.') {
				j++
			}
			unit, ok := durationUnits[p.s[p.i:j]]
			if !ok {
				return valExpr{}, errValue
			}
			p.i = j
			x.num, x.dur = v*float64(unit), true
			return x, nil
		}
		p.i = at
		return x, nil
	case isIdent(c):
		var name strings.Builder
		for {
			j := p.i
			for j < len(p.s) && (isIdent(p.s[j]) || '0' <= p.s[j] && p.s[j] <= '9') {
				j++
			}
			name.WriteString(p.s[p.i:j])
			p.i = j
			// A dot followed by a name goes on with it, unless what
			// follows is a call of a method on a value already named.
			if p.i+1 < len(p.s) && p.s[p.i] == '.' && isIdent(p.s[p.i+1]) {
				name.WriteByte('.')
				p.i++
				continue
			}
			break
		}
		x := valExpr{name: unqualify(name.String())}
		if p.i < len(p.s) && p.s[p.i] == '{' {
			fields, err := p.fields()
			if err != nil {
				return valExpr{}, err
			}
			x.lit, x.fields = true, fields
			return x, nil
		}
		if p.i < len(p.s) && p.s[p.i] == '(' {
			args, err := p.args()
			if err != nil {
				return valExpr{}, err
			}
			x.call, x.args = true, args
		}
		// Methods: Palette.Accent.Alpha(0.5) was read as one name; split
		// the last part off when it is called.
		if x.call {
			if i := strings.LastIndexByte(x.name, '.'); i > 0 {
				recv := x.name[:i]
				m := valExpr{name: x.name[i+1:], call: true, args: x.args}
				x = valExpr{name: recv, methods: []valExpr{m}}
			}
		}
		for p.i+1 < len(p.s) && p.s[p.i] == '.' {
			p.i++
			j := p.i
			for j < len(p.s) && isIdent(p.s[j]) {
				j++
			}
			m := valExpr{name: p.s[p.i:j], call: true}
			p.i = j
			args, err := p.args()
			if err != nil {
				return valExpr{}, err
			}
			m.args = args
			x.methods = append(x.methods, m)
		}
		return x, nil
	}
	return valExpr{}, errValue
}

// durationUnits are the durations of package time a number multiplies.
var durationUnits = map[string]time.Duration{
	"time.Nanosecond": time.Nanosecond, "time.Microsecond": time.Microsecond,
	"time.Millisecond": time.Millisecond, "time.Second": time.Second, "time.Minute": time.Minute,
}

// fields parses the fields of a composite literal, {Name: value, ...}.
func (p *valParser) fields() ([]valField, error) {
	p.i++ // {
	var out []valField
	for {
		p.space()
		if p.i < len(p.s) && p.s[p.i] == '}' {
			p.i++
			return out, nil
		}
		j := p.i
		for j < len(p.s) && (isIdent(p.s[j]) || '0' <= p.s[j] && p.s[j] <= '9') {
			j++
		}
		name := p.s[p.i:j]
		p.i = j
		p.space()
		if name == "" || p.i >= len(p.s) || p.s[p.i] != ':' {
			return nil, errValue
		}
		p.i++
		x, err := p.expr()
		if err != nil {
			return nil, err
		}
		out = append(out, valField{name, x})
		p.space()
		if p.i < len(p.s) && p.s[p.i] == ',' {
			p.i++
		} else if p.i >= len(p.s) || p.s[p.i] != '}' {
			return nil, errValue
		}
	}
}

func (p *valParser) args() ([]valExpr, error) {
	if p.i >= len(p.s) || p.s[p.i] != '(' {
		return nil, errValue
	}
	p.i++
	var args []valExpr
	for {
		p.space()
		if p.i < len(p.s) && p.s[p.i] == ')' {
			p.i++
			return args, nil
		}
		a, err := p.expr()
		if err != nil {
			return nil, err
		}
		args = append(args, a)
		p.space()
		if p.i < len(p.s) && p.s[p.i] == ',' {
			p.i++
		} else if p.i >= len(p.s) || p.s[p.i] != ')' {
			return nil, errValue
		}
	}
}

func isIdent(c byte) bool { return c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// unqualify drops the package a name starts with.
func unqualify(s string) string {
	if i := strings.IndexByte(s, '.'); i > 0 && indexOf(valueQualifiers, s[:i]) >= 0 {
		return s[i+1:]
	}
	return s
}

// one returns the single value typed.
func one(xs []valExpr) (valExpr, error) {
	if len(xs) != 1 {
		return valExpr{}, errValue
	}
	return xs[0], nil
}

func toNum(x valExpr) (float32, error) {
	if !x.isNum || x.percent {
		return 0, errValue
	}
	return float32(x.num), nil
}

func toLength(x valExpr) (style.Length, error) {
	switch {
	case x.isNum && x.percent:
		return style.Percent(float32(x.num)), nil
	case x.isNum:
		return style.Px(float32(x.num)), nil
	case strings.EqualFold(x.name, "Fill") && !x.call:
		return style.Fill, nil
	case strings.EqualFold(x.name, "Auto") && !x.call:
		return style.Auto, nil
	case strings.EqualFold(x.name, "MinContent") && !x.call:
		return style.MinContent, nil
	case strings.EqualFold(x.name, "MaxContent") && !x.call:
		return style.MaxContent, nil
	case strings.EqualFold(x.name, "Fit") && !x.call:
		return style.Fit, nil
	case x.call && len(x.args) == 1 && strings.EqualFold(x.name, "Px"):
		v, err := toNum(x.args[0])
		return style.Px(v), err
	case x.call && len(x.args) == 1 && strings.EqualFold(x.name, "Percent"):
		v, err := toNum(x.args[0])
		return style.Percent(v), err
	}
	return 0, errValue
}

func toEdges(xs []valExpr) (style.Edges, error) {
	if len(xs) == 1 && xs[0].call && strings.EqualFold(xs[0].name, "Pad") {
		xs = xs[0].args
	}
	var v []float32
	for _, x := range xs {
		n, err := toNum(x)
		if err != nil {
			return style.Edges{}, err
		}
		v = append(v, n)
	}
	if len(v) != 1 && len(v) != 2 && len(v) != 4 {
		return style.Edges{}, errValue
	}
	return style.Pad(v...), nil
}

func toFraction(x valExpr) (style.Fraction, error) {
	if x.call && strings.EqualFold(x.name, "Frac") && len(x.args) == 1 {
		x = x.args[0]
	}
	if x.isNum && x.percent {
		return style.Frac(float32(x.num) / 100), nil
	}
	v, err := toNum(x)
	return style.Frac(v), err
}

func toColor(x valExpr) (style.Color, error) {
	c, err := toColorBase(x)
	if err != nil {
		return c, err
	}
	for _, m := range x.methods {
		if !strings.EqualFold(m.name, "Alpha") || len(m.args) != 1 {
			return style.Color{}, errValue
		}
		a, err := toNum(m.args[0])
		if err != nil {
			return style.Color{}, err
		}
		c = c.Alpha(a)
	}
	return c, nil
}

func toColorBase(x valExpr) (style.Color, error) {
	switch {
	case x.isStr:
		return style.ParseHex(x.str)
	case !x.call && strings.HasPrefix(x.name, "Palette."):
		if i := indexOf(paletteNames[1:], x.name[len("Palette."):]); i >= 0 {
			return reflect.ValueOf(style.Palette).Field(i).Interface().(style.Color), nil
		}
	case !x.call && strings.EqualFold(x.name, "Transparent"):
		return style.Transparent, nil
	case x.call && strings.EqualFold(x.name, "Hex") && len(x.args) == 1 && x.args[0].isStr:
		return style.ParseHex(x.args[0].str)
	case x.call && (strings.EqualFold(x.name, "RGB") && len(x.args) == 3 || strings.EqualFold(x.name, "RGBA") && len(x.args) == 4):
		var v [4]float32
		v[3] = 1
		for i, a := range x.args {
			n, err := toNum(a)
			if err != nil {
				return style.Color{}, err
			}
			v[i] = n
		}
		b := func(f float32) uint8 { return uint8(max(0, min(f, 255))) }
		return style.RGBA(b(v[0]), b(v[1]), b(v[2]), v[3]), nil
	case x.call && (strings.EqualFold(x.name, "Oklch") || strings.EqualFold(x.name, "P3")) && len(x.args) == 3:
		var v [3]float32
		for i, a := range x.args {
			n, err := toNum(a)
			if err != nil {
				return style.Color{}, err
			}
			v[i] = n
		}
		if strings.EqualFold(x.name, "P3") {
			return style.P3(v[0], v[1], v[2]), nil
		}
		return style.Oklch(v[0], v[1], v[2]), nil
	case x.call && strings.EqualFold(x.name, "LightDark") && len(x.args) == 2:
		l, err := toColor(x.args[0])
		if err != nil {
			return style.Color{}, err
		}
		d, err := toColor(x.args[1])
		if err != nil {
			return style.Color{}, err
		}
		return style.LightDark(l, d), nil
	}
	return style.Color{}, errValue
}

func toEnum(x valExpr, names []string) (uint8, error) {
	if x.isNum {
		if n := int(x.num); n >= 1 && n <= len(names) {
			return uint8(n), nil
		}
		return 0, errValue
	}
	for i, n := range names {
		if !x.call && strings.EqualFold(n, x.name) {
			return uint8(i + 1), nil
		}
	}
	return 0, errValue
}

func toWeight(x valExpr) (style.Weight, error) {
	if x.call && strings.EqualFold(x.name, "Weight") && len(x.args) == 1 {
		x = x.args[0]
	}
	if x.isNum {
		return style.Weight(x.num), nil
	}
	if i := indexOf(weightNames[:], x.name); i >= 0 && !x.call {
		return weightValues[i], nil
	}
	return 0, errValue
}

func toCursor(x valExpr) (style.CursorShape, error) {
	for c, n := range cursorNames {
		if !x.call && (strings.EqualFold(n, x.name) || strings.EqualFold("Cursor"+x.name, n)) {
			return c, nil
		}
	}
	return 0, errValue
}

func toBool(x valExpr) (bool, error) {
	switch {
	case !x.call && x.name == "true":
		return true, nil
	case !x.call && x.name == "false":
		return false, nil
	}
	return false, errValue
}

func toString(xs []valExpr, raw string) string {
	if len(xs) == 1 && xs[0].isStr {
		return xs[0].str
	}
	return strings.TrimSpace(raw)
}

func toTrack(x valExpr) (style.Track, error) {
	var t style.Track
	switch {
	case !x.call:
		return t, errValue
	case strings.EqualFold(x.name, "FitContent") && len(x.args) == 0:
		t = style.FitContent()
	case len(x.args) != 1:
		return t, errValue
	case strings.EqualFold(x.name, "Fixed"), strings.EqualFold(x.name, "Fr"), strings.EqualFold(x.name, "PercentTrack"):
		v, err := toNum(x.args[0])
		if err != nil {
			return t, err
		}
		switch {
		case strings.EqualFold(x.name, "Fr"):
			t = style.Fr(v)
		case strings.EqualFold(x.name, "PercentTrack"):
			t = style.PercentTrack(v)
		default:
			t = style.Fixed(v)
		}
	default:
		return t, errValue
	}
	for _, m := range x.methods {
		switch {
		case strings.EqualFold(m.name, "Min") && len(m.args) == 1:
			v, err := toNum(m.args[0])
			if err != nil {
				return t, err
			}
			t = t.Min(v)
		case strings.EqualFold(m.name, "Max") && len(m.args) == 1:
			v, err := toNum(m.args[0])
			if err != nil {
				return t, err
			}
			t = t.Max(v)
		case strings.EqualFold(m.name, "MinContent") && len(m.args) == 0:
			t = t.MinContent()
		default:
			return t, errValue
		}
	}
	return t, nil
}

func toTracks(x valExpr) (style.TrackList, error) {
	switch {
	case x.call && strings.EqualFold(x.name, "Repeat") && len(x.args) == 2:
		n, err := toNum(x.args[0])
		if err != nil || n < 1 {
			return style.TrackList{}, errValue
		}
		t, err := toTrack(x.args[1])
		return style.Repeat(int(n), t), err
	case x.call && strings.EqualFold(x.name, "RepeatAutoFill") && len(x.args) == 1:
		t, err := toTrack(x.args[0])
		return style.RepeatAutoFill(t), err
	case x.call && strings.EqualFold(x.name, "RepeatAutoFit") && len(x.args) == 1:
		t, err := toTrack(x.args[0])
		return style.RepeatAutoFit(t), err
	case x.call && strings.EqualFold(x.name, "Tracks") && len(x.args) > 0:
		ts := make([]style.Track, len(x.args))
		for i, a := range x.args {
			var err error
			if ts[i], err = toTrack(a); err != nil {
				return style.TrackList{}, err
			}
		}
		return style.Tracks(ts...), nil
	}
	return style.TrackList{}, errValue
}

// literal returns the fields of x, a composite literal of the type named
// name, by name, or an error when x is not one or has a field twice.
func literal(x valExpr, name string) (map[string]valExpr, error) {
	if !x.lit || x.name != name && x.name != "" {
		return nil, errValue
	}
	out := map[string]valExpr{}
	for _, f := range x.fields {
		if _, twice := out[f.name]; twice {
			return nil, errValue
		}
		out[f.name] = f.x
	}
	return out, nil
}

// setNums sets the fields of a literal that are numbers, by name, and
// reports an error for a field that is not among them or not a number.
func setNums(fs map[string]valExpr, nums map[string]*float32) error {
	for name, x := range fs {
		ptr, ok := nums[name]
		if !ok {
			continue
		}
		v, err := toNum(x)
		if err != nil {
			return err
		}
		*ptr = v
		delete(fs, name)
	}
	return nil
}

func toShadow(x valExpr) (style.BoxShadow, error) {
	var sh style.BoxShadow
	fs, err := literal(x, "BoxShadow")
	if err != nil {
		return sh, err
	}
	if err := setNums(fs, map[string]*float32{"X": &sh.X, "Y": &sh.Y, "Blur": &sh.Blur, "Spread": &sh.Spread}); err != nil {
		return sh, err
	}
	if c, ok := fs["Color"]; ok {
		if sh.Color, err = toColor(c); err != nil {
			return sh, err
		}
		delete(fs, "Color")
	}
	if v, ok := fs["Inset"]; ok {
		if sh.Inset, err = toBool(v); err != nil {
			return sh, err
		}
		delete(fs, "Inset")
	}
	if len(fs) > 0 {
		return sh, errValue
	}
	return sh, nil
}

// textCall reads the numbers and the last color of a call of name with n
// arguments, as TextStroke(2, c).
func textCall(x valExpr, name string, n int) ([]float32, style.Color, error) {
	if !x.call || !strings.EqualFold(x.name, name) || len(x.args) != n {
		return nil, style.Color{}, errValue
	}
	nums := make([]float32, n-1)
	for i := range nums {
		v, err := toNum(x.args[i])
		if err != nil {
			return nil, style.Color{}, err
		}
		nums[i] = v
	}
	c, err := toColor(x.args[n-1])
	return nums, c, err
}

func toTextStroke(x valExpr) (textStroke, error) {
	v, c, err := textCall(x, "TextStroke", 2)
	if err != nil {
		return textStroke{}, err
	}
	return textStroke{width: max(v[0], 0), color: c}, nil
}

func toTextShadow(x valExpr) (textShadow, error) {
	v, c, err := textCall(x, "TextShadow", 4)
	if err != nil {
		return textShadow{}, err
	}
	return textShadow{x: v[0], y: v[1], blur: max(v[2], 0), color: c}, nil
}

func toPose(x valExpr) (style.Transform, error) {
	var po style.Transform
	fs, err := literal(x, "Transform")
	if err != nil {
		return po, err
	}
	if err := setNums(fs, map[string]*float32{"X": &po.X, "Y": &po.Y, "XPercent": &po.XPercent, "YPercent": &po.YPercent,
		"Scale": &po.Scale, "Rotate": &po.Rotate, "ScaleX": &po.ScaleX, "ScaleY": &po.ScaleY, "SkewX": &po.SkewX,
		"SkewY": &po.SkewY, "RotateX": &po.RotateX, "RotateY": &po.RotateY, "Z": &po.Z, "Perspective": &po.Perspective}); err != nil {
		return po, err
	}
	for name, f := range map[string]*style.Fraction{"OriginX": &po.OriginX, "OriginY": &po.OriginY} {
		if v, ok := fs[name]; ok {
			if *f, err = toFraction(v); err != nil {
				return po, err
			}
			delete(fs, name)
		}
	}
	if len(fs) > 0 {
		return po, errValue
	}
	return po, nil
}

// easings are the easing curves the Styles tab names.
var easings = [...]struct {
	name string
	fn   Easing
}{{"Linear", Linear}, {"EaseIn", EaseIn}, {"EaseOut", EaseOut}, {"EaseInOut", EaseInOut}}

// animations are the springs the Styles tab names.
var animations = [...]struct {
	name string
	a    *Animation
}{{"Smooth", &Smooth}, {"Snappy", &Snappy}, {"Bouncy", &Bouncy}}

func fmtDuration(d time.Duration) string {
	switch {
	case d%time.Second == 0:
		return strconv.FormatInt(int64(d/time.Second), 10) + " * time.Second"
	case d%time.Millisecond == 0:
		return strconv.FormatInt(int64(d/time.Millisecond), 10) + " * time.Millisecond"
	}
	return strconv.FormatInt(int64(d), 10) + " * time.Nanosecond"
}

func fmtAnimation(a Animation) string {
	for _, n := range animations {
		if sameAnimation(a, *n.a) {
			return stylePkg + n.name
		}
	}
	var parts []string
	if a.Duration != 0 {
		parts = append(parts, "Duration: "+fmtDuration(a.Duration))
	}
	if a.Ease != nil {
		name := "Ease(…)"
		for _, e := range easings {
			if reflect.ValueOf(a.Ease).Pointer() == reflect.ValueOf(e.fn).Pointer() {
				name = stylePkg + e.name
			}
		}
		parts = append(parts, "Ease: "+name)
	}
	if a.Spring != (SpringOptions{}) {
		var sp []string
		if a.Spring.Duration != 0 {
			sp = append(sp, "Duration: "+fmtDuration(a.Spring.Duration))
		}
		for _, f := range [...]struct {
			name string
			v    float64
		}{{"Bounce", a.Spring.Bounce}, {"Mass", a.Spring.Mass}, {"Stiffness", a.Spring.Stiffness}, {"Damping", a.Spring.Damping}, {"Precision", a.Spring.Precision}} {
			if f.v != 0 {
				sp = append(sp, f.name+": "+strconv.FormatFloat(f.v, 'g', -1, 64))
			}
		}
		parts = append(parts, "Spring: "+stylePkg+"SpringOptions{"+strings.Join(sp, ", ")+"}")
	}
	if a.Delay != 0 {
		parts = append(parts, "Delay: "+fmtDuration(a.Delay))
	}
	return stylePkg + "Animation{" + strings.Join(parts, ", ") + "}"
}

// sameAnimation reports whether a and b are the same, their curves by
// their functions.
func sameAnimation(a, b Animation) bool {
	pa, pb := uintptr(0), uintptr(0)
	if a.Ease != nil {
		pa = reflect.ValueOf(a.Ease).Pointer()
	}
	if b.Ease != nil {
		pb = reflect.ValueOf(b.Ease).Pointer()
	}
	return pa == pb && a.Duration == b.Duration && a.Spring == b.Spring && a.Delay == b.Delay
}

// transitionFlags are the fields of a Transition saying what animates.
var transitionFlags = [...]struct {
	name string
	get  func(t *Transition) *bool
}{
	{"Colors", func(t *Transition) *bool { return &t.Colors }},
	{"Opacity", func(t *Transition) *bool { return &t.Opacity }},
	{"Radius", func(t *Transition) *bool { return &t.Radius }},
	{"Shadow", func(t *Transition) *bool { return &t.Shadow }},
	{"Pose", func(t *Transition) *bool { return &t.Pose }},
	{"Position", func(t *Transition) *bool { return &t.Position }},
	{"Size", func(t *Transition) *bool { return &t.Size }},
	{"Width", func(t *Transition) *bool { return &t.Width }},
	{"Height", func(t *Transition) *bool { return &t.Height }},
	{"AfterExits", func(t *Transition) *bool { return &t.AfterExits }},
	{"Fly", func(t *Transition) *bool { return &t.Fly }},
	{"ScaleContent", func(t *Transition) *bool { return &t.ScaleContent }},
}

// transitionTimes are the durations of a Transition the Styles tab edits.
var transitionTimes = [...]struct {
	name string
	get  func(t *Transition) *time.Duration
}{
	{"ExitDuration", func(t *Transition) *time.Duration { return &t.ExitDuration }},
	{"ExitDelay", func(t *Transition) *time.Duration { return &t.ExitDelay }},
}

func fmtTransition(v TransitionValue) string {
	t, ok := v.(*Transition)
	if !ok {
		return fmt.Sprintf("%T", v)
	}
	var parts []string
	if !sameAnimation(t.Animation, Animation{}) {
		parts = append(parts, "Animation: "+fmtAnimation(t.Animation))
	}
	for _, f := range transitionFlags {
		if *f.get(t) {
			parts = append(parts, f.name+": true")
		}
	}
	for _, f := range transitionTimes {
		if d := *f.get(t); d != 0 {
			parts = append(parts, f.name+": "+fmtDuration(d))
		}
	}
	return "&" + stylePkg + "Transition{" + strings.Join(parts, ", ") + "}"
}

func toDuration(x valExpr) (time.Duration, error) {
	if !x.dur && !(x.isNum && x.num == 0) {
		return 0, errValue
	}
	return time.Duration(x.num), nil
}

func toAnimation(x valExpr) (Animation, error) {
	if !x.lit && !x.call {
		for _, n := range animations {
			if x.name == n.name {
				return *n.a, nil
			}
		}
		return Animation{}, errValue
	}
	var a Animation
	fs, err := literal(x, "Animation")
	if err != nil {
		return a, err
	}
	for name, v := range fs {
		switch name {
		case "Duration":
			a.Duration, err = toDuration(v)
		case "Delay":
			a.Delay, err = toDuration(v)
		case "Ease":
			err = errValue
			for _, e := range easings {
				if v.name == e.name && !v.call && !v.lit {
					a.Ease, err = e.fn, nil
				}
			}
		case "Spring":
			var sf map[string]valExpr
			if sf, err = literal(v, "SpringOptions"); err != nil {
				return a, err
			}
			for sn, sv := range sf {
				switch sn {
				case "Duration":
					a.Spring.Duration, err = toDuration(sv)
				case "Bounce", "Mass", "Stiffness", "Damping", "Precision":
					if !sv.isNum || sv.percent || sv.dur {
						return a, errValue
					}
					*map[string]*float64{"Bounce": &a.Spring.Bounce, "Mass": &a.Spring.Mass, "Stiffness": &a.Spring.Stiffness,
						"Damping": &a.Spring.Damping, "Precision": &a.Spring.Precision}[sn] = sv.num
				default:
					err = errValue
				}
				if err != nil {
					return a, err
				}
			}
		default:
			err = errValue
		}
		if err != nil {
			return a, err
		}
	}
	if (a.Spring.Duration != 0 || a.Spring.Bounce != 0) && (a.Spring.Stiffness != 0 || a.Spring.Damping != 0) {
		return a, errValue // which a spring would panic on
	}
	return a, nil
}

func toTransition(x valExpr) (*Transition, error) {
	fs, err := literal(x, "Transition")
	if err != nil {
		return nil, err
	}
	t := &Transition{}
	for name, v := range fs {
		if name == "Animation" {
			if t.Animation, err = toAnimation(v); err != nil {
				return nil, err
			}
			continue
		}
		found := false
		for _, f := range transitionTimes {
			if f.name == name {
				d, err := toDuration(v)
				if err != nil {
					return nil, err
				}
				*f.get(t), found = d, true
			}
		}
		for _, f := range transitionFlags {
			if f.name == name {
				b, err := toBool(v)
				if err != nil {
					return nil, err
				}
				*f.get(t), found = b, true
			}
		}
		if !found {
			return nil, errValue
		}
	}
	return t, nil
}
