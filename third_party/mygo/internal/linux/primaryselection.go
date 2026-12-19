//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"unsafe"

	"github.com/egoist/mygo/transfer"
)

var (
	gdkDisplayGetPrimaryClipboard func(display ptr) ptr
	gdkClipboardGetContent        func(cb ptr) ptr
)

func bindPrimaryClipboard() {
	if gdkDisplayGetPrimaryClipboard == nil {
		mustBind(libGTK, &gdkDisplayGetPrimaryClipboard, "gdk_display_get_primary_clipboard")
		mustBind(libGTK, &gdkClipboardGetContent, "gdk_clipboard_get_content")
		bindClipboardSetContent()
	}
}

// SetPrimarySelection publishes the surface's selection through GDK on
// both X11 and Wayland. An empty selection relinquishes only our offer.
func (s *surface) SetPrimarySelection(text string) {
	if text == "" {
		s.clearPrimarySelection()
		return
	}
	if s.area == 0 {
		return
	}
	bindPrimaryClipboard()
	board := gdkDisplayGetPrimaryClipboard(gtkWidgetGetDisplay(s.area))
	_, provider := newLazyContent(transfer.TextData(text), nil, nil)
	if !gdkClipboardSetContent(board, provider) {
		gObjectUnref(provider)
		return
	}
	if s.primaryOffer != 0 {
		gObjectUnref(s.primaryOffer)
	}
	s.primaryBoard, s.primaryOffer, s.primaryText = board, provider, text
}

// ReadPrimarySelection returns the display's PRIMARY selection text on
// X11 and Wayland, for a middle click to paste, or "" when none is
// offered or the user turned middle-click paste off
// (gtk-enable-primary-paste, which GTK's text widgets follow too).
func (s *surface) ReadPrimarySelection() string {
	if s.area == 0 {
		return ""
	}
	if settings := gtkSettingsGetDefault(); settings != 0 {
		on := int32(1)
		gObjectGetPtr(settings, cs("gtk-enable-primary-paste"), unsafe.Pointer(&on), 0)
		if on == 0 {
			return ""
		}
	}
	clip() // binds the clipboard's functions
	bindPrimaryClipboard()
	if s.primaryOffer != 0 && gdkClipboardGetContent(s.primaryBoard) == s.primaryOffer {
		return s.primaryText
	}
	board := gdkDisplayGetPrimaryClipboard(gtkWidgetGetDisplay(s.area))
	if board == 0 {
		return ""
	}
	return readBoardText(board)
}

func (s *surface) clearPrimarySelection() {
	if s.primaryOffer == 0 {
		return
	}
	if gdkClipboardGetContent(s.primaryBoard) == s.primaryOffer {
		gdkClipboardSetContent(s.primaryBoard, 0)
	}
	gObjectUnref(s.primaryOffer)
	s.primaryBoard, s.primaryOffer, s.primaryText = 0, 0, ""
}
