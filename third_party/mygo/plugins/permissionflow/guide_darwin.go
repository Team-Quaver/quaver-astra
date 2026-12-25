//go:build darwin && !ios

package permissionflow

import (
	"context"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/l10n"
)

// Guide's panel is an NSPanel that never takes the focus, so that System
// Settings stays the active app while the user drags. A goroutine follows
// System Settings through the window server (CGWindowListCopyWindowInfo),
// which needs no permission, 30 times a second, and moves the panel on the
// main thread when the window has moved, or hides it while another app is
// in front. Since macOS 27.3 the panel follows the steps of adding the
// app with +. Its card starts a drag to the file picker, or on older
// systems to the list itself.

type nsPoint struct{ X, Y float64 }
type nsSize struct{ Width, Height float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}

func (r rect) ns() nsRect { return nsRect{nsPoint{r.X, r.Y}, nsSize{r.W, r.H}} }

func fromNS(r nsRect) rect { return rect{r.Origin.X, r.Origin.Y, r.Size.Width, r.Size.Height} }

const (
	nsWindowStyleMaskBorderless         = 0
	nsWindowStyleMaskNonactivatingPanel = 1 << 7
	nsBackingStoreBuffered              = 2
	nsFloatingWindowLevel               = 3
	nsCollectionCanJoinAllSpaces        = 1 << 0
	nsCollectionFullScreenAuxiliary     = 1 << 8
	nsVisualEffectMaterialPopover       = 6
	nsVisualEffectBlendingBehindWindow  = 0
	nsVisualEffectStateActive           = 1
	nsBoxCustom                         = 4
	nsNoTitle                           = 0
	nsDragOperationCopy                 = 1
	nsDragOperationGeneric              = 1 << 2
	nsDraggingFormationNone             = 1
	nsImageOnly                         = 1
	nsImageResizingModeStretch          = 1
	kCGWindowListOptionOnScreenOnly     = 1 << 0
	kCGWindowListExcludeDesktopElements = 1 << 4

	// The panel's layout, in points.
	panelPadding = 12
	panelRadius  = 16
	cardHeight   = 48
	iconSize     = 32
	closeSize    = 18
	dragIconSize = 56

	// trackInterval is how often the panel follows System Settings.
	trackInterval = time.Second / 30
	// settingsMisses is how many times in a row System Settings must be
	// missing for the panel to close: it is missing for a moment while it
	// opens or changes pages.
	settingsMisses = 12
	// settingsWait is how long System Settings may take to open.
	settingsWait = 10 * time.Second
)

// AppKit uses UIKit's alignment values on Apple silicon.
func centerText(label objc.ID) {
	if runtime.GOARCH == "arm64" {
		label.Send(sel("setAlignment:"), 1)
	} else {
		label.Send(sel("setAlignment:"), 2)
	}
}

var (
	classesOnce sync.Once
	classesErr  error

	// active is the flow whose panel shows, which the panel's classes
	// reach; one shows at a time. Main thread only, like the panel.
	active *flow

	flowMu   sync.Mutex
	lastFlow *flow // the flow running, which a new one stops
)

// A flow is one call of Guide.
type flow struct {
	p               Permission
	app, name, lang string
	steps           bool
	stop            chan struct{} // closed when the user closes it, or another flow starts
	stopOnce        sync.Once
	dragging        atomic.Bool

	// Main thread only.
	view       settingsView
	picker     rect // AppKit coordinates of the file picker, for a drop
	progress   progress
	panel      objc.ID
	views      panelViews
	shown      bool
	dragOrigin nsPoint
}

// panelViews are the views of the panel, which its content view keeps.
type panelViews struct {
	target, border, label, close, body    objc.ID
	cardBox, icon, name, hint, hand, card objc.ID
	separator, scroll, highlight          objc.ID
	rows                                  []stepRow

	// Moving the panel doesn't require laying out the same rows again.
	width, height, maxHeight float64
	rendered                 progress
}

func (f *flow) close() { f.stopOnce.Do(func() { close(f.stop) }) }

