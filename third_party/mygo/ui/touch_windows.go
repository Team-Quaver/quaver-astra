//go:build windows

package ui

// Windows has touch screens, whose fingers its backend sends as Touch:
// true pointer events (internal/windows, fingerMessage). A window follows
// them once the first lands: until then it is a desktop's, as most
// Windows PCs have none.
func init() { touchOnDemand = (*engine).enableTouch }
