package platform

import (
	"image"
	"math"

	"github.com/egoist/mygo/transfer"
)

// FramePixels returns the size in device pixels of the frames of a
// surface of width×height DIPs, scale device pixels to a DIP. Package ui
// draws frames of that size and the backends show them: both compute it
// here, in float32 as ui keeps sizes: a product in float64 rounds up to
// another pixel at fractional scales (25 DIPs at 1.2 are 30 pixels in
// float64 and 31 in float32), and a frame of another size than the one
// shown is drawn again.
func FramePixels(width, height, scale float32) (int, int) {
	return int(math.Ceil(float64(width * scale))), int(math.Ceil(float64(height * scale)))
}

// Surface is the drawing area of a window created with
// WindowOptions.Surface, which shows content MyGo draws itself (package
// ui) instead of a webview. Its methods run on the main thread.
type Surface interface {
	// Native returns the native objects a GPU renderer draws into, which it
	// calls before making one: a surface that shows frames drawn in memory
	// through those objects (Windows' Composed) lets go of them then.
	Native() SurfaceNative
	// Size returns the size of the drawing area in DIPs and how many
	// device pixels a DIP is.
	Size() (width, height, scale float64)
	// RequestFrame asks for a SurfaceFrame event at the next opportunity
	// to draw: the next display refresh, WM_PAINT or GTK draw. Requests
	// made before it comes coalesce.
	RequestFrame()
	// RefreshRate returns how many times a second the display showing the
	// surface refreshes, at most, 0 when unknown.
	RefreshRate() float64
	// PresentPixels shows a frame drawn in memory: premultiplied BGRA rows
	// of stride bytes, width×height device pixels. It is called while
	// handling a SurfaceFrame event.
	PresentPixels(pix []byte, stride, width, height int)
	// SetCursor sets the pointer's shape over the surface.
	SetCursor(c Cursor)
	// SetTextInput turns text input (IME composition) on for an editable
	// element, telling input methods where its caret is and the text
	// around it, or off.
	SetTextInput(t TextInputState)
	// UpdateAccessibility gives assistive technology the content's
	// elements. The content calls it after every frame once the surface
	// sent AccessibilityOn.
	UpdateAccessibility(tree *AccessTree)
	// StartDataDrag starts a native transfer; CancelDataDrag cancels the
	// source owned by this surface. Both run on the main thread.
	StartDataDrag(DragRequest)
	CancelDataDrag()
	// SetDropFormats registers the formats the content can receive.
	SetDropFormats([]transfer.Format)
	// NewWebView creates a web view under the surface, hidden until
	// PlaceWebViews shows it. Of opts, the options of a webview apply
	// (UserScripts, Schemes, DevTools, UserAgent, Zoom, BackgroundColor,
	// Transparent); h hears of its page.
	NewWebView(opts *WindowOptions, h WindowHandler) (WebView, error)
	// PlaceWebViews shows the web views of the surface where the content's
	// last frame shows them, in the order it painted them, and hides the
	// others, which keep their pages. A press on one, which takes it,
	// comes as WebViewPress.
	PlaceWebViews(views []WebViewPlacement)
}

// DMABUFPresenter shows a GPU renderer's frames on a surface by the
// DMA-BUFs holding them (Linux). Its methods run on the main thread.
type DMABUFPresenter interface {
	// DMABUFFormats returns the formats and modifiers of buffers the
	// toolkit can show, which the renderer's buffers must be of.
	DMABUFFormats() []DMABUFFormat
	// PresentDMABUF shows b, drawn and done with by the GPU, while handling
	// a SurfaceFrame event. It differs from the buffer presented before
	// only within damage, in device pixels, unless damage is nil. release
	// runs on the main thread once neither the toolkit nor the compositor
	// reads b any more: the renderer must not draw into b, nor close its
	// file descriptors, before. It reports false where the toolkit
	// refused b, which then does not show: the renderer shows its frames
	// otherwise (release runs all the same).
	PresentDMABUF(b DMABUF, damage []image.Rectangle, release func()) bool
}

// DMABUFFormat is a format of DMA-BUFs: a DRM fourcc and modifier.
type DMABUFFormat struct {
	Fourcc   uint32
	Modifier uint64
}

// DMABUF is a buffer of pixels a GPU drew, shared as file descriptors
// that stay the renderer's: premultiplied, of Fourcc's layout with
// Modifier's tiling, Width×Height device pixels, its rows going down.
type DMABUF struct {
	Fourcc        uint32
	Modifier      uint64
	Width, Height int
	Planes        []DMABUFPlane
}

// DMABUFPlane is a plane of a DMA-BUF: its file descriptor, and the
// offset and stride of its pixels in bytes.
type DMABUFPlane struct {
	FD             int
	Offset, Stride uint32
}

// DamageSurface is a Surface that shows a frame drawn in memory by what
// changed since the last one: Linux's, whose toolkit then repaints, and
// the compositor takes, only that.
type DamageSurface interface {
	// PresentDamage is PresentPixels for a frame that differs from the
	// last one presented only within damage, in device pixels.
	PresentDamage(pix []byte, stride, width, height int, damage []image.Rectangle)
}

// OccludableSurface is a Surface that tells when nothing of it shows, as
// when other windows cover its window, while the system may still give it
// frames: the content then draws nothing that moves until it shows again.
type OccludableSurface interface {
	// Occluded reports whether nothing of the surface shows on screen. The
	// surface sends SurfaceHidden as none of it shows any more, and
	// SurfaceShown once some of it shows again.
	Occluded() bool
}