func registerClasses() error {
	classesOnce.Do(func() {
		source := objc.GetProtocol("NSDraggingSource")
		writing := objc.GetProtocol("NSPasteboardWriting")
		var protocols []*objc.Protocol
		if source != nil {
			protocols = append(protocols, source)
		}
		_, classesErr = objc.RegisterClass("MyGoPermissionFlowDragView", objc.GetClass("NSView"), protocols, nil, []objc.MethodDef{
			{Cmd: sel("mouseDown:"), Fn: cardMouseDown},
			{Cmd: sel("mouseDragged:"), Fn: cardMouseDragged},
			{Cmd: sel("acceptsFirstMouse:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
			{Cmd: sel("mouseDownCanMoveWindow"), Fn: func(objc.ID, objc.SEL) bool { return false }},
			{Cmd: sel("resetCursorRects"), Fn: cardResetCursorRects},
			{Cmd: sel("draggingSession:sourceOperationMaskForDraggingContext:"), Fn: func(objc.ID, objc.SEL, objc.ID, int) uint {
				if active != nil && active.steps {
					return nsDragOperationCopy | nsDragOperationGeneric
				}
				return nsDragOperationCopy
			}},
			{Cmd: sel("draggingSession:endedAtPoint:operation:"), Fn: cardDragEnded},
			{Cmd: sel("ignoreModifierKeysForDraggingSession:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
		})
		if classesErr != nil {
			return
		}
		protocols = nil
		if writing != nil {
			protocols = append(protocols, writing)
		}
		_, classesErr = objc.RegisterClass("MyGoPermissionFlowAppWriter", objc.GetClass("NSObject"), protocols, nil, []objc.MethodDef{
			{Cmd: sel("writableTypesForPasteboard:"), Fn: writerTypes},
			{Cmd: sel("pasteboardPropertyListForType:"), Fn: writerPropertyList},
		})
		if classesErr != nil {
			return
		}
		_, classesErr = objc.RegisterClass("MyGoPermissionFlowTarget", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: sel("close:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if active != nil && active.views.target == self {
					active.close()
				}
			}},
			{Cmd: sel("selectStep:"), Fn: stepClicked},
		})
	})
	return classesErr
}

// The pasteboard types System Settings takes an app dragged from Finder
// with.
var appTypes = []string{
	"public.file-url",
	"public.url",
	"NSFilenamesPboardType",
	"com.apple.pasteboard.promised-file-url",
	"public.utf8-plain-text",
}

func writerTypes(_ objc.ID, _ objc.SEL, _ objc.ID) objc.ID {
	arr := class("NSMutableArray").Send(sel("array"))
	for _, t := range appTypes {
		arr.Send(sel("addObject:"), nsString(t))
	}
	return arr
}

func writerPropertyList(_ objc.ID, _ objc.SEL, typ objc.ID) objc.ID {
	if active == nil {
		return 0
	}
	path := active.app
	switch goString(typ) {
	case "public.file-url", "public.url", "com.apple.pasteboard.promised-file-url":
		u := class("NSURL").Send(sel("fileURLWithPath:"), nsString(path))
		return u.Send(sel("absoluteString"))
	case "NSFilenamesPboardType":
		return class("NSArray").Send(sel("arrayWithObject:"), nsString(path))
	case "public.utf8-plain-text":
		return nsString(path)
	}
	return 0
}

func cardResetCursorRects(self objc.ID, _ objc.SEL) {
	bounds := objc.Send[nsRect](self, sel("bounds"))
	self.Send(sel("addCursorRect:cursor:"), bounds, class("NSCursor").Send(sel("openHandCursor")))
}

func cardMouseDown(self objc.ID, _ objc.SEL, event objc.ID) {
	if active == nil || active.views.card != self {
		return
	}
	active.dragOrigin = objc.Send[nsPoint](event, sel("locationInWindow"))
}

func (f *flow) dragWriter() objc.ID {
	if f.steps {
		// NSOpenPanel selects the actual file dropped on it.
		return class("NSURL").Send(sel("fileURLWithPath:"), nsString(f.app))
	}
	return class("MyGoPermissionFlowAppWriter").Send(sel("alloc")).Send(sel("init")).Send(sel("autorelease"))
}

func cardMouseDragged(self objc.ID, _ objc.SEL, event objc.ID) {
	f := active
	if f == nil || f.views.card != self || f.dragging.Load() {
		return
	}
	at := objc.Send[nsPoint](event, sel("locationInWindow"))
	if math.Hypot(at.X-f.dragOrigin.X, at.Y-f.dragOrigin.Y) <= 4 {
		return
	}
	item := class("NSDraggingItem").Send(sel("alloc")).Send(sel("initWithPasteboardWriter:"), f.dragWriter())
	defer item.Send(sel("release"))
	icon := class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("iconForFile:"), nsString(f.app))
	icon.Send(sel("setSize:"), nsSize{dragIconSize, dragIconSize})
	p := objc.Send[nsPoint](self, sel("convertPoint:fromView:"), at, objc.ID(0))
	item.Send(sel("setDraggingFrame:contents:"), nsRect{nsPoint{p.X - dragIconSize/2, p.Y - dragIconSize/2}, nsSize{dragIconSize, dragIconSize}}, icon)
	session := self.Send(sel("beginDraggingSessionWithItems:event:source:"), class("NSArray").Send(sel("arrayWithObject:"), item), event, self)
	if session == 0 {
		return
	}
	session.Send(sel("setAnimatesToStartingPositionsOnCancelOrFail:"), true)
	session.Send(sel("setDraggingFormation:"), nsDraggingFormationNone)
	f.dragging.Store(true)
	f.panel.Send(sel("setIgnoresMouseEvents:"), true)
	f.panel.Send(sel("setAlphaValue:"), 0.72)
}

