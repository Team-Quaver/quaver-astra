package surface

import "github.com/egoist/mygo/internal/platform"

// TrayAutomation is the optional connection between a Tray and an inspector.
// The callbacks are called on the main thread. The core only creates this
// connection when an inspector has installed TrayAutomate.
type TrayAutomation struct {
	ID       func() string
	Title    func() string
	ToolTip  func() string
	Menu     func() *platform.Menu
	HasClick func() bool
	Click    func() error
	Invoke   func(id int) error
}

// TrayAutomate is set by a plugin that inspects trays. It returns a function
// that removes the tray from the plugin's registry.
var TrayAutomate func(TrayAutomation) func()