// WideGamutSurface is a Surface that tells whether its window's screen
// shows colors outside the sRGB gamut (macOS's).
type WideGamutSurface interface {
	// WideGamut reports whether the screen showing most of the window
	// shows colors outside the sRGB gamut, as Display P3 screens do.
	WideGamut() bool
}

// GlassPlacement is where a surface shows the system's glass
// (Surface.PlaceGlass), under its content, in DIPs from its top left.
type GlassPlacement struct {
	// ID identifies the element showing the glass from one frame to the
	// next.
	ID uint64
	// Frame is the glass's box; Clip the part of it that shows.
	Frame, Clip RectF
	// Radii are the corners of the hole the content leaves, clockwise
	// from the top left, and CornerRadius the one the glass view takes,
	// where it takes one.
	Radii        [4]float64
	CornerRadius float64
	// Style is NSGlassEffectView's style: 0 regular, 1 clear.
	Style int
	// Tint colors the glass, nil for none.
	Tint *Color
}

// ViewSurface is a Surface that shows views of the platform's own under
// it, as it shows web views: those of native modules (package native),
// shown with ui.NativeView. macOS's and Windows' surfaces are.
type ViewSurface interface {
	// EmbedView puts view, an NSView on macOS, or on Windows content
	// IDCompositionVisual::SetContent takes (an IDXGISwapChain1 made with
	// CreateSwapChainForComposition, scaled to the element, or an
	// IDCompositionSurface), under the surface, hidden
	// until PlaceWebViews shows it as it shows a web view. The WebView it
	// returns stands for it there; of its Page, only what concerns a view
	// applies (Focus, TabInto, Close, which takes the view out of the
	// window and lets go of it). The surface keeps view while it shows it.
	EmbedView(view uintptr) (WebView, error)
}

// GlassSurface is a Surface that draws the system's glass under its
// content, as macOS 26's NSGlassEffectView does, where the content leaves a
// hole.
type GlassSurface interface {
	// NativeGlassSupported reports whether the system's glass is available.
	NativeGlassSupported() bool
	// PlaceGlass shows the glass where the content's last frame shows it,
	// and hides the rest.
	PlaceGlass(places []GlassPlacement)
}

// MaterialSurface is a Surface whose window can show a material
// (vibrancy) behind the content, wherever its frames are transparent.
type MaterialSurface interface {
	// ShowsMaterial reports whether the window shows a material behind the
	// content now: what its frames leave transparent shows it, rather than
	// nothing.
	ShowsMaterial() bool
}

// PacedSurface is a Surface whose frames following each other come at the
// display's refreshes, marked Paced: a renderer that waits for the display
// lets such a frame draw once the display can take it, with FrameNow.
type PacedSurface interface {
	// FrameNow sends a SurfaceFrame at once, as a refresh would, for a
	// frame a Paced one left to draw.
	FrameNow()
}

// RefreshSurface is a PacedSurface whose frames drawn in memory
// (PresentPixels) show at once, and whose frames asked for (RequestFrame)
// come at once, not at the display's refreshes, as Windows' do: after
// each frame drawn in memory, the content waits for the next refresh off
// the main thread, and Paced frames that come meanwhile wait for it.
type RefreshSurface interface {
	// AwaitRefresh returns once the display shows its next refresh, or
	// at once when nothing is to show. It blocks, and is called from a
	// goroutine of its own, never the main thread.
	AwaitRefresh()
}

// FrameRateSurface is a Surface that can have its display refresh less
// often than it can while frames come at a lower rate, as macOS's display
// links do on ProMotion displays.
type FrameRateSurface interface {
	// SetFrameRate tells how many frames a second come from now on while
	// they follow each other, a whole fraction of RefreshRate, or 0 for
	// one each refresh.
	SetFrameRate(fps float64)
}

// FrameAheadSurface is a Surface whose frames asked for take long to be
// asked of the display, as Android's do: a RequestFrame crosses to the
// host's UI thread before it reaches Choreographer, which asks for the
// display's next refresh. A frame asked for after the last was presented
// would miss the next refresh whenever that frame took most of one, and
// frames would come at half the display's rate. While the view animates,
// FrameAhead has the content ask for its next frame as it starts drawing
// one, rather than once it presented it: the requests coalesce, and a
// frame that runs late finds one frame waiting, not several.
type FrameAheadSurface interface {
	// FrameAhead reports whether frames are asked for as the last starts.
	FrameAhead() bool
}

// ImmediateFrameSurface is a Surface whose RequestFrame sends a
// SurfaceFrame at once, as Windows' does, rather than at the display's next
// refresh: a frame due at a later refresh waits on a timer instead.
type ImmediateFrameSurface interface {
	// FramesAtOnce marks the surface.
	FramesAtOnce()
}

// MaximizeButtonSurface is a Surface whose window makes the maximize
// button its content draws (in a window without its own, as
// WindowOptions.HideWindowButtons) the system's for the pointer: Windows
// shows the snap layouts over it. Package ui reaches it only once a view
// marks such a button (ui.Element.MaximizeButton), for apps that mark none
// not to link it.
type MaximizeButtonSurface interface {
	// SetMaximizeButton tells where the content shows the window's
	// maximize button, in DIPs from the top-left corner of the content.
	// The zero RectF is nowhere.
	SetMaximizeButton(r RectF)
}