// A cancelled drag doesn't advance the instructions. The callback may
// outlive the flow if another Guide started during a drag.
func cardDragEnded(self objc.ID, _ objc.SEL, _ objc.ID, at nsPoint, operation uint) {
	f := active
	if f == nil || f.views.card != self {
		return
	}
	f.dragging.Store(false)
	f.panel.Send(sel("setIgnoresMouseEvents:"), false)
	f.panel.Send(sel("setAlphaValue:"), 1.0)
	if f.steps {
		f.progress.drop(operation != 0, f.picker, at.X, at.Y)
		f.place(f.view, f.shown)
	}
}

func defaultApp() string {
	var path string
	withPool(func() {
		path = goString(class("NSBundle").Send(sel("mainBundle")).Send(sel("bundlePath")))
	})
	if strings.HasSuffix(path, ".app") {
		return path
	}
	if exe, err := os.Executable(); err == nil {
		return exe
	}
	return path
}

func guide(ctx context.Context, p Permission, opts GuideOptions) (Status, error) {
	if err := loadCore(); err != nil {
		return Unknown, err
	}
	if err := ctx.Err(); err != nil {
		st, _ := check(p)
		return st, err
	}
	if err := registerClasses(); err != nil {
		return Unknown, err
	}
	f := &flow{
		p: p, app: opts.App, name: opts.Name, lang: i18n.Locale(),
		steps: macOS273OrLater(macMajor, macMinor), stop: make(chan struct{}),
	}
	if f.app == "" {
		f.app = defaultApp()
	}
	if f.name == "" {
		f.name = appName(f.app)
	}
	flowMu.Lock()
	if lastFlow != nil {
		lastFlow.close()
	}
	lastFlow = f
	flowMu.Unlock()
	defer func() {
		flowMu.Lock()
		if lastFlow == f {
			lastFlow = nil
		}
		flowMu.Unlock()
		mygo.RunOnMain(func() { withPool(f.destroy) })
	}()

	if f.steps && p == Accessibility && (opts.App == "" || opts.App == defaultApp()) {
		// Register this app for Recently Requested before opening the page.
		// A request always names the caller, never an alternate bundle.
		if st, err := request(ctx, p); err != nil || st == Granted {
			return st, err
		}
	}
	if err := openSettings(p); err != nil {
		return Unknown, err
	}
	var (
		panel   = macCanAdd(p)
		t       = time.NewTicker(trackInterval)
		started = time.Now()
		seen    bool // System Settings was there
		misses  int  // times in a row it wasn't
		last    settingsView
		front   bool // whether it was in front
		ticks   int
	)
	defer t.Stop()
	for {
		if ticks%int(pollInterval/trackInterval) == 0 {
			if st, err := check(p); err != nil || st == Granted || st == Restricted {
				return st, err
			}
		}
		ticks++

		pid, foreground := settingsProcess()
		var view settingsView
		track := foreground.track(f.steps, front, f.dragging.Load())
		if pid != 0 && panel && track {
			view = settingsFrame(pid, p, last.id, f.steps)
		}
		switch {
		case view.id != 0 || pid != 0 && !panel:
			seen, misses = true, 0
		case pid != 0 && !track:
			// The window may be on another Space.
			misses = 0
		case seen:
			if misses++; misses >= settingsMisses {
				return check(p)
			}
		case time.Since(started) > settingsWait:
			return check(p)
		}
		show := view.id != 0
		if f.steps {
			switch foreground {
			case authPanel:
				view.step = authenticate
			case filePanel:
				view.step = dragApp
			}
		}
		if show != front || show && view != last {
			front = show
			if show {
				last = view
			}
			mygo.RunOnMain(func() { f.place(view, show) })
		}

		select {
		case <-ctx.Done():
			st, _ := check(p)
			return st, ctx.Err()
		case <-f.stop:
			return check(p)
		case <-t.C:
		}
	}
}

