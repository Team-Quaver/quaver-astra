//go:build !mygo_noinspector

package ui

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// styleField is a field of Style as the Styles tab shows and edits it:
// its value written in Go (inspector_values.go), whether it is set, and
// how to set it from what was typed and to unset it. A field without set
// is shown, not edited.
type styleField struct {
	name string
	// text says the field is inherited by the text inside the element.
	text  bool
	get   func(s *cstyle) (string, bool)
	set   func(s *cstyle, xs []valExpr, raw string) error
	unset func(s *cstyle)
}

func lengthField(name string, f func(*cstyle) *style.Length) styleField {
	return styleField{name: name,
		get: func(s *cstyle) (string, bool) { v := *f(s); return fmtLength(v), v != 0 },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				*f(s), err = toLength(x)
			}
			return err
		},
		unset: func(s *cstyle) { *f(s) = 0 }}
}

func floatField(name string, text bool, f func(*cstyle) *float32) styleField {
	return styleField{name: name, text: text,
		get: func(s *cstyle) (string, bool) { v := *f(s); return fmtNum(v), v != 0 },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				*f(s), err = toNum(x)
			}
			return err
		},
		unset: func(s *cstyle) { *f(s) = 0 }}
}

func intField(name string, f func(*cstyle) *int16) styleField {
	return styleField{name: name,
		get: func(s *cstyle) (string, bool) { v := *f(s); return fmt.Sprint(v), v != 0 },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err != nil {
				return err
			}
			v, err := toNum(x)
			*f(s) = int16(v)
			return err
		},
		unset: func(s *cstyle) { *f(s) = 0 }}
}

func tracksField(name string, f func(*cstyle) *style.TrackList) styleField {
	return styleField{name: name,
		get: func(s *cstyle) (string, bool) { v := *f(s); return fmtTracks(v), v.Len() > 0 },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				*f(s), err = toTracks(x)
			}
			return err
		},
		unset: func(s *cstyle) { *f(s) = style.TrackList{} }}
}

func colorField(name string, text bool, f func(*cstyle) *style.Color) styleField {
	return styleField{name: name, text: text,
		get: func(s *cstyle) (string, bool) { v := *f(s); return fmtColor(v), v.IsSet() },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				*f(s), err = toColor(x)
			}
			return err
		},
		unset: func(s *cstyle) { *f(s) = style.Color{} }}
}

func boolField(name string, text bool, f func(*cstyle) *bool) styleField {
	return styleField{name: name, text: text,
		get: func(s *cstyle) (string, bool) { v := *f(s); return fmt.Sprint(v), v },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				*f(s), err = toBool(x)
			}
			return err
		},
		unset: func(s *cstyle) { *f(s) = false }}
}

// breakAllField is s.BreakAll's field, which turns breaking lines
// between any graphemes on as the attribute does.
func breakAllField() styleField {
	f := boolField("BreakAll", true, func(s *cstyle) *bool { return &s.BreakAll })
	set := f.set
	f.set = func(s *cstyle, xs []valExpr, raw string) error {
		err := set(s, xs, raw)
		if s.BreakAll {
			uses{}.BreakAll()
		}
		return err
	}
	return f
}

// textBoxTrimField is s.TextBoxTrim's field, which turns trimming on
// as the attribute does.
func textBoxTrimField() styleField {
	f := enumField("TextBoxTrim", false, textTrimNames, func(s *cstyle) *style.TextTrim { return &s.TextBoxTrim })
	set := f.set
	f.set = func(s *cstyle, xs []valExpr, raw string) error {
		err := set(s, xs, raw)
		if s.TextBoxTrim > style.TrimNone {
			uses{}.TextBoxTrim()
		}
		return err
	}
	return f
}

// textBoxEdgeField is s.TextBoxEdge's field: its over edge and its
// under edge, or one for both as the attribute takes it.
func textBoxEdgeField() styleField {
	return styleField{name: "TextBoxEdge", text: true,
		get: func(s *cstyle) (string, bool) {
			e := s.TextBoxEdge
			return fmtEnum(uint8(e.Over), textEdgeNames) + ", " + fmtEnum(uint8(e.Under), textEdgeNames), e != style.TextEdges{}
		},
		set: func(s *cstyle, xs []valExpr, _ string) error {
			if len(xs) < 1 || len(xs) > 2 {
				return errValue
			}
			var edges [2]style.TextEdge
			for i, x := range xs {
				v, err := toEnum(x, textEdgeNames)
				if err != nil {
					return err
				}
				edges[i] = style.TextEdge(v)
			}
			var under []style.TextEdge
			if len(xs) == 2 {
				under = edges[1:]
			}
			s.TextBoxEdge = resolved(style.TextBoxEdge(edges[0], under...)).TextBoxEdge
			return nil
		},
		unset: func(s *cstyle) { s.TextBoxEdge = style.TextEdges{} }}
}

