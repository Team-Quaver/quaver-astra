package ui

import (
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/gridlayout"
	"github.com/egoist/mygo/internal/i18nlink"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/scene"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// engine is a window's retained interface: its nodes, styles and what
// they last laid out and painted.
type engine struct {
	nodes  []node
	texts  []string
	tcache []textCache
	ext    []*nodeExt
	// keys are the keys given to nodes (Element.Key, For, ForStore, List,
	// Grid), kept aside from nodeExt so a keyed row group needs none of it.
	keys map[nodeID]any
	// clips are the clips the nodes last painted anew under, by id, for
	// nodes that left part of themselves out for being out of view (not
	// whole): they copy what they painted only under the same clip.
	clips map[nodeID]Rect
	// inks are the nodes' inks, as paint found them (inkOf).
	inks []inkCache
	// paints counts the frames painted, by which masks made lately are
	// kept (mask.go).
	paints uint64
	// checkScene enables sceneMisfit validation after incremental paints.
	checkScene bool
	// paintDirty tracks whether a single node was marked dirtyPaint/dirtyRedraw
	// since the last paint (0 = none, paintDirtyMany = multiple/unknown),
	// paired with e.moved and e.treeGen at that paint for tryPatchPaint.
	paintDirty   nodeID
	paintMoved   uint32
	paintTreeGen uint64
	// treeGen counts node allocations and retirements, so windowHost can
	// tell when the tree stopped changing even while small repaints keep
	// presenting frames.
	treeGen    uint64
	free       []nodeID
	retired    []nodeID
	freeExt    []*nodeExt
	forScratch forScratch
	// tidyAsked tells that the host was asked to tidy (engine.tidy);
	// tidyChecked, that a node was retired outside a frame since the
	// last recycle, which asked whether the window shows.
	tidyAsked, tidyChecked bool
	styles                 styleTable
	// replacing is the group of a Dynamic making its elements anew, in
	// building, a group aside: the elements it holds besides building
	// leave once the run went through, which an element made meanwhile
	// sees as leaving (Transition.AfterExits).
	replacing, building nodeID

	root  nodeID
	owner *reactive.Owner
	ctx   *Context
	host  host
	text  *text.System
	theme *Theme
	// themeSet says the app set the theme, which the system's appearance
	// then does not change; themes are the light and dark ones it follows
	// the appearance with, when the app set them (SetThemes).
	themeSet bool
	themes   [2]*Theme
	// systemDark is the system's dark appearance, as the window or a
	// Tester told it, even while the app set a theme of its own: an app
	// that paints both looks itself reads it to follow the desktop
	// (Context.SystemDark). Where the host cannot say it itself, as in a
	// Tester, systemDarkSet records whether SetDark has, and systemTheme
	// and SetThemes follow it as a window follows the desktop's.
	systemDark    bool
	systemDarkSet bool
	// lit is the theme the app set or the appearance chose, which theme
	// is unless the window is not drawn active (inactive), when theme is
	// its copy in its InactiveAccent, dim.
	lit, dim *Theme
	dimOf    *Theme
	inactive bool
	// dims are the copies of Themed's themes in their InactiveAccent,
	// while the window is drawn inactive (drawnScoped).
	dims map[*Theme]*Theme
	// themed says a Themed was made, whose elements show in a theme of
	// their own (themeOf).
	themed bool
	// langs says an element was given a language (Element.Lang), which the
	// layers opened from inside it take.
	langs bool
	// follows is the default theme the window follows the desktop's
	// preferences with, made from from for prefs.
	follows struct {
		from, to *Theme
		prefs    Preferences
	}
	// activeSig, hiddenSig and regionSig are the signals of
	// Context.WindowActive, WindowHidden and Region, nil until a view
	// asks (windowstate.go).
	activeSig, hiddenSig, regionSig any
	// byFinger says a finger pressed last, not the mouse, and no key was
	// typed since: what it focuses shows an on-screen keyboard.
	byFinger bool
	// liftFocus defers moving focus out of a text input until pointerUp
	// (before click) so the keyboard stays put while the finger is down.
	liftFocus struct {
		on           bool
		id, from     nodeID
		gen, fromGen uint32
	}
	// lastTouch says the last pointer event was a finger's: a finger
	// hovers nothing, and only a mouse or a trackpad, as on a tablet,
	// shows scroll bars by being over them.
	lastTouch bool
	// insetsSig is Context.SafeArea's signal, nil until a view reads it.
	insetsSig *reactive.Signal[Insets]
	// reservedSig is Context.Reserved's, nil until a view reads it.
	reservedSig *reactive.Signal[Reserved]
	// regionChanged reads the user's regional formats again, once a view
	// asked for them (Region).
	regionChanged func()

	width, height, scale float32
	// laidW and laidH are the size the root was last laid out at.
	laidW, laidH float32
	// layClip is the active scroll-viewport clip in the local coordinates
	// of the node being arranged, when layClipped is set.
	// layWIndep and layHIndep report whether the node currently being arranged
	// received a width/height independent of its own content (so stretched or
	// percentage children can safely act as relayout boundaries).
	layClip    Rect
	layClipped bool
	layWIndep  bool
	layHIndep  bool
	// tightDirty holds laid-out fixed-size boxes whose descendants became
	// layout-dirty without needing their ancestors to re-run flex.
	tightDirty []nodeID
	// dirtyLists records up to maxDirtyKids distinct dirty children for
	// containers whose dirtyKid == dirtyKidSome, so multi-dirty layout runs
	// in O(K) instead of scanning all N children.
	dirtyLists []dirtyKidList
	// pass counts layout passes; kidsBuf is the stack of children being
	// laid out.
	pass uint32
	// textStyleGen bumps whenever any inherited text style, direction,
	// language or theme changes, so plain text nodes can skip ancestor walks.
	textStyleGen uint32
	kidsBuf      []kid
	fkBuf        []fastKid
	oofBuf       []nodeID
	// kidsIdle counts frames since flex needed more than 64 entries in
	// kidsBuf, so an oversized scratch buffer is released once settled.
	kidsIdle uint8
	// hasFlow says at least one node in the engine has built a flowIndex.
	hasFlow bool
	// floors are the narrowest the children of a row being shrunk go
	// (shrinkKids); widest the widths of texts' widest words found
	// (textWidest), by node, for the text they were found for; altHeight
	// holds the second cached width/height pair for nodes measured at two
	// widths (naturalHeight).
	floors    []float32
	widest    map[nodeID]widestWord
	altHeight map[nodeID]altHeight
	// zUsed says a style ordering an element among its siblings, or
	// making it sticky, was resolved; stickies are the sticky elements,
	// and stuckMoved the count of moves when they last painted anew; zBuf
	// is the stack of the children ordered by zKids (zorder.go).
	zUsed      bool
	stickies   []stickyRef
	stuckMoved uint32
	zBuf       []nodeID
	// layersDue are the elements whose layers bindings set in the flush
	// running, which merge as it ends (queueLayer): through mergeDue,
	// mergeQueued, registered with the flush once (layersAfter).
	layersDue   []queuedLayers
	layersAfter bool
	mergeDue    func()
	// barDrag is the scroll bar's thumb the pointer drags, barOver the
	// scroll container whose bar it is over and which (scrollbar.go).
	barDrag     barDrag
	barOver     nodeID
	barOverAxis uint8
	// barFlashes are overlay scroll bars held visible briefly after
	// scrolling; barFlashStop cancels their shared hold timer, and
	// barFading tells whether any is actively fading out.
	barFlashes   []barFlash
	barFlashStop func()
	barFading    bool
	// under is the innermost node under the pointer within the scroll
	// containers it is over, which show their bars, hitScroller where
	// hitIn finds it.
	under, hitScroller nodeID
	// hitOver tells hitIn that the pointer is over the box of a node
	// inside the one it tests, which takes the pointer though it takes
	// no press, as a label out of its clickable row's box: the press goes
	// to the row.
	hitOver bool
	// slopHit is the element hitIn found in whose hit slop (s.HitSlop)
	// the pointer is, the nearest, and slopDist how far its box is, squared.
	slopHit  nodeID
	slopDist float32
	// arranging is the innermost node arranging its children, which
	// measuring them may lay out (relaid).
	arranging nodeID
	// linesBuf is the stack of the lines of the children being laid out
	// (Wrap), grid what grids lay out with, made by the first.
	linesBuf []flexLine
	grid     *gridState
	// windowing is the virtual container placing its rows, 0 for none.
	windowing nodeID
	// placeShown has the Placers that place what shows of their elements
	// place again where that changed (Element.Shown, which sets it, so
	// that apps without them do not link it), and the lists making rows
	// while they show (ListElement.MadeWhileShown).
	placeShown func() bool
	// follow adds a Placer, or a list making rows while they show, to
	// those placeShown places: v is its layout, and stale reports whether
	// what shows of it changed from what it last placed for. No field of
	// the engine names the placer's type, so that apps without Placers do
	// not link them.
	follow  func(id nodeID, v virtualLayout, stale func(shown Rect) bool)
	painter Painter
	// pictures are the SVGs drawn in their own colors, by size.
	pictures map[pictureKey]*picture
	// picturesBy are the pictures of each element, by the key of none
	// of their colors.
	picturesBy map[pictureOf]pictureKey
	// picturesMax is how many pictures there may be before those no
	// frame painted lately are forgotten (sweepPictures).
	picturesMax int
	// paths is what painting paths reuses, once one is (path.go).
	paths *pathState
	// opaqueUnder and holes are the painter's, kept from one paint to the next
	// (Painter.under), and lastHoles the holes of the last scene.
	opaqueUnder      []opaqueBox
	holes, lastHoles []Rect

	// The scenes: cur is built from prev, reusing what did not change.
	cur, prev *scene.Scene
	// textGen is the text system's atlas generations prev was painted
	// with: glyphs of another refer to other places in the atlases.
	textGen [2]uint64
	// textVer is the versions of the atlases when prev was painted: the
	// masks a frame draws for the first time are in their transient room,
	// which another window's frame may since have drawn over (#750).
	textVer [2]uint64
	// tabsUsed, prettyUsed, breakAllUsed and trimUsed say the window's
	// text system was told to set tab stops, keep last lines from holding
	// a word alone, break lines between any graphemes and trim the boxes
	// of texts, as the first text asked: each window's, which may be its
	// own (a Recorder's, a Tester's).
	tabsUsed, prettyUsed, breakAllUsed, trimUsed bool
	theme0                                       *Theme

	hovered, pressed, focused nodeID
	// primarySource and primaryText are the selection last offered as
	// the system's PRIMARY (publishPrimary); primaryKey is what the
	// focused editor's selection was checked at, which primaryStale says
	// an event may have changed since: a frame reads the selection's text
	// only then, not as a large selection scrolls.
	primarySource Element
	primaryText   string
	primaryKey    primaryKey
	primaryStale  bool
	// spaceHeld is the button with the focus that Space holds down, which
	// it clicks as it goes up (spaceDown).
	spaceHeld nodeID
	// hoverChain is the hovered node and its ancestors as setHover last
	// entered them, innermost first, which the next move of the hover
	// leaves; hoverNext the buffer of the next. hoverLost says the
	// hovered node went (retire), which the frame's end leaves.
	hoverChain, hoverNext []movingRef
	hoverLost             bool
	// hitDirty says something hit-testing depends on (visibility, disabled,
	// pointer handlers, hit slop, clip, tree structure, pose/lifted/inert)
	// changed since the last rehover; hasCustomHit says at least one element
	// installed a custom HitTest callback.
	hitDirty     bool
	hasCustomHit bool
	// hoverMoved is moved as the hover was last found anew (rehover).
	hoverMoved uint32
	// pressChain is the hover's chain as the press going on first moved,
	// whose elements hover while the pointer is over them (pressHover);
	// pressBuf keeps its room between presses.
	pressChain, pressBuf []movingRef
	// focusLost says the node with the focus went (retire), which the
	// next frame tells.
	focusLost bool
	// focusSeq counts focus transitions so a re-entrant setFocus supersedes
	// an outer one; focusDepth and focusOrigin keep the outermost transition's
	// starting node for wakeFocus and focusMoved.
	focusSeq    uint64
	focusDepth  int
	focusOrigin nodeID
	// scopeFocus is the Selectable container whose text has the focus,
	// which a press on the text gave it (selScope.pointer): the focus
	// goes back to it as the text goes, is disabled or hidden.
	scopeFocus    nodeID
	scopeFocusGen uint32
	// withinChain is the node with the focus and its ancestors, which
	// have stateFocusWithin, as moveWithin last set it, innermost first;
	// withinNext the buffer of the next.
	withinChain, withinNext []movingRef
	// groups follows the groups of the window (Element.Group) and the
	// elements showing their states: a *groupTracker, which apps
	// without groups do not link.
	groups groupFollower
	// pressTaken says a gesture took the press, which then clicks
	// nothing (Draggable).
	pressTaken bool
	// dragAround, set by the first DragAxis, has a mouse's press that
	// moves go to what drags that way around the element pressed;
	// pressSettled says the press moved past the slop, which decides it.
	dragAround   func(Point)
	pressSettled bool
	// pressButton is the button pressing what is pressed, which its
	// moves tell (PointerEvent.Button), and pressMods the modifier keys
	// held as it went down, which its click is made with.
	pressButton int
	pressMods   Modifiers
	// clickMods are the modifier keys of the click whose handlers run,
	// while clicking: what Modifiers returns then.
	clickMods Modifiers
	clicking  bool
	// readsDisabled: a Painter read Disabled, which an element's Disabled
	// paints again in what is inside it.
	readsDisabled bool
	// countAt is what the last press pressed, noCount for none (a scroll
	// bar's) and 0 before the first, countBase the system's count of
	// clicks before its first, and pressClicks the count of the last
	// press of each button, which its release carries: a count of clicks
	// in a row starts over on another element.
	countAt     nodeID
	countBase   int
	pressClicks [3]int
	// menuGone says a menuPress found its row's item gone since the row
	// was placed, for the menu not to open (contextMenu).
	menuGone bool
	// rowMenu returns, for the menu key, the element with the context menu
	// of the row chosen in the focused collection, and where the menu
	// opens: set by the first List made.
	rowMenu func(e *engine, focused nodeID) (nodeID, Point)
	// inertRoots are elements in sight that take neither the pointer nor the
	// keyboard, as a Router's page going away.
	inertRoots []nodeID
	// said are texts for assistive technology to read out, as a Router's
	// page title, said those the last frame told it.
	said, saidNow []string
	// wakeFocus wakes what read where the focus is as it moves, set as a
	// binding or a memo first reads it (readFocus): apps that never do
	// link none of it.
	wakeFocus func(old, id nodeID)
	// focusVisible says the focus came from the keyboard.
	focusVisible bool
	pointer      Point
	pressAt      Point
	pressBy      PointerType
	pointerIn    bool
	mods         Modifiers
	cursor       style.CursorShape
	// keyTypes says the key down being handled was taken by an element
	// taking text itself, and types still (key).
	keyTypes bool
	// wheel is the scroll event being handled, as the platform told it,
	// for OnScroll.
	wheel ScrollEvent
	// keyUps are the OnKeyUp handlers, by element, and onChange the
	// OnChange ones.
	keyUps    map[nodeID]func(KeyEvent) bool
	onChange  map[nodeID]func()
	shortcuts []*shortcut
	// textInput is the node a text input method edits, 0 for none.
	textInput nodeID
	// sentInput is the state last told the host, so an unchanged frame
	// does not ask the platform again.
	sentInput    platform.TextInputState
	sentInputSet bool
	// unfocused says the window does not have the keyboard (inactive is
	// whether it is drawn active, which it can be without); activeFn, set
	// once a text input is made, follows it changing (caret.go); blink
	// blinks the focused text input's caret.
	unfocused bool
	// byPos are the keys held whose press stood for its place on the
	// keyboard (byPosition), which their releases stand for too.
	byPos    []Key
	activeFn func(on bool)
	// scopesHooked says a Selectable container follows the focus moving
	// to and from its texts (selectableBox).
	scopesHooked bool
	blink        caretBlink

	// layers are the roots above the view, the last on top (layer.go);
	// restack says one opened or closed since the last frame.
	layers  []*layer
	restack bool
	timers  []*timer
	// tips shows tooltips, once an element has one (tooltip.go), and
	// cards opens preview cards, once an element has one
	// (previewcard.go): both hear the hover move.
	tips  tipper
	cards hoverer
	// marks marks the matches of TextHighlights, once an element has one
	// (texthighlight.go).
	marks textMarker
	// fmts are the regional formats of the controls showing dates and
	// times, once one shows (formats.go), which localeChanged tells of a
	// change of the language or the formats.
	fmts          *formats
	localeChanged func()
	// toasts are the window's toasts, a *toaster once one shows
	// (toast.go): not of that type, which would bring its code into
	// every app.
	toasts any
	// recorder is the window's shortcut recorders, a *recorderWindow
	// once one is made (shortcutrecorder.go).
	recorder any
	// drawnMenus draws the menus of ContextMenu and Element.Menu in the
	// window (SetMenuPresentation).
	drawnMenus bool
	// menuOpen is the *menuTrigger whose drawn menu shows: a window shows
	// one at a time. An any, so that apps without menus do not link the
	// trigger's type through the engine's.
	menuOpen any
	// menuSig tells those that read PopoverMenuOpen, nil until one does.
	menuSig changeSig

	// motion is the code that animates, once an element has a transition
	// (transition.go): nil in apps without, which do not link it. moving
	// are the nodes whose tracks move, which the frames move until they
	// come to rest; reduceMotion says that the desktop asks for less
	// motion; resized that the frame laid out at a new size of the window,
	// which does not animate.
	motion motionEngine
	moving []movingRef
	// spareMoving is the storage of the list tick went through last,
	// which the next takes up.
	spareMoving  []movingRef
	reduceMotion bool
	// touchCfg is the system's thresholds of touch gestures, zero for
	// MyGo's own (touch.go).
	touchCfg platform.TouchConfig
	// desktopReduce is whether the desktop asks for less motion, which
	// the app's motion setting (Context.SetMotion) may override into
	// reduceMotion.
	desktopReduce bool
	motionSetting MotionSetting
	// hasExit says at least one node in the engine has been styled with an
	// Exit transition, so depart/For must check leave instead of retiring
	// directly.
	hasExit bool
	// wheels are the notches of a mouse wheel on their way (wheel.go).
	wheels []wheelGlide
	// ahead says the frame asked for the next already (frameAhead).
	ahead bool
	// rtl lays the window out right to left; dirs counts the elements
	// given a direction of their own, which an element's then reads.
	rtl  bool
	dirs int
	// instant says the changes until the next frame is laid out go to
	// their targets at once (Context.DisableAnimations).
	instant bool
	// themeFades are the elements whose colors the theme's change began
	// cross-fading since the last frame, which DisableAnimations settles.
	themeFades []nodeID
	// langInBody says a body of the view read the language, which a
	// change of the language makes the view anew for (mount).
	langInBody bool
	// reduceChanged runs as the desktop asks for less motion, or no
	// more: videos (video.go) set it; videos are the players the
	// window's elements show, a *[]*VideoPlayer: a field of that type
	// would link the players' methods into every app, as the engine's
	// type goes in interfaces.
	reduceChanged func()
	videos        any
	// prefs are the desktop's other settings (Preferences), and again
	// the nodes whose drawings asked to paint in the next frame
	// (Painter.RepaintNext).
	prefs           Preferences
	again, againBuf []movingRef
	resized         bool
	// loops run the window's frame loops (OnFrame, frameclock.go): nil
	// until the first starts, in apps without, which do not link them.
	loops frameRunner
	// extended are the scroll containers that go on under the window's
	// insets, past where layout put their edges (insets.go).
	extended []movingRef
	// relive shows a node's paint-time Pose and Opacity (live.go) over
	// its resolved style st, as that changes: nil in apps without, which
	// do not link that code.
	relive func(e *engine, id nodeID, st *cstyle)
	// What connects the window to the platform, for the features that
	// need it (platform.go): handlers of the surface's events beyond the
	// engine's own, functions run after each frame, and what a press on a
	// DragWindow handle does. Each is set by the feature's constructor,
	// so that apps not using it link none of it.
	events map[platform.SurfaceEventKind]func(platform.SurfaceEvent) bool
	framed []func()
	// tracks are the ScrollStates bound to containers of the window,
	// which it scrolls once laid out and writes once presented
	// (scrollstate.go): nil until TrackScroll, so that apps without it
	// link none of it.
	tracks scrollSyncer
	// rules draws Element.Dividers and Element.Debug (rules.go), nil
	// until either.
	rules ruleDrawer
	// snap is scroll snapping (snap.go), nil until ScrollSnap.
	snap snapEngine
	// inline composes a RichText from its runs and lays out the elements
	// inside it (inline.go, richtext_compose.go), nil until a RichText.
	inline  inliner
	dragWin func(id nodeID, clicks int)
	// skipTab reports whether Tab passes over a member of a group that is
	// one stop of Tab (skipsTab), set as the first such group is made, so
	// that apps without one link none of it.
	skipTab func(id nodeID) bool
	// moved counts what moved or resized boxes (layout, scrolls, layers
	// opening and closing, opacity), for what follows boxes, as web
	// views, to skip the frames that moved none.
	moved uint32
	// corners returns the radius the frames are cut to
	// (surface.Conn.ContentCorners), cornerR the one the last frame was.
	corners func() float64
	cornerR float32
	// escape does what an Escape nothing took does to the window
	// (surface.Conn.Escape): a flyout closes. It reports whether it did
	// anything.
	escape func() bool
	// web is the window's web views and views of the platform, a
	// *webViews (webview.go); drop its drop targets, a *drops (drop.go);
	// fileHover its passive file drag observers, a *fileHoverState
	// (file_hover.go); touches its fingers, a *touches (touches.go); glass its system's
	// glass, a *glasses (nativeglass.go); bar the room its controls take, a
	// *Signal[TitleBar], and winCtl and maxBtn what a title bar drawn by
	// the view does, a *windowControls and a *maximizeButton
	// (titlebar.go); material whether the window shows its material, a
	// *Signal[bool] (material.go). Each is nil until a view uses it, and not of its
	// type, whose descriptors would come into every app. gesture follows
	// presses beyond what elements do with them, as dragging values and
	// data out of elements (dragdrop.go), and paints over the frame.
	web, drop, fileHover, touches, glass, bar, winCtl, maxBtn, material any
	// refileHover rechecks passive file drag hover after layout, clipping,
	// disabled or zoom changes (file_hover.go): nil until OnFileDragHover,
	// so apps without it link none of it.
	refileHover func() bool
	// matches are the elements with a Match, a *matchTable (match.go);
	// inViews those telling whether they show, an *inViews (inview.go),
	// truncs whether their text is cut, a *truncations (truncated.go),
	// pacing the drawings asking for a rate, a *pacer (framerate.go),
	// repaints those asking to paint again later, a *repaintTimers
	// (animate.go), and inMotion those telling whether they move, a
	// *transitionings (transitioning.go), sizes those telling their size,
	// a *sizeWatches (elsize.go), and hooks the functions the app runs
	// after each frame, a *frameHooks (afterframe.go).
	matches, inViews, truncs, pacing, repaints, inMotion, sizes, hooks any
	// unpace has the display refresh at its own rate again, for a frame
	// asked for while the drawings asking for a rate had it refresh less
	// often (framerate.go); nil until one asks.
	unpace func()
	// spanPaint is what Painter.TextSpans paints a layout's runs with,
	// kept from one call to the next: a *textNode, which a field of its
	// type would link the painting of rich text into every app.
	spanPaint any
	// lineTracks are the text areas telling where their lines are, a
	// *lineTracks (textlines.go).
	lineTracks any
	// hitLift is the element flying with a Match that hit testing looks
	// in, which it skips elsewhere (lifter).
	hitLift nodeID
	// fstats measures frames for MYGO_FRAME_STATS, nil while it is unset.
	fstats  *frameStats
	gesture pointerGesture
	// looked is the source of the value dragged whose copy paints now
	// with its DragLook, which look is, merged over its style
	// (paintStyle); 0 for none.
	looked nodeID
	look   *cstyle
	// touch is what fingers do on a touch screen (touch.go): panning and
	// flinging what scrolls, long presses, pulls to refresh. It is nil
	// where no touch screen is (newTouch), on desktops, which link none
	// of it. fingersMove says that what the fingers left going still
	// moves, which the frames move on. stack is the window's Router shown
	// as the system's stack of screens, a *routerStack (router_stack.go).
	touch       toucher
	fingersMove bool
	stack       any
	// insets are how far in the system covers the window's edges, as a
	// phone's bars and keyboard: the root lays out inside them;
	// revealFocus says the keyboard came up, which the next layout scrolls
	// the input with the focus into view for.
	insets      platform.Insets
	revealFocus bool
	// reserved is what the system keeps of the window, in its DIPs
	// (Context.Reserved).
	reserved platform.Reserved
	// focusAfter is the focus given to an element held back (AfterExits),
	// which it takes once it shows, unless the focus moved meanwhile.
	focusAfter *heldFocus
	// zoom is the content's zoom and the window's own size (zoom.go), nil
	// until the view zooms. Size and Scale make their signals on first read.
	zoom     *zoomState
	sizeSig  windowSignal[Size]
	scaleSig windowSignal[float32]
	// themeSig, prefsSig, zoomSig, localeSig, modsSig and dirSig are what
	// the Context's getters of them read, so that a binding reading one
	// follows its changes (tracked.go): nil until one is read. dirSigs
	// tracks per-node direction reads made under an element, so an
	// Element.Direction change wakes only what is inside it.
	themeSig, prefsSig, zoomSig, localeSig, modsSig, dirSig changeSig
	dirSigs                                                 map[nodeID]changeSig

	// insp is the window's inspector, in windows whose developer tools
	// are on (inspector.go): nil elsewhere, and in builds without it
	// (mygo_noinspector), which link none of it. dock is the width its
	// panel takes at the window's right, which the view is laid out
	// beside, dockH the height it takes at the bottom of a phone, which
	// the view is laid out above.
	insp  devTools
	dock  float32
	dockH float32

	// access says assistive technology reads the window, which each
	// frame then tells its tree; accessDirty that something it reads
	// changed (dirtyAccess), which a frame with nothing else to do tells
	// alone.
	access      bool
	accessDirty bool
	// accessTold is the tree assistive technology was told last, and
	// accessSpare the one the next is made in: the window keeps its tree
	// and its memory from frame to frame, and tells only a tree that
	// changed (tellAccess). accessTelling says the host is being told.
	accessTold, accessSpare *platform.AccessTree
	accessTelling           bool
	// accessPace is how often at most a window tells what changed while
	// the user did nothing (putOffAccess), 0 for every frame (a
	// Tester's), and accessLater how it runs a function on the main
	// thread once a time passed; accessToldAt is when it last made a tree
	// to tell. accessDue says a frame put off telling what it changed,
	// which accessLater then has a frame tell (accessTimer says it was
	// asked to), and accessUrgent that the user did something since the
	// last tree.
	accessPace                           time.Duration
	accessLater                          func(d time.Duration, fn func())
	accessToldAt                         time.Time
	accessDue, accessTimer, accessUrgent bool
	// accessRanges, accessWalks and accessKey are what the walk of the
	// next tree takes from the one told last (access_reuse.go);
	// accessDerivedTold and accessDerivedNew tell, for each node of the
	// tree told last and of the one being made, that setPositions gave its
	// place in its set.
	accessRanges                        []accessRange
	accessWalks                         uint32
	accessKey                           accessKey
	accessDerivedTold, accessDerivedNew []bool
	asked                               bool
	// inner is innerText's memory.
	inner innerTexts
	// held says that a frame left work for the next while nothing of
	// the window showed: the frames wait until some of it shows again
	// (SurfaceShown), as browsers pause the animation frames of windows
	// out of sight, rather than draw frames nobody sees.
	held    bool
	inFrame bool
	// counted says the frame running counted itself in stats.Frames, as
	// it does before laying out (frameBefore).
	counted bool
	// painting says the frame is painting, and paintMarks are the marks
	// made meanwhile, as by a widget learning the display's scale as it
	// paints, which go on once it painted: painting clears what it marked.
	painting   bool
	paintMarks []paintMark
	// canvasDraws are the canvases drawn as the paint's try painted, each
	// with how to draw it again, and canvasRedo those of the try before:
	// a try that paints again, as the atlases filled, draws again those
	// its Draw functions do not, as one that draws its canvas once.
	canvasDraws, canvasRedo []canvasDraw
	now                     time.Time
	closed                  bool
	// closing says the window closed during a frame, as a close button's
	// Draw or a layout callback closing it, or during an event, as a
	// click's handler closing it where the window closes at once (GTK):
	// the frame or the event stops where it is and the engine closes as
	// it ends, not under the nodes it walks.
	closing bool
	// handling is how deep the window is in handling events (engine.event).
	handling int
	stats    Stats
	untrackd []string

	// menuRelease is what releasing the pointer's button does after its
	// press opened a menu drawn in the window, which took the press.
	menuRelease func(p Point)
	// announcing are the texts for screen readers to read out once, which
	// the next frame's access tree carries (Context.Announce).
	announcing []string
	// live is what the live regions of the last tree sent held
	// (access_live.go).
	live *liveState

	// What the features of input and focus beyond the engine's own hook
	// into (focus.go, inputmore.go), each set by the feature's first
	// use, so that apps without it link none of it: watchers see the
	// surface's events before the engine handles them (keys held,
	// ObserveInput, OnPressOutside), focusMoved hears the focus move
	// (FocusGroup, FocusBind, OnFocusLeave), beforeLayout runs once as
	// the next frame starts (AutoFocus), groupKeys and overlayKeys take
	// keys the focus left (FocusGroup, OverlayShortcut). afterEvent is
	// what the watchers leave to run once the event was handled
	// (OnPressOutside).
	watchers     []func(ev *platform.SurfaceEvent)
	afterEvent   []func()
	focusMoved   []func(from, to nodeID)
	beforeLayout []func()
	groupKeys    func(k KeyEvent) bool
	overlayKeys  func(k KeyEvent) bool
	// spatial moves the focus with the arrows by where the elements are
	// (SetSpatialFocus).
	spatial spatialKeys
	// madeIn hears a Show, For or Dynamic make its elements anew, in the
	// group it gives (Toolbar, which styles its buttons): nil until a
	// widget that needs it is made.
	madeIn func(group nodeID)
	// repeat says the key the shortcut running took came as the
	// auto-repeat of a key held (ShortcutRepeated).
	repeat bool
	// The last pointer sample, for PointerEvent's device, pressure,
	// timestamp and pen angles.
	ptr                 PointerType
	pressure            float32
	pointerTime         float64
	tiltX, tiltY, twist int
	// inputs is the state of those features, an *inputState made on
	// first use (inputmore.go).
	inputs any
}

// pointerGesture follows the pointer's presses beyond what elements do
// with them: a feature sets it (Element.Drag), so that apps without it
// link none of its methods.
type pointerGesture interface {
	styleHolder
	// press tells of a press of button at p, before the element under it
	// has it.
	press(p Point, button int)
	// move tells of the pointer moving to p, and reports whether the
	// gesture took the move from the element pressed.
	move(p Point) bool
	// release tells of the press ending at p, and reports whether the
	// gesture took it, which then clicks nothing.
	release(p Point, canceled bool) bool
	// escape reports whether the gesture took Escape, giving up.
	escape() bool
	// lifts reports whether id is a source of what the gesture drags,
	// which a finger held on it lifts (touch.go), and dragging whether
	// the gesture drags now. lift tells that the finger did: before, its
	// moves drag nothing.
	lifts(id nodeID) bool
	lift()
	dragging() bool
	// paint paints over the frame, and beforePaint tells of a frame about
	// to paint.
	paint(p *Painter)
	beforePaint()
}

// toucher is what fingers do on a touch screen (touch.go).
type toucher interface {
	// pointer handles a pointer event of a finger, which it may move to
	// what the finger nearly touches, and reports whether it took it,
	// which the engine then does nothing more with.
	pointer(ev *platform.SurfaceEvent) bool
	// tick moves on what fingers left going to the frame's time, and
	// reports whether something still moves.
	tick(now time.Time) bool
	// paint paints what fingers show of a container that clips, inside
	// its clip; bars returns how much its scroll bars show, from 0 to 1.
	paint(p *Painter, id nodeID, box Rect)
	bars(id nodeID) float32
	// stretch returns the transform of what id holds as Android's
	// stretch shows it. paintStretched paints what id holds stretched by
	// m from a temporary GPU layer of it unstretched
	// (Painter.paintStretchLayer), or reports false for the painter to
	// paint it stretched itself: here, for apps of desktops, which have
	// no touch, not to link it.
	stretch(id nodeID, box Rect) (scene.Affine, bool)
	paintStretched(p *Painter, id nodeID, st *cstyle, box, inner Rect, ox, oy, sx, sy float32, m scene.Affine, clips bool) bool
	invalidateStretch(id nodeID)
	// paintTop paints over all the window shows: a text's handles.
	// typed hears keys typed and commands, which hide them.
	paintTop(p *Painter)
	typed()
	// keyboardShows counts taps asking to show the keyboard again.
	keyboardShows() uint32
	// settle springs id's content back to where it rests, as its pull to
	// refresh starts or ends.
	settle(id nodeID)
	// holds reports whether a finger holds container id, panning it.
	holds(id nodeID) bool
	// surface reads what the window's surface tells of a touch screen:
	// its insets. lowMemory lets go of what the next frames make again.
	surface(s platform.Surface)
	lowMemory()
	// setBackSwiper connects Router's back-swipe handler to fingers once
	// per window, returning true the first time (router_swipe.go).
	// clearBackSwipe drops any active finger swipe when Router.BeginBack
	// takes over, and resetTitleScroll clears the last title-scroll value
	// sent to the host when a system stack changes screens (router_stack.go).
	setBackSwiper(s backSwiper) bool
	clearBackSwipe()
	resetTitleScroll()
}

// backSwiper is what fingers ask of Router's back-swipe gesture
// (router_swipe.go), registered by Router.View so apps without a Router do
// not link it.
type backSwiper interface {
	edgeRTL() (rtl, ok bool)
	skipEdgeSwipe() bool
	start()
	to(x float32)
	giveUp()
	moving() bool
	clear()
}

// newTouch makes what fingers do in a window, where the platform has
// touch screens (enableTouch): nil elsewhere.
var newTouch func(e *engine) toucher

// touchOnDemand has a window follow fingers once the first one lands, on
// desktops whose backend sends fingers as Touch: true pointer events
// (Windows, touch_windows.go): mice there keep the desktop's ways until a
// finger comes. Nil elsewhere, so that the desktops without it link none
// of touch.go.
var touchOnDemand func(e *engine)

// host is what the engine draws on: a window's surface, or a Tester's.
type host interface {
	requestFrame()
	present(s *scene.Scene)
	setCursor(c style.CursorShape)
	setTextInput(t platform.TextInputState)
	updateAccessibility(t *platform.AccessTree)
	post(fn func())
	clipboard() clipboard
	// now is the time; wakeAt has the engine's timers run at t, and
	// returns a function stopping that, nil where nothing is to stop.
	now() time.Time
	wakeAt(t time.Time) (stop func())
	// popupMenu shows m as the system's menu at (x, y), calling chosen
	// with the ID of the item chosen, if one is; it reports whether the
	// host has such menus.
	popupMenu(m *platform.Menu, x, y float32, chosen func(id int)) bool
}

// clipboard is what widgets use of the system clipboard.
type clipboard interface {
	ReadText() string
	WriteText(s string)
}

// Stats counts the work of a window's frames, for tests and budgets that
// count work rather than time it.
type Stats struct {
	// Frames is how many frames were laid out and painted; Made how many
	// nodes were made.
	Frames, Made int
	// Measured is how many nodes were measured anew, Arranged how many
	// laid out their children anew, Shaped how many texts were shaped.
	Measured, Arranged, Shaped int
	// Painted is how many nodes painted anew, Reused how many subtrees
	// copied what they painted in the last frame, and Moved how many
	// copied it translated, having moved by whole device pixels.
	Painted, Reused, Moved int
	// Bindings is how many times bindings and effects ran.
	Bindings int
	// Hovers is how many times the engine found what is under the
	// pointer anew: a hit test over the window's nodes.
	Hovers int
	// Restyled is how many times an element's resolved style changed: a
	// style set, or a state of its own or of its group's that it has a
	// style for.
	Restyled int
	// Layers is how many layers of elements (Effect, Cache, Blur) painted
	// what they hold anew.
	Layers int
}

func newEngine(h host) *engine {
	e := &engine{
		host:         h,
		styles:       newStyleTable(),
		text:         text.Shared(),
		theme:        LightTheme(),
		cur:          &scene.Scene{},
		prev:         &scene.Scene{},
		scale:        1,
		textStyleGen: 1,
		// Text of the usual size until the desktop tells otherwise.
		prefs: Preferences{TextScale: 1},
	}
	e.lit = e.theme
	// Id 0 is no node; start with room for a small tree so alloc does not
	// immediately reallocate on root.
	e.nodes = make([]node, 1, 64)
	e.texts = make([]string, 1, 64)
	e.tcache = make([]textCache, 1, 64)
	e.ext = make([]*nodeExt, 1, 64)
	e.inks = make([]inkCache, 1, 64)
	e.root = e.alloc(kindBox)
	root := e.styles.styleID(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background), style.TextColor(style.Palette.Text))
	e.n(e.root).base = root
	e.setStyle(e.root, root)
	e.ctx = &Context{e: e}
	// A phone's host sets the environment after the package's variables
	// took it. Read, not kept: Testers are made on many goroutines at once.
	threshold, on := frameStatsThreshold, frameStatsOn
	if !on {
		threshold, on = frameStatsSetting(os.Getenv("MYGO_FRAME_STATS"))
	}
	if on {
		e.fstats = newFrameStats(threshold)
	}
	if newTouch != nil {
		e.touch = newTouch(e)
	}
	return e
}