// System Settings can hand the foreground to a sheet's host.
func settingsProcess() (pid int32, foreground settingsOwner) {
	foreground = otherApp
	withPool(func() {
		apps := class("NSRunningApplication").Send(sel("runningApplicationsWithBundleIdentifier:"), nsString(settingsBundleID))
		if sendUint(apps, sel("count")) == 0 {
			return
		}
		app := apps.Send(sel("firstObject"))
		pid = int32(sendInt(app, sel("processIdentifier")))
		front := class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("frontmostApplication"))
		if front != 0 && int32(sendInt(front, sel("processIdentifier"))) == pid {
			foreground = settingsApp
		} else if front != 0 {
			foreground = settingsHelper(goString(front.Send(sel("bundleIdentifier"))))
		}
	})
	return pid, foreground
}

// NSWorkspace names the foreground app by bundle ID. The window server
// gives the names of the processes hosting a menu or sheet.
func settingsHelper(name string) settingsOwner {
	switch name {
	case privacySettingsID, "SecurityPrivacyExtension":
		return privacyExtension
	case "com.apple.appkit.xpc.openAndSavePanelService", "Open and Save Panel Service":
		return filePanel
	case "com.apple.LocalAuthenticationRemoteService", "LocalAuthenticationRemoteService",
		"com.apple.SecurityAgent", "SecurityAgent", "com.apple.LocalAuthentication.UIAgent", "coreautha":
		return authPanel
	}
	return otherApp
}

func settingsFrame(pid int32, p Permission, previous int, steps bool) (view settingsView) {
	withPool(func() {
		list := cgWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly|kCGWindowListExcludeDesktopElements, 0)
		if list == 0 {
			return
		}
		defer cfRelease(list)
		var (
			kPID    = nsString("kCGWindowOwnerPID")
			kOwner  = nsString("kCGWindowOwnerName")
			kID     = nsString("kCGWindowNumber")
			kLayer  = nsString("kCGWindowLayer")
			kAlpha  = nsString("kCGWindowAlpha")
			kBounds = nsString("kCGWindowBounds")
			windows []settingsWindow
		)
		n := sendUint(list, sel("count"))
		for i := range n {
			w := list.Send(sel("objectAtIndex:"), i)
			sw := settingsWindow{alpha: 1}
			if v := w.Send(sel("objectForKey:"), kPID); v == 0 || int32(sendInt(v, sel("integerValue"))) != pid {
				if !steps {
					continue
				}
				sw.owner = settingsHelper(goString(w.Send(sel("objectForKey:"), kOwner)))
				if sw.owner == otherApp {
					continue
				}
			}
			sw.id = sendInt(w.Send(sel("objectForKey:"), kID), sel("integerValue"))
			if v := w.Send(sel("objectForKey:"), kLayer); v != 0 {
				sw.layer = sendInt(v, sel("integerValue"))
			}
			if v := w.Send(sel("objectForKey:"), kAlpha); v != 0 {
				sw.alpha = sendFloat(v, sel("doubleValue"))
			}
			b := w.Send(sel("objectForKey:"), kBounds)
			if b == 0 {
				continue
			}
			num := func(k string) float64 {
				v := b.Send(sel("objectForKey:"), nsString(k))
				if v == 0 {
					return 0
				}
				return sendFloat(v, sel("doubleValue"))
			}
			sw.bounds = rect{num("X"), num("Y"), num("Width"), num("Height")}
			windows = append(windows, sw)
			if previous != 0 && sw.id == previous && sw.alpha > 0 && sw.layer == 0 {
				break // Nothing behind Settings can be its sheet.
			}
		}
		view = settingsViewOf(p, windows, previous)
	})
	return view
}