// InsetSurface is a Surface whose edges something covers, as the system's
// bars, a display's cutout and the keyboard cover a phone's screen.
type InsetSurface interface {
	// Insets are how far in from each edge the content is covered: the
	// content lays out inside them and paints its background under them.
	Insets() Insets
}

// ReservedSurface is an InsetSurface parts of whose screen the system
// keeps, and whose bars may stand in a column at a side, as iOS's do on
// the iPhone Duo.
type ReservedSurface interface {
	// Reserved is what the system keeps of the content, in DIPs.
	Reserved() Reserved
}

// Reserved is what the system keeps of a surface, whatever its insets: where
// the screen divides in two, as a foldable's fold half-open, which the
// content should not cross; what it occludes, as a camera in the screen;
// and the edge its bars stand on in a column, "left" or "right", or "".
type Reserved struct {
	Divisions, Occlusions []RectF
	VerticalBar           string
}

// TouchSurface is a Surface of a touch screen, whose system has more to say
// to fingers than pixels.
type TouchSurface interface {
	// Haptic plays a haptic (DeviceBackend.Haptic).
	Haptic(kind string)
	// ShowEditMenu shows the system's menu of the editing commands named, of
	// "cut", "copy", "paste" and "selectAll", at a point in DIPs; they come as
	// SurfaceCommand.
	ShowEditMenu(x, y float64, actions []string)
	// HideEditMenu takes the menu of ShowEditMenu away, as what it was
	// for loses the focus or a finger lands elsewhere.
	HideEditMenu()
	// ShowMagnifier shows the system's magnifier of what is at a point in
	// DIPs, as a finger drags a text handle, until HideMagnifier.
	ShowMagnifier(x, y float64)
	HideMagnifier()
	// SetBackAvailable tells whether the content takes the system's back:
	// without, it leaves the app, as the system's predictive back shows.
	SetBackAvailable(on bool)
}

// PictureInPictureSurface shows system players in picture in picture.
type PictureInPictureSurface interface {
	// SetPictureInPicture readies player, whose video shows at frame,
	// starting it in the background if auto; h hears it on the main thread.
	SetPictureInPicture(player uintptr, frame RectF, auto bool, h PictureInPictureHandler)
	// ReleasePictureInPicture lets go of player, stopping it.
	ReleasePictureInPicture(player uintptr)
	// TogglePictureInPicture moves player's video in or out.
	TogglePictureInPicture(player uintptr)
	// PictureInPictureRestored lets the system finish a restore, once the
	// window shows the video again.
	PictureInPictureRestored(player uintptr)
}

// PictureInPictureHandler hears a video's picture in picture.
type PictureInPictureHandler interface {
	// PictureInPictureChanged reports that it started or stopped.
	PictureInPictureChanged(active bool)
	// PictureInPictureRestore asks the app to show the video again, after
	// which it calls PictureInPictureRestored.
	PictureInPictureRestore()
}

// StackSurface is a Surface whose window can show the pages of a Router as
// the system's own stack of screens, as phones have: a navigation bar at
// the top with the title of the page shown and a back button, and on iOS
// the system's transitions and its swipe from the left edge
// (ui.Router.SystemStack).
type StackSurface interface {
	// CanStack reports whether the window can show a stack: a window of
	// its own scene, on an iPad, cannot.
	CanStack() bool
	// StackMoves reports whether the system moves the screens as they come
	// and go, as iOS does, and follows a finger going back: the content
	// then shows each page at once. Where it does not, as on Android, the
	// content moves its pages itself, under the system's bar.
	StackMoves() bool
	// SetStack shows screens as the stack: the first page and those
	// deeper, up to the one shown. The screens of the Keys the stack
	// shows stay; it pushes the screens after them, or pops back to them,
	// and replaces the others at once. It returns once the system took
	// what the surface shows for the screen going out of sight, so that
	// the frame presented next shows the page coming. No screens take the
	// stack away.
	SetStack(screens []StackScreen)
	// StackShown tells that the content presented the page the stack shows
	// last, after SetStack or SurfaceStackPopped.
	StackShown()
}

// TitleScrollSurface is a Surface whose host's bars follow the page's
// vertical scroll, as iOS's navigation bar collapses its large title as the
// page scrolls under it. The page's scroll views then start under the top
// inset, their content below it, and slide under the bars.
type TitleScrollSurface interface {
	// TitleScrolls reports whether the bars follow the page (iOS's do;
	// Android's, which nothing covers the page with, don't).
	TitleScrolls() bool
	// SetTitleScroll tells the host how far the page is scrolled down.
	SetTitleScroll(y float64)
}

// StackScreen is a screen of a StackSurface's stack: a page of a Router,
// Key telling it apart from the other pages.
type StackScreen struct {
	Key   uint64
	Title string
	// HideTabs tells that the bar of tabs hides while the screen shows.
	HideTabs bool
	// PreventPop disables swipe-back on iOS and makes the back button
	// report SurfaceStackPopAttempt while this screen is on top.
	PreventPop bool
}

// PluginViewSurface is a Surface that holds native views of plugins' native
// code, as it does web views: under it, where its frames leave holes. The
// WebView of one has no page: only its place, its keyboard and Close do
// anything.
type PluginViewSurface interface {
	NewPluginView(viewType string, args []byte, h WindowHandler) (WebView, error)
}

// IdleSurface is a Surface that can give back memory once frames stop.
type IdleSurface interface {
	// Idle tells that no frame came for a while: the surface may give
	// back memory that drawing frames took and freed.
	Idle()
}