func stringField(name string, text bool, f func(*cstyle) *string) styleField {
	return styleField{name: name, text: text,
		get: func(s *cstyle) (string, bool) { v := *f(s); return fmt.Sprintf("%q", v), v != "" },
		set: func(s *cstyle, xs []valExpr, raw string) error {
			*f(s) = toString(xs, raw)
			return nil
		},
		unset: func(s *cstyle) { *f(s) = "" }}
}

func enumField[T ~uint8](name string, text bool, names []string, f func(*cstyle) *T) styleField {
	return styleField{name: name, text: text,
		get: func(s *cstyle) (string, bool) { v := *f(s); return fmtEnum(uint8(v), names), v != 0 },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err != nil {
				return err
			}
			v, err := toEnum(x, names)
			*f(s) = T(v)
			return err
		},
		unset: func(s *cstyle) { *f(s) = 0 }}
}

// styleFields are Style's fields, in its order. The state styles
// (Hover…Checked) are shown as styles of their own (stateFields).
var styleFields = []styleField{
	enumField("Direction", false, directionNames, func(s *cstyle) *style.Axis { return &s.Direction }),
	boolField("Reverse", false, func(s *cstyle) *bool { return &s.Reverse }),
	lengthField("Width", func(s *cstyle) *style.Length { return &s.Width }),
	lengthField("Height", func(s *cstyle) *style.Length { return &s.Height }),
	lengthField("MinWidth", func(s *cstyle) *style.Length { return &s.MinWidth }),
	lengthField("MinHeight", func(s *cstyle) *style.Length { return &s.MinHeight }),
	lengthField("MaxWidth", func(s *cstyle) *style.Length { return &s.MaxWidth }),
	lengthField("MaxHeight", func(s *cstyle) *style.Length { return &s.MaxHeight }),
	{name: "Padding",
		get: func(s *cstyle) (string, bool) { return fmtEdges(s.Padding), s.Padding.IsSet() },
		set: func(s *cstyle, xs []valExpr, _ string) (err error) {
			s.Padding, err = toEdges(xs)
			return err
		},
		unset: func(s *cstyle) { s.Padding = style.Edges{} }},
	{name: "Margin",
		get: func(s *cstyle) (string, bool) { return fmtEdges(s.Margin), s.Margin.IsSet() },
		set: func(s *cstyle, xs []valExpr, _ string) (err error) {
			s.Margin, err = toEdges(xs)
			return err
		},
		unset: func(s *cstyle) { s.Margin = style.Edges{} }},
	floatField("Gap", false, func(s *cstyle) *float32 { return &s.Gap }),
	floatField("GapX", false, func(s *cstyle) *float32 { return &s.GapX }),
	floatField("GapY", false, func(s *cstyle) *float32 { return &s.GapY }),
	boolField("Wrap", false, func(s *cstyle) *bool { return &s.Wrap }),
	boolField("WrapReverse", false, func(s *cstyle) *bool { return &s.WrapReverse }),
	floatField("Grow", false, func(s *cstyle) *float32 { return &s.Grow }),
	boolField("NoShrink", false, func(s *cstyle) *bool { return &s.NoShrink }),
	lengthField("Basis", func(s *cstyle) *style.Length { return &s.Basis }),
	floatField("Shrink", false, func(s *cstyle) *float32 { return &s.Shrink }),
	floatField("AspectRatio", false, func(s *cstyle) *float32 { return &s.AspectRatio }),
	enumField("Align", false, alignNames, func(s *cstyle) *style.Alignment { return &s.Align }),
	enumField("Justify", false, alignNames, func(s *cstyle) *style.Alignment { return &s.Justify }),
	enumField("AlignSelf", false, alignNames, func(s *cstyle) *style.Alignment { return &s.AlignSelf }),
	enumField("AlignContent", false, alignNames, func(s *cstyle) *style.Alignment { return &s.AlignContent }),
	tracksField("Columns", func(s *cstyle) *style.TrackList { return &s.Columns }),
	tracksField("Rows", func(s *cstyle) *style.TrackList { return &s.Rows }),
	tracksField("AutoRows", func(s *cstyle) *style.TrackList { return &s.AutoRows }),
	tracksField("AutoColumns", func(s *cstyle) *style.TrackList { return &s.AutoColumns }),
	enumField("AutoFlow", false, gridFlowNames, func(s *cstyle) *style.GridFlow { return &s.AutoFlow }),
	enumField("JustifyItems", false, alignNames, func(s *cstyle) *style.Alignment { return &s.JustifyItems }),
	enumField("JustifySelf", false, alignNames, func(s *cstyle) *style.Alignment { return &s.JustifySelf }),
	intField("ColumnStart", func(s *cstyle) *int16 { return &s.ColumnStart }),
	intField("RowStart", func(s *cstyle) *int16 { return &s.RowStart }),
	intField("ColumnSpan", func(s *cstyle) *int16 { return &s.ColumnSpan }),
	intField("RowSpan", func(s *cstyle) *int16 { return &s.RowSpan }),
	intField("Order", func(s *cstyle) *int16 { return &s.Order }),
	{name: "HitSlop",
		get: func(s *cstyle) (string, bool) { return fmtEdges(s.HitSlop), s.HitSlop.IsSet() },
		set: func(s *cstyle, xs []valExpr, _ string) (err error) {
			s.HitSlop, err = toEdges(xs)
			return err
		},
		unset: func(s *cstyle) { s.HitSlop = style.Edges{} }},
	enumField("Position", false, positionNames, func(s *cstyle) *style.PositionMode { return &s.Position }),
	lengthField("Top", func(s *cstyle) *style.Length { return &s.Top }),
	lengthField("Right", func(s *cstyle) *style.Length { return &s.Right }),
	lengthField("Bottom", func(s *cstyle) *style.Length { return &s.Bottom }),
	lengthField("Left", func(s *cstyle) *style.Length { return &s.Left }),
	lengthField("Start", func(s *cstyle) *style.Length { return &s.Start }),
	lengthField("End", func(s *cstyle) *style.Length { return &s.End }),
	{name: "Attach", get: func(s *cstyle) (string, bool) { return fmtAttach(s.Attach), s.Attach != 0 }},
	intField("ZIndex", func(s *cstyle) *int16 { return &s.ZIndex }),
	enumField("Overflow", false, overflowNames, func(s *cstyle) *style.OverflowMode { return &s.Overflow }),
	enumField("SnapAlign", false, alignNames, func(s *cstyle) *style.Alignment { return &s.SnapAlign }),
	enumField("SnapAlignX", false, alignNames, func(s *cstyle) *style.Alignment { return &s.SnapAlignX }),
	enumField("SnapAlignY", false, alignNames, func(s *cstyle) *style.Alignment { return &s.SnapAlignY }),
	boolField("Invisible", false, func(s *cstyle) *bool { return &s.Invisible }),
	colorField("Background", false, func(s *cstyle) *style.Color { return &s.Background }),
	floatField("BorderWidth", false, func(s *cstyle) *float32 { return &s.BorderWidth }),
	{name: "Borders",
		get: func(s *cstyle) (string, bool) { return fmtEdges(s.Borders), s.Borders.IsSet() },
		set: func(s *cstyle, xs []valExpr, _ string) (err error) {
			s.Borders, err = toEdges(xs)
			return err
		},
		unset: func(s *cstyle) { s.Borders = style.Edges{} }},
	enumField("BorderStyle", false, borderStyleNames, func(s *cstyle) *style.LineStyle { return &s.BorderStyle }),
	colorField("BorderColor", false, func(s *cstyle) *style.Color { return &s.BorderColor }),
	floatField("Radius", false, func(s *cstyle) *float32 { return &s.Radius }),
	{name: "Corners", get: func(s *cstyle) (string, bool) { return fmtCorners(s.Corners), s.Corners.IsSet() }},
	{name: "Gradient", get: func(s *cstyle) (string, bool) { return fmtGradient(s.Gradient), s.Gradient != nil }},
	{name: "BorderGradient", get: func(s *cstyle) (string, bool) { return fmtGradient(s.BorderGradient), s.BorderGradient != nil }},
	{name: "Shadow",
		get: func(s *cstyle) (string, bool) { return fmtShadow(s.Shadow), s.Shadow != style.BoxShadow{} },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				s.Shadow, err = toShadow(x)
			}
			return err
		},
		unset: func(s *cstyle) { s.Shadow = style.BoxShadow{} }},
	{name: "Shadows", get: func(s *cstyle) (string, bool) {
		if s.Shadows == nil {
			return "nil", false
		}
		return fmtShadows(s.Shadows), true
	}},
	{name: "ClipInset", get: func(s *cstyle) (string, bool) { return fmtInset(s.ClipInset), s.ClipInset.IsSet() }},
	{name: "Opacity",
		get: func(s *cstyle) (string, bool) { _, ok := s.Opacity.Value(); return fmtFraction(s.Opacity), ok },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				s.Opacity, err = toFraction(x)
			}
			return err
		},
		unset: func(s *cstyle) { s.Opacity = style.Fraction{} }},
	{name: "Pose",
		get: func(s *cstyle) (string, bool) { return fmtPose(s.Pose), s.Pose != style.Transform{} },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				s.Pose, err = toPose(x)
				if err == nil {
					sa.Mark(s.p(), sa.UPoseX)
				}
			}
			return err
		},
		unset: func(s *cstyle) { s.Pose = style.Transform{} }},
	{name: "Transforms", get: func(s *cstyle) (string, bool) {
		if s.Transforms == nil {
			return "nil", false
		}
		return fmtTransforms(*s.Transforms), true
	}},
	boolField("BackfaceHidden", false, func(s *cstyle) *bool { return &s.BackfaceHidden }),
	boolField("Collapse", false, func(s *cstyle) *bool { return &s.Collapse }),
	{name: "Cursor",
		get: func(s *cstyle) (string, bool) { return fmtCursor(s.Cursor), s.Cursor != 0 },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				s.Cursor, err = toCursor(x)
			}
			return err
		},
		unset: func(s *cstyle) { s.Cursor = 0 }},
	floatField("Blur", false, func(s *cstyle) *float32 { return &s.Blur }),
	{name: "Font", text: true,
		get: func(s *cstyle) (string, bool) { return fmt.Sprintf("%q", s.Font), s.Font != "" },
		set: func(s *cstyle, xs []valExpr, raw string) error {
			s.Font = toString(xs, raw)
			return nil
		},
		unset: func(s *cstyle) { s.Font = "" }},
	floatField("FontSize", true, func(s *cstyle) *float32 { return &s.FontSize }),
	{name: "FontWeight", text: true,
		get: func(s *cstyle) (string, bool) { return fmtWeight(s.FontWeight), s.FontWeight != 0 },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				s.FontWeight, err = toWeight(x)
			}
			return err
		},
		unset: func(s *cstyle) { s.FontWeight = 0 }},
	boolField("Italic", true, func(s *cstyle) *bool { return &s.Italic }),
	colorField("TextColor", true, func(s *cstyle) *style.Color { return &s.TextColor }),
	floatField("LineHeight", true, func(s *cstyle) *float32 { return &s.LineHeight }),
	floatField("LetterSpacing", true, func(s *cstyle) *float32 { return &s.LetterSpacing }),
	enumField("TextAlign", true, alignNames, func(s *cstyle) *style.Alignment { return &s.TextAlign }),
	{name: "MaxLines",
		get: func(s *cstyle) (string, bool) { return fmt.Sprint(s.MaxLines), s.MaxLines != 0 },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err != nil {
				return err
			}
			n, err := toNum(x)
			s.MaxLines = int(n)
			return err
		},
		unset: func(s *cstyle) { s.MaxLines = 0 }},
	boolField("NoWrap", false, func(s *cstyle) *bool { return &s.NoWrap }),
	boolField("SingleLine", false, func(s *cstyle) *bool { return &s.SingleLine }),
	boolField("Underline", true, func(s *cstyle) *bool { return &s.Underline }),
	boolField("Strikethrough", true, func(s *cstyle) *bool { return &s.Strikethrough }),
	floatField("FixedLineHeight", true, func(s *cstyle) *float32 { return &s.FixedLineHeight }),
	boolField("WavyUnderline", true, func(s *cstyle) *bool { return &s.WavyUnderline }),
	boolField("DottedUnderline", true, func(s *cstyle) *bool { return &s.DottedUnderline }),
	colorField("DecorationColor", true, func(s *cstyle) *style.Color { return &s.DecorationColor }),
	floatField("DecorationThickness", true, func(s *cstyle) *float32 { return &s.DecorationThickness }),
	floatField("UnderlineOffset", true, func(s *cstyle) *float32 { return &s.UnderlineOffset }),
	floatField("BaselineShift", false, func(s *cstyle) *float32 { return &s.BaselineShift }),
	colorField("TextBackground", true, func(s *cstyle) *style.Color { return &s.TextBackground }),
	{name: "TextStroke", text: true,
		get: func(s *cstyle) (string, bool) { return fmtTextStroke(s.TextStroke), s.TextStroke != textStroke{} },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				s.TextStroke, err = toTextStroke(x)
			}
			return err
		},
		unset: func(s *cstyle) { s.TextStroke = textStroke{} }},
	{name: "TextShadow", text: true,
		get: func(s *cstyle) (string, bool) { return fmtTextShadow(s.TextShadow), s.TextShadow != textShadow{} },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err == nil {
				s.TextShadow, err = toTextShadow(x)
			}
			return err
		},
		unset: func(s *cstyle) { s.TextShadow = textShadow{} }},
	stringField("FontFeatures", true, func(s *cstyle) *string { return &s.FontFeatures }),
	floatField("TabSize", true, func(s *cstyle) *float32 { return &s.TabSize }),
	boolField("Balance", false, func(s *cstyle) *bool { return &s.Balance }),
	boolField("Pretty", false, func(s *cstyle) *bool { return &s.Pretty }),
	breakAllField(),
	stringField("Ellipsis", false, func(s *cstyle) *string { return &s.Ellipsis }),
	colorField("SelectionColor", true, func(s *cstyle) *style.Color { return &s.SelectionColor }),
	colorField("CaretColor", true, func(s *cstyle) *style.Color { return &s.CaretColor }),
	colorField("PlaceholderColor", true, func(s *cstyle) *style.Color { return &s.PlaceholderColor }),
	floatField("CaretWidth", true, func(s *cstyle) *float32 { return &s.CaretWidth }),
	textBoxTrimField(),
	textBoxEdgeField(),
	{name: "Transition",
		get: func(s *cstyle) (string, bool) { return fmtTransition(s.Transition), s.Transition != nil },
		set: func(s *cstyle, xs []valExpr, _ string) error {
			x, err := one(xs)
			if err != nil {
				return err
			}
			t, err := toTransition(x)
			if err == nil {
				s.Transition = t
			}
			return err
		},
		unset: func(s *cstyle) { s.Transition = nil }},
}

