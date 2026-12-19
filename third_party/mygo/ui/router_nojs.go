//go:build !js

package ui

// maxHistory is how many entries a history holds, fewer in browsers
// (router_js.go).
const maxHistory = 100

func getBrowserHistory() browserHistoryStore { return nil }
