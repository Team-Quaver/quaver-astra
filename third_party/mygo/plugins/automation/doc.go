// Package automation lets another process drive a running app, as an
// end-to-end test runner or an agent does: list its windows, read what
// their native UI shows as elements, act on them, send pointer, wheel,
// key and text input, choose items of the application menu, evaluate
// scripts in pages, capture windows as PNG images, and wait for them to
// settle.
//
// An app opts in by importing the package:
//
//	import _ "github.com/egoist/mygo/plugins/automation"
//
// Once ready, a desktop app listens on its own private Unix domain
// socket. Run mygo-automation list, then mygo-automation open --pid <pid>.
// To listen on an explicit socket and stay out of discovery, set
// MYGO_AUTOMATION before launch:
//
//	MYGO_AUTOMATION=/tmp/app.sock ./app
//
// Builds without the inspector of native UI (-tags mygo_noinspector, as
// mygo build makes for release) leave the plugin out: it never listens
// there. See docs/plugins/automation.md for the protocol, and for
// mygo-automation (cmd/mygo-automation), its command line client for
// agents.
package automation