// mount makes the view's elements under the root. A binding that says
// what depends on the language (a catalog's message, Context.Locale)
// says it again as the language changes, in place (language.go); where
// the view's body said it once, the view is made anew then, as it was
// made first, keeping the focus where it was.
func (e *engine) mount(view func()) {
	// The window's owner belongs to no computation that runs as it
	// mounts: a binding waiting on the main thread (mygo's offMain) runs
	// the event loop, and another window's first frame in it (#3239).
	// The window disposes it as it closes (detach).
	e.owner = reactive.NewDetached()
	e.owner.SetScope(e.ctx)
	followLanguage(e)
	e.owner.Run(func() {
		e.ctx.in(e.root, 0, func() {
			c := here()
			// What the view made goes, its cleanups running, before it
			// runs again, as a window's view first runs: a widget whose
			// state the app keeps (an editor's) mounts it anew.
			var shown *reactive.Owner
			reactive.OnCleanup(func() {
				if shown != nil {
					shown.Dispose()
				}
			})
			type langState struct {
				locale  string
				catalog uint64
			}
			lang := reactive.NewMemo(func() langState {
				return langState{c.Locale(), i18nlink.CatalogVersion.Load()}
			})
			reactive.NewEffect(func() {
				lang.Get()
				if shown != nil && !e.langInBody {
					// Its bindings said it all again.
					return
				}
				var focus focusPath
				refocus, visible := false, e.focusVisible
				if shown != nil {
					if e.focused != 0 {
						focus, refocus = e.pathOf(e.focused)
					}
					// A language changing is no motion: what goes and what
					// comes, as a dialog shown, show at once.
					e.instant = true
					e.wake()
					untracked(func() {
						shown.Dispose()
						for k := e.n(e.root).first; k != 0; {
							next := e.n(k).next
							e.remove(k)
							k = next
						}
					})
				}
				e.langInBody = false
				shown = reactive.NewRoot()
				shown.Run(func() { c.in(e.root, 0, view) })
				if refocus {
					untracked(func() {
						if id := e.at(focus); id != 0 && e.n(id).flags&flagFocusable != 0 {
							e.setFocus(id, visible)
						}
					})
				}
			})
		})
	})
}

