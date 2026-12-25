//go:build mygo_noinspector

package ui

// Builds with mygo_noinspector (production builds of mygo build) have no
// inspector: the engine's calls of it (engine.insp) are left out whole.
const inspectorBuilt = false

// inspectStrayPlace is the inspector's (inspector.go): never called here.
func inspectStrayPlace() {}
