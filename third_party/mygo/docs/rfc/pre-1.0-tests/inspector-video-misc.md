# Pre-1.0 tests: the inspector, video and the rest

The tests of the inspector (copying, editing, layout overlays, roles),
idle windows, InView's amount, memory, the recorder, video and seeking,
web views in native UI, resizing the surface, `ui/shader`, `ui/command`,
`ui/mobile` and ui's benchmarks; and, outside ui, `mygo migrate-ui` and
`mygo vet`, examples/gallery, the Linux end-to-end tests, internal/linux,
internal/gpu/gl, internal/shaderir, internal/uigen, internal/uimigrate,
internal/uivet, plugins/glass and plugins/terminal, which the 1.0 rewrite
deleted, and what became of each. Old files are at 53e31139c.

Recorded decisions applied: the inspector shows and edits Go's `ui.Style`
fields, not CSS, with Computed and Properties one section and
Performance counting work (docs/rfc/porting.md, "The inspector"); the
Linux backend moved to GTK 4, WebKitGTK 6.0, Vulkan and a D-Bus tray
(2f5395bd2, 9ae174f4b, 741b752b2, 300852340); `mygo migrate-ui` and
`mygo vet` were rewritten for 1.0 (porting.md, "mygo vet and mygo
migrate-ui"); devstate went (#2827).

## The inspector

- TestInspectorCopiesStylesTurnedOffAsComments (ui/inspector_copy_test.go): ported → TestInspectorCopiesStylesTurnedOffAsComments (ui/inspector_copy_test.go)
- TestInspectorCopiesTheElementChosenWithTheShortcut (ui/inspector_copy_test.go): ported → TestInspectorCopiesTheElementChosenWithTheShortcut (ui/inspector_copy_test.go)
- TestInspectorRowMenuCopies (ui/inspector_copy_test.go): ported → TestInspectorRowMenuCopies (ui/inspector_copy_test.go); its Copy computed and Copy properties items dropped: the Computed and Properties tabs are one section of the Styles tab, which Copy styles copies (porting.md, "The inspector": "Changed from the old inspector")
- TestCSSBoundRoundTrip (ui/inspector_edit_test.go): dropped: 1.0's Style holds one s.Length per bound (docs/rfc/retained-ui.md, "Styling: one Style value"), so a bound in DIPs and percent at once (min(78%, 544px)) is no value to write or read; single bounds round trip in TestInspectorValues (ui/inspector_test.go)
- TestGoCallsAreElementMethods (ui/inspector_edit_test.go): regression fixed → TestGoCallsAreElementMethods (ui/inspector_edit_test.go): Copy as Go could not write Blur, FixedLineHeight, the decorations, FontFeatures, SelectionColor, CaretColor or Ellipsis, and wrote a wide color as its nearest sRGB hex (the fixes of TestStyleKnownCoversOwnStyles and TestInspectorColorText)
- TestInspectorAddsDeclarations (ui/inspector_edit_test.go): regression fixed → TestInspectorAddsDeclarations (ui/inspector_edit_test.go): + took one field only, and dropped a field Style has not without marking it
- TestInspectorArrowsMoveANumber (ui/inspector_edit_test.go): renamed → TestInspectorEditsStyles (ui/inspector_test.go)
- TestInspectorCloseDropsEdits (ui/inspector_edit_test.go): renamed → TestInspectorEditsStyles (ui/inspector_test.go)
- TestInspectorCopiesChangesAsGo (ui/inspector_edit_test.go): regression fixed → TestInspectorCopiesChangesAsGo (ui/inspector_edit_test.go): Copy as Go left out where the element was made and the values typed that do not read
- TestInspectorEditsAValue (ui/inspector_edit_test.go): renamed → TestInspectorEditsStyles (ui/inspector_test.go)
- TestInspectorEscapeGoesBack (ui/inspector_edit_test.go): renamed → TestInspectorEditsStyles (ui/inspector_test.go)
- TestInspectorForcedFocusRings (ui/inspector_edit_test.go): regression fixed → TestInspectorForcedFocusRings (ui/inspector_edit_test.go): forcing :focus-visible drew no focus ring
- TestInspectorInheritedDeclarations (ui/inspector_edit_test.go): regression fixed → TestInspectorInheritedDeclarations (ui/inspector_edit_test.go): an inherited field could not be turned off on the element setting it
- TestInspectorTurnsDeclarationsOff (ui/inspector_edit_test.go): regression fixed → TestInspectorTurnsDeclarationsOff (ui/inspector_edit_test.go): a field turned off and on again stayed a change, which Copy as Go wrote
- TestInspectorUnsetZIndex (ui/inspector_edit_test.go): ported → TestInspectorUnsetZIndex (ui/inspector_edit_test.go)
- TestParseCSS (ui/inspector_edit_test.go): regression fixed → TestParseCSS (ui/inspector_edit_test.go): Up and Down stepped a color's hex digits (s.Hex("#112233") to "#112234"); CSS's named colors and rgb() are Go's s.Hex and s.RGB, which read
- TestSetStyleRoundTripsOwnStyles (ui/inspector_edit_test.go): regression fixed → TestStyleKnownCoversOwnStyles (ui/inspector_edit_test.go) and TestInspectorInsetShadow (ui/inspector_panel_test.go), the rest renamed → TestInspectorValues (ui/inspector_test.go): blur, fixed line heights, the decorations, font features and selection and caret colors had no field in the Styles tab, and an inset Shadow did not read back
- TestStyleKnownCoversOwnStyles (ui/inspector_edit_test.go): regression fixed → TestStyleKnownCoversOwnStyles (ui/inspector_edit_test.go): 21 fields of ui.Style (Blur, Collapse, FixedLineHeight, the decorations, TextStroke, TextShadow, FontFeatures, TabSize, Ellipsis, the caret's and selection's colors…) were shown, added and turned off nowhere
- TestInspectorClosingDropsLayouts (ui/inspector_layout_test.go): regression fixed → TestInspectorClosingDropsLayouts (ui/inspector_layout_test.go): closing the inspector kept the grids' tracks it held
- TestInspectorFlexRoom (ui/inspector_layout_test.go): regression fixed → TestInspectorFlexRoom (ui/inspector_layout_test.go): a row laid out right to left was hatched from the wrong side, over its children
- TestInspectorFlexRoomOfAColumn (ui/inspector_layout_test.go): ported → TestInspectorFlexRoomOfAColumn (ui/inspector_layout_test.go)
- TestInspectorFlexRoomOfWrappedLines (ui/inspector_layout_test.go): regression fixed → TestInspectorFlexRoomOfWrappedLines (ui/inspector_layout_test.go): a wrapped container showed no room, beside its lines or between them
- TestInspectorFlexRoomWhileScrolled (ui/inspector_layout_test.go): regression fixed → TestInspectorFlexRoomWhileScrolled (ui/inspector_layout_test.go): the room of a scrolled container was hatched outside it
- TestInspectorGridTracksArePlaced (ui/inspector_layout_test.go): ported → TestInspectorGridTracksArePlaced (ui/inspector_layout_test.go)
- TestInspectorGridTracksOfACachedLayout (ui/inspector_layout_test.go): ported → TestInspectorGridTracksOfACachedLayout (ui/inspector_layout_test.go)
- TestInspectorGridTracksRightToLeft (ui/inspector_layout_test.go): regression fixed → TestInspectorGridTracksRightToLeft (ui/inspector_layout_test.go): a grid laid out right to left had its tracks drawn and numbered as left to right
- TestInspectorLayoutBadges (ui/inspector_layout_test.go): ported → TestInspectorLayoutBadges (ui/inspector_layout_test.go); its half on the layout cache going off while a badge is on dropped: 1.0 lays out the grid shown again instead (toggleLayout), checked by TestInspectorGridTracksOfACachedLayout
- TestInspectorShowsGridTracks (ui/inspector_layout_test.go): regression fixed → TestInspectorShowsGridTracks (ui/inspector_layout_test.go): a grid's gaps were hatched between its first and last tracks only, not as tall and wide as the grid
- TestInspectorRoleNames (ui/inspector_roles_test.go): regression fixed → TestInspectorRoleNames (ui/inspector_panel_test.go): 17 roles (landmarks, headings, alerts, logs, tree grids…) had no name in the tree or the Properties
- TestInspectorAccessHidden (ui/inspector_test.go): regression fixed → TestInspectorAccessHidden (ui/inspector_panel_test.go): the Properties did not say an element is hidden from assistive technology
- TestInspectorColorText (ui/inspector_test.go): regression fixed → TestInspectorColorText (ui/inspector_panel_test.go): a wide color (s.Oklch, s.P3) was written, and copied as Go, as its nearest sRGB hex
- TestInspectorDarkPalette (ui/inspector_test.go): ported → TestInspectorDarkPalette (ui/inspector_panel_test.go)
- TestInspectorInsetShadow (ui/inspector_test.go): regression fixed → TestInspectorInsetShadow (ui/inspector_panel_test.go): an inset Shadow, written with Inset: true, did not read back
- TestInspectorSettles (ui/inspector_test.go): ported → TestInspectorSettles (ui/inspector_panel_test.go)
- TestInspectorShowsADuplicateKey (ui/inspector_test.go): ported → TestInspectorShowsADuplicateKey (ui/inspector_panel_test.go)
- TestInspectorTabs (ui/inspector_test.go): ported → TestInspectorTabs (ui/inspector_panel_test.go); its frame budget in milliseconds at the display's rate dropped: Performance counts work instead of timing it (porting.md, "The inspector")
- TestInspectorTooltipShows (ui/inspector_test.go): ported → TestInspectorTooltipShows (ui/inspector_panel_test.go)
- TestInspectorTransition (ui/inspector_test.go): ported → TestInspectorTransition (ui/inspector_panel_test.go)
- TestInspectorTreeChosenRow (ui/inspector_test.go): ported → TestInspectorTreeChosenRow (ui/inspector_panel_test.go)

## ui: idle, memory, video, web views, shaders and the rest

- TestDiffFrameAllocs (ui/bench_test.go): regression fixed → TestDiffFrameAllocs (ui/diffscene_bench_test.go): each text painted anew allocated its text style (5 allocs per scroll frame within made rows). Rows made beyond a List's Overscan are made anew in 1.0 by design (virtual), so "within rows made" uses Overscan(200).
- TestDevStateOff (ui/devstate_test.go): dropped: b4f6c2ed9 (#2827) removed the state windows kept across mygo dev's restarts (devstate).
- TestSettledWindowSleeps (ui/idle_test.go): regression fixed → TestSettledWindowSleeps (ui/idle_test.go): a text input's caret blinked forever, waking an idle window.
- TestInViewAmount (ui/inviewamount_test.go): ported → TestInViewAmount (ui/inview_amount_test.go)
- TestEditorDiscardedRedoReleasesDocument (ui/memory_test.go): regression fixed → TestEditorDiscardedRedoReleasesDocument (ui/memory_test.go): discarded redo steps stayed in the slice's storage.
- TestEditorParagraphLayoutReleasesOldDocument (ui/memory_test.go): regression fixed → TestEditorParagraphLayoutReleasesOldDocument (ui/memory_test.go): undo steps kept a full copy of the old text as a string.
- TestEditorSmallDocumentReleasesIndexes (ui/memory_test.go): regression fixed → TestEditorSmallDocumentReleasesIndexes (ui/memory_test.go): a large text replaced by a small one kept its paragraph slice.
- TestEditorUndoReleasesOldDocument (ui/memory_test.go): regression fixed → TestEditorUndoReleasesOldDocument (ui/memory_test.go): each undo step held the whole old text as a string beside its rope.
- TestElementPoolFollowsViewSize (ui/memory_test.go): renamed → TestNodeStoreReusesSlots (ui/memory_test.go) (1.0's node store keeps slots, named by generational handles: checks they are reused and steady frames allocate ≤2)
- TestExitTransitionPoolReusesStorageDuringMotion (ui/memory_test.go): regression fixed → TestExitTransitionPoolReusesStorageDuringMotion (ui/memory_test.go): the list of moving elements was made anew each frame, 8 allocs a frame.
- TestRemovedContentReleasesResources (ui/memory_test.go): regression fixed → TestRemovedContentReleasesResources (ui/memory_test.go): the spare scene kept removed images' pixels alive while the window stayed idle.
- TestSpringProgress (ui/recorder_test.go): ported → TestSpringProgress (ui/recorder_test.go)
- TestResizeDuringBuildUsesCurrentSurface (ui/resize_during_build_test.go): ported → TestResizeDuringBuildUsesCurrentSurface (ui/surface_resize_test.go)
- TestOpenGL (ui/shader/gpu_linux_test.go): ported → TestOpenGL (ui/shader/gl_linux_test.go) (Linux shaders compile to SPIR-V; tests also compile GLSL via alsoCode; passed in Docker, Mesa llvmpipe GL 4.5 + ES 3.2)
- TestOpenGLBackdrop (ui/shader/gpu_linux_test.go): ported → TestOpenGLBackdrop (ui/shader/gl_linux_test.go) (passed in Docker)
- TestOpenGLBools (ui/shader/gpu_linux_test.go): ported → TestOpenGLBools (ui/shader/gl_linux_test.go) (passed in Docker)
- TestOpenGLDfdy (ui/shader/gpu_linux_test.go): ported → TestOpenGLDfdy (ui/shader/gl_linux_test.go) (passed in Docker)
- TestOpenGLEffect (ui/shader/gpu_linux_test.go): ported → TestOpenGLEffect (ui/shader/gl_linux_test.go) (passed in Docker)
- TestOpenGLInstances (ui/shader/gpu_linux_test.go): ported → TestOpenGLInstances (ui/shader/gl_linux_test.go) (passed in Docker)
- TestOpenGLMasked (ui/shader/gpu_linux_test.go): ported → TestOpenGLMasked (ui/shader/gl_linux_test.go) (passed in Docker)
- TestDrawReleasedBitmap (ui/shader/shader_test.go): ported → TestDrawReleasedBitmap (ui/shader/shader_test.go)
- TestStressScenes (ui/stress_bench_test.go): ported → TestStressScenes (ui/stress_bench_test.go) (with BenchmarkStressFrame, which docs/architecture.md describes; the GPU variant not ported)
- TestSurfaceResizeDuringFrameSchedulesRelayout (ui/surface_resize_test.go): ported → TestSurfaceResizeDuringFrameSchedulesRelayout (ui/surface_resize_test.go)
- TestSurfaceResizeRelayoutWithoutPointer (ui/surface_resize_test.go): ported → TestSurfaceResizeRelayoutWithoutPointer (ui/surface_resize_test.go)
- TestAPNGDecoderDimensions (ui/video_seek_test.go): ported → TestAPNGDecoderDimensions (ui/video_seek_test.go)
- TestAPNGDecoderFrames (ui/video_seek_test.go): ported → TestAPNGDecoderFrames (ui/video_seek_test.go)
- TestEngineVideo (ui/video_seek_test.go): regression fixed → TestEngineVideo (ui/video_seek_test.go): a system's video with sound stopped once the view no longer showed it.
- TestEngineVideoBuiltOutOfSight (ui/video_seek_test.go): ported → TestEngineVideoBuiltOutOfSight (ui/video_seek_test.go)
- TestEngineVideoReadyByFrame (ui/video_seek_test.go): ported → TestEngineVideoReadyByFrame (ui/video_seek_test.go)
- TestVideoRate (ui/video_seek_test.go): ported → TestVideoRate (ui/video_seek_test.go)
- TestVideoSeeker (ui/video_seek_test.go): ported → TestVideoSeeker (ui/video_seek_test.go)
- TestVideoDropsLateFrames (ui/video_test.go): ported → TestVideoDropsLateFrames (ui/video_seek_test.go)
- TestVideoDropsSuspendedTime (ui/video_test.go): regression fixed → TestVideoDropsSuspendedTime (ui/video_seek_test.go): after the process stood still, a decoder's video raced through the frames to catch up.
- TestPopoverLastPressDecides (ui/webview_test.go): ported → TestPopoverLastPressDecides (ui/webview_more_test.go)
- TestWebViewNotOpaque (ui/webview_test.go): not ported: it pins Painter.opaque, which 1.0 has no more: 1.0 paints no subpixel glyphs anywhere (paint.go passes opaque=false to System.Glyph), so text over a web view cannot color the page; the loss of subpixel text itself is under "Seen elsewhere" in regressions-B.md (a separate PR).
- TestWebViewOpacity (ui/webview_test.go): regression fixed → TestWebViewOpacity (ui/webview_more_test.go): a web view's hole faded twice by its opacity, a translucent page faded over painted panels, and a web view faded out whole was taken away and stale.
- TestWebViewScaledRounded (ui/webview_test.go): regression fixed → TestWebViewScaledRounded (ui/webview_more_test.go): a web view did not follow its panel as a transition posed or faded it.
- TestCompositionAndAccessibleStructure (ui/command/command_test.go): regression fixed → TestCompositionAndAccessibleStructure (ui/command/ported_test.go): an option read a stale set size after filtering, no description, and the field no list-box popup.
- TestItemsDoNotScroll (ui/command/command_test.go): ported → TestItemsDoNotScroll (ui/command/ported_test.go)
- TestSheetContent (ui/mobile/mobile_test.go): renamed → TestSheet (ui/mobile/mobile_test.go) (its tap on the content is TestSheet's first check)
- TestSheetDismiss (ui/mobile/mobile_test.go): renamed → TestSheet (ui/mobile/mobile_test.go) (its tap outside closing is TestSheet's last check)
- TestSheetReopens (ui/mobile/mobile_test.go): ported → TestSheetReopens (ui/mobile/sheet_more_test.go)
- TestSheetTurns (ui/mobile/mobile_test.go): ported → TestSheetTurns (ui/mobile/sheet_more_test.go)
- TestValueFrameRetainedHeap (ui/testdata/legacy_api_bench_test.go): ported → TestValueFrameRetainedHeap (ui/value_frame_test.go) (it logs only, as before; it lived in testdata and never ran)

## Outside ui: tools, the gallery, Linux, GL and the plugins

- TestMigrateUIPreviewWriteAndIgnoredDirectories (cmd/mygo/migrate_ui_test.go): ported → TestMigrateUI (cmd/mygo/migrate_ui_test.go), which had the preview, -write and the ignored directories; the file's mode kept by -write and invalid Go in an ignored directory are checked there now
- TestVetUICgo (cmd/mygo/vet_ui_test.go): renamed → TestVetCgo (cmd/mygo/vet_test.go)
- TestVetUIJSON (cmd/mygo/vet_ui_test.go): renamed → TestVetJSON (cmd/mygo/vet_test.go)
- TestVetUIPGO (cmd/mygo/vet_ui_test.go): renamed → TestVetPGO (cmd/mygo/vet_test.go)
- TestCardPaddingFollowsDirection (examples/gallery/main_test.go): regression fixed → TestCardPaddingFollowsDirection (examples/gallery/main_test.go): the overlays page's Card had its start padding on the left right to left too
- TestDonutLegendFitsItsCard (examples/gallery/main_test.go): regression fixed → TestDonutLegendFitsItsCard (examples/gallery/main_test.go): the donut's row stopped wrapping, so its legend ran past a narrow card
- TestListDerivedSelection (examples/gallery/main_test.go): ported → TestListDerivedSelection (examples/gallery/main_test.go)
- TestConvertArgCallbacks (internal/uigen/main_test.go): dropped: uigen generated the fluent facade over the old renderer, which 1.0 replaced with one `ui.Style` value and methods of behavior (docs/rfc/retained-ui.md, "Styling: one Style value instead of fluent methods"); internal/uigen is gone with it
- TestStoredValuesAndGoroutineCaptures (internal/uivet/analyze_test.go): dropped: 1.0's elements are retained and meant to be kept in fields and variables ("keep it to change the element later", ui.Element), and a goroutine takes c := ui.Current() before it starts (docs/ui/views.md); vet's checks were rewritten for 1.0 (docs/rfc/porting.md, "mygo vet and mygo migrate-ui"), and what it checks of goroutines and package initialization now is TestAnalyze's testdata/threads, making and async
- TestAccessLiveRegionAttributes (internal/e2e/access_roles_linux_test.go): dropped: the Linux backend moved to GTK 4, whose GtkAccessible has no live-region property and gives AT-SPI no ATK attributes of them (xml-roles, live, container-live); its landmarks and live regions read by role, which TestAccessLandmarksAndLiveRegions (internal/e2e/access_roles_test.go) checks on Linux
- TestFrameClockFollowsMonitor (internal/e2e/frame_clock_linux_test.go): dropped: GtkGLArea's frame clock went with GTK 4 (9ae174f4b, "the tests of GtkGLArea's frame clock, damage and probe go with it")
- TestGLDamageWayland (internal/e2e/gl_damage_linux_test.go): dropped: GtkGLArea went with GTK 4 and Vulkan on Linux
- TestGLProbeWindow (internal/e2e/glprobe_linux_test.go): dropped: GtkGLArea went with GTK 4 and Vulkan on Linux
- TestTrayIconPath (internal/e2e/tray_linux_test.go): renamed → TestTrayIconPixmap (internal/e2e/tray_linux_test.go): the D-Bus tray gives the icon as pixels, no name a panel's theme would replace (#1207)
- TestMakeAreaCurrentWithoutGTK (internal/gpu/gl/load_linux_test.go): dropped: MakeAreaCurrent went with GtkGLArea (741b752b2, "no app on Linux links package gl")
- TestNeedsRestore (internal/gpu/gl/load_linux_test.go): dropped: restoring GtkGLArea's context went with it
- TestEventPhysicalKey (internal/linux/physical_key_test.go): renamed → TestPhysicalKey (internal/linux/physical_key_test.go): the same keycodes; GTK 3's GdkEventKey layout went with GTK 4, which gives the keycode by gdk_key_event_get_keycode
- TestSaneResolution (internal/linux/resolution_test.go): dropped: the fix of GTK 3's gdk_screen_get_resolution for WebKitGTK 4.1 went with GTK 4 and WebKitGTK 6.0, which have no GdkScreen
- TestRefreshInterval (internal/linux/surface_test.go): dropped: GTK 3's GdkFrameTimings, which the backend set the monitor's interval in, went with GTK 4
- TestSetRefreshInterval (internal/linux/surface_test.go): dropped: as TestRefreshInterval, GTK 3's GdkFrameTimings layouts
- TestTrayDeduplicatesSetters (internal/linux/trayhost_test.go): ported → TestTrayDeduplicatesSetters (internal/linux/tray_test.go), the title and the tooltip, on the D-Bus tray's signals; its image and template re-tint are TestTrayDeduplicatesImage, its replay on a watcher's return TestTrayOnBus (it registers again)
- TestTrayDestroyedWhileHeld (internal/linux/trayhost_test.go): dropped: holding calls while the watcher was away went with libayatana's fallback icon (300852340, "The holding of calls while the watcher was away (#1784) goes with libayatana's fallback icon"); a destroyed icon leaves the bus, TestTrayOnBus
- TestTrayHoldsWhileWatcherAway (internal/linux/trayhost_test.go): dropped: as TestTrayDestroyedWhileHeld; the icon registers again when the watcher returns, TestTrayOnBus
- TestTrayWithoutWatcher (internal/linux/trayhost_test.go): dropped: libayatana's fallback icon, for sessions with no watcher, went with the D-Bus tray
- TestShapeRegion (internal/linux/webview_test.go): renamed → TestWebViewAt (internal/linux/webview_test.go): GTK 4's surface passes the pointer to the web views by contains, not an input shape, over the same clips and covers
- TestOpenGL (internal/shaderir/interp/gpu_linux_test.go): ported → TestOpenGL (internal/shaderir/interp/gpu_linux_test.go): OpenGL draws the browsers' and Android's shaders, whose offscreen stays on Linux for this; run with Mesa in Docker
- TestMigrationAliasesScopesAndNilValues (internal/uimigrate/migrate_test.go): ported → TestOtherCode (internal/uimigrate/migrate_test.go), its import under another name; its *ui.Element nil checks made Valid() were the migration to value elements, which 1.0's tool, rewritten to migrate 53e31139c's API (docs/rfc/porting.md, "mygo vet and mygo migrate-ui"), has no use for: those elements are values with Valid() already, left as they are
- TestMigrationBuilderCallbacks (internal/uimigrate/migrate_test.go): ported → TestOtherCode (internal/uimigrate/migrate_test.go), a ContextMenu's callback kept; List's and Table's callbacks are the "takes the items and a key" notes of TestChanges, the grid's rows Style's Rows (TestGolden's layout)
- TestMigrationDeclaredUIAliases (internal/uimigrate/migrate_test.go): dropped: an alias of *ui.Element made Valid() was the migration to value elements; 1.0's tool migrates 53e31139c's API, whose elements are values (docs/rfc/porting.md, "mygo vet and mygo migrate-ui"; syntax only)
- TestMigrationDoesNotChangeOtherBuilders (internal/uimigrate/migrate_test.go): ported → TestOtherCode (internal/uimigrate/migrate_test.go)
- TestMigrationDotImportRequiresReview (internal/uimigrate/migrate_test.go): renamed → TestDotImport (internal/uimigrate/migrate_test.go)
- TestMigrationKeysBeforeConstruction (internal/uimigrate/migrate_test.go): ported → TestOtherCode (internal/uimigrate/migrate_test.go): 1.0's direction, c.Key("done") becoming .Key("done") after the constructor, the context's nil check kept
- TestMigrationNilChecksFollowUISignatures (internal/uimigrate/migrate_test.go): dropped: as TestMigrationDeclaredUIAliases, nil checks of *ui.Element were the migration to value elements; that migrated code builds against 1.0 is TestCounterBuilds
- TestMigrationPreservesLocalValuePolling (internal/uimigrate/migrate_test.go): ported → TestOtherCode (internal/uimigrate/migrate_test.go): polling left as it is, now with 1.0's note that Changed() is gone, and the same notes a second time
- TestMigrationPreservesNonUIAliases (internal/uimigrate/migrate_test.go): ported → TestOtherCode (internal/uimigrate/migrate_test.go)
- TestMigrationSharesPackageFieldsAndTupleHelpers (internal/uimigrate/migrate_test.go): ported → TestOtherCode (internal/uimigrate/migrate_test.go), what one file declares (a function taking the context) known in another; its element fields made Valid() were the migration to value elements
- TestOpenGL (plugins/glass/gpu_linux_test.go): ported → TestOpenGL (plugins/glass/gpu_linux_test.go), beside TestVulkan: the glass's and the blur's GLSL drawn by OpenGL and OpenGL ES, the browsers' and Android's renderer; run with Mesa in Docker
- TestBlurEndsSelecting (plugins/terminal/terminal_test.go): regression fixed → TestBlurEndsSelecting (plugins/terminal/terminal_test.go), with TestBlurCancelsThePress (ui/inputmore_test.go): the window losing the keyboard no longer ended a press, so a terminal went on selecting with no button held