// wake asks for a frame. During one, it only notes it: the frame asks
// for the next as it ends if something is left to do (needsFrame), and
// not for what it did itself.
func (e *engine) wake() {
	if e.closed || e.closing || e.host == nil {
		return
	}
	if e.unpace != nil && !e.inFrame {
		// What asked, as a key or the wheel, would wait for the display's
		// next refresh at the lower rate (a fifth of a second at 5 frames
		// a second), even with a frame already asked for: the frame comes
		// at the display's rate, and the drawings tell theirs again as
		// they paint (engine.pace).
		e.unpace()
	}
	if e.asked {
		return
	}
	e.asked = true
	if e.inFrame {
		return
	}
	e.host.requestFrame()
}

// moves reports whether something moves from frame to frame: tracks,
// fingers, a wheel's glide or a frame loop.
func (e *engine) moves() bool {
	return len(e.moving) > 0 || e.fingersMove || len(e.wheels) > 0 || e.barFading || e.loops != nil && e.loops.running()
}

// aheadHost is a host that may have frames asked for as the last starts
// (platform.FrameAheadSurface).
type aheadHost interface{ frameAhead() bool }

// frameAhead asks for the next frame as soon as the frame being drawn
// knows it needs one, before it presents, where the host asks for frames
// ahead (platform.FrameAheadSurface, Android's): as something moves after
// the frame's animations ran, as a drawing asks for its next frame
// (Painter.AnimationFrame), or as what the frame laid out and painted
// started moving. It asks once a frame, and none while nothing of the
// window shows, where what moves waits until it shows. The frame's end
// asks again, as it does everywhere (needsFrame), which the host
// coalesces with this one.
func (e *engine) frameAhead() {
	if e.ahead || !e.inFrame || e.closing {
		return
	}
	if a, ok := e.host.(aheadHost); !ok || !a.frameAhead() {
		return
	}
	if w, ok := e.host.(windowStateHost); ok && w.occluded() {
		return
	}
	e.ahead = true
	e.host.requestFrame()
}