// KeyCaptureSurface is a Surface that can give the content every key
// pressed in its window first, as a shortcut recorder records the keys
// the user presses (ui.ShortcutRecorder): before the shortcuts of the
// app's menus, which would otherwise run, and before the window's own
// keys, as Alt opening Windows' menu bar or F10 Linux's. The system's
// own keys (Cmd+Tab, Alt+Tab, the shortcuts of other apps) still go to
// the system.
type KeyCaptureSurface interface {
	// CaptureKeys turns capturing on or off. While on, each key pressed
	// comes as KeyPressed or RawKeyPressed whatever menu has it as its
	// shortcut, and what the content took the window does nothing else
	// with.
	CaptureKeys(on bool)
}

// BackgroundSurface is a Surface told the color the content's frames fill
// the window with, which its window shows where no frame of its size
// shows yet: on Windows, DWM can show a window at its new size, as the
// user drags its border, before the frame of that size, and would show
// black where the window grew.
type BackgroundSurface interface {
	// SetBackground sets the color, opaque, or transparent for none.
	SetBackground(c Color)
}

// FirstFrameSurface is a Surface told when the content's first frame
// reached it: a window made hidden draws that frame while hidden, which
// no paint or refresh of the display asks for, and which makes it ready
// to show. Windows' window also stays out of sight until then, rather
// than show what it holds before, white.
type FirstFrameSurface interface {
	// FirstFrame tells that the content presented its first frame. It is
	// called once, within the frame, before the window is told it is
	// ready to show, and again for the first frame presented after each
	// SurfaceRenew, on the surface's new native objects: Android's
	// SurfaceView holds back the window's first draw until it shows one.
	FirstFrame()
}

// TextInputState is the state of the text input that has the keyboard,
// for input methods.
type TextInputState struct {
	// Active is true while an editable element has the keyboard.
	Active bool
	// Caret is the caret's rectangle, in DIPs relative to the surface.
	Caret RectF
	// Text is the input's text around the caret, and Start and End are the
	// selection in it, in runes: both the caret when nothing is selected.
	// Input methods read it to edit what was typed before, as the accents
	// of macOS's press and hold replace the letter they decorate.
	Text       string
	Start, End int
	// Client supplies full text and geometry for a custom text element. The
	// Text/Start/End snapshot remains the plain-widget and TextCaret fallback.
	Client TextInputClient
	// NoInputMethod keeps input methods out while Active: keys type the
	// characters of the keyboard's layout as TextInput, and nothing is
	// composed, as winit's set_ime_allowed(false). Browsers cannot turn
	// input methods off, and ignore it.
	NoInputMethod bool
	// Traits describe the input to on-screen keyboards.
	Traits TextTraits
	// ShowKeyboard counts the requests for the on-screen keyboard to show,
	// as a finger taps the input again after the keyboard was dismissed
	// while it kept the focus.
	ShowKeyboard uint32
}

// TextTraits describe a text input to on-screen keyboards. On macOS and
// Windows, ASCII keyboard kinds also start the input in alphanumeric mode
// while leaving the input method available. Zero values are the keyboard's
// defaults.
type TextTraits struct {
	Keyboard    KeyboardKind
	ReturnKey   ReturnKeyKind
	Capitalize  CapitalizeKind
	Autocorrect AutocorrectKind
	Autofill    AutofillKind
	// Multiline and Secure tell a text area and a password field.
	Multiline, Secure bool
}

// KeyboardKind is the layout of an on-screen keyboard.
type KeyboardKind uint8

const (
	KeyboardDefault KeyboardKind = iota
	KeyboardEmail
	KeyboardNumber
	KeyboardDecimal
	KeyboardPhone
	KeyboardURL
	KeyboardSearch
	// KeyboardASCII requests a keyboard capable of entering ASCII characters.
	KeyboardASCII
)

// ASCII reports whether the kind starts in alphanumeric mode on desktops
// that support it.
func (k KeyboardKind) ASCII() bool {
	switch k {
	case KeyboardASCII, KeyboardEmail, KeyboardURL, KeyboardNumber, KeyboardDecimal, KeyboardPhone:
		return true
	default:
		return false
	}
}

// ReturnKeyKind is what the return key of an on-screen keyboard says.
type ReturnKeyKind uint8

const (
	ReturnDefault ReturnKeyKind = iota
	ReturnDone
	ReturnGo
	ReturnNext
	ReturnSearch
	ReturnSend
)

// CapitalizeKind is what an on-screen keyboard capitalizes.
type CapitalizeKind uint8

const (
	CapitalizeDefault CapitalizeKind = iota
	CapitalizeNone
	CapitalizeWords
	CapitalizeSentences
	CapitalizeCharacters
)

// AutocorrectKind is whether an on-screen keyboard corrects what is typed.
type AutocorrectKind uint8

const (
	AutocorrectDefault AutocorrectKind = iota
	AutocorrectOn
	AutocorrectOff
)

// AutofillKind names what an input holds, for the system's passwords and
// contacts.
type AutofillKind uint8

const (
	AutofillNone AutofillKind = iota
	AutofillUsername
	AutofillPassword
	AutofillNewPassword
	AutofillOneTimeCode
	AutofillEmail
	AutofillName
	AutofillPhone
	AutofillAddress
	AutofillPostalCode
	AutofillCreditCard
)

