# Pre-1.0 tests: accessibility, the Tester, keys and focus

The tests of the access tree and what assistive technology does with
it, the Tester's clicks, reads and clock, automation, click counts,
focus and bringing it into view, hover, IgnoreInput, keys (held,
modifiers, by their place on the keyboard, shortcuts and their repeats,
ObserveInput) and windows drawn inactive that the 1.0 rewrite deleted,
and what became of each. Old files are at 53e31139c.

Recorded decisions applied: 1.0 names no element by its content, but
rows, items, headers, headings, links and statuses are named by it again
(e2b8146a6); Focused and FocusWithin read as signals; the Tester clicks
what a user means (#2818). Testers do not run in parallel: the signals'
graph is the process's, on one goroutine (docs/rfc/porting.md).

1.0 design kept where the old tests differed: a box with only a context
menu lets primary presses through it; Tester.Find gives the layout box,
unclipped (AccessInfo.Bounds is what shows); the Tester's clock steps
16 ms a frame from the first; a primary button fades to InactiveAccent
in a window drawn inactive, as Theme documents.

- TestAccessDisabledLook (ui/access_disabled_test.go): ported → TestAccessDisabledLook (ui/access_more_test.go)
- TestAccessGridSpans (ui/access_grid_test.go): regression fixed → TestAccessGridSpans (ui/access_more_test.go): cells spanning several columns or rows told assistive technology they spanned one
- TestAccessGridList (ui/access_grid_test.go): ported → TestAccessGridList (ui/access_lists_test.go)
- TestAccessNameSkipsInertButton (ui/access_inert_test.go): ported → TestAccessNameSkipsInertButton (ui/access_more_test.go)
- TestAccessNameSkipsInertStatus (ui/access_inert_test.go): ported → TestAccessNameSkipsInertStatus (ui/access_more_test.go)
- TestAccessNameSkipsLeavingPage (ui/access_inert_test.go): regression fixed → TestAccessNameSkipsLeavingPage (ui/access_more_test.go): the page a Router leaves named the region around it and stayed in the access tree
- TestLiveRegions (ui/access_live_test.go): ported → TestLiveRegions (ui/access_live_test.go): read through Tester.Announcements and Alerts, as a frame that changes nothing sends no tree in 1.0
- TestRegionSeparatorRowHeader (ui/access_live_test.go): regression fixed → TestRegionSeparatorRowHeader (ui/access_live_test.go): a region or a form without a name was a landmark, and a vertical rule read as running across
- TestRowHeaderKeepsChildren (ui/access_live_test.go): ported → TestRowHeaderKeepsChildren (ui/access_live_test.go)
- TestStatusLiveRegion (ui/access_live_test.go): ported → TestStatusLiveRegion (ui/access_live_test.go)
- TestTableRowHeaders (ui/access_live_test.go): ported → TestTableRowHeaders (ui/access_live_test.go)
- TestAccessReadOnlyInfo (ui/access_readonly_test.go): ported → TestAccessReadOnlyInfo (ui/access_readonly_test.go)
- TestAccessReadOnlyRoles (ui/access_readonly_test.go): regression fixed → TestAccessReadOnlyRoles (ui/access_readonly_test.go): ReadOnly was told on every role and on MyGo's own controls, taking a built-in slider's steps away
- TestAccessChildren (ui/access_relations_test.go): ported → TestAccessChildren (ui/access_more_test.go)
- TestDeletionInsertion (ui/access_relations_test.go): ported → TestDeletionInsertion (ui/access_more_test.go)
- TestOrientation (ui/access_relations_test.go): regression fixed → TestOrientation (ui/access_more_test.go): a separator taller than wide, told no orientation, read as running across
- TestAccessPositionInSet (ui/access_set_test.go): regression fixed → TestAccessPositionInSet (ui/access_more_test.go): the app's place lost to a Tree's, and places of 0 or less went to assistive technology
- TestAccessSelected (ui/access_set_test.go): regression fixed → TestAccessSelected (ui/access_more_test.go): a tab or a tree item told selected became selectable; the part about Element.Selected painting went with Selected (1.0's looks are the app's Style)
- TestRoleDescriptionControlsPopupSort (ui/access_states_test.go): ported → TestRoleDescriptionControlsPopupSort (ui/access_more_test.go)
- TestAccessibilityOfOverlays (ui/access_test.go): ported → TestAccessibilityOfOverlays (ui/access_tree_test.go)
- TestAccessibilityScrollsToARowNoLongerBuilt (ui/access_test.go): ported → TestAccessibilityScrollsToARowNoLongerBuilt (ui/access_lists_test.go)
- TestAccessibilityTree (ui/access_test.go): ported → TestAccessibilityTree (ui/access_tree_test.go)
- TestColumnHeaderShowsItsChildren (ui/access_test.go): regression fixed → TestColumnHeaderShowsItsChildren (ui/access_tree_test.go): a Table's header held its title's text and its resize edge as nodes of their own
- TestHeadingShowsItsChildren (ui/access_test.go): ported → TestHeadingShowsItsChildren (ui/access_tree_test.go)
- TestInputMethodContext (ui/access_test.go): ported → TestInputMethodContext (ui/ime_context_test.go)
- TestLinkShowsItsChildren (ui/access_test.go): ported → TestLinkShowsItsChildren (ui/access_tree_test.go)
- TestRole (ui/access_test.go): ported → TestRole (ui/access_tree_test.go)
- TestRowNamedByLabels (ui/access_test.go): ported → TestRowNamedByLabels (ui/access_tree_test.go)
- TestAccessibilityOfLists (ui/access_test.go): regression fixed → TestAccessibilityOfLists (ui/access_lists_test.go): a row of a list that focusing chooses said it took no focus and offered no focus action
- TestAccessibilityOfTables (ui/access_test.go): ported → TestAccessibilityOfTables (ui/access_lists_test.go)
- TestAccessibilityEditsCustomTextInputClient (ui/access_text_client_test.go): regression fixed → TestAccessibilityEditsCustomTextInputClient (ui/access_textclient_test.go): a TextInputClient's field took no set-value or insert-text from assistive technology
- TestAccessTextboxStatesWithoutEditor (ui/access_textbox_test.go): regression fixed → TestAccessTextboxStatesWithoutEditor (ui/access_textclient_test.go): ReadOnly and Multiline were told on a button, and Multiline over a built-in editor's
- TestAccessHiddenInert (ui/accesshidden_test.go): regression fixed → TestAccessHiddenInert (ui/access_more_test.go): a Selectable container selected the text of what is inert
- TestAccessHiddenInline (ui/accesshidden_test.go): regression fixed → TestAccessHiddenInline (ui/access_more_test.go): a RichText's runs hidden from assistive technology named it; its elements in the lines show their own texts in 1.0
- TestAutomationTreeKeys (ui/automation_test.go): renamed → TestAutomationKeys (ui/automation_test.go)
- TestAutomationSettlesOutOfSight (ui/automation_test.go): regression fixed → TestAutomationSettlesOutOfSight (ui/automation_test.go): a window out of sight read as pending after Settle built its frame, so automation's idle timed out
- TestHandlerClickCount (ui/click_count_test.go): regression fixed → TestHandlerClickCount (ui/click_count_test.go): a release came with no count of clicks
- TestReleaseCarriesPressCount (ui/click_count_test.go): regression fixed → TestReleaseCarriesPressCount (ui/click_count_test.go): a release came with no count of clicks, not its press's
- TestClickOnNewElementIsNotDouble (ui/click_count_test.go): regression fixed → TestClickOnNewElementIsNotDouble (ui/click_count_test.go): the first click on an element a click put under the pointer counted as a double click
- TestBackendCountPerElement (ui/click_count_test.go): regression fixed → TestBackendCountPerElement (ui/click_count_test.go): the system's count of clicks went on across elements
- TestBackendCountPerHandlerInFocusable (ui/click_count_test.go): regression fixed → TestBackendCountPerHandlerInFocusable (ui/click_count_test.go): two elements in one focusable element shared a count of clicks
- TestScrollbarPressStartsOver (ui/click_count_test.go): regression fixed → TestScrollbarPressStartsOver (ui/click_count_test.go): a press a scroll bar took did not start the count of clicks over
- TestHiddenScrollbarPassesPress (ui/click_count_test.go): ported → TestHiddenScrollbarPassesPress (ui/click_count_test.go)
- TestReleaseDuringPress (ui/click_count_test.go): ported → TestReleaseDuringPress (ui/click_count_test.go)
- TestBlurAfterReleaseOfDrag (ui/click_count_test.go): ported → TestBlurAfterReleaseOfDrag (ui/click_count_test.go)
- TestEnterAfterReleaseOfDrag (ui/click_count_test.go): ported → TestEnterAfterReleaseOfDrag (ui/click_count_test.go)
- TestPressOfElementGoneReleases (ui/click_count_test.go): ported → TestPressOfElementGoneReleases (ui/click_count_test.go)
- TestSearchFieldProgrammaticFocus (ui/field_focus_test.go): regression fixed → TestSearchFieldProgrammaticFocus (ui/field_focus_test.go): Tab into a text field left the caret at the end rather than selecting its text (the Handle modes are gone with Handle)
- TestFocusLeft (ui/focus_events_test.go): renamed → TestOnFocusLeave (ui/focus_test.go)
- TestFocusLeftToAnElementBuiltAfter (ui/focus_events_test.go): renamed → TestOnFocusLeaveToAnElementMadeAfter (ui/focus_test.go)
- TestFocusLeftIntoAListOpening (ui/focus_events_test.go): renamed → TestOnFocusLeaveIntoAListOpening (ui/focus_test.go)
- TestTabBringsTheFocusRingIntoView (ui/focus_reveal_test.go): regression fixed → TestTabBringsTheFocusRingIntoView (ui/focus_reveal_test.go): a control brought into view sat flush with the scroll view's edge, its focus ring cut off
- TestFocusEveryFrameKeepsTheUserScroll (ui/focus_reveal_test.go): ported → TestFocusEveryFrameKeepsTheUserScroll (ui/focus_reveal_test.go)
- TestFocusUnderAPressKeepsTheScroll (ui/focus_reveal_test.go): ported → TestFocusUnderAPressKeepsTheScroll (ui/focus_reveal_test.go)
- TestAutoFocusAndHandlePreventScroll (ui/focus_reveal_test.go): ported → TestAutoFocusAndHandlePreventScroll (ui/focus_reveal_test.go): AutoFocus on a button and a SearchField; the Handle ways are gone with Handle
- TestFocusTwoOptionsPanic (ui/focus_reveal_test.go): regression fixed → TestFocusTwoOptionsPanic (ui/focus_reveal_test.go): Focus and AutoFocus dropped all but the first of several FocusOptions without a word
- TestHandleSelectAllAndFocusWithPreventScroll (ui/focus_reveal_test.go): not ported: Handle is gone in 1.0; Focus with PreventScroll is TestFocusPreventScroll (ui/focus_test.go) and Tab's select-all TestSearchFieldProgrammaticFocus
- TestHitFilterMatches (ui/hitfilter_test.go): not ported: 1.0 hit-tests in one walk (hitIn) with no pre-filter, so there is no filtered test to check against the whole one
- TestHoverLookPaintsAsBuilt (ui/hover_look_test.go): ported → TestHoverLookPaintsAsBuilt (ui/hover_look_test.go): a frame painting only what the hover changed against one painting everything
- TestHoverReadAsBuiltBuilds (ui/hover_look_test.go): ported → TestHoverReadAsBuiltBuilds (ui/hover_look_test.go): a style reading the hover through a signal restyles and paints, made and laid out once
- TestIgnoreInputTakesNoFocus (ui/ignoreinput_test.go): ported → TestIgnoreInputTakesNoFocus (ui/ignoreinput_test.go)
- TestIgnoreInputScrollsAndSetsValue (ui/ignoreinput_test.go): ported → TestIgnoreInputScrollsAndSetsValue (ui/ignoreinput_test.go)
- TestKeyAfterStatePanicsInTester (ui/key_order_test.go): not ported: 1.0's Element.Key names an element for automation; an element is its node, made once, so a key given after its state was read changes nothing to panic over
- TestLateKeyLogsOnceOutsideTester (ui/key_order_test.go): not ported: as TestKeyAfterStatePanicsInTester, no late key exists to log; a key given twice under one parent is logged (keyGivenTwice)
- TestKeyAfterChildrenAndModifiersWorks (ui/key_order_test.go): ported → TestKeyAfterChildrenAndModifiersWorks (ui/key_order_test.go)
- TestPointerKeysFollowTheirObjects (ui/key_test.go): ported → TestPointerKeysFollowTheirObjects (ui/key_test.go): For keyed by pointers
- TestKeysOfDifferentTypesDiffer (ui/key_test.go): ported → TestKeysOfDifferentTypesDiffer (ui/key_test.go): For keyed by any
- TestNaNKeys (ui/key_test.go): regression fixed → TestNaNKeys (ui/key_test.go): For keyed by a NaN made its rows anew on each change and then looped its group's children, hanging layout
- TestUncomparableKeys (ui/key_test.go): regression fixed → TestUncomparableKeys (ui/key_test.go): For, List, GridView, Tree and OutlineTable keyed by an interface type panicked inside the engine on a key Go can't compare, as a slice in an any; such a key keys its row by its value printed, as pre-1.0's keyHash did
- TestKeysAllocateNothing (ui/key_test.go): not ported: 1.0 keys no element per frame (keyedID is gone); For keys its rows once, as the items change
- TestKeysHeldWhateverHasTheFocus (ui/keys_held_test.go): ported → TestKeysHeldWhateverHasTheFocus (ui/keys_held_test.go)
- TestKeysHeldByPosition (ui/keys_held_test.go): regression fixed → TestKeysHeldByPosition (ui/keys_held_test.go): a key stayed held when its release named no key, a key no shortcut names was held, and none held read as an empty slice
- TestKeysHeldFrames (ui/keys_held_test.go): ported → TestKeysHeldFrames (ui/keys_held_test.go): releases ask for a frame only where a binding reads the keys
- TestLateKeyedRowsMoveNoNode (ui/latekey_test.go): not ported: 1.0's Element.Key only names the node it is given to; rows are made once and no key moves them
- TestModifierKeyFocus (ui/modifier_keys_test.go): ported → TestModifierKeyFocus (ui/modifier_keys_test.go)
- TestInputEventCode (ui/modifier_keys_test.go): ported → TestInputEventCode (ui/modifier_keys_test.go)
- TestModifierKeysKeepShortcuts (ui/modifier_keys_test.go): ported → TestModifierKeysKeepShortcuts (ui/modifier_keys_test.go)
- TestHeldKeysLiftCode (ui/modifier_keys_test.go): ported → TestHeldKeysLiftCode (ui/modifier_keys_test.go)
- TestModifiersHeld (ui/modifiers_test.go): regression fixed → TestModifiersHeld (ui/modifiers_test.go): the window losing the keyboard kept the modifiers held, so a view lit while Cmd is held stayed lit after Cmd+Tab
- TestHoldModifiersAcrossPointerEvents (ui/modifiers_test.go): ported → TestHoldModifiersAcrossPointerEvents (ui/modifiers_test.go): moves through OnPointerMove, presses and releases through OnPointer, the wheel through OnScroll; no pinch carries modifiers in 1.0
- TestHoldModifiersAcrossDragAndDrop (ui/modifiers_test.go): ported → TestHoldModifiersAcrossDragAndDrop (ui/modifiers_test.go)
- TestObserveInputSeesKeysTypedInADescendant (ui/observe_input_test.go): ported → TestObserveInputSeesKeysTypedInADescendant (ui/observe_input_test.go): the window's Shortcut in place of the region's
- TestObserveInputRunsOutermostFirstBeforeTheFocus (ui/observe_input_test.go): ported → TestObserveInputRunsOutermostFirstBeforeTheFocus (ui/observe_input_test.go)
- TestObserveInputSeesPressesInside (ui/observe_input_test.go): ported → TestObserveInputSeesPressesInside (ui/observe_input_test.go)
- TestObserveInputUnusedKeepsNoChain (ui/observe_input_test.go): ported → TestObserveInputUnusedKeepsNoChain (ui/observe_input_test.go): no element observing, nothing watches the events
- TestPhysicalKeyMatchesShortcutOnOtherLayout (ui/physical_key_test.go): regression fixed → TestPhysicalKeyMatchesShortcutOnOtherLayout (ui/physical_key_test.go): Cmd+S on a layout typing no US key (Cyrillic, Georgian) ran no shortcut
- TestPhysicalPunctuationShortcutOnOtherLayout (ui/physical_key_test.go): regression fixed → TestPhysicalPunctuationShortcutOnOtherLayout (ui/physical_key_test.go): as above, for punctuation by its place
- TestPhysicalKeyKeepsCyrillicTyping (ui/physical_key_test.go): ported → TestPhysicalKeyKeepsCyrillicTyping (ui/physical_key_test.go)
- TestPhysicalKeyGeorgianShortcutAndTyping (ui/physical_key_test.go): regression fixed → TestPhysicalKeyGeorgianShortcutAndTyping (ui/physical_key_test.go): as TestPhysicalKeyMatchesShortcutOnOtherLayout
- TestPhysicalKeyJapaneseComposition (ui/physical_key_test.go): ported → TestPhysicalKeyJapaneseComposition (ui/physical_key_test.go)
- TestPhysicalKeyReleaseMatchesItsPress (ui/physical_key_test.go): regression fixed → TestPhysicalKeyReleaseMatchesItsPress (ui/physical_key_test.go): the release of a key named by its place came with no name, as did its press
- TestPhysicalKeyReleaseAfterInterruptedPress (ui/physical_key_test.go): regression fixed → TestPhysicalKeyReleaseAfterInterruptedPress (ui/physical_key_test.go): as TestPhysicalKeyReleaseMatchesItsPress
- TestPasteAndMatchStyleFallsBack (ui/physical_key_test.go): regression fixed → TestPasteAndMatchStyleFallsBack (ui/physical_key_test.go): an editor knowing Paste alone, as a terminal, took nothing of Paste and Match Style
- TestShortcutRepeatedInActions (ui/shortcut_repeat_test.go): ported → TestShortcutRepeatedInActions (ui/shortcut_repeat_test.go): the focused element's OnKey reads KeyEvent.Repeat, element shortcuts being gone
- TestOverlayShortcutRepeated (ui/shortcut_repeat_test.go): ported → TestOverlayShortcutRepeated (ui/shortcut_repeat_test.go)
- TestOnWindowShortcutFromDeepInTheTree (ui/shortcut_repeat_test.go): ported → TestOnWindowShortcutFromDeepInTheTree (ui/shortcut_repeat_test.go): Shortcut is the window's; OnKey in place of the element's OnShortcut
- TestOnWindowShortcutYieldsToTheFocusAndDialogs (ui/shortcut_repeat_test.go): ported → TestOnWindowShortcutYieldsToTheFocusAndDialogs (ui/shortcut_repeat_test.go)
- TestTesterAccessRows (ui/tester_access_test.go): regression fixed → TestTesterAccessRows (ui/tester_access_test.go): a chosen row read as Checked as well as Selected in AccessInfo
- TestTesterAccessStates (ui/tester_access_test.go): ported → TestTesterAccessStates (ui/tester_access_test.go)
- TestTesterAccessRelations (ui/tester_access_test.go): ported → TestTesterAccessRelations (ui/tester_access_test.go)
- TestTesterAccessTabPanel (ui/tester_access_test.go): ported → TestTesterAccessTabPanel (ui/tester_access_test.go)
- TestTesterAccessLandmarks (ui/tester_access_test.go): ported → TestTesterAccessLandmarks (ui/tester_access_test.go)
- TestTesterAccessBoundsClipped (ui/tester_access_test.go): regression fixed → TestTesterAccessBoundsClipped (ui/tester_access_test.go): nothing made out of view read as offscreen, and AccessInfo.Bounds was not clipped (Find stays the layout box in 1.0)
- TestTesterAccessBoundsClippedChildren (ui/tester_access_test.go): regression fixed → TestTesterAccessBoundsClippedChildren (ui/tester_access_test.go): nodes added by AccessChildren and a RichText's links were not clipped nor offscreen (the ClipX case not ported: 1.0 clips both axes or none)
- TestClickOffWindowElement (ui/tester_click_test.go): regression fixed → TestClickOffWindowElement (ui/tester_click_test.go): Click and RightClick clicked an element whose middle is outside the window
- TestClickRejectsClippedOrCoveredElement (ui/tester_click_test.go): regression fixed → TestClickRejectsClippedOrCoveredElement (ui/tester_click_test.go): RightClick right-clicked whatever covered the element and opened its menu (a box with only a context menu now lets primary presses through, as 1.0's hit test does)
- TestClickVisibleElement (ui/tester_click_test.go): ported → TestClickVisibleElement (ui/tester_click_test.go)
- TestClickRejectsVisibleScrollbarOverElement (ui/tester_click_test.go): regression fixed → TestClickRejectsVisibleScrollbarOverElement (ui/tester_click_test.go): Click clicked an element under a scroll bar that shows, which scrolled
- TestNamedClickUsesTheRequestedButton (ui/tester_click_test.go): regression fixed → TestNamedClickUsesTheRequestedButton (ui/tester_click_test.go): RightClick opened the menu of a child with one of its own
- TestRightClickRowWithMenuOnItsContent (ui/tester_click_test.go): ported → TestRightClickRowWithMenuOnItsContent (ui/tester_click_test.go)
- TestNamedClickOnWebViewIgnoringInput (ui/tester_click_test.go): regression fixed → TestNamedClickOnWebViewIgnoringInput (ui/tester_click_test.go): Click and RightClick by name failed on a web view that ignores input, which the system gives the pointer
- TestTesterClicksInlineLinkWithParagraphLabel (ui/tester_label_test.go): ported → TestTesterClicksInlineLinkWithParagraphLabel (ui/tester_click_test.go)
- TestTesterAccessKeepsAnnouncements (ui/tester_live_test.go): ported → TestTesterAccessKeepsAnnouncements (ui/access_live_test.go)
- TestTesterAlertRead (ui/tester_live_test.go): renamed → TestAlertRead (ui/access_live_test.go)
- TestTesterAnnounceAndStatus (ui/tester_live_test.go): renamed → TestAnnounceAndStatus (ui/access_live_test.go)
- TestTesterAnnouncementsWithoutScreenReader (ui/tester_live_test.go): regression fixed → TestTesterAnnouncementsWithoutScreenReader (ui/access_live_test.go): Tester.Announcements returned nothing the view announced without a screen reader
- TestTesterLogRead (ui/tester_live_test.go): renamed → TestLogRead (ui/access_live_test.go)
- TestTesterStatusBeforeScreenReader (ui/tester_live_test.go): renamed → TestStatusBeforeScreenReader (ui/access_live_test.go)
- TestTesterStatusRead (ui/tester_live_test.go): renamed → TestStatusRead (ui/access_live_test.go)
- TestTesterStartsAt (ui/tester_now_test.go): ported → TestTesterStartsAt (ui/tester_clock_test.go)
- TestGroupLinksAcrossTesters (ui/tester_parallel_groups_test.go): ported → TestParallelTestsTakeTurns (ui/tester_turn_test.go): the signals' graph is the process's, so tests that run in parallel take turns for their whole run (ui.TakeTurn); the test runs them so under go test -race, with an element faded
- TestMaximizeButtonLinksAcrossTesters (ui/tester_parallel_maximize_test.go): ported → TestParallelTestsTakeTurns (ui/tester_turn_test.go): the signals' graph is the process's, so tests that run in parallel take turns for their whole run (ui.TakeTurn); the test runs them so under go test -race, with a maximize button placed
- TestMorphLinksAcrossTesters (ui/tester_parallel_morph_test.go): ported → TestParallelTestsTakeTurns (ui/tester_turn_test.go): the signals' graph is the process's, so tests that run in parallel take turns for their whole run (ui.TakeTurn); the test runs them so under go test -race, with text morphing
- TestSnapLinksAcrossTesters (ui/tester_parallel_snap_test.go): ported → TestParallelTestsTakeTurns (ui/tester_turn_test.go): the signals' graph is the process's, so tests that run in parallel take turns for their whole run (ui.TakeTurn); the test runs them so under go test -race, with a scroll snapping
- TestTwoTestersInParallel (ui/tester_parallel_test.go): ported → TestParallelTestsTakeTurns (ui/tester_turn_test.go): the signals' graph is the process's, so tests that run in parallel take turns for their whole run (ui.TakeTurn); the test runs them so under go test -race, with new glyphs every frame
- TestParallelTestersStyledText (ui/tester_parallel_test.go): ported → TestParallelTestsTakeTurns (ui/tester_turn_test.go): the signals' graph is the process's, so tests that run in parallel take turns for their whole run (ui.TakeTurn); the test runs them so under go test -race, with rich text of several styles
- TestParallelTestersZIndex (ui/tester_parallel_test.go): ported → TestParallelTestsTakeTurns (ui/tester_turn_test.go): the signals' graph is the process's, so tests that run in parallel take turns for their whole run (ui.TakeTurn); the test runs them so under go test -race, with buttons raised with ZIndex, the click going to the raised one
- TestEnableTouchAcrossTesters (ui/tester_parallel_test.go): ported → TestParallelTestsTakeTurns (ui/tester_turn_test.go): the signals' graph is the process's, so tests that run in parallel take turns for their whole run (ui.TakeTurn); the test runs them so under go test -race, with fingers followed and insets set
- TestTextDecorationLinksAcrossTesters (ui/tester_parallel_test.go): ported → TestParallelTestsTakeTurns (ui/tester_turn_test.go): the signals' graph is the process's, so tests that run in parallel take turns for their whole run (ui.TakeTurn); the test runs them so under go test -race, with text stroked and shadowed
- TestATesterDrawsRegisteredFonts (ui/tester_parallel_test.go): ported → TestATesterDrawsRegisteredFonts (ui/tester_clock_test.go)
- TestTesterTextSystemUnreachable (ui/tester_parallel_test.go): regression fixed → TestTesterTextSystemUnreachable (ui/tester_texts_test.go): Testers drew in the process's text system, so what one test drew and set (the room it made in the glyph atlases, a language not set back) was what the next started with; each Tester has its own again, kept for the next once it is unreachable (ui/tester_texts.go)
- TestConcurrentTestersHaveTheirOwnTextSystems (ui/tester_text_test.go): dropped: tests that run in parallel take turns (ui.TakeTurn, TestParallelTestsTakeTurns in ui/tester_turn_test.go), so no two Testers draw at once; each has a text system of its own (TestTestersReuseTextSystems, ui/tester_texts_test.go)
- TestTestersReuseTextSystems (ui/tester_text_test.go): regression fixed → TestTestersReuseTextSystems (ui/tester_texts_test.go): the same; Render draws in the process's text system, as its docs say, so only an unreachable Tester leaves one
- TestTesterTextsOverMaxWaitForTheNextTester (ui/tester_text_test.go): regression fixed → TestTesterTextsOverMaxWaitForTheNextTester (ui/tester_texts_test.go): the same; Testers end as they become unreachable, with no end of their own
- TestReusedTextSystemStartsAnew (ui/tester_text_test.go): regression fixed → TestReusedTextSystemStartsAnew and TestTesterLocaleStaysItsOwn (ui/tester_texts_test.go): the same; the code editor and the rich text editor shape in their window's text system again (Context.TextSystem), as the editor did before 1.0
- TestHoverAsPopupCloses (ui/unhover_test.go): ported → TestHoverAsPopupCloses (ui/unhover_test.go)
- TestWindowActiveFadesAccent (ui/window_active_test.go): regression fixed → TestWindowActiveFadesAccent (ui/window_active_test.go): LightTheme's inactive gray under the white accent text had a contrast of 2.56, not 4.5 (the primary button fading to the gray, not to Surface, is 1.0's documented design)
- TestWindowActiveKeepsLayout (ui/window_active_test.go): ported → TestWindowActiveKeepsLayout (ui/window_active_test.go)
- TestWindowDoubleClicked (ui/window_double_click_test.go): renamed → TestWindowDoubleClick (ui/platform_test.go)
