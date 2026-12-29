//go:build darwin && !ios && !mygo_appstore

package darwin

// The private selectors of AppKit and WebKit used by the darwin backend.
// With mygo_appstore, spi_appstore.go replaces each with "". This keeps
// their names out of the binary and makes respondsTo take the same path
// as on a system without the selector. Titled windows also skip the
// custom frame classes in corners.go. See TestSPIOnlyInSPIFiles.

// appStore reports a build for the Mac App Store.
const appStore = false

// WebKit can answer synchronously, so there is nothing to cache.
func (*window) readDefaultAgent()   {}
func (*window) forgetDefaultAgent() {}

func (w *window) defaultAgent() string {
	if respondsTo(w.web, spiUserAgent) {
		return goString(send(w.web, spiUserAgent))
	}
	return ""
}

const (
	selCornerRadii                = "_getCachedWindowCornerRadii"
	selCornerRadius               = "_getCachedDefaultWindowCornerRadius"
	spiAdjustedCornerRadii        = "_adjustedCornerRadii:"
	spiCornerMaskChanged          = "_cornerMaskChanged"
	spiFrameViewClassForStyleMask = "frameViewClassForStyleMask:"
	spiTopCornerRounded           = "topCornerRounded"
	spiBottomCornerRounded        = "bottomCornerRounded"
)

// WebKit's.
const (
	spiSetClipsToVisibleRect = "_setClipsToVisibleRect:"

	spiDeveloperExtrasEnabled                 = "developerExtrasEnabled"
	spiAllowFileAccessFromFileURLs            = "allowFileAccessFromFileURLs"
	spiSetAllowsPictureInPictureMediaPlayback = "_setAllowsPictureInPictureMediaPlayback:"
	spiAllowsPictureInPictureMediaPlayback    = "_allowsPictureInPictureMediaPlayback"
	spiSetWindowOcclusionDetectionEnabled     = "_setWindowOcclusionDetectionEnabled:"
	spiWindowOcclusionDetectionEnabled        = "_windowOcclusionDetectionEnabled"

	spiHiddenPageDOMTimerThrottlingEnabled             = "_hiddenPageDOMTimerThrottlingEnabled"
	spiSetHiddenPageDOMTimerThrottlingEnabled          = "_setHiddenPageDOMTimerThrottlingEnabled:"
	spiHiddenPageCSSAnimationSuspensionEnabled         = "_hiddenPageCSSAnimationSuspensionEnabled"
	spiSetHiddenPageCSSAnimationSuspensionEnabled      = "_setHiddenPageCSSAnimationSuspensionEnabled:"
	spiPageVisibilityBasedProcessSuppressionEnabled    = "_pageVisibilityBasedProcessSuppressionEnabled"
	spiSetPageVisibilityBasedProcessSuppressionEnabled = "_setPageVisibilityBasedProcessSuppressionEnabled:"

	spiFeatures                                    = "_features"
	spiIsEnabledForFeature                         = "_isEnabledForFeature:"
	spiSetEnabledForFeature                        = "_setEnabled:forFeature:"
	spiExperimentalFeatures                        = "_experimentalFeatures"
	spiIsEnabledForExperimentalFeature             = "_isEnabledForExperimentalFeature:"
	spiSetEnabledForExperimentalFeature            = "_setEnabled:forExperimentalFeature:"
	spiPreferPageRenderingUpdatesNear60FPSEnabled  = "PreferPageRenderingUpdatesNear60FPSEnabled"

	spiIsPlayingAudio         = "_isPlayingAudio"
	spiMediaMutedState        = "_mediaMutedState"
	spiSetPageMuted           = "_setPageMuted:"
	spiDisplayCaptureState    = "_displayCaptureState"
	spiSetDisplayCaptureState = "_setDisplayCaptureState:completionHandler:"

	spiCanTogglePictureInPicture = "_canTogglePictureInPicture"
	spiTogglePictureInPicture    = "_togglePictureInPicture"
	spiIsPictureInPictureActive  = "_isPictureInPictureActive"

	spiUserAgent            = "_userAgent"
	spiWebProcessIdentifier = "_webProcessIdentifier"
	spiGPUProcessIdentifier = "_gpuProcessIdentifier"
	spiSetUsesPageCache     = "_setUsesPageCache:"
	spiScrollPosition       = "_scrollPosition"
	spiInspector            = "_inspector"
	spiIsUserInitiated      = "_isUserInitiated"

	spiContextMenuDidCreateDownload = "_webView:contextMenuDidCreateDownload:"

	// The GUI tests' (testhooks.go).
	spiSetMockCaptureDevicesEnabled       = "_setMockCaptureDevicesEnabled:"
	spiSetMediaDevicesEnabled             = "_setMediaDevicesEnabled:"
	spiSetMockCaptureDevicesPromptEnabled = "_setMockCaptureDevicesPromptEnabled:"
	spiSetGetUserMediaRequiresFocus       = "_setGetUserMediaRequiresFocus:"
)

// AppKit's.
const (
	spiWantsKeyDownForEvent   = "_wantsKeyDownForEvent:"
	spiCornerRadius           = "_cornerRadius"
	spiSetForceMainAppearance = "_setForceMainAppearance:"
	spiHasActiveAppearance    = "_hasActiveAppearance"
	spiHighlightItem          = "highlightItem:"

	spiBusyButClickableCursor               = "busyButClickableCursor"
	spiWaitCursor                           = "_waitCursor"
	spiHelpCursor                           = "_helpCursor"
	spiZoomInCursor                         = "_zoomInCursor"
	spiZoomOutCursor                        = "_zoomOutCursor"
	spiCellCursor                           = "_cellCursor"
	spiWindowResizeNorthWestSouthEastCursor = "_windowResizeNorthWestSouthEastCursor"
	spiWindowResizeNorthEastSouthWestCursor = "_windowResizeNorthEastSouthWestCursor"
)
