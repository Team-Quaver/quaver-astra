# Tests taken off the branch until their native UI is ported

Read each at 53e31139c, port it to the 1.0 ui, and put it back.

Back: package mygo's web view, untrusted, session, drag, flyout and fit
tests and its content tests of what connects native UI to the window
(webview_test.go, drag_test.go, content_test.go, …), and ui's own
(ui/webview_test.go, ui/platform_test.go), TestWebViewRoundedScaled
with its scales (a panel's `Pose`).

## internal/e2e

Back, ported to the 1.0 ui: every file and declaration taken off the
branch, the harness's MYGO_E2E_COOKIE_VIEW and MYGO_E2E_AUTOMATION_APP
apps, and the helpers of native UI (content_helpers_test.go:
`fill`, `setBackground`, `clearBackground`, `countFrames`, `webViewSlot`,
`keyShortcuts`, `onMain`; access_grid_test.go: the spreadsheet of the
grid tests). A view runs once: a test waits for a frame with a Draw
counting the frames that paint its element (`countFrames`), or repaints
an element (`Element.Repaint` in `Window.Update`), since a window paints
only what changed and `Invalidate` alone draws nothing. What 1.0 has no
setter for, the accessibility tests tell through `Element.Access`: rows'
and columns' counts, places and spans, levels, role descriptions,
popups, sorting, busy, orientation, key shortcuts, autocomplete.

They compile and vet on darwin, linux and windows; none of them was run
in a desktop session yet. With motion, gestures and right to left
ported: TestReorderByDragging (`ListElement.Reorder`),
TestDraggableByDragging, TestContentWindowPerspective (`Pose`'s
`RotateY` and `Perspective`, `BackfaceHidden`),
TestContentWindowTransitionBlur (`Blur` in an `Enter` style) and the
scaled half of TestContentWindowWebViewRoundedScaled (a web view in a
panel posed at half its size) are back too.

Back with text and input (the shared selection, the Edit menu's
commands, text inputs' context menus, `OnTextKey`, `TextBuffer`):
TestContentWindowTextSelection, TestContentWindowEditMenuEnabled (all of
it), TestContentWindowDrawnEditMenu (the input's focus read with
`Element.Focused` on the main thread, as 1.0 has no
`Context.FocusTakesText`), TestContentWindowComposingBackspace,
TestContentWindowTextKeys and TestContentWindowTextBufferInputMethod.

Back since, with accessibility, menus and the bases: TestContentWindowAccessibility
and TestContentWindowObserved (assistive technology's actions),
TestContentWindowIgnoreInput, TestContentWindowAccessHidden,
TestContentWindowVibrancy, TestWindowHiddenBuildsAsItHides,
TestWindowActive (with native UI drawn active or not), TestTextLanguage
(the overrides, `Lang`), TestAccessDisabled, TestAccessListBox
(`SelectBase`, `PositionInSet`, `AccessSelected`), TestAutomationCLI (a
button's children presentational), and TestAccessControlsPopupSortSelected's
`Controls`.

With the inspector's rest, TestContentWindowInspector is back too: none
is skipped.

Left out of tests that are back: an element's own Cmd+C enabling Copy on macOS
(TestContentWindowEditMenuEnabled). Back in them: a List shown as a grid
(TestAccessGrid on Linux, with `ListElement.Role`), and keys of elements
outside collections (TestAutomation, TestAutomationOutOfSight and
TestAutomationCLI press by `Element.Key` again). Rows
of grids are named by their app (`Label`), as 1.0 names no element by its
content.

## package mygo

Back: TestClipboardOwnershipAndWindowClosure, TestNewMenuIconSVG (with
`ui.SVG.Image` back), TestNowPlayingRaise, TestContentLocale (with the
region, which a date input follows), TestContentFollowsPreferences,
TestContentMenuRoles (its edit roles too, as text inputs take the Edit
menu's commands), TestContentDuplicateKeyTellsWhere, TestContentMenuIcon,
TestMenuIconSVGInADrawnMenu, TestContentMenuRightToLeft and
TestContentDirection (right to left; the direction checked by where a
row lays a box out, as a view runs once).

With the inspector's rest, TestContentInspector is back too: none is
skipped.
