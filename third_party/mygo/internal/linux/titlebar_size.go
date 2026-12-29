//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"fmt"
	"slices"
	"strings"
)

// controlsBase is the theme's own sizing of a title bar and its window
// controls, in DIPs: the height of a header bar, the size of the icon a
// title button draws, and face, the natural size of the button's image
// child when the theme pads it into a larger hover target (such as
// Default's 30 DIP circle around a 16 DIP icon). background is set when
// the theme draws that icon as the button's background image, as Breeze
// does, rather than in its image child.
type controlsBase struct {
	bar, icon, face int
	background      bool
}

// controlsClassForHeight names the CSS class that sizes a hidden title
// bar's header bars at height.
func controlsClassForHeight(height int) string {
	return fmt.Sprintf("mygo-height-%d", height)
}

// controlsSizeRequest returns the size a hidden title bar's header bar asks
// GTK for at height: its natural width, and height.
func controlsSizeRequest(height int) (int32, int32) {
	return -1, int32(height)
}

// controlsCSSForHeight returns the CSS that gives a hidden title bar's
// header bars, and their window controls, the sizes TitleBarHeight asks
// for. The theme's own title bar height and icon size, measured before
// TitleBarHeight resizes a bar, keep the buttons at the theme's proportion
// of the bar: GTK stretches a button's box with its header bar but draws
// its icon at the theme's size, so the icon would stay small in a taller
// bar (#4402).
func controlsCSSForHeight(height int, base controlsBase) string {
	if height <= 0 {
		return ""
	}
	class := "headerbar.mygo-window-controls." + controlsClassForHeight(height)
	icon := 0
	if base.bar > 0 && base.icon > 0 {
		icon = (base.icon*height + base.bar/2) / base.bar
	}
	if icon <= 0 {
		return class + " { min-height: 0; }"
	}
	if base.background {
		return fmt.Sprintf(`%[1]s { min-height: 0; }
%[1]s windowcontrols button { min-width: %[2]dpx; min-height: %[2]dpx; background-size: %[2]dpx %[2]dpx; }`, class, icon)
	}
	if base.face > base.icon {
		face := max((base.face*height+base.bar/2)/base.bar, icon)
		return fmt.Sprintf(`%[1]s { min-height: 0; }
%[1]s windowcontrols button > image { -gtk-icon-size: %[2]dpx; min-width: %[3]dpx; min-height: %[3]dpx; }`, class, icon, face)
	}
	return fmt.Sprintf(`%[1]s { min-height: 0; }
%[1]s windowcontrols button > image { -gtk-icon-size: %[2]dpx; }`, class, icon)
}

// controlsTheme remembers the metrics measured for a GTK theme, so that
// every window of the theme measures them once. Main thread only.
var controlsTheme struct {
	name string
	base controlsBase
}

var (
	// controlsSizeProvider holds the active CSS for all TitleBarHeight
	// values used so far, replaced when a new height is requested or the
	// GTK theme changes. Main thread only.
	controlsSizeProvider ptr
	controlsSizedHeights []int
)

// applyControlsHeightCSS ensures height's scaled window-control rules are
// loaded in the display's controlsSizeProvider. Main thread only.
func applyControlsHeightCSS(height int) {
	if height <= 0 || slices.Contains(controlsSizedHeights, height) {
		return
	}
	controlsSizedHeights = append(controlsSizedHeights, height)
	refreshControlsSizeCSS()
}

// refreshControlsSizeCSS rebuilds controlsSizeProvider for every requested
// TitleBarHeight using the active GTK theme's metrics. Main thread only.
func refreshControlsSizeCSS() {
	if len(controlsSizedHeights) == 0 {
		return
	}
	display := gdkDisplayGetDefault()
	if display == 0 {
		return
	}
	base := controlsBaseOfTheme()
	var b strings.Builder
	for _, h := range controlsSizedHeights {
		if css := controlsCSSForHeight(h, base); css != "" {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(css)
		}
	}
	if controlsSizeProvider != 0 {
		gtkStyleContextRemoveProviderForDisplay(display, controlsSizeProvider)
		gObjectUnref(controlsSizeProvider)
		controlsSizeProvider = 0
	}
	if b.Len() == 0 {
		return
	}
	provider := gtkCSSProviderNew()
	gtkCSSProviderLoadFromString(provider, cs(b.String()))
	gtkStyleContextAddProviderForDisplay(display, provider, priorityApplication)
	controlsSizeProvider = provider
}

