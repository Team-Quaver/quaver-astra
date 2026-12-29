//go:build darwin && !ios && mygo_appstore

package darwin

import "github.com/ebitengine/purego/objc"

// appStore reports a build for the Mac App Store.
const appStore = true

// WebKit exposes the default user agent to JavaScript. Read it in an
// isolated world on the initial blank page so Page.UserAgent can answer on
// the main thread without waiting for the web process.
var defaultAgents = make(map[*window]string) // main thread only

func (w *window) defaultAgent() string { return defaultAgents[w] }
func (w *window) forgetDefaultAgent()  { delete(defaultAgents, w) }

func (w *window) readDefaultAgent() {
	if w.web == 0 || defaultAgents[w] != "" {
		return
	}
	withPool(func() {
		if goString(send(w.web, "customUserAgent")) != "" {
			return
		}
		const evaluate = "evaluateJavaScript:inFrame:inContentWorld:completionHandler:"
		if !respondsTo(w.web, evaluate) {
			return
		}
		blk := newBlock(func(_ objc.Block, result, err id) {
			if err == 0 && !w.closed && goString(send(w.web, "customUserAgent")) == "" {
				defaultAgents[w] = goString(result)
			}
		})
		defer blk.Release()
		send(w.web, evaluate, uintptr(nsString("navigator.userAgent")), 0,
			uintptr(send(class("WKContentWorld"), "defaultClientWorld")), uintptr(blk))
	})
}

// Titled windows keep AppKit's own frame classes in an App Store build
// (corners.go is excluded).
func cornerWindowClass(cls string) string { return cls }
func (*window) invalidateCorners()        {}

// Empty selectors make respondsTo take the public fallback.
const (
	selCornerRadii  = ""
	selCornerRadius = ""
)

// WebKit's.
const (
	spiSetClipsToVisibleRect = ""

	spiDeveloperExtrasEnabled                 = ""
	spiAllowFileAccessFromFileURLs            = ""
	spiSetAllowsPictureInPictureMediaPlayback = ""
	spiAllowsPictureInPictureMediaPlayback    = ""
	spiSetWindowOcclusionDetectionEnabled     = ""
	spiWindowOcclusionDetectionEnabled        = ""

	spiHiddenPageDOMTimerThrottlingEnabled             = ""
	spiSetHiddenPageDOMTimerThrottlingEnabled          = ""
	spiHiddenPageCSSAnimationSuspensionEnabled         = ""
	spiSetHiddenPageCSSAnimationSuspensionEnabled      = ""
	spiPageVisibilityBasedProcessSuppressionEnabled    = ""
	spiSetPageVisibilityBasedProcessSuppressionEnabled = ""

	spiFeatures                                    = ""
	spiIsEnabledForFeature                         = ""
	spiSetEnabledForFeature                        = ""
	spiExperimentalFeatures                        = ""
	spiIsEnabledForExperimentalFeature             = ""
	spiSetEnabledForExperimentalFeature            = ""
	spiPreferPageRenderingUpdatesNear60FPSEnabled  = ""

	spiIsPlayingAudio         = ""
	spiMediaMutedState        = ""
	spiSetPageMuted           = ""
	spiDisplayCaptureState    = ""
	spiSetDisplayCaptureState = ""

	spiCanTogglePictureInPicture = ""
	spiTogglePictureInPicture    = ""
	spiIsPictureInPictureActive  = ""

	spiWebProcessIdentifier = ""
	spiGPUProcessIdentifier = ""
	spiSetUsesPageCache     = ""
	spiScrollPosition       = ""
	spiInspector            = ""
	spiIsUserInitiated      = ""

	spiContextMenuDidCreateDownload = ""

	// The GUI tests' (testhooks.go).
	spiSetMockCaptureDevicesEnabled       = ""
	spiSetMediaDevicesEnabled             = ""
	spiSetMockCaptureDevicesPromptEnabled = ""
	spiSetGetUserMediaRequiresFocus       = ""
)

// AppKit's.
const (
	spiWantsKeyDownForEvent   = ""
	spiCornerRadius           = ""
	spiSetForceMainAppearance = ""
	spiHasActiveAppearance    = ""
	spiHighlightItem          = ""

	spiBusyButClickableCursor               = ""
	spiWaitCursor                           = ""
	spiHelpCursor                           = ""
	spiZoomInCursor                         = ""
	spiZoomOutCursor                        = ""
	spiCellCursor                           = ""
	spiWindowResizeNorthWestSouthEastCursor = ""
	spiWindowResizeNorthEastSouthWestCursor = ""
)