// SurfaceNative holds the native objects of a Surface.
type SurfaceNative struct {
	// HWND is the surface's child window (Windows).
	HWND uintptr
	// Composed tells that the window has no redirection bitmap, which
	// would hide its material (Windows): a GPU renderer presents through
	// DirectComposition, with the frames' alpha, which the material shows
	// through.
	Composed bool
	// View is the surface's NSView and Layer its layer (macOS).
	View, Layer uintptr
	// Widget is the surface's GtkWidget (Linux).
	Widget uintptr
	// DMABUF shows the frames a GPU renderer draws into DMA-BUFs, which
	// the toolkit composites, or scans out, without copying them (Linux's
	// GTK 4); nil where the surface takes frames in memory only.
	DMABUF DMABUFPresenter
	// Canvas is the number of the canvas's WebGL 2 context (package gl's
	// Context.ID), current while SurfaceFrame events are handled
	// (browsers).
	Canvas uintptr
	// Window is the surface's ANativeWindow, which an EGL context draws
	// into (Android); Layer is its CAMetalLayer on iOS.
	Window uintptr
}

// RectF is a rectangle in DIPs with fractional coordinates.
type RectF struct{ X, Y, W, H float64 }

// Contains reports whether the point is inside r.
func (r RectF) Contains(x, y float64) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}

// Insets are how far in from each edge of a surface its content is
// covered, in DIPs: by the system's bars, a display's cutout or rounded
// corners, or the keyboard (phones).
type Insets struct{ Top, Left, Bottom, Right float64 }

// SurfaceEventKind is the kind of a SurfaceEvent.
type SurfaceEventKind uint8

const (
	// SurfaceFrame asks the content to draw a frame now.
	SurfaceFrame SurfaceEventKind = iota
	// SurfaceResize reports a new Size; a frame follows.
	SurfaceResize
	// PointerMove reports the pointer at X, Y.
	PointerMove
	// PointerDown and PointerUp report Button pressed or released at X,
	// Y; Clicks counts quick successive presses (2 for a double click),
	// by the system's double-click settings. A release may leave it 0, for
	// its press's.
	PointerDown
	PointerUp
	// PointerCancel reports that the system ended the pointer's press
	// without a release, as Pointer Events' pointercancel: every button
	// held is let go of, and no PointerUp follows for them. The content
	// commits nothing a release would. Backends send it when they lose the
	// press to the system (a browser's pointercancel, a window losing the
	// mouse capture or a pointer grab while a button is down, a menu's
	// loop taking the release), and the content ignores one while nothing
	// is pressed.
	PointerCancel
	// PointerLeave reports the pointer left the surface.
	PointerLeave
	// PointerScroll scrolls by DX, DY DIPs at X, Y: positive DY moves the
	// view down the content, as dragging a scroll bar's thumb down does.
	PointerScroll
	// PointerZoom zooms by Scale at X, Y, as pinching a touchpad does: 2
	// shows the content twice as large as it was.
	PointerZoom
	// KeyPressed and KeyReleased report Key with Mods; Repeat marks
	// auto-repeat.
	KeyPressed
	KeyReleased
	// ModifiersChanged reports the modifier keys held, Mods, as one of
	// them goes down or up on its own.
	ModifiersChanged
	// RawKeyPressed and RawKeyReleased report a key by its position, Code,
	// that KeyPressed and KeyReleased leave out: a modifier, a lock key, or
	// one the layout types no Key for. PhysicalKey is set where it can be,
	// Key never is. The content reports whether it took the press or the
	// release, which then goes no further in the system, as Alt opening
	// the window's menu bar.
	RawKeyPressed
	RawKeyReleased
	// TextInput inserts Text, typed or committed by an input method.
	TextInput
	// TextComposition shows Text as the input method's composition, its
	// caret at rune Caret; an empty Text ends the composition.
	TextComposition
	// SurfaceFocus and SurfaceBlur report the surface gaining or losing
	// the keyboard.
	SurfaceFocus
	SurfaceBlur
	// SurfaceCommand performs the edit command Text: "copy", "cut",
	// "paste", "pasteAndMatchStyle", "selectAll", "undo", "redo" or
	// "delete" (Edit menu roles), or a Format menu role's: "bold",
	// "italic", "underline", "strikethrough", "alignLeft", "alignCenter"
	// or "alignRight".
	SurfaceCommand
	// SurfaceCommandEnabled asks whether SurfaceCommand with Text would
	// act now, for a menu to enable its item: WindowHandler.SurfaceEvent
	// reports it.
	SurfaceCommandEnabled
	// FileDragOver reports files of another app dragged over X, Y, and
	// FileDragLeave that they left. FileDrop drops Files at X, Y.
	// WindowHandler.SurfaceEvent returns whether the content takes them
	// there.
	FileDragOver
	FileDragLeave
	FileDrop
	// AccessibilityOn reports that assistive technology asked about the
	// surface: the content calls UpdateAccessibility at once and after
	// every frame from then on.
	AccessibilityOn
	// AccessAction performs Action on the element ID of the accessibility
	// tree, with Text the value of AccessSetValue.
	AccessAction
	// SurfaceShown reports that some of an OccludableSurface shows again
	// after none did, and SurfaceHidden that none of it shows any more.
	SurfaceShown
	SurfaceHidden
	// DataDragOver queries a destination; DataDrop commits a transfer.
	// DataDragLeave clears its hover state. Drag carries the query/result.
	DataDragOver
	DataDragLeave
	DataDrop
	// SurfaceRenew reports that the native objects a GPU renderer draws
	// into changed (Surface.Native), as a window of Windows composes its
	// frames once it has web views: the content makes its renderer again,
	// or, for one that outlives them (Android's EGL context), lets go of
	// what draws into the old ones and attaches it to the new ones.
	SurfaceRenew
	// WebViewPress reports that Button went down at X, Y on a web view
	// the content shows there (Surface.PlaceWebViews), which takes the
	// press and what follows: the content notes it, as popovers close for
	// a press outside them, but handles none of it.
	WebViewPress
	// WebViewTabOut reports that Tab moved the keyboard out of WebView
	// past its page's last element, or Shift+Tab (Mods) past its first:
	// the surface has the keyboard again, and the content moves the focus
	// on from the web view's element.
	WebViewTabOut
	// SurfaceLowMemory reports that the system is short of memory: the
	// content lets go of what it can make again.
	SurfaceLowMemory
	// SurfaceBackGesture reports the system's gesture of going back as it
	// goes, Android's predictive back: Text is "started", "progress" with
	// how far in Scale, from 0 to 1, or "cancelled"; going back comes as the
	// back key.
	SurfaceBackGesture
	// SurfaceScrollToTop reports a tap on iOS's status bar, which sends what
	// scrolls under it back to its top.
	SurfaceScrollToTop
	// SurfaceStackPopped reports that the user took screens off the stack
	// of StackSurface.SetStack, with its back button or a swipe: To is how
	// many screens stay.
	SurfaceStackPopped
	// SurfaceStackPopAttempt reports a tap on the back button of a screen
	// with PreventPop on iOS. ID is the screen's Key.
	SurfaceStackPopAttempt
	// WebViewKey reports Key with Mods, pressed in the page of WebView,
	// which has the keyboard, and which the page left unhandled: it did
	// not cancel it, type it into an editable element or compose with it,
	// and it is neither Tab nor a modifier key on its own. The content
	// takes it as if the web view's element had the focus, and the
	// keyboard stays with the page.
	WebViewKey
	// TouchDown, TouchMove, TouchUp and TouchCancel report a finger on a
	// touchscreen landing, moving, lifting or taken by the system (as for
	// an edge's gesture, where no TouchUp follows) at X, Y, with Pressure
	// and the size of its contact (Width, Height) where the device tells
	// them. ID tells the fingers down at once apart
	// from the TouchDown to the TouchUp or TouchCancel; it may be used
	// again after. They come besides the pointer events a backend makes of
	// the fingers (taps, scrolls, pinches), which they leave as they are:
	// the content tracks them only for elements that ask (ui.Element.Touches).
	// Windows (WM_POINTER), Linux (GDK's touch sequences) and browsers
	// (Pointer Events of pointerType touch) send them; macOS has no
	// touchscreen, and a trackpad's fingers are not points on the screen.
	TouchDown
	TouchMove
	TouchUp
	TouchCancel
	// DragRegionAt asks whether a finger landing at X, Y moves the
	// window, as the mouse's press does on a drag region of a title bar
	// the content draws (ui's DragWindow), but for one that scrolls, which
	// the finger scrolls: WindowHandler.SurfaceEvent reports it, and
	// changes nothing. A backend that makes taps of fingers itself
	// (TouchGesture), which press only as they lift, asks as a finger
	// lands, and leaves one that does to the system's mouse, whose press
	// moves the window (Windows).
	DragRegionAt
	// SurfaceScrollsAt asks whether a finger dragging vertically at X, Y
	// with motion DY (> 0 dragging down, < 0 dragging up) is taken by a
	// scrollable or vertically draggable element of the content rather
	// than an enclosing native sheet: WindowHandler.SurfaceEvent reports
	// it, and changes nothing.
	SurfaceScrollsAt
)