// fieldIndex returns the index of the field named name, -1 for none.
func fieldIndex(name string) int {
	for i := range styleFields {
		if strings.EqualFold(styleFields[i].name, name) {
			return i
		}
	}
	return -1
}

// The styles of a Style: its own (inspOwn), and those of its states.
const (
	inspOwn = iota
	inspHover
	inspPressed
	inspFocused
	inspFocusVisible
	inspDisabled
	inspChecked
	inspInvalid
	inspFocusWithin
	inspGroupHover
	inspGroupPressed
	inspGroupFocusWithin
	inspEnter
	inspExit
)

var subStyleNames = [...]string{"Style", "Hover", "Pressed", "Focused", "FocusVisible", "Disabled", "Checked", "Invalid",
	"FocusWithin", "GroupHover", "GroupPressed", "GroupFocusWithin", "Enter", "Exit"}

// subStyle returns the style of s that sub names: s itself, or a state's,
// nil when s has none.
func subStyle(s *cstyle, sub int) **cstyle {
	switch sub {
	case inspHover:
		return &s.Hover
	case inspPressed:
		return &s.Pressed
	case inspFocused:
		return &s.Focused
	case inspFocusVisible:
		return &s.FocusVisible
	case inspDisabled:
		return &s.Disabled
	case inspChecked:
		return &s.Checked
	case inspInvalid:
		return &s.Invalid
	case inspFocusWithin:
		return &s.FocusWithin
	case inspGroupHover:
		return &s.GroupHover
	case inspGroupPressed:
		return &s.GroupPressed
	case inspGroupFocusWithin:
		return &s.GroupFocusWithin
	case inspEnter:
		return &s.Enter
	case inspExit:
		return &s.Exit
	}
	return nil
}