// workBits are the dirty bits a frame has work for, in a node and in its
// subtree: layout, placing a virtual container's rows, and paint. A
// node's dirtyText is the business of laying it out, which dirtyLayout
// comes with; dirtyAccess is not kept by nodes (engine.accessDirty).
const workBits = (dirtyLayout|dirtyWindow|dirtyPaint)*(1|1<<16) | dirtyRedraw

// needsFrame reports whether something changed that the last frame did
// not lay out or paint, or moves.
func (e *engine) needsFrame() bool {
	if len(e.moving) > 0 || len(e.beforeLayout) > 0 || len(e.tightDirty) > 0 || e.fingersMove || len(e.wheels) > 0 || e.barFading || len(e.again) > 0 || e.restack || e.n(e.root).dirty&workBits != 0 || e.width != e.laidW || e.height != e.laidH {
		return true
	}
	if e.access && e.accessDirty {
		return true
	}
	if e.loops != nil && e.loops.running() {
		return true
	}
	for _, l := range e.layers {
		if !l.waits && e.n(l.root).dirty&workBits != 0 {
			return true
		}
	}
	return false
}

// outOfSight reports whether nothing of the window shows, as far as the
// system tells.
func (e *engine) outOfSight() bool {
	h, ok := e.host.(windowStateHost)
	return ok && h.occluded()
}

// dirty reports whether the next frame has anything to lay out or paint:
// a fixed-size box to lay out anew in place (tightDirty) too, which marks
// nothing above it.
func (e *engine) dirty() bool {
	return e.n(e.root).dirty&workBits != 0 || len(e.tightDirty) > 0 || e.width != e.laidW || e.height != e.laidH || e.layersDirty()
}