// place follows System Settings or hides the panel. Main thread.
func (f *flow) place(view settingsView, show bool) {
	select {
	case <-f.stop:
		return
	default:
	}
	if !show {
		if f.panel != 0 && f.shown {
			f.panel.Send(sel("orderOut:"), objc.ID(0))
			f.shown = false
		}
		return
	}
	if f.steps {
		f.progress.follow(f.view, view)
	}
	f.view = view
	withPool(func() {
		screens := class("NSScreen").Send(sel("screens"))
		n := objc.Send[uint](screens, sel("count"))
		if n == 0 {
			return
		}
		mainHeight := objc.Send[nsRect](screens.Send(sel("objectAtIndex:"), uint(0)), sel("frame")).Size.Height
		settings := flipRect(view.frame, mainHeight)
		var visible []rect
		for i := range n {
			visible = append(visible, fromNS(objc.Send[nsRect](screens.Send(sel("objectAtIndex:"), i), sel("visibleFrame"))))
		}
		screen := screenOf(settings, visible)
		w := panelWidth(settings, screen)
		if f.steps {
			f.picker = rect{}
			if view.step == dragApp {
				f.picker = flipRect(view.sheet, mainHeight)
			}
			settings = flipRect(view.anchor(), mainHeight)
			w = stepsFrame(settings, screen, 0).W
		}
		if f.panel == 0 {
			f.build(w)
		}
		var target rect
		if f.steps {
			target = stepsFrame(settings, screen, f.layoutSteps(w, screen.H-2*screenInset))
		} else {
			target = panelFrame(settings, screen, f.layout(w))
		}
		f.panel.Send(sel("setFrame:display:"), target.ns(), true)
		f.panel.Send(sel("invalidateShadow"))
		if !f.shown {
			f.panel.Send(sel("orderFrontRegardless"))
			f.shown = true
		}
		active = f
	})
}

func (f *flow) build(w float64) {
	panel := class("NSPanel").Send(sel("alloc")).Send(sel("initWithContentRect:styleMask:backing:defer:"),
		nsRect{Size: nsSize{w, 100}}, uint(nsWindowStyleMaskBorderless|nsWindowStyleMaskNonactivatingPanel), uint(nsBackingStoreBuffered), false)
	panel.Send(sel("setLevel:"), nsFloatingWindowLevel)
	panel.Send(sel("setReleasedWhenClosed:"), false)
	panel.Send(sel("setOpaque:"), false)
	panel.Send(sel("setBackgroundColor:"), class("NSColor").Send(sel("clearColor")))
	panel.Send(sel("setHasShadow:"), true)
	panel.Send(sel("setHidesOnDeactivate:"), false)
	panel.Send(sel("setCollectionBehavior:"), uint(nsCollectionCanJoinAllSpaces|nsCollectionFullScreenAuxiliary))
	panel.Send(sel("setMovableByWindowBackground:"), false)

	effect := class("NSVisualEffectView").Send(sel("alloc")).Send(sel("initWithFrame:"), nsRect{})
	effect.Send(sel("setMaterial:"), nsVisualEffectMaterialPopover)
	effect.Send(sel("setBlendingMode:"), nsVisualEffectBlendingBehindWindow)
	effect.Send(sel("setState:"), nsVisualEffectStateActive)
	// A layer's corner radius doesn't clip what the view blurs from behind
	// the window: a mask does, and the window's shadow follows it.
	mask := roundedMask(panelRadius)
	effect.Send(sel("setMaskImage:"), mask)
	mask.Send(sel("release"))
	panel.Send(sel("setContentView:"), effect)
	effect.Send(sel("release"))

	color := func(name string) objc.ID { return class("NSColor").Send(sel(name)) }
	v := &f.views
	v.border = newBox(color("clearColor"), panelRadius)
	effect.Send(sel("addSubview:"), v.border)
	v.border.Send(sel("release"))

	v.target = class("MyGoPermissionFlowTarget").Send(sel("alloc")).Send(sel("init"))
	v.label = class("NSTextField").Send(sel("wrappingLabelWithString:"), nsString(""))
	v.body = effect
	if f.steps {
		v.label.Send(sel("setStringValue:"), nsString(f.p.Title()))
		v.label.Send(sel("setFont:"), class("NSFont").Send(sel("boldSystemFontOfSize:"), 15.0))
		f.buildSteps(effect)
	} else {
		text := class("NSMutableAttributedString").Send(sel("alloc")).Send(sel("init"))
		for _, r := range panelText(f.name, f.p.Title(), f.lang) {
			font := class("NSFont").Send(sel("systemFontOfSize:"), 13.0)
			if r.bold {
				font = class("NSFont").Send(sel("boldSystemFontOfSize:"), 13.0)
			}
			attrs := class("NSMutableDictionary").Send(sel("dictionary"))
			attrs.Send(sel("setObject:forKey:"), font, nsString("NSFont"))
			attrs.Send(sel("setObject:forKey:"), color("labelColor"), nsString("NSColor"))
			part := class("NSAttributedString").Send(sel("alloc")).Send(sel("initWithString:attributes:"), nsString(r.text), attrs)
			text.Send(sel("appendAttributedString:"), part)
			part.Send(sel("release"))
		}
		v.label.Send(sel("setAttributedStringValue:"), text)
		text.Send(sel("release"))
	}
	effect.Send(sel("addSubview:"), v.label)

	closeButton := class("NSButton").Send(sel("alloc")).Send(sel("initWithFrame:"), nsRect{})
	closeButton.Send(sel("setBordered:"), false)
	closeButton.Send(sel("setImagePosition:"), nsImageOnly)
	if img := symbol("xmark.circle.fill", l10n.In(f.lang).Close()); img != 0 {
		closeButton.Send(sel("setImage:"), img)
		closeButton.Send(sel("setContentTintColor:"), color("secondaryLabelColor"))
	} else {
		closeButton.Send(sel("setTitle:"), nsString("✕"))
	}
	closeButton.Send(sel("setTarget:"), v.target)
	closeButton.Send(sel("setAction:"), sel("close:"))
	effect.Send(sel("addSubview:"), closeButton)
	closeButton.Send(sel("release"))
	v.close = closeButton
	f.panel = panel
	f.buildCard(v.body)
}