// inspEdit is a change the Styles tab made to a field of an element's
// style or of one of its states' (sub): the value typed, or the field
// turned off.
type inspEdit struct {
	sub   int
	field int
	value string
	off   bool
	// name is the name typed of a field Style has not (field -1).
	name string
}

// fieldUnits returns the units of the resolved style the field i is
// made of, which an edit marks set and turning it off unsets: its own,
// the sides of Padding, Margin and Borders, the parts of Pose.
func fieldUnits(i int) []uint {
	unitsOnce.Do(func() {
		unitsOf = make([][]uint, len(styleFields))
		for i := range styleFields {
			name := styleFields[i].name
			for u, unit := range sa.UnitNames {
				rest, ok := strings.CutPrefix(unit, name)
				switch {
				case !ok:
					continue
				case rest == "",
					name == "Pose",
					(name == "Padding" || name == "Margin" || name == "Borders" || name == "HitSlop") &&
						(rest == "Top" || rest == "Right" || rest == "Bottom" || rest == "Left" || rest == "Flags"):
					unitsOf[i] = append(unitsOf[i], uint(u))
				}
			}
		}
	})
	return unitsOf[i]
}

var (
	unitsOnce sync.Once
	unitsOf   [][]uint
)

// stateUnits are the units of the styles of states, by inspHover….
var stateUnits = [...]uint{inspHover: sa.UHover, inspPressed: sa.UPressed, inspFocused: sa.UFocused,
	inspFocusVisible: sa.UFocusVisible, inspDisabled: sa.UDisabled, inspChecked: sa.UChecked, inspInvalid: sa.UInvalid,
	inspFocusWithin: sa.UFocusWithin, inspGroupHover: sa.UGroupHover, inspGroupPressed: sa.UGroupPressed,
	inspGroupFocusWithin: sa.UGroupFocusWithin, inspEnter: sa.UEnter, inspExit: sa.UExit}