// frame lays out and paints what changed, and presents it.
func (e *engine) frame(now time.Time) {
	e.asked = false
	if e.closed {
		return
	}
	defer e.ctx.enter()()
	e.fstats.begin(e)
	e.now = now
	if e.styles.due() {
		e.sweepStyles()
	}
	e.inFrame, e.ahead = true, false
	defer func() {
		// The next frame, if this one left something to do.
		e.inFrame, e.asked, e.counted = false, false, false
		if e.closing {
			e.close()
			return
		}
		if !e.closed && e.needsFrame() {
			if e.outOfSight() {
				e.held = true
				return
			}
			e.wake()
		}
	}()
	if e.focusLost {
		e.focusGone()
	}
	// The frame loops run first, and what they changed lays out and
	// paints in this frame.
	if e.loops != nil {
		e.loops.run(now)
	}
	// What moves goes where the time puts it, before laying out and
	// painting what it shows.
	if e.motion != nil {
		e.motion.tick(e, now)
	}
	if e.touch != nil {
		e.fingersMove = e.touch.tick(now)
	}
	if len(e.wheels) > 0 {
		e.glideWheels(now)
	}
	if len(e.barFlashes) > 0 {
		e.tickBarFlashes(now)
	}
	if e.moves() {
		e.frameAhead()
	}
	if len(e.again) > 0 {
		e.repaintAgain()
	}
	// A radius of the corners that changed with nothing else, as a window
	// maximizes where it already filled the screen, paints anew: each
	// frame asks it (surface.Conn.ContentCorners).
	if !e.dirty() && e.prev.Width > 0 && !e.revealFocus && len(e.beforeLayout) == 0 && (e.corners == nil || e.corner() == e.cornerR) {
		e.trimKidsBuf()
		// Nothing to lay out or paint: what assistive technology reads,
		// if that changed alone, and the input method, which an event
		// asking for the frame may have changed (a tap's keyboard).
		if e.accessDirty {
			e.tellAccess()
		}
		e.updateTextInput()
		// DisableAnimations lasts until the next frame, this one.
		e.instant = false
		e.themeFades = e.themeFades[:0]
		return
	}
	e.fstats.lap(phaseAnimate)
	if inspectorBuilt && e.insp != nil {
		e.insp.frameStart()
	}
	e.stats.Frames++
	e.counted = true
	if e.restack {
		e.moved++
	}
	e.restack = false
	e.layout()
	if e.closing {
		return
	}
	if e.tracks != nil {
		e.tracks.sync(false)
	}
	if e.snap != nil {
		e.snap.laid()
	}
	e.fstats.lap(phaseLayout)
	if inspectorBuilt && e.insp != nil {
		e.insp.laidOut()
	}
	if len(e.beforeLayout) > 0 {
		// What waited for the frame, as an element focusing itself as it
		// shows (AutoFocus).
		fns := e.beforeLayout
		e.beforeLayout = nil
		for _, fn := range fns {
			fn()
		}
		e.layout()
	}
	if e.revealFocus {
		// The keyboard came up: what it covers of the input in use shows.
		e.revealFocus = false
		if e.focused != 0 {
			e.reveal(e.focused)
			e.layout()
		}
	}
	if e.marks != nil && e.marks.laid() {
		// It scrolled to the current match.
		e.layout()
	}
	e.instant = false
	e.themeFades = e.themeFades[:0]
	// Whether the frame found what is under the pointer before painting,
	// and how many bindings had run by then.
	hovered, effects := false, 0
	if e.moved != e.hoverMoved {
		// What moved, as a list scrolling, brought another element under
		// the pointer: the frame paints it hovering, not the one it left.
		// What that changes, as a button showing on the row, lays out.
		hovered, effects = true, reactive.ReadStats().Effects
		e.rehover()
		e.layout()
	}
	if e.refileHover != nil && e.refileHover() {
		if e.closing {
			return
		}
		e.layout()
	}
	e.paint()
	if e.closing {
		return
	}
	e.fstats.lap(phasePaint)
	if e.needsFrame() {
		// What the frame itself started moving, as an element that moved
		// in the layout.
		e.frameAhead()
	}
	e.host.present(e.prev)
	e.fstats.lap(phasePresent)
	if len(e.framed) > 0 || e.tracks != nil {
		// What the frame showed, as sizes (Element.Size) and scroll
		// places (ScrollState), is written in one batch: what reads
		// several of them runs once, seeing them all as shown.
		e.handle(e.afterPresent)
	}
	// The frame frees what was retired, a tidy asked out of sight too:
	// the window idles as a window that showed all along.
	e.tidyAsked = false
	e.recycle()
	e.trimKidsBuf()
	if e.moved != e.hoverMoved || e.hoverLost || e.hitDirty || e.hasCustomHit || e.refileHover != nil || len(e.inertRoots) > 0 || (hovered && reactive.ReadStats().Effects != effects) {
		// What the frame changed may take the pointer anew where nothing
		// moved, as an element turning invisible or taking clicks; or
		// what ran after the hit test above, as the hover's handlers or
		// afterPresent's, moved or changed something; or the hovered
		// element went. A frame that changed nothing hit-testing reads
		// skips rehover completely (#3302).
		e.rehover()
	}
	if d, ok := e.gesture.(*dragger); ok {
		d.reover()
	}
	e.tellAccess()
	e.updateTextInput()
	if inspectorBuilt {
		if l := e.remakeLog(); l != nil {
			l.frameEnd()
		}
	}
	if inspectorBuilt && e.insp != nil {
		e.insp.frameEnd()
	}
	e.fstats.end(e)
}

// focusGone tells what follows the focus that the node holding it went
// since the last frame, unless the focus moved on since: it is nowhere.
// The elements around it do not hear it leave them (OnFocusLeave), as a
// list's row may go as it changes while the list keeps the keyboard.
// focusOutside returns where the focus goes as id, holding it, is
// disabled or hidden: back to the Selectable container whose text had it
// (scopeFocus), outside id, else nowhere.
func (e *engine) focusOutside(id nodeID) nodeID {
	if s := e.scopeFocus; s != 0 && e.alive(s, e.scopeFocusGen) && !e.within(s, id) {
		return s
	}
	return 0
}

func (e *engine) focusGone() {
	e.focusLost = false
	if e.focused != 0 {
		return
	}
	if s := e.scopeFocus; s != 0 && e.alive(s, e.scopeFocusGen) {
		if e.setFocus(s, false); e.focused != 0 {
			return
		}
	}
	e.moveWithin(0)
	if e.tips != nil {
		e.tips.update()
	}
	for _, fn := range e.focusMoved {
		fn(0, 0)
	}
}

// announceHearer is a host that hears what the view announces while no
// assistive technology reads the window, as a Tester's does
// (Tester.Announcements).
type announceHearer interface{ heard(said []string) }

// tellAccess tells assistive technology the window's tree, while one
// reads it, with what the frame announces.
func (e *engine) tellAccess() {
	if e.access && e.accessTelling {
		// Asked again as the host is told, as by a native callback: the
		// next frame tells what changed meanwhile.
		e.accessDirty = true
		return
	}
	if e.access && e.putOffAccess() {
		e.accessDirty = false
		return
	}
	e.accessDirty, e.accessDue, e.accessUrgent = false, false, false
	e.saidNow, e.said = e.said, nil
	if e.access {
		e.accessToldAt = e.clock()
		// Made in the memory of the tree told before the last, which the
		// host let go of as it was told the last.
		t := e.accessSpare
		if t == nil {
			t = new(platform.AccessTree)
		}
		was := t.Nodes
		e.accessTreeIn(t, true)
		if checkAccess {
			e.checkAccessTree(t)
		}
		e.liveRegions(t)
		e.windowAccess(t)
		if p, ok := e.host.(accessPreparer); ok {
			p.prepareAccess(t)
		}
		if n := len(t.Nodes); n < len(was) {
			// Let go of the strings of the nodes it no longer has (fewer
			// nodes were made in the same memory).
			clear(was[n:])
		}
		if old := e.accessTold; old != nil && sameAccess(old, t) {
			// Nothing it reads changed, as a caret blinks or a color
			// changes: the host keeps the tree it has.
			e.accessSpare = t
		} else {
			e.accessSpare, e.accessTold = e.accessTold, t
			e.accessDerivedTold, e.accessDerivedNew = e.accessDerivedNew, e.accessDerivedTold[:0]
			e.accessTelling = true
			e.host.updateAccessibility(t)
			e.accessTelling = false
		}
	} else if h, ok := e.host.(announceHearer); ok && len(e.saidNow)+len(e.announcing) > 0 {
		// No screen reader reads them, but a Tester hears them.
		h.heard(append(append([]string(nil), e.saidNow...), e.announcing...))
	}
	e.announcing = e.announcing[:0]
}

// accessPace is how often at most a window on screen tells assistive
// technology what changes while the user does nothing, as Chromium
// defers such updates by 150 ms.
const accessPace = 100 * time.Millisecond

// putOffAccess reports whether the frame leaves telling assistive
// technology what changed to a later one, and has a timer tell it then.
// What changes every frame without the user doing anything, as a list
// scrolling by itself or a dashboard's 600 numbers, is told at most every
// accessPace, rather than have the window make a tree, and the platform
// raise an event for each change, every frame: what the user did (an
// input event, an action of assistive technology), the focus moving, a
// layer or the size changing and announcements are told at once.
func (e *engine) putOffAccess() bool {
	if e.accessPace == 0 || e.accessTold == nil || e.accessUrgent || len(e.said)+len(e.announcing) > 0 {
		return false
	}
	now := e.clock()
	if now.Sub(e.accessToldAt) >= e.accessPace ||
		e.accessKey != (accessKey{e.focused, e.topModal(), len(e.layers), e.width, e.height, e.zoomed()}) {
		return false
	}
	e.accessDue = true
	if !e.accessTimer {
		e.accessTimer = true
		e.accessLater(e.accessToldAt.Add(e.accessPace).Sub(now), func() {
			e.accessTimer = false
			if e.accessDue {
				e.accessDirty = true
				e.wake()
			}
		})
	}
	return true
}

// devTools is what the inspector does in the engine's frames, input and
// styles (inspector.go): an interface, so that builds without it
// (mygo_noinspector) link none of its code.
type devTools interface {
	// event sees the surface's events before the engine, and reports
	// whether it took ev: its keys, and the pointer while it picks.
	event(ev *platform.SurfaceEvent) bool
	// handled runs once the engine handled an event event did not take.
	handled()
	// frameStart runs as a frame starts laying out, laidOut once it laid
	// out and before it paints, frameEnd once it presented.
	frameStart()
	laidOut()
	frameEnd()
	// styled returns the style id the element gets for s, with what the
	// inspector's Styles tab changed of it.
	styled(id nodeID, s uint32) uint32
	// forced returns the states the inspector forces on the element.
	forced(id nodeID) uint8
	// gridTracks tells where grid id's tracks went, from its content box
	// at (x0, y0), w wide, mirrored across it right to left (rtl), for its
	// layout overlay.
	gridTracks(id nodeID, x0, y0, w float32, rtl bool, r gridlayout.Result)
	// made notes where the app makes element id, for the Styles tab.
	made(id nodeID)
	// keepStyles keeps the ids of the styles it holds through a sweep
	// (engine.sweepStyles), and keepsStyles reports whether it holds any.
	keepStyles(t *styleTable)
	keepsStyles() bool
}

// setTheme changes the theme the window shows: t, or in a window not
// drawn active the copy of it in its InactiveAccent (drawnTheme).
func (e *engine) setTheme(t *Theme) {
	lit := t != e.lit
	e.lit = t
	if t = e.drawnTheme(t); t != e.theme {
		text := t.Font != e.theme.Font || t.FontSize != e.theme.FontSize
		spaced := t.Space(1) != e.theme.Space(1)
		rounded := t.Radius != e.theme.Radius
		old := e.theme
		e.theme = t
		e.bumpTextStyle()
		if e.motion != nil {
			e.motion.theme(e, old)
		}
		bits := dirtyPaint
		if text {
			bits |= dirtyText | dirtyLayout
		}
		if t.DisableAutoDimming != old.DisableAutoDimming || t.disabledOpacity() != old.disabledOpacity() {
			// The opacity of what is disabled follows it (dimDisabled).
			for i := 1; i < len(e.nodes); i++ {
				if e.nodes[i].flags&(flagDisabled|flagRemoved) == flagDisabled {
					e.restyle(nodeID(i))
				}
			}
		}
		if spaced || rounded {
			// The widgets' metrics follow the Spacing, and their corners
			// the Radius (composeStyle).
			e.restyleAll()
		}
		if spaced {
			bits |= dirtyLayout
		}
		e.markAll(bits)
	}
	if lit {
		e.changed(e.themeSig)
	}
}

// Context is a window's: its theme, clock, clipboard and other services.
// Current returns the window's while its view is made and while its
// handlers, effects, timers and frames run; a goroutine that needs it
// takes it before it starts.
type Context struct {
	e *engine
	// parent is the element new ones go into, before the one before
	// (0 for at the end): 0 outside a view, Children, Show, For or
	// Dynamic, where no element can be made.
	parent, before nodeID
}