func (f *flow) buildCard(effect objc.ID) {
	v := &f.views
	color := func(name string) objc.ID { return class("NSColor").Send(sel(name)) }
	// The card: a box, the app's icon and name, a hint, and over them the
	// view the drag starts from, which gets every click on the card.
	cardBox := newBox(color("controlBackgroundColor").Send(sel("colorWithAlphaComponent:"), 0.65), 10)
	effect.Send(sel("addSubview:"), cardBox)
	cardBox.Send(sel("release"))
	v.cardBox = cardBox

	icon := class("NSImageView").Send(sel("imageViewWithImage:"),
		class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("iconForFile:"), nsString(f.app)))
	effect.Send(sel("addSubview:"), icon)
	v.icon = icon

	name := class("NSTextField").Send(sel("labelWithString:"), nsString(f.name))
	name.Send(sel("setFont:"), class("NSFont").Send(sel("systemFontOfSize:"), 15.0))
	name.Send(sel("setLineBreakMode:"), 4) // NSLineBreakByTruncatingTail
	effect.Send(sel("addSubview:"), name)
	v.name = name

	hint := class("NSTextField").Send(sel("labelWithString:"), nsString(l10n.In(f.lang).GuideDragHint()))
	hint.Send(sel("setFont:"), class("NSFont").Send(sel("systemFontOfSize:"), 9.0))
	hint.Send(sel("setTextColor:"), color("secondaryLabelColor"))
	centerText(hint)
	effect.Send(sel("addSubview:"), hint)
	v.hint = hint

	if img := symbol("hand.draw", l10n.In(f.lang).GuideDragHint()); img != 0 {
		hand := class("NSImageView").Send(sel("imageViewWithImage:"), img)
		hand.Send(sel("setContentTintColor:"), color("secondaryLabelColor"))
		effect.Send(sel("addSubview:"), hand)
		v.hand = hand
	}

	card := class("MyGoPermissionFlowDragView").Send(sel("alloc")).Send(sel("initWithFrame:"), nsRect{})
	card.Send(sel("setToolTip:"), nsString(f.app))
	effect.Send(sel("addSubview:"), card)
	card.Send(sel("release"))
	v.card = card
}