// EditCommands are the menu roles of edit commands, which native UI takes as
// a SurfaceCommand and answers SurfaceCommandEnabled for.
var EditCommands = map[string]bool{
	"undo": true, "redo": true, "cut": true, "copy": true, "paste": true, "pasteAndMatchStyle": true,
	"delete": true, "selectAll": true,
}

// SurfaceEvent is input on a Surface, or a change of it.
type SurfaceEvent struct {
	Kind SurfaceEventKind
	// X and Y locate the pointer in DIPs relative to the surface.
	X, Y float64
	// Button is 0 for the primary button, 1 the secondary, 2 the middle.
	Button int
	Clicks int
	// DX and DY are scroll distances in DIPs; Precise marks touchpads and
	// other devices that scroll by pixels rather than by lines. Momentum
	// marks scrolling that continues after the fingers leave a touchpad.
	// Swipe marks a touchpad's scroll that may be a swipe between pages
	// (macOS): the content then reports whether it took the scroll
	// sideways, for the swipe goes on where it did not. Phase is where in
	// a touchpad's scrolling gesture PointerScroll is, where the platform
	// tells it.
	DX, DY   float64
	Precise  bool
	Momentum bool
	Swipe    bool
	Phase    ScrollPhase
	// Scale is PointerZoom's, and Rotation the radians clockwise two fingers
	// turned since the last, on touch screens.
	Scale, Rotation float64
	// Pointer is the device of PointerMove, PointerDown and PointerUp, as
	// Pointer Events' pointerType, and Pressure how hard a pen or a finger
	// presses, from 0 to 1, where the device tells: 0 where it does not,
	// as a mouse, which the content takes for Pointer Events' default.
	// PressureKnown reports that Pressure is a real reading, including 0,
	// so an in-contact zero is preserved instead of becoming 0.5.
	Pointer       PointerKind
	Pressure      float64
	PressureKnown bool
	// Time is the pointer sample's timestamp in milliseconds of the
	// platform's monotonic clock, including fractional milliseconds,
	// or 0 where unavailable. It is not a wall-clock timestamp.
	Time float64
	// TiltX and TiltY are pen angles in degrees, from -90 to 90,
	// positive toward the right and bottom of the surface. Twist is
	// clockwise rotation around the pen's axis, from 0 to 359 degrees.
	// Each is 0 where the device or backend does not report it.
	TiltX, TiltY, Twist int
	// Width and Height are the size of a finger's contact with the
	// touchscreen in DIPs, of TouchDown and TouchMove, where the device
	// tells it: 0 where it does not.
	Width, Height float64
	Key           Key
	// PhysicalKey is the key by its position on an ANSI US keyboard,
	// whatever the active layout types; KeyUnknown where the backend does
	// not report it. Key and PhysicalKey agree on a US layout.
	PhysicalKey Key
	// Code is the key by its position, on any keyboard and with the sides
	// of the modifiers told apart; CodeUnknown where the backend does not
	// report it. KeyPressed, KeyReleased and the raw keys have it.
	Code   KeyCode
	Mods   Modifiers
	Repeat bool
	// Handled, where a backend sets it on KeyPressed, is set to whether
	// a handler of the content acted on the key (ui's OnKey), rather than
	// a text input keeping it to type, whose text the input method brings
	// after it. A typing key that an element taking text itself (ui's
	// TextClient) takes is kept to type too: its text comes to the
	// element, which may drop it.
	Handled *bool
	Text    string
	Caret   int
	// Replace makes TextInput replace, and TextComposition compose over,
	// the runes From to To of the last TextInputState.Text, instead of the
	// selection.
	Replace  bool
	From, To int
	// Files are the paths of FileDrop's files, or original native paths
	// for DataDrop's legacy file-listener fallback.
	Files []string
	Drag  *DataDragEvent
	// ID and Action are AccessAction's; ID is also the finger of
	// TouchDown, TouchMove, TouchUp and TouchCancel.
	ID     uint64
	Action AccessActionKind
	// WebView is WebViewTabOut's and WebViewKey's.
	WebView WebView
	// Canceled marks a PointerUp of a finger the system took away, as a second
	// finger or its own gesture does: it clicks nothing and throws nothing.
	Canceled bool
	// Touch marks pointer events of a finger on a touch screen, which
	// has no hover: a drag of one pans what scrolls under it, and no
	// pointer stays over the content after it lifts.
	Touch bool
	// TouchTime is when the finger was where the event says, in seconds
	// of the host's monotonic clock (iOS's and Android's event times), or 0
	// where the host gives none.
	TouchTime float64
	// FrameTime is the target presentation timestamp of a SurfaceFrame in
	// seconds of the host's monotonic clock (CADisplayLink.targetTimestamp
	// on iOS, Choreographer frameTimeNanos on Android), or 0 where the host
	// gives none.
	FrameTime float64
	// Paced marks a SurfaceFrame of frames following each other at the
	// display's refreshes (PacedSurface): the content may draw it later,
	// once the display can take it, which it tells by returning true from
	// SurfaceEvent; the refreshes go on meanwhile.
	Paced bool
}