// current holds the contexts of the windows whose views are being made or
// whose handlers, effects or frames run, the innermost last, and top the
// last, or outside when there is none: Current's. Like the reactive owner,
// they are the main thread's alone.
var (
	current []*Context
	top     = &outside
)

// outside is the context of no window, which has no parent.
var outside Context

func init() {
	reactive.CurrentScope = func() any {
		if top == &outside {
			return nil
		}
		return top
	}
	reactive.EnterScope = func(scope any) int {
		c := scope.(*Context)
		if top == c {
			return -1
		}
		return push(c)
	}
	reactive.ExitScope = func(n int) {
		pop(n)
	}
}

// Current returns the context of the window whose view is being made, or
// whose event handler, binding, memo, effect, timer, posted function or
// frame is running. Outside those it panics: a goroutine takes the context
// before it starts, and posts what it does with it (Context.Post).
func Current() *Context {
	if top == &outside {
		panic("ui.Current called outside a window: call it while a view is made or while the window's handlers and effects run, and give goroutines the context they need")
	}
	return top
}

// cur returns the current context for a function making elements, and
// outside any window panics naming that function.
func cur() *Context {
	if top == &outside {
		panic(madeOutside())
	}
	return top
}

// here returns the current context for a function whose first step is
// to make an element (add): outside any window it is outside, on which
// add panics naming the function. It calls nothing, so that the
// constructors calling it stay small enough to inline.
func here() *Context { return top }

// push makes c current, and returns the depth to pop back to.
func push(c *Context) int {
	n := len(current)
	current = append(current, c)
	top = c
	return n
}

// pop takes away the contexts made current above depth n, what a panic
// left there too.
func pop(n int) {
	clear(current[n:])
	current = current[:n]
	top = &outside
	if n > 0 {
		top = current[n-1]
	}
}

// enter makes c current until the function it returns runs.
func (c *Context) enter() func() {
	n := push(c)
	return func() { pop(n) }
}

// handle runs an event handler of the window: with its context current,
// untracked, its changes batched.
func (e *engine) handle(fn func()) {
	defer e.ctx.enter()()
	handle(fn)
}

// SystemDark reports whether the system shows dark apps. Unlike Theme's
// Dark, it stays the system's while the app set a theme of its own.
func (c *Context) SystemDark() bool { return c.e.systemDark }

// Theme returns the window's theme. A binding, memo or effect reading it
// runs again when the theme changes; a view's body reads it as it is now.
func (c *Context) Theme() *Theme {
	readWindowValue(&c.e.themeSig)
	if c.e.themed && c.parent != 0 {
		// Inside a Themed, as its elements are made.
		if t := c.e.scopedTheme(c.parent); t != nil {
			return t
		}
	}
	if c.e.lit != nil {
		return c.e.lit
	}
	return c.e.theme
}

// SetTheme sets the window's theme, which then no longer follows the
// system's appearance; nil follows it again.
func (c *Context) SetTheme(t *Theme) {
	if t == nil {
		c.e.themeSet = false
		c.e.systemTheme()
		return
	}
	c.e.themeSet = true
	c.e.setTheme(t)
}

// SetThemes has the window follow the system's appearance with light and
// dark in place of LightTheme and DarkTheme, as a window of its own look
// does; nil, nil goes back to those.
func (c *Context) SetThemes(light, dark *Theme) {
	e := c.e
	if light == nil || dark == nil {
		e.themes = [2]*Theme{}
	} else {
		e.themes = [2]*Theme{light, dark}
	}
	e.themeSet = false
	e.systemTheme()
}

// Post runs fn on the main thread soon: the way to change signals from
// another goroutine. It is safe from any goroutine.
func (c *Context) Post(fn func()) { c.e.host.post(func() { c.e.handle(fn) }) }

// Now returns the time: the frame's while one is being made, else the
// window's clock, as in handlers and in what After runs (a Tester's clock
// moves only as the test advances it).
func (c *Context) Now() time.Time {
	if c.e.inFrame && !c.e.now.IsZero() {
		return c.e.now
	}
	return c.e.clock()
}

// add makes a node of kind k into the element being made.
func (c *Context) add(k kind) Element {
	if c.parent == 0 {
		panic(madeOutside())
	}
	e := c.e
	para := nodeID(0)
	if e.inline != nil {
		para = e.paraOf(c.parent)
	}
	if para == 0 && e.n(c.parent).kind == kindText {
		panic("ui: elements go inside a RichText, not a Text: ui.RichText(func() { ... })")
	}
	if para != 0 && k == kindText {
		// A run of the paragraph's words.
		k = kindRun
	}
	id := e.alloc(k)
	e.insert(c.parent, id, c.before)
	if k == kindRun {
		e.n(id).flags |= flagHidden
	}
	if inspectorBuilt && e.insp != nil {
		e.insp.made(id)
	}
	return Element{c: c, id: id, gen: e.n(id).gen}
}

// inState holds the Context and reactive body state saved by enterIn and
// restored by exitIn on hot row-mount paths to avoid closure allocations.
type inState struct {
	parent, before nodeID
	depth          int
	body           reactive.Body
}

func (c *Context) enterIn(id, before nodeID) inState {
	s := inState{parent: c.parent, before: c.before}
	c.parent, c.before = id, before
	s.depth = push(c)
	s.body = reactive.EnterBody()
	return s
}

func (c *Context) exitIn(s inState) {
	c.parent, c.before = s.parent, s.before
	pop(s.depth)
	reactive.ExitBody(s.body)
}

// in runs fn with new elements going into id, before before.
func (c *Context) in(id, before nodeID, fn func()) {
	p, b := c.parent, c.before
	c.parent, c.before = id, before
	n := push(c)
	// fn makes elements once: what it reads untracked never updates
	// them, even made by a Show's watch or a handler.
	u := reactive.EnterBody()
	defer func() {
		c.parent, c.before = p, b
		pop(n)
		reactive.ExitBody(u)
	}()
	fn()
	if c.e.madeIn != nil && c.e.n(id).kind == kindGroup {
		c.e.madeIn(id)
	}
}

// madeOutside says which element was made outside a view, and what to do:
// the first exported function making it, as ui.Button.
func madeOutside() string {
	name := "an element"
	pcs := make([]uintptr, 16)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)])
	for {
		f, more := frames.Next()
		fn := f.Function[strings.LastIndex(f.Function, "/")+1:]
		if i := strings.IndexAny(fn, "[("); i >= 0 {
			fn = fn[:i]
		}
		if dot := strings.IndexByte(fn, '.'); dot >= 0 && dot+1 < len(fn) && 'A' <= fn[dot+1] && fn[dot+1] <= 'Z' {
			if i := strings.Index(fn[dot+1:], "."); i >= 0 {
				fn = fn[:dot+1+i]
			}
			name = fn
			break
		}
		if !more {
			break
		}
	}
	return name + " made outside a view: make elements in a view, Show, For or Dynamic"
}

// Element is an element of a window, made by a constructor such as Box,
// Text or Button. It lasts as long as the element: keep it to change the
// element later, from an event handler. Its methods do nothing once the
// element is gone.
type Element struct {
	c   *Context
	id  nodeID
	gen uint32
}

// node returns the element's node id, 0 when it is gone.
func (el Element) node() nodeID {
	if el.c == nil || el.id == 0 || int(el.id) >= len(el.c.e.nodes) {
		return 0
	}
	n := &el.c.e.nodes[el.id]
	if n.gen != el.gen || n.flags&flagRemoved != 0 {
		return 0
	}
	return el.id
}

// Valid reports whether the element is still in its window.
func (el Element) Valid() bool { return el.node() != 0 }

// ID returns a number naming the element in its window, another
// element's never, as the key of what an app notes of it: the parts of
// a selection (SelectedTexts) are the elements of the texts they are
// in, which it tells by their IDs.
func (el Element) ID() uint64 {
	if el.c == nil {
		return 0
	}
	return uint64(el.id)<<32 | uint64(el.gen)
}

// Children makes the elements inside this one: fn runs once, now, with
// the elements it makes going into this one, after those it holds
// already: called again, it adds more, and on a widget with content of
// its own (a Button's label) its elements follow that content. A Text
// has none; those of a RichText go in its lines.
func (el Element) Children(fn func()) Element {
	if id := el.node(); id != 0 {
		el.c.in(id, 0, fn)
	}
	return el
}

// Label names the element for assistive technology, and for Tester's
// lookups. The last call names it: a value an earlier call gave as a
// function or a signal no longer does as it changes, as a Button's own
// text, which names it, once the app calls Label.
func (e *engine) setLabel(id nodeID, by uint32, s string) {
	if x := e.x(id); x.labelBy == by {
		x.label, x.named = s, s != ""
		e.mark(id, dirtyAccess)
	}
}

const (
	boolSrcFunc uint8 = iota
	boolSrcSignal
	boolSrcMemo
)

func boolSrc(v any) (uint8, unsafe.Pointer, bool) {
	switch x := v.(type) {
	case func() bool:
		return boolSrcFunc, sa.FuncPtr(x), true
	case *Signal[bool]:
		return boolSrcSignal, unsafe.Pointer(x), true
	case *Memo[bool]:
		return boolSrcMemo, unsafe.Pointer(x), true
	}
	return 0, nil, false
}

func readBoolSrc(srcK uint8, src unsafe.Pointer) bool {
	switch srcK {
	case boolSrcFunc:
		return (*(*func() bool)(unsafe.Pointer(&src)))()
	case boolSrcSignal:
		return (*Signal[bool])(src).Get()
	default:
		return (*Memo[bool])(src).Get()
	}
}

type labelBinding struct {
	eff   reactive.RunnerEffect
	e     *engine
	src   unsafe.Pointer
	last  string
	id    nodeID
	gen   uint32
	by    uint32
	srcK  uint8
	wrote bool
}

func bindLabel(e *engine, id nodeID, gen, by uint32, srcK uint8, src unsafe.Pointer) {
	b := &labelBinding{e: e, id: id, gen: gen, by: by, srcK: srcK, src: src}
	reactive.InitRunnerEffect(&b.eff, b)
}

func (b *labelBinding) RunEffect() {
	s := readStringSrc(b.srcK, b.src)
	if b.wrote && s == b.last {
		return
	}
	u := reactive.EnterUntrack()
	defer reactive.ExitUntrack(u)
	if b.e.alive(b.id, b.gen) {
		b.e.setLabel(b.id, b.by, s)
	}
	b.last, b.wrote = s, true
}

func (el Element) Label[V StringValue](v V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		x := e.x(id)
		x.labelBy++
		by := x.labelBy
		if _, ok := any((*V)(nil)).(*string); ok {
			s := *(*string)(unsafe.Pointer(&v))
			if sayAgain != nil {
				if say := sayAgain(s); say != nil {
					bindLabel(e, id, el.gen, by, strSrcFunc, sa.FuncPtr(say))
					return el
				}
			}
			x.label, x.named = s, s != ""
			e.mark(id, dirtyAccess)
			return el
		}
		bindLabelAny(el, id, by, v)
	}
	return el
}

func bindLabelAny(el Element, id nodeID, by uint32, v any) {
	e := el.c.e
	if k, p, ok := stringSrc(v); ok {
		bindLabel(e, id, el.gen, by, k, p)
		return
	}
	if !bindAsync(v, func(s string) {
		if el.node() != 0 {
			e.setLabel(id, by, s)
		}
	}) {
		s := anyString(v)
		x := e.x(id)
		x.label, x.named = s, s != ""
		e.mark(id, dirtyAccess)
	}
}