// controlsThemeChanged re-measures the theme and refreshes sized hidden
// title bars when gtk-theme-name changes at run time. Main thread only.
func controlsThemeChanged() {
	controlsTheme.name = ""
	controlsTheme.base = controlsBase{}
	if len(controlsSizedHeights) == 0 {
		return
	}
	refreshControlsSizeCSS()
	for _, w := range theBackend.windows {
		if !w.closed && w.controls != nil && w.opts.TitleBarHeight > 0 {
			w.measureControls()
		}
	}
}

// controlsBaseOfTheme returns the theme's own title bar and window control
// sizes, measured from a header bar it never shows. Main thread only.
func controlsBaseOfTheme() controlsBase {
	name := ""
	if settings := gtkSettingsGetDefault(); settings != 0 {
		name = gtkThemeName(settings)
	}
	if name == controlsTheme.name && controlsTheme.base.bar > 0 {
		return controlsTheme.base
	}
	controlsTheme.name, controlsTheme.base = name, measureControlsBase()
	return controlsTheme.base
}

// measureControlsBase measures the theme's own header bar and the icon of
// one of its window controls, in DIPs. GTK lays a header bar's buttons out
// only in a window, which it never shows here. The bar and its button face
// are measured untouched first; then a temporary sheet clears the image's
// min size, so that a theme which pads its image into a hover circle, as
// Default does, also gives the icon's own size.
func measureControlsBase() controlsBase {
	display := gdkDisplayGetDefault()
	if display == 0 {
		return controlsBase{}
	}
	win := gtkWindowNew()
	defer gtkWindowDestroy(win)
	bar := gtkHeaderBarNew()
	gtkHeaderBarSetDecorationLayout(bar, cs(":close"))
	gtkWidgetAddCSSClass(bar, cs("titlebar"))
	gtkWindowSetTitlebar(win, bar)
	var minimum, width, height int32
	gtkWidgetMeasure(bar, gtkOrientationHorizontal, -1, &minimum, &width, nil, nil)
	gtkWidgetMeasure(bar, gtkOrientationVertical, width, &minimum, &height, nil, nil)
	base := controlsBase{bar: int(height)}
	_, buttons := buttonsOf(bar)
	if len(buttons) == 0 {
		return base
	}
	button := buttons[0]
	image := gtkWidgetGetFirstChild(button)
	if controlsStyleBound() {
		if ctx := gtkWidgetGetStyleContext(button); ctx != 0 {
			var padding, border, margin gtkBorder
			gtkStyleContextGetPadding(ctx, &padding)
			gtkStyleContextGetBorder(ctx, &border)
			gtkStyleContextGetMargin(ctx, &margin)
			background := false
			if image != 0 {
				if ictx := gtkWidgetGetStyleContext(image); ictx != 0 {
					var color gdkRGBA
					gtkStyleContextGetColor(ictx, &color)
					background = color.A == 0
				}
			}
			if background {
				// The theme draws the icon as the button's background
				// image (Breeze), so the image child's size is not the
				// icon's: the button's content box is.
				var minimumWidth, naturalWidth, minimumHeight, naturalHeight int32
				gtkWidgetMeasure(button, gtkOrientationHorizontal, -1, &minimumWidth, &naturalWidth, nil, nil)
				gtkWidgetMeasure(button, gtkOrientationVertical, naturalWidth, &minimumHeight, &naturalHeight, nil, nil)
				icon := int(naturalHeight) - int(padding.Top) - int(padding.Bottom) -
					int(border.Top) - int(border.Bottom) - int(margin.Top) - int(margin.Bottom)
				if icon > 0 {
					base.icon, base.background = icon, true
				}
				return base
			}
		}
	}
	if image != 0 {
		var faceWidth, faceHeight int32
		gtkWidgetMeasure(image, gtkOrientationHorizontal, -1, nil, &faceWidth, nil, nil)
		gtkWidgetMeasure(image, gtkOrientationVertical, faceWidth, nil, &faceHeight, nil, nil)
		face := max(int(faceWidth), int(faceHeight))
		if icon := measureControlsIcon(display); icon > 0 {
			base.icon = icon
			if face > icon {
				base.face = face
			}
		} else if face > 0 {
			base.icon = face
		}
	}
	return base
}

