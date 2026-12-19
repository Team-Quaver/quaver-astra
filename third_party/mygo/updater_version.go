package mygo

import "github.com/egoist/mygo/internal/update/version"

// CompareUpdateVersions orders release versions as Updater.Check does:
// numbers numerically, a pre-release before its release, ignoring an optional
// leading "v" and "+..." build metadata. It returns -1, 0, or 1 when a is
// older than, the same as, or newer than b.
func CompareUpdateVersions(a, b string) int { return version.Compare(a, b) }