func (el Element) setDisabled(id nodeID, on bool) {
	e := el.c.e
	n := e.n(id)
	e.hitDirty = true
	if on {
		n.flags |= flagDisabled
		if e.within(e.focused, id) {
			e.setFocus(e.focusOutside(id), false)
		}
		if e.within(e.pressed, id) {
			e.cancelPress(e.pointer)
		}
	} else {
		n.flags &^= flagDisabled
	}
	// Its state, and that of what is inside it, as before 1.0's
	// IsDisabled; its dimming, its own.
	e.inheritDisabled(id)
	e.restyle(id)
	e.disabledRead(id)
	// What it draws may read it, and what reads the frames, as a
	// selection holding its text, looks again; a run's paragraph
	// takes clicks on its words, or not.
	e.mark(id, dirtyPaint|dirtyAccess)
	if n.kind == kindRun && e.inline != nil {
		e.inline.runChanged(id)
	}
}

// Disabled turns the element off while v is true, with what is inside
// it: they take no input and no focus, a press held on them ends without
// a click, assistive technology reads them as disabled, and their
// Disabled styles apply. The element shows at half its opacity (the
// theme's DisabledOpacity) with what is inside it, unless its Disabled
// style sets an opacity, DimDisabled(false) keeps it, or the theme's
// DisableAutoDimming.
type disabledBinding struct {
	eff   reactive.RunnerEffect
	el    Element
	src   unsafe.Pointer
	srcK  uint8
	last  bool
	wrote bool
}

func bindDisabled(el Element, srcK uint8, src unsafe.Pointer) {
	b := &disabledBinding{el: el, srcK: srcK, src: src}
	reactive.InitRunnerEffect(&b.eff, b)
}

func (b *disabledBinding) RunEffect() {
	on := readBoolSrc(b.srcK, b.src)
	if b.wrote && on == b.last {
		return
	}
	u := reactive.EnterUntrack()
	defer reactive.ExitUntrack(u)
	if id := b.el.node(); id != 0 {
		b.el.setDisabled(id, on)
	}
	b.last, b.wrote = on, true
}

func (el Element) Disabled[V BoolValue](v V) Element {
	if id := el.node(); id != 0 {
		if _, ok := any((*V)(nil)).(*bool); ok {
			el.setDisabled(id, *(*bool)(unsafe.Pointer(&v)))
			return el
		}
		bindDisabledAny(el, id, v)
	}
	return el
}

func bindDisabledAny(el Element, id nodeID, v any) {
	if k, p, ok := boolSrc(v); ok {
		bindDisabled(el, k, p)
		return
	}
	if !bindAsync(v, func(on bool) {
		if el.node() != 0 {
			el.setDisabled(id, on)
		}
	}) {
		el.setDisabled(id, anyBool(v))
	}
}

func (el Element) setHidden(id nodeID, on bool) {
	e := el.c.e
	n := e.n(id)
	if n.kind == kindRun {
		// A run leaves its paragraph's words.
		if r := e.x(id).runOf(); r.off != on {
			r.off = on
			e.inline.runChanged(id)
		}
		return
	}
	over := e.overHidden(id)
	if (n.flags&flagHidden != 0) == on && !over {
		return
	}
	if over {
		// Hidden by the app now, not by its toolbar.
		e.ext[id].over = false
	}
	if on {
		n.flags |= flagHidden
		if e.focused != 0 && e.within(e.focused, id) {
			// As the web's display: none, the focus goes.
			e.setFocus(e.focusOutside(id), false)
		}
	} else {
		n.flags &^= flagHidden
	}
	e.moved++
	e.hitDirty = true
	e.mark(n.parent, dirtyLayout|dirtyPaint|dirtyAccess)
	e.mark(id, dirtyLayout|dirtyPaint)
	// The layers opened from inside it, with it.
	e.syncLayers()
}

type hiddenBinding struct {
	eff   reactive.RunnerEffect
	el    Element
	src   unsafe.Pointer
	srcK  uint8
	last  bool
	wrote bool
}

func bindHidden(el Element, srcK uint8, src unsafe.Pointer) {
	b := &hiddenBinding{el: el, srcK: srcK, src: src}
	reactive.InitRunnerEffect(&b.eff, b)
}

func (b *hiddenBinding) RunEffect() {
	on := readBoolSrc(b.srcK, b.src)
	if b.wrote && on == b.last {
		return
	}
	u := reactive.EnterUntrack()
	defer reactive.ExitUntrack(u)
	if id := b.el.node(); id != 0 {
		b.el.setHidden(id, on)
	}
	b.last, b.wrote = on, true
}

// Hidden takes the element out of the window while v is true: it takes
// no room, shows nothing and takes no input, and keeps what is in it.
func (el Element) Hidden[V BoolValue](v V) Element {
	if id := el.node(); id != 0 {
		if _, ok := any((*V)(nil)).(*bool); ok {
			el.setHidden(id, *(*bool)(unsafe.Pointer(&v)))
			return el
		}
		bindHiddenAny(el, id, v)
	}
	return el
}

func bindHiddenAny(el Element, id nodeID, v any) {
	if k, p, ok := boolSrc(v); ok {
		bindHidden(el, k, p)
		return
	}
	if !bindAsync(v, func(on bool) {
		if el.node() != 0 {
			el.setHidden(id, on)
		}
	}) {
		el.setHidden(id, anyBool(v))
	}
}

type checkedBinding struct {
	eff   reactive.RunnerEffect
	e     *engine
	src   unsafe.Pointer
	id    nodeID
	gen   uint32
	srcK  uint8
	last  bool
	wrote bool
}

func bindChecked(e *engine, id nodeID, gen uint32, srcK uint8, src unsafe.Pointer) {
	b := &checkedBinding{e: e, id: id, gen: gen, srcK: srcK, src: src}
	reactive.InitRunnerEffect(&b.eff, b)
}

func (b *checkedBinding) RunEffect() {
	on := readBoolSrc(b.srcK, b.src)
	if b.wrote && on == b.last {
		return
	}
	u := reactive.EnterUntrack()
	defer reactive.ExitUntrack(u)
	if b.e.alive(b.id, b.gen) {
		b.e.setState(b.id, stateChecked, on)
		b.e.mark(b.id, dirtyAccess)
	}
	b.last, b.wrote = on, true
}

// Checked shows the element's Checked style while v is true, and tells
// assistive technology.
func (el Element) Checked[V BoolValue](v V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		if _, ok := any((*V)(nil)).(*bool); ok {
			e.setState(id, stateChecked, *(*bool)(unsafe.Pointer(&v)))
			e.mark(id, dirtyAccess)
			return el
		}
		bindCheckedAny(el, id, v)
	}
	return el
}

func bindCheckedAny(el Element, id nodeID, v any) {
	e := el.c.e
	if k, p, ok := boolSrc(v); ok {
		bindChecked(e, id, el.gen, k, p)
		return
	}
	if !bindAsync(v, func(on bool) {
		if el.node() != 0 {
			e.setState(id, stateChecked, on)
			e.mark(id, dirtyAccess)
		}
	}) {
		e.setState(id, stateChecked, anyBool(v))
		e.mark(id, dirtyAccess)
	}
}

// Selected shows the element as chosen among its siblings while v is
// true, as a row of a list: in the accent color, faded in a window not
// drawn as active. It tells assistive technology so as Checked does. The
// look is the element's own, under its style: a Checked style the app
// gives draws over it.
//
//	ui.Row().Selected(func() bool { return current.Get() == id })
func (el Element) Selected[V BoolValue](v V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		n := e.n(id)
		n.base = e.styles.over(n.base, selectedLook.get())
		e.setStyle(id, e.composeStyle(id))
	}
	return el.Checked(v)
}

// selectedLook is the look of Selected: the accent while checked.
var selectedLook = &lazyStyle{make: func() style.Attr {
	return style.Checked(style.Background(style.Palette.Accent), style.TextColor(style.Palette.AccentText))
}}

// OnClick runs fn when the element is clicked, or activated from the
// keyboard or by assistive technology. It runs between frames, with the
// changes it makes applied together.
func (el Element) OnClick(fn func()) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.x(id).onClick = fn
		e.n(id).flags |= flagClickable
		e.hitDirty = true
	}
	return el
}

// OnHover runs fn with true as the pointer enters the element and false
// as it leaves. It adds to any hover handler already on the element, in
// order, so widgets that track hover keep working.
func (el Element) OnHover(fn func(in bool)) Element {
	if id := el.node(); id != 0 && fn != nil {
		e := el.c.e
		m := e.x(id).moreOf()
		m.onHover = chainBool(m.onHover, fn)
		e.n(id).flags |= flagHovers
		e.hitDirty = true
	}
	return el
}

// OnPress runs fn with true as a press of the primary button or a finger
// on the element begins, or Space held on it with the focus, and false as
// it ends, released or taken by a drag or a scroll: a scrubber holding
// its media still while the pointer holds it. It adds to any press
// handler already on the element, in order.
//
//	ui.Slider(at, 0, 1).OnPress(func(down bool) { held = down })
func (el Element) OnPress(fn func(down bool)) Element {
	if id := el.node(); id != 0 && fn != nil {
		m := el.c.e.x(id).moreOf()
		m.onPress = chainBool(m.onPress, fn)
		el.c.e.n(id).flags |= flagClickable
		el.c.e.hitDirty = true
	}
	return el
}

// OnPointer runs fn with the presses, moves and releases of the pointer
// on the element. A press on it captures the pointer until its release.
// On a touch screen, a finger that goes on to swipe along an axis the
// element does not claim (DragAxis, DragWhere) scrolls what scrolls
// around it, whatever its shape; with nothing scrolling around it, the
// drag is the element's, as a mouse's is (#4416).
//
// fn runs before what the element did with the pointer already, which
// still runs after it, as Base UI merges an app's handlers with its
// components' own: a slider (Slider, SliderBase) or a Draggable given an
// OnPointer still drags. Two OnPointer run the last given first.
func (el Element) OnPointer(fn func(PointerEvent)) Element {
	if id := el.node(); id != 0 {
		x := el.c.e.x(id)
		x.moreOf().onPointer, x.fingerPans = beforePointer(fn, x.more.onPointer), false
		el.c.e.n(id).flags |= flagClickable
		el.c.e.hitDirty = true
	}
	return el
}

// beforePointer returns a pointer handler running fn, then then, if any.
func beforePointer(fn, then func(PointerEvent)) func(PointerEvent) {
	if then == nil {
		return fn
	}
	if fn == nil {
		return then
	}
	return func(ev PointerEvent) {
		fn(ev)
		then(ev)
	}
}

// beforeKey returns a key handler running fn, then then, if any, unless
// fn took the key.
func beforeKey(fn, then func(KeyEvent) bool) func(KeyEvent) bool {
	if then == nil {
		return fn
	}
	if fn == nil {
		return then
	}
	return func(k KeyEvent) bool { return fn(k) || then(k) }
}

// chainBool returns a handler running first, then next, if any.
func chainBool(first, next func(bool)) func(bool) {
	if first == nil {
		return next
	}
	if next == nil {
		return first
	}
	return func(v bool) {
		first(v)
		next(v)
	}
}

// chainMove returns a pointer-move handler running first, then next, if any.
func chainMove(first, next func(float32, float32)) func(float32, float32) {
	if first == nil {
		return next
	}
	if next == nil {
		return first
	}
	return func(x, y float32) {
		first(x, y)
		next(x, y)
	}
}

