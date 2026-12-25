//go:build !js

package protocol

import "github.com/egoist/mygo/internal/platform"

// BodyLimits caps the request bodies of custom schemes that MyGo holds
// in memory, across every scheme handled here and the mygo scheme. Zero
// leaves a limit off.
type BodyLimits struct {
	// MaxRequestBodyBytes is the largest body of one request. A larger
	// one gets 413 Content Too Large, without the handler.
	MaxRequestBodyBytes int64
	// MaxInFlightRequestBodyBytes is the most bytes the bodies of all the
	// requests being served hold at once. A request that would go over it
	// gets 503 Service Unavailable, without the handler, or 413 if its body
	// alone is larger, since it could never fit.
	MaxInFlightRequestBodyBytes int64
}

// SetBodyLimits sets the limits on the request bodies of custom schemes,
// for the whole process; it returns an error, keeping the limits it had,
// when one is negative. Set them before the pages upload, so that every
// body being served counts.
//
// Desktop backends check a body of a known size before copying it, and
// count a streamed one as each chunk arrives, stopping at the first limit
// it goes over. A body counts until its handler returns, panics included:
// a handler that reads an upload and then streams a long response keeps
// its bytes counted until it ends. WebKitGTK builds without the API of
// request bodies give no body to count. Phones' hosts hand over whole
// bodies, and the limits do nothing there; browsers have no custom
// schemes, and no SetBodyLimits.
func SetBodyLimits(l BodyLimits) error {
	return platform.SetSchemeBodyLimits(platform.SchemeBodyLimits{
		MaxRequestBodyBytes:         l.MaxRequestBodyBytes,
		MaxInFlightRequestBodyBytes: l.MaxInFlightRequestBodyBytes,
	})
}