// setIn reports whether s sets the field i: a value other than its zero,
// or a zero an attribute gave (s.Width(0)).
func setIn(s *cstyle, i int) (string, bool) {
	v, ok := styleFields[i].get(s)
	if !ok {
		if slices.ContainsFunc(fieldUnits(i), s.has) {
			return v, true
		}
	}
	return v, ok
}

// applyEdits returns s with edits applied, and the edits that do not
// apply (a value that does not parse). A field typed is set, even to its
// zero value, as an attribute of zero sets it; a field turned off is not.
func applyEdits(s cstyle, edits []inspEdit) (cstyle, []bool) {
	bad := make([]bool, len(edits))
	for i, ed := range edits {
		target := &s
		if ed.sub != inspOwn {
			p := subStyle(&s, ed.sub)
			var c cstyle
			if *p != nil {
				c = **p
			}
			// A copy: the style the app shares stays as it is.
			*p = &c
			target = &c
			sa.Mark(s.p(), stateUnits[ed.sub])
		}
		if ed.field < 0 {
			bad[i] = true
			continue
		}
		f := &styleFields[ed.field]
		if f.set == nil {
			bad[i] = true
			continue
		}
		if ed.off || strings.TrimSpace(ed.value) == "" {
			f.unset(target)
			for _, u := range fieldUnits(ed.field) {
				sa.Unset(target.p(), u)
			}
			continue
		}
		xs, err := parseValues(ed.value)
		if err == nil {
			c := *target
			if err = f.set(&c, xs, ed.value); err == nil {
				*target = c
				for _, u := range fieldUnits(ed.field) {
					sa.Mark(target.p(), u)
				}
			}
		}
		bad[i] = err != nil
	}
	return s, bad
}