// OnPointerMove runs fn as the pointer moves over the element, or over
// what is inside it, without a press, with where it is in the element's
// box: a chart choosing the point nearest the pointer. OnHover tells when
// it leaves. It adds to any pointer-move handler already on the element,
// in order.
func (el Element) OnPointerMove(fn func(x, y float32)) Element {
	if id := el.node(); id != 0 && fn != nil {
		m := el.c.e.x(id).moreOf()
		m.onMove = chainMove(m.onMove, fn)
		el.c.e.n(id).flags |= flagHovers
		el.c.e.hitDirty = true
	}
	return el
}

// OnKey runs fn with the keys pressed while the element has the focus;
// fn reports whether it took the key, which otherwise goes to the
// element's parent.
//
// fn runs before what the element did with keys already, which gets the
// keys fn does not take, as Base UI merges an app's handlers with its
// components' own: an OnKey taking Space from a slider leaves it the
// arrows, and returning true for a key keeps it from the slider. Two
// OnKey run the last given first.
func (el Element) OnKey(fn func(KeyEvent) bool) Element {
	if id := el.node(); id != 0 {
		x := el.c.e.x(id)
		x.moreOf().onKey = beforeKey(fn, x.more.onKey)
	}
	return el
}

// OnShortcut runs fn for key pressed with exactly the modifiers mods
// while the element, or one inside it, has the focus, unless one inside
// it takes the key first: a shortcut of a panel or an editor rather than
// the window's (Shortcut). It is an OnKey taking that key. A field inside
// it taking text takes the keys that type, as Shortcut's do; given to the
// field itself, it runs.
//
//	editor.OnShortcut(ui.Cmd, ui.KeyB, app.bold)
func (el Element) OnShortcut(mods Modifiers, key Key, fn func()) Element {
	id := el.node()
	return el.OnKey(func(k KeyEvent) bool {
		if e := el.c.e; k.Mods != mods || k.Key != key || e.focused != id && e.leavesToText(k) {
			return false
		}
		fn()
		return true
	})
}

// OnFocus runs fn with true as the element takes the focus and false as
// it loses it. It adds to any focus handler already on the element, in
// order, so widgets that track focus keep working.
func (el Element) OnFocus(fn func(bool)) Element {
	if id := el.node(); id != 0 && fn != nil {
		m := el.c.e.x(id).moreOf()
		m.onFocus = chainBool(m.onFocus, fn)
	}
	return el
}

// Baseline puts the element's baseline y DIPs below its top, where a row
// aligned by its baselines (s.Align(s.Baseline)) lines it up, in place of
// that of its first line of text or its first child: an icon beside text
// declares where the text's baseline goes through it, as SF Symbols do.
//
//	ui.Box().Style(s.Width(13), s.Height(13)).Baseline(11.1)
func (el Element) Baseline(y float32) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		x := e.x(id)
		if x.more.hasBaseline && x.more.ownBaseline == y {
			return el
		}
		x.moreOf().ownBaseline, x.moreOf().hasBaseline = y, true
		if p := e.n(id).parent; p != 0 {
			e.relayout(p)
		}
	}
	return el
}

// KeepFocus leaves the keyboard focus where it is while the element, or
// what is inside it, is pressed: the popups and bars of a control that
// keeps typing while the user picks in them, as a field's toolbar whose
// buttons act on its text, or the completions of an editor.
func (el Element) KeepFocus() Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).keepFocusIn = true
	}
	return el
}

// Focusable lets the element take the keyboard focus, by Tab and by a
// press.
func (el Element) Focusable() Element {
	if id := el.node(); id != 0 {
		el.c.e.n(id).flags |= flagFocusable
		el.c.e.hitDirty = true
	}
	return el
}

// Role tells assistive technology what the element is.
func (el Element) Role(r AccessRole) Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).role = platform.AccessRole(r)
	}
	return el
}

// DrawOver paints the element with fn after its children, in the
// element's box, as a frame over a picture or a badge over an icon.
func (el Element) DrawOver(fn func(p *Painter, r Rect)) Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).moreOf().drawOver = fn
		el.c.e.mark(id, dirtyPaint)
	}
	return el
}

// Draw paints the element with fn, after its background and before its
// children, in the element's box. fn runs as the element paints: after
// what it read changes, call Repaint.
func (el Element) Draw(fn func(p *Painter, r Rect)) Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).moreOf().draw = fn
		el.c.e.mark(id, dirtyPaint)
	}
	return el
}

// Repaint paints the element again in the next frame, as a drawing whose
// data changed.
func (el Element) Repaint() {
	if id := el.node(); id != 0 {
		el.c.e.mark(id, dirtyRedraw)
	}
}

// Bounds returns the element's box in the window, in DIPs, as last laid
// out and as the poses of it and its ancestors show it: the bounds of
// what it shows. LayoutBounds is the box the layout gave it.
func (el Element) Bounds() Rect {
	if id := el.node(); id != 0 {
		return el.c.e.shownBox(id)
	}
	return Rect{}
}

// LocalToWindow maps (x, y), a point of the element's box from its top
// left corner, to the window, in DIPs, as the poses of the element and its
// ancestors show it: where to put a popup at a point of a rotated canvas,
// or what to click in a test. WindowToLocal maps back.
func (el Element) LocalToWindow(x, y float32) (wx, wy float32) {
	id := el.node()
	if id == 0 {
		return x, y
	}
	e := el.c.e
	r := e.absRect(id)
	x, y = r.X+x, r.Y+y
	for a := id; a != 0; a = e.n(a).parent {
		if e.n(a).flags&(flagPosed|flagMoving) == 0 || e.n(a).kind == kindGroup {
			continue
		}
		if m, ok := e.matrixOf(a, e.absRect(a)); ok {
			x, y = m.Point(x, y)
		}
		if e.n(a).lifted {
			break // flying, out of the poses around it
		}
	}
	return x, y
}

// WindowToLocal maps (x, y), a point of the window in DIPs, to the
// element's box, from its top left corner, through the poses of it and
// its ancestors, as pointer events reach it. ok is false where a pose
// flattens the element to a line, which no point of the window maps back
// to.
func (el Element) WindowToLocal(x, y float32) (lx, ly float32, ok bool) {
	id := el.node()
	if id == 0 {
		return x, y, true
	}
	e := el.c.e
	var chain [32]nodeID
	k := 0
	for a := id; a != 0 && k < len(chain); a = e.n(a).parent {
		if e.n(a).flags&(flagPosed|flagMoving) != 0 && e.n(a).kind != kindGroup {
			chain[k] = a
			k++
		}
		if e.n(a).lifted {
			break // flying, out of the poses around it
		}
	}
	for i := k - 1; i >= 0; i-- {
		m, posed := e.matrixOf(chain[i], e.absRect(chain[i]))
		if !posed {
			continue
		}
		inv, ok := m.Inverse()
		if !ok {
			return 0, 0, false
		}
		x, y = inv.Point(x, y)
	}
	r := e.absRect(id)
	return x - r.X, y - r.Y, true
}

// LayoutBounds returns the element's box in the window, in DIPs, as the
// layout gave it, before any pose moved it.
func (el Element) LayoutBounds() Rect {
	if id := el.node(); id != 0 {
		return el.c.e.absRect(id)
	}
	return Rect{}
}

// Focus gives the element the keyboard focus. When the focus moves to
// it, it scrolls the containers around it as little as shows it, once
// laid out, as Tab does and the web's focus() does, unless options say
// PreventScroll: the focus given back to a cell of a grid as a dialog
// closes keeps the grid where the user left it. While a pointer button
// is held it scrolls nothing: what a press focuses, as the line a grip
// moves, is under the pointer.
//
//	cell.Focus(ui.FocusOptions{PreventScroll: true})
func (el Element) Focus(options ...FocusOptions) {
	if len(options) > 1 {
		panic("ui: Focus takes at most one FocusOptions")
	}
	if id := el.node(); id != 0 {
		e := el.c.e
		if e.n(id).kind == kindRun {
			if e.inline != nil {
				e.inline.focusRun(id, options)
			}
			return
		}
		if e.heldIn(id) {
			// Unseen until its siblings left: it takes it as it shows.
			e.focusAfter = &heldFocus{el, e.n(id).gen, options}
			return
		}
		moved := e.focused != id
		// The ring shows as the last input left it, as the web's focus()
		// shows it: after Tab or a key pressing a button, not after a
		// press of the pointer, unless options say otherwise.
		visible := e.focusVisible
		if len(options) > 0 {
			visible = (visible || options[0].FocusVisible) && !options[0].NoRing
		}
		e.setFocus(id, visible)
		if moved && e.focused == id && e.pressed == 0 && (len(options) == 0 || !options[0].PreventScroll) {
			e.revealFocus = true
			e.wake()
		}
	}
}

// FocusOptions say how Focus and AutoFocus give the focus, as the web's
// FocusOptions: PreventScroll leaves the scroll containers around the
// element where they are, and FocusVisible shows the focus ring, as Tab
// would, also when the last input was the pointer: a focus moved by a
// gamepad or a remote, which the app handles itself. The next press of
// the pointer that moves the focus hides it.
//
// NoRing gives the focus with no ring, no FocusVisible style and no
// tooltip, also when the last input was the keyboard's, as focusVisible:
// false does on the web: for a pointer that chooses where the keyboard
// goes on from without moving the focus itself, as it enters a row,
// presses its secondary button on it or presses one that keeps the focus
// where it is (KeepFocus). The next Tab shows the ring again. It wins over
// FocusVisible.
type FocusOptions struct {
	PreventScroll bool
	FocusVisible  bool
	NoRing        bool
}

// Ref keeps the element in r, to reach it from elsewhere.
func (el Element) Ref(r *Element) Element {
	*r = el
	return el
}

// Box returns an element that holds others, laid out in a column.
func Box() Element { return here().add(kindBox) }

// Column returns an element laying its children out top to bottom.
func Column() Element { return here().add(kindBox) }

// setBaseStyleID sets the element's base style to an interned one, as
// baseStyle does: Row, ZStack and Spacer keep theirs in the style table.
func (el Element) setBaseStyleID(base uint32) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.n(id).base = base
		e.setStyle(id, e.composeStyle(id))
	}
	return el
}

// Row returns an element laying its children out side by side.
func Row() Element {
	el := here().add(kindBox)
	t := &el.c.e.styles
	if t.rowBase == 0 {
		t.rowBase = t.styleID(style.Direction(style.Horizontal), style.Align(style.Center))
	}
	return el.setBaseStyleID(t.rowBase)
}

// ZStack returns an element overlaying its children on top of each other along
// the Z axis, as SwiftUI's ZStack, centered in both axes and sized to its
// largest child. Justify/JustifySelf align horizontally, Align/AlignSelf
// vertically.
func ZStack() Element {
	el := here().add(kindBox)
	t := &el.c.e.styles
	if t.zstackBase == 0 {
		t.zstackBase = t.styleID(style.Direction(style.Stacked), style.Align(style.Center), style.Justify(style.Center))
	}
	return el.setBaseStyleID(t.zstackBase)
}

// Spacer returns an element taking the room left in its parent.
func Spacer() Element {
	el := here().add(kindBox)
	t := &el.c.e.styles
	if t.spacerBase == 0 {
		t.spacerBase = t.styleID(style.Grow(1))
	}
	return el.setBaseStyleID(t.spacerBase)
}

// afterPresent runs what waited for the frame to be shown, and writes
// where the tracked scroll containers are.
func (e *engine) afterPresent() {
	for _, fn := range e.framed {
		fn()
	}
	if e.tracks != nil {
		e.tracks.sync(true)
	}
}