// ScrollPhase is where a PointerScroll is in the gesture of the fingers
// on a touchpad: ScrollNoPhase for a wheel, the momentum after the
// fingers left, and where the platform does not tell.
type ScrollPhase uint8

const (
	ScrollNoPhase ScrollPhase = iota
	// ScrollBegan is the gesture's first event: the fingers touched the
	// touchpad, or began to scroll.
	ScrollBegan
	// ScrollMoved is the fingers moving.
	ScrollMoved
	// ScrollEnded is the fingers lifting, the momentum to follow.
	ScrollEnded
	// ScrollCanceled ends a gesture that did not complete: the fingers
	// lifted without scrolling, or the system took them.
	ScrollCanceled
)

// PointerKind is the kind of device of a pointer event.
type PointerKind uint8

const (
	// PointerMouse is a mouse, or a touchpad, which moves the pointer as
	// one does.
	PointerMouse PointerKind = iota
	// PointerPen is a pen on a tablet or a screen, its eraser too.
	PointerPen
	// PointerTouch is a finger on a touchscreen.
	PointerTouch
)

// Modifiers are the modifier keys held during an event.
type Modifiers uint8

const (
	ModShift Modifiers = 1 << iota
	ModCtrl
	ModAlt
	// ModSuper is Command on macOS and the Windows key elsewhere.
	ModSuper
)

// Key identifies a key. Letter and digit keys follow the keyboard layout:
// KeyA is the key that types an a.
type Key uint16

