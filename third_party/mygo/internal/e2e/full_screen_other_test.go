//go:build !(darwin && !ios) && !js

package e2e

// accessoryFullScreen hides the Dock icon of an app with a window in full
// screen, which other systems do not have.
func accessoryFullScreen(string) {}