// roundedMask returns an image of a rounded rectangle that stretches to
// any size, keeping its corners, for NSVisualEffectView's maskImage.
func roundedMask(radius float64) objc.ID {
	side := 2*radius + 1
	img := class("NSImage").Send(sel("alloc")).Send(sel("initWithSize:"), nsSize{side, side})
	img.Send(sel("lockFocus"))
	class("NSColor").Send(sel("blackColor")).Send(sel("set"))
	class("NSBezierPath").Send(sel("bezierPathWithRoundedRect:xRadius:yRadius:"), nsRect{Size: nsSize{side, side}}, radius, radius).Send(sel("fill"))
	img.Send(sel("unlockFocus"))
	type nsEdgeInsets struct{ Top, Left, Bottom, Right float64 }
	img.Send(sel("setCapInsets:"), nsEdgeInsets{radius, radius, radius, radius})
	img.Send(sel("setResizingMode:"), nsImageResizingModeStretch)
	return img
}

// newBox returns a rounded box with the separator's border, filled.
func newBox(fill objc.ID, radius float64) objc.ID {
	box := class("NSBox").Send(sel("alloc")).Send(sel("initWithFrame:"), nsRect{})
	box.Send(sel("setBoxType:"), nsBoxCustom)
	box.Send(sel("setTitlePosition:"), nsNoTitle)
	box.Send(sel("setBorderWidth:"), 1.0)
	box.Send(sel("setCornerRadius:"), radius)
	box.Send(sel("setBorderColor:"), class("NSColor").Send(sel("separatorColor")))
	box.Send(sel("setFillColor:"), fill)
	return box
}

// symbol returns an SF Symbol, which macOS 11 and later have, or 0.
func symbol(name, description string) objc.ID {
	img := class("NSImage")
	if !objc.Send[bool](img, sel("respondsToSelector:"), sel("imageWithSystemSymbolName:accessibilityDescription:")) {
		return 0
	}
	return img.Send(sel("imageWithSystemSymbolName:accessibilityDescription:"), nsString(name), nsString(description))
}

func setFrame(view objc.ID, r rect) {
	if view != 0 {
		view.Send(sel("setFrame:"), r.ns())
	}
}

func labelHeight(label objc.ID, width float64) float64 {
	// Measure the cell with its insets. A preferred layout width is the
	// width of the text alone and can leave the last line clipped.
	bounds := nsRect{Size: nsSize{width, math.MaxFloat64}}
	return math.Ceil(objc.Send[nsSize](label.Send(sel("cell")), sel("cellSizeForBounds:"), bounds).Height)
}

// layout lays out the panel under Settings on systems before 27.3.
func (f *flow) layout(w float64) float64 {
	v := &f.views
	textW := w - 2*panelPadding - closeSize - 6
	labelH := labelHeight(v.label, textW)
	h := panelPadding + labelH + 8 + cardHeight + panelPadding
	setFrame(v.border, rect{0, 0, w, h})
	setFrame(v.label, rect{panelPadding, h - panelPadding - labelH, textW, labelH})
	setFrame(v.close, rect{w - panelPadding - closeSize, h - panelPadding - closeSize + 2, closeSize, closeSize})
	f.layoutCard(rect{panelPadding, panelPadding, w - 2*panelPadding, cardHeight})
	return h
}

func (f *flow) layoutCard(card rect) {
	v := &f.views
	setFrame(v.cardBox, card)
	setFrame(v.icon, rect{card.X + 8, card.Y + (cardHeight-iconSize)/2, iconSize, iconSize})
	setFrame(v.name, rect{card.X + 8 + iconSize + 8, card.Y + (cardHeight-20)/2, card.W - iconSize - 70, 20})
	setFrame(v.hand, rect{card.maxX() - 38, card.Y + 20, 24, 18})
	setFrame(v.hint, rect{card.maxX() - 44, card.Y + 6, 36, 12})
	setFrame(v.card, card)
	f.panel.Send(sel("invalidateCursorRectsForView:"), v.card)
}

// destroy closes the panel. Main thread.
func (f *flow) destroy() {
	if active == f {
		active = nil
	}
	if f.panel == 0 {
		return
	}
	f.panel.Send(sel("orderOut:"), objc.ID(0))
	f.panel.Send(sel("close"))
	f.panel.Send(sel("release"))
	f.views.target.Send(sel("release"))
	f.panel, f.views = 0, panelViews{}
}