const (
	KeyUnknown Key = iota
	KeyEnter
	KeyEscape
	KeyBackspace
	KeyTab
	KeySpace
	KeyDelete
	KeyInsert
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyLeft
	KeyRight
	KeyUp
	KeyDown
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyMinus
	KeyEqual
	KeyComma
	KeyPeriod
	KeySlash
	KeySemicolon
	KeyQuote
	KeyBracketLeft
	KeyBracketRight
	KeyBackslash
	KeyBackquote
	KeyContextMenu
	Key0
	Key1
	Key2
	Key3
	Key4
	Key5
	Key6
	Key7
	Key8
	Key9
	KeyA
	KeyB
	KeyC
	KeyD
	KeyE
	KeyF
	KeyG
	KeyH
	KeyI
	KeyJ
	KeyK
	KeyL
	KeyM
	KeyN
	KeyO
	KeyP
	KeyQ
	KeyR
	KeyS
	KeyT
	KeyU
	KeyV
	KeyW
	KeyX
	KeyY
	KeyZ
	// KeyBack and KeyForward go back and forward in a history: the side
	// buttons of a mouse, the keys of keyboards that have them, and on
	// macOS swipes between pages.
	KeyBack
	KeyForward
)

// KeyForRune returns the key typing r unshifted, KeyUnknown for others.
func KeyForRune(r rune) Key {
	switch {
	case r >= 'a' && r <= 'z':
		return KeyA + Key(r-'a')
	case r >= 'A' && r <= 'Z':
		return KeyA + Key(r-'A')
	case r >= '0' && r <= '9':
		return Key0 + Key(r-'0')
	}
	switch r {
	case '-':
		return KeyMinus
	case '=':
		return KeyEqual
	case ',':
		return KeyComma
	case '.':
		return KeyPeriod
	case '/':
		return KeySlash
	case ';':
		return KeySemicolon
	case '\'':
		return KeyQuote
	case '[':
		return KeyBracketLeft
	case ']':
		return KeyBracketRight
	case '\\':
		return KeyBackslash
	case '`':
		return KeyBackquote
	case ' ':
		return KeySpace
	}
	return KeyUnknown
}

// scancodeKeys maps the scancodes of the letter, digit and punctuation keys
// of an ANSI US keyboard to the key at that position. The main block's
// codes are the same in Linux's evdev and in XT set 1, which Windows
// reports.
var scancodeKeys = map[uint16]Key{
	2: Key1, 3: Key2, 4: Key3, 5: Key4, 6: Key5, 7: Key6, 8: Key7, 9: Key8, 10: Key9, 11: Key0,
	12: KeyMinus, 13: KeyEqual,
	16: KeyQ, 17: KeyW, 18: KeyE, 19: KeyR, 20: KeyT, 21: KeyY, 22: KeyU, 23: KeyI, 24: KeyO, 25: KeyP,
	26: KeyBracketLeft, 27: KeyBracketRight,
	30: KeyA, 31: KeyS, 32: KeyD, 33: KeyF, 34: KeyG, 35: KeyH, 36: KeyJ, 37: KeyK, 38: KeyL,
	39: KeySemicolon, 40: KeyQuote, 41: KeyBackquote, 43: KeyBackslash,
	44: KeyZ, 45: KeyX, 46: KeyC, 47: KeyV, 48: KeyB, 49: KeyN, 50: KeyM,
	51: KeyComma, 52: KeyPeriod, 53: KeySlash,
}

// KeyForScancode returns the key at a scancode's position on an ANSI US
// keyboard, whatever the layout types (SurfaceEvent.PhysicalKey), or
// KeyUnknown for a key it does not map. A scancode is Linux's evdev code
// (the X keycode less 8) or Windows's XT set 1 code without the extended
// flag.
func KeyForScancode(code uint16) Key { return scancodeKeys[code] }

// KeyForCode returns the key at code's position on an ANSI US keyboard,
// whatever the layout types, as KeyForScancode does.
func KeyForCode(code KeyCode) Key {
	switch {
	case code >= CodeKeyA && code <= CodeKeyZ:
		return KeyA + Key(code-CodeKeyA)
	case code >= CodeDigit1 && code <= CodeDigit9:
		return Key1 + Key(code-CodeDigit1)
	}
	switch code {
	case CodeDigit0:
		return Key0
	case CodeMinus:
		return KeyMinus
	case CodeEqual:
		return KeyEqual
	case CodeBracketLeft:
		return KeyBracketLeft
	case CodeBracketRight:
		return KeyBracketRight
	case CodeBackslash:
		return KeyBackslash
	case CodeSemicolon:
		return KeySemicolon
	case CodeQuote:
		return KeyQuote
	case CodeBackquote:
		return KeyBackquote
	case CodeComma:
		return KeyComma
	case CodePeriod:
		return KeyPeriod
	case CodeSlash:
		return KeySlash
	}
	return KeyUnknown
}

// KeyByPosition reports whether a key press whose layout key is key may
// stand for its physical key: only when the layout types no US key, and a
// shortcut modifier is held, so that typing stays on the layout.
func KeyByPosition(key, physical Key, mods Modifiers) bool {
	return key == KeyUnknown && physical != KeyUnknown && mods&(ModCtrl|ModAlt|ModSuper) != 0
}

// Cursor is a pointer shape.
type Cursor uint8

const (
	CursorDefault Cursor = iota
	CursorPointer
	CursorText
	CursorMove
	CursorResizeEW
	CursorResizeNS
	CursorResizeNWSE
	CursorResizeNESW
	CursorNotAllowed
	CursorCrosshair
	CursorGrab
	CursorGrabbing
	CursorResizeN
	CursorResizeE
	CursorResizeS
	CursorResizeW
	CursorResizeColumn
	CursorResizeRow
	CursorVerticalText
	CursorCopy
	CursorAlias
	CursorContextMenu
	CursorNone
	CursorProgress
	CursorWait
	CursorHelp
	CursorCell
	CursorZoomIn
	CursorZoomOut
	CursorAllScroll
	CursorNoDrop
)
