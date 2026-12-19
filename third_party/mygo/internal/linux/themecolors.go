//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "strings"

// The colors of an appearance the app chose. The user's gtk.css, which
// GTK loads at GTK_STYLE_PROVIDER_PRIORITY_USER, above the theme, may
// define the theme's named colors for the desktop's appearance: KDE's
// imports colors.css, the colors of the desktop's color scheme under the
// names Breeze's theme draws with (theme_fg_color_breeze and the others),
// and keeps them whichever variant of the theme GTK loads. An app that
// chose the other appearance would get the dark variant's widgets in the
// light scheme's colors, as dark title buttons over its dark page
// (#3701). Where the colors GTK resolves do not have the appearance the
// app chose, the theme's own colors of that variant come back, as
// Firefox takes another theme where its dark or light one does not
// change the colors: a provider of their definitions at the user's
// priority, added after the user's gtk.css, under the app's own sheet
// (Theme.SetGTKCSS). Where they have it, the desktop's colors stay, a
// color scheme of the user's own included.

var (
	// themeColors is the provider of the theme's colors, 0 for none. Main
	// thread only.
	themeColors ptr
	// settingSource is true while SetSource changes GTK's settings, which
	// keepThemeColors follows once they are all set.
	settingSource bool

	gtkCSSProviderLoadNamed               func(p ptr, name, variant *byte)
	gtkCSSProviderToString                func(p ptr) ptr
	gtkWidgetGetStyleContext              func(w ptr) ptr
	gtkStyleContextLookupColor            func(ctx ptr, name *byte, color *gdkRGBA) bool
	gtkLabelNewForThemeColors             func(text *byte) ptr
	themeColorsBound, themeColorsBindable bool
)

// bindThemeColors binds what keepThemeColors calls, once.
func bindThemeColors() bool {
	if !themeColorsBound {
		themeColorsBound = true
		t := libGTK
		themeColorsBindable = bind(t, &gtkCSSProviderLoadNamed, "gtk_css_provider_load_named") &&
			bind(t, &gtkCSSProviderToString, "gtk_css_provider_to_string") &&
			bind(t, &gtkWidgetGetStyleContext, "gtk_widget_get_style_context") &&
			bind(t, &gtkStyleContextLookupColor, "gtk_style_context_lookup_color") &&
			bind(t, &gtkLabelNewForThemeColors, "gtk_label_new")
	}
	return themeColorsBindable
}

// keepThemeColors gives the app the theme's colors of the appearance it
// chose where the colors GTK resolves have the other. Main thread only.
func keepThemeColors() {
	if settingSource {
		return
	}
	display := gdkDisplayGetDefault()
	if display == 0 {
		return
	}
	if themeColors != 0 {
		gtkStyleContextRemoveProviderForDisplay(display, themeColors)
		gObjectUnref(themeColors)
		themeColors = 0
	}
	if themeSource != "light" && themeSource != "dark" || !bindThemeColors() {
		return
	}
	dark := themeSource == "dark"
	if resolved, ok := resolvedDark(); !ok || resolved == dark {
		return
	}
	var variant *byte
	if dark {
		variant = cs("dark")
	}
	theme := gtkCSSProviderNew()
	gtkCSSProviderLoadNamed(theme, cs(gtkThemeName(gtkSettingsGetDefault())), variant)
	colors := colorDefinitions(takeStr(gtkCSSProviderToString(theme)))
	gObjectUnref(theme)
	if colors == "" {
		return
	}
	themeColors = gtkCSSProviderNew()
	gtkCSSProviderLoadFromString(themeColors, cs(colors))
	gtkStyleContextAddProviderForDisplay(display, themeColors, priorityUser)
	// The app's sheet stays above: of providers of one priority, the one
	// added last wins.
	if styleProvider != 0 {
		gtkStyleContextRemoveProviderForDisplay(display, styleProvider)
		gtkStyleContextAddProviderForDisplay(display, styleProvider, priorityUser)
	}
}

// resolvedDark reports whether the background GTK resolves for windows,
// theme_bg_color (or GTK 4's window_bg_color), is dark, and false where
// neither is defined.
func resolvedDark() (dark, ok bool) {
	label := gObjectRefSink(gtkLabelNewForThemeColors(nil))
	defer gObjectUnref(label)
	ctx := gtkWidgetGetStyleContext(label)
	var c gdkRGBA
	for _, name := range [...]string{"theme_bg_color", "window_bg_color"} {
		if gtkStyleContextLookupColor(ctx, cs(name), &c) {
			return isDarkColor(c), true
		}
	}
	return false, false
}

// isDarkColor reports whether c, opaque, is darker than middle gray, by
// its relative luminance.
func isDarkColor(c gdkRGBA) bool {
	return 0.2126*c.R+0.7152*c.G+0.0722*c.B < 0.5
}

// colorDefinitions returns the @define-color rules of a style sheet as
// gtk_css_provider_to_string prints it, one a line.
func colorDefinitions(css string) string {
	var b strings.Builder
	for line := range strings.Lines(css) {
		if strings.HasPrefix(line, "@define-color ") {
			b.WriteString(line)
		}
	}
	return b.String()
}

// themeNameChanged is the user data of cbThemeChanged's handler of
// gtk-theme-name.
const themeNameChanged ptr = 1
