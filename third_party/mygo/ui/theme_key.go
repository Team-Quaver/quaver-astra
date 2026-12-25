package ui

import "maps"

// ThemeKey names a value of type T a component library adds to a Theme.
// Its identity is its address. Share the pointer between the code that
// sets the value and the components that read it. A zero ThemeKey is
// usable by address. Copying the key itself creates a different key.
type ThemeKey[T any] struct {
	_ byte // distinct keys must have distinct addresses
}

type themeExtensions = map[any]any

// NewThemeKey returns a new key, independent of every other key, even
// those of the same type.
//
//	var blur = ui.NewThemeKey[float32]()
//	t := blur.With(ui.LightTheme(), 26)
//	radius, ok := blur.Lookup(t)
func NewThemeKey[T any]() *ThemeKey[T] { return new(ThemeKey[T]) }

// With returns a copy of base with k set to value. A nil base starts at
// LightTheme. With panics on a nil key. Copies made by WithAccent,
// WithPreferences and inactive windows keep the values. Treat them as
// immutable. Copies share the underlying data of slices and maps.
func (k *ThemeKey[T]) With(base *Theme, value T) *Theme {
	if k == nil {
		panic("ui: nil ThemeKey")
	}
	if base == nil {
		base = LightTheme()
	}
	t := *base
	values := make(themeExtensions)
	if base.extensions != nil {
		maps.Copy(values, *base.extensions)
	}
	values[k] = value
	t.extensions = &values
	return &t
}

// Lookup returns the value for k and whether it is present. A missing key
// or a nil theme gives the zero value of T and false.
func (k *ThemeKey[T]) Lookup(t *Theme) (T, bool) {
	if t == nil || t.extensions == nil {
		var zero T
		return zero, false
	}
	v, ok := (*t.extensions)[k]
	// A present nil interface has no dynamic type to assert.
	value, _ := v.(T)
	return value, ok
}
