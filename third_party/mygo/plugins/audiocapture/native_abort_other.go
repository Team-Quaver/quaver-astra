//go:build !ios && !android

package audiocapture

func abortPendingMobileStarts() {}
func abortPendingNativeCalls()  {}
