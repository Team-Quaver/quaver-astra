// Package uihook reaches what package ui keeps out of its public API, for
// the module's own tests: the tree the backends get for assistive
// technology (internal/platform's AccessTree), which apps' tests read
// with Tester.AccessAll. Apps link none of it: a Tester sets it.
package uihook

import "github.com/egoist/mygo/internal/platform"

// Tree is set by package ui as a Tester is made.
var Tree func(tester any) *platform.AccessTree

// AccessTree returns what assistive technology reads of the window of
// tester, a *ui.Tester, as the backends get it, its boxes in the window.
func AccessTree(tester any) *platform.AccessTree { return Tree(tester) }
