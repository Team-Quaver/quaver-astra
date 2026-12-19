//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

var (
	iconOnce sync.Once

	gFileQueryInfo             func(file ptr, attributes *byte, flags uint32, cancellable ptr, gerr *ptr) ptr
	gFileInfoGetIcon           func(info ptr) ptr
	gDesktopAppInfoNewFromFile func(path *byte) ptr
	gAppInfoGetIcon            func(info ptr) ptr
	gtkIconThemeGetForDisplay  func(display ptr) ptr
	gtkIconThemeLookupByGicon  func(theme, icon ptr, size, scale int32, direction, flags uint32) ptr
	gtkIconPaintableGetFile    func(paintable ptr) ptr
	gdkPixbufNewFromFileAtSize func(path *byte, width, height int32, gerr *ptr) ptr
	gContentTypeGuess          func(filename *byte, data ptr, size uintptr, uncertain *int32) ptr
	gContentTypeGetIcon        func(contentType ptr) ptr
)

func loadIcons() {
	iconOnce.Do(func() {
		mustBind(libGIO, &gFileQueryInfo, "g_file_query_info")
		mustBind(libGIO, &gFileInfoGetIcon, "g_file_info_get_icon")
		mustBind(libGIO, &gDesktopAppInfoNewFromFile, "g_desktop_app_info_new_from_filename")
		mustBind(libGIO, &gAppInfoGetIcon, "g_app_info_get_icon")
		mustBind(libGTK, &gtkIconThemeGetForDisplay, "gtk_icon_theme_get_for_display")
		mustBind(libGTK, &gtkIconThemeLookupByGicon, "gtk_icon_theme_lookup_by_gicon")
		mustBind(libGTK, &gtkIconPaintableGetFile, "gtk_icon_paintable_get_file")
		mustBind(libPixbuf, &gdkPixbufNewFromFileAtSize, "gdk_pixbuf_new_from_file_at_size")
		mustBind(libGIO, &gFileGetPath, "g_file_get_path")
		mustBind(libGIO, &gContentTypeGuess, "g_content_type_guess")
		mustBind(libGIO, &gContentTypeGetIcon, "g_content_type_get_icon")
	})
}

// FileIcon returns the icon the file manager shows for a file or a folder,
// that of its content type (GIO's standard::icon), or the icon of the
// application of a desktop entry, from the icon theme at size by size
// pixels. Where the theme has no icon of the application, a desktop entry
// gets that of its content type, as other files do.
func (shell) FileIcon(path string, size int) ([]byte, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	loadIcons()
	if strings.HasSuffix(path, ".desktop") {
		if app := gDesktopAppInfoNewFromFile(cs(path)); app != 0 {
			png := themeIcon(gAppInfoGetIcon(app), size)
			gObjectUnref(app)
			if png != nil {
				return png, nil
			}
		}
	}
	f := gFileNewForPath(cs(path))
	var gerr ptr
	info := gFileQueryInfo(f, cs("standard::icon"), 0, 0, &gerr)
	gObjectUnref(f)
	if info == 0 {
		return nil, gErr(gerr)
	}
	defer gObjectUnref(info)
	if png := themeIcon(gFileInfoGetIcon(info), size); png != nil {
		return png, nil
	}
	return nil, fmt.Errorf("mygo: the icon theme has no icon for %q", path)
}

// TypeIcon returns the icon the file manager shows for files with the
// extension ext: that of the content type GIO guesses from such a name,
// from the icon theme at size by size pixels.
func (shell) TypeIcon(ext string, size int) ([]byte, error) {
	loadIcons()
	ct := gContentTypeGuess(cs("file."+ext), 0, 0, nil)
	icon := gContentTypeGetIcon(ct)
	gFree(ct)
	png := themeIcon(icon, size)
	gObjectUnref(icon)
	if png == nil {
		return nil, fmt.Errorf("mygo: the icon theme has no icon for files of type %q", ext)
	}
	return png, nil
}

// themeIcon draws a GIcon from the icon theme at size by size pixels, or
// returns nil where the theme has none of its names.
func themeIcon(icon ptr, size int) []byte {
	if icon == 0 {
		return nil
	}
	// GIO's themed icons list their generic names themselves. GTK 4 always
	// finds an icon, its "image-missing" where the theme has none of the
	// names: that one is no icon of the file.
	display := gdkDisplayGetDefault()
	if display == 0 {
		return nil
	}
	const ltr = 1 // GTK_TEXT_DIR_LTR
	paintable := gtkIconThemeLookupByGicon(gtkIconThemeGetForDisplay(display), icon, int32(size), 1, ltr, 0)
	if paintable == 0 {
		return nil
	}
	defer gObjectUnref(paintable)
	file := gtkIconPaintableGetFile(paintable)
	if file == 0 {
		return nil
	}
	path := takeStr(gFileGetPath(file))
	gObjectUnref(file)
	if path == "" || strings.Contains(path, "image-missing") {
		return nil
	}
	// The icon at size by size pixels, as GTK 3's GTK_ICON_LOOKUP_FORCE_SIZE
	// drew it: scaled to fit, its aspect kept.
	pix := gdkPixbufNewFromFileAtSize(cs(path), int32(size), int32(size), nil)
	if pix == 0 {
		return nil
	}
	defer gObjectUnref(pix)
	return pngFromPixbuf(pix)
}