// declarations returns the fields s sets, as "Name: value", in order.
func declarations(s *cstyle) []inspDecl {
	var out []inspDecl
	for i := range styleFields {
		if v, ok := setIn(s, i); ok {
			out = append(out, inspDecl{field: i, name: styleFields[i].name, value: v})
		}
	}
	return out
}

// inspDecl is a field a style sets, as the Styles tab shows it.
type inspDecl struct {
	field       int
	name, value string
	// off says the inspector turned it off; edited that it changed it;
	// bad that what was typed does not parse; inherited names the
	// element it comes from.
	off, edited, bad bool
	inherited        string
	// from is the element an inherited field comes from.
	from nodeID
}

// styleAttrs writes what s sets as Go: the attributes giving it, its
// states' included (s.Width(100), s.Hover(s.Opacity(0.8))).
func styleAttrs(s *cstyle) string {
	var parts []string
	for _, d := range declarations(s) {
		parts = append(parts, attrCall(d.name, d.value))
	}
	for sub := inspHover; sub <= inspExit; sub++ {
		if p := *subStyle(s, sub); p != nil {
			parts = append(parts, valuePkg+subStyleNames[sub]+"("+styleAttrs(p)+")")
		}
	}
	return strings.Join(parts, ", ")
}

// attrCall writes the attribute setting the field name to value, which
// is the value as the Styles tab writes it: s.Width(100), s.Padding(8,
// 12).
func attrCall(name, value string) string {
	// args returns the arguments of value, a call of fn, or value.
	args := func(fn string) string {
		if a, ok := strings.CutPrefix(value, valuePkg+fn+"("); ok {
			return strings.TrimSuffix(a, ")")
		}
		return value
	}
	switch name {
	case "Padding", "Margin", "HitSlop":
		return valuePkg + name + "(" + args("Pad") + ")"
	case "Borders":
		return valuePkg + "BorderWidth(" + args("Pad") + ")"
	case "Corners":
		return valuePkg + "Radius(" + args("Round") + ")"
	case "Opacity":
		return valuePkg + "Opacity(" + args("Frac") + ")"
	case "Shadows":
		return valuePkg + "Shadow(" + value + ")"
	case "Start", "End":
		return valuePkg + "Inset" + name + "(" + value + ")"
	case "Gradient":
		return stylePkg + "GradientFill(" + value + ")"
	case "BorderGradient":
		return stylePkg + "BorderGradient(" + value + ")"
	case "Transition":
		return stylePkg + "Animate(" + value + ")"
	case "TextStroke", "TextShadow", "Attach":
		return value // a call already
	}
	return valuePkg + name + "(" + value + ")"
}