// measureControlsIcon measures the icon child of a title button with its
// min-width and min-height cleared, in a fresh unshown window so GTK
// resolves the temporary sheet without waiting for a frame tick.
func measureControlsIcon(display ptr) int {
	clear := gtkCSSProviderNew()
	gtkCSSProviderLoadFromString(clear, cs("headerbar.mygo-measuring windowcontrols button > image { min-width: 0; min-height: 0; }"))
	gtkStyleContextAddProviderForDisplay(display, clear, priorityUser)
	defer func() {
		gtkStyleContextRemoveProviderForDisplay(display, clear)
		gObjectUnref(clear)
	}()
	win := gtkWindowNew()
	defer gtkWindowDestroy(win)
	bar := gtkHeaderBarNew()
	gtkWidgetAddCSSClass(bar, cs("mygo-measuring"))
	gtkHeaderBarSetDecorationLayout(bar, cs(":close"))
	gtkWidgetAddCSSClass(bar, cs("titlebar"))
	gtkWindowSetTitlebar(win, bar)
	_, buttons := buttonsOf(bar)
	if len(buttons) == 0 {
		return 0
	}
	image := gtkWidgetGetFirstChild(buttons[0])
	if image == 0 {
		return 0
	}
	var imageWidth, imageHeight int32
	gtkWidgetMeasure(image, gtkOrientationHorizontal, -1, nil, &imageWidth, nil, nil)
	gtkWidgetMeasure(image, gtkOrientationVertical, imageWidth, nil, &imageHeight, nil, nil)
	return max(int(imageWidth), int(imageHeight))
}

// GtkBorder holds the padding, border or margin GTK resolves for a
// widget, in its left, right, top and bottom fields.
type gtkBorder struct {
	Left, Right, Top, Bottom int16
}

var (
	gtkStyleContextGetPadding func(ctx ptr, padding *gtkBorder)
	gtkStyleContextGetBorder  func(ctx ptr, border *gtkBorder)
	gtkStyleContextGetMargin  func(ctx ptr, margin *gtkBorder)
	gtkStyleContextGetColor   func(ctx ptr, color *gdkRGBA)
	controlsStyleBindable     bool
	controlsStyleBoundOnce    bool
)

// controlsStyleBound binds what measureControlsBase reads a button's
// padding, border and margin, and its image's color, with.
func controlsStyleBound() bool {
	if !controlsStyleBoundOnce {
		controlsStyleBoundOnce = true
		if gtkWidgetGetStyleContext == nil {
			bind(libGTK, &gtkWidgetGetStyleContext, "gtk_widget_get_style_context")
		}
		controlsStyleBindable = gtkWidgetGetStyleContext != nil &&
			bind(libGTK, &gtkStyleContextGetPadding, "gtk_style_context_get_padding") &&
			bind(libGTK, &gtkStyleContextGetBorder, "gtk_style_context_get_border") &&
			bind(libGTK, &gtkStyleContextGetMargin, "gtk_style_context_get_margin") &&
			bind(libGTK, &gtkStyleContextGetColor, "gtk_style_context_get_color")
	}
	return controlsStyleBindable
}
