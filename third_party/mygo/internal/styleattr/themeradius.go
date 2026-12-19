package styleattr

import "unsafe"

var themeRadiusOp = Op{Name: "themeRadius", Unit: UThemeRadius, Decode: func(d unsafe.Pointer, x Attr) {
	Put(d, OffThemeRadius, UThemeRadius, x.a != 0)
}}

// ThemeRadius marks a widget's base style whose corners follow the
// theme's Radius: its Radius and Corners are made for a Radius of 6 and
// move by what the theme's differs from it, as the built-in controls'
// took the theme's before 1.0. Package ui composes it (composeStyle); the
// widgets outside it (the code editor's, the rich text editor's) put it
// in their base styles too.
func ThemeRadius() Attr { return Attr{op: &themeRadiusOp, a: 1} }