// changesAsGo writes what the Styles tab changed, by element: the
// attributes to give after the element's (its properties, a state's
// whole), and the properties turned off, to remove from where the view
// sets them.
func (in *inspector) changesAsGo() string {
	var b strings.Builder
	e := in.e
	for _, id := range in.editOrder {
		ed := in.edits[id]
		if ed == nil || !e.alive(id, ed.gen) || len(ed.list) == 0 {
			continue
		}
		orig := *e.styles.get(ed.orig)
		now, bad := applyEdits(orig, ed.list)
		base := e.styles.get(e.n(id).base)
		var set cstyle
		var removed []string
		for sub := range inspEnter + 1 {
			changed := false
			for _, x := range ed.list {
				if x.sub == sub {
					changed = true
				}
			}
			if !changed {
				continue
			}
			if sub != inspOwn {
				*subStyle(&set, sub) = *subStyle(&now, sub)
				continue
			}
			for _, x := range ed.list {
				if x.sub != inspOwn || x.field < 0 {
					continue
				}
				f := &styleFields[x.field]
				if v, ok := f.get(&now); ok {
					c := set
					if xs, err := parseValues(v); err == nil && f.set(&c, xs, v) == nil {
						set = c
						for _, u := range fieldUnits(x.field) {
							sa.Mark(set.p(), u)
						}
					}
					continue
				}
				if v, ok := f.get(&orig); ok {
					note := f.name + " (" + v + ")"
					if _, own := f.get(base); own {
						note += ", which the widget sets: override it"
					}
					removed = append(removed, note)
				}
			}
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("// " + in.describeNode(id))
		if src := in.sourceOf(id); src != "" {
			// Where the app made it, to find the code to change.
			b.WriteString(" (" + shortSource(src) + ")")
		}
		b.WriteByte('\n')
		if !set.equal(&cstyle{}) {
			b.WriteString(".Style(" + styleAttrs(&set) + ")\n")
		}
		for _, r := range removed {
			b.WriteString("// Remove " + r + "\n")
		}
		// What was typed that does not read, which the code leaves out.
		for i, x := range ed.list {
			if !bad[i] {
				continue
			}
			name := x.name
			if x.field >= 0 {
				name = styleFields[x.field].name
			}
			if x.sub != inspOwn {
				name = subStyleNames[x.sub] + "." + name
			}
			b.WriteString("// Not understood: " + name + ": " + x.value + "\n")
		}
	}
	return b.String()
}
