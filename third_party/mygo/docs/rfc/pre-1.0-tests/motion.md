# Pre-1.0 tests: motion

The tests of transitions and their layers, the motion API (animated
values, springs, keyframes, loops, timelines, throws, scroll-linked
motion), Match and Morph, transforms and poses that the 1.0 rewrite
deleted, and what became of each. Old files are at 53e31139c.

Recorded decisions applied: a Size transition moves its siblings (the
flex layout gives the element the room it shows); tests wait on
Element.Transitioning, not on an offset signal; a Transition naming no
property animates neither Position nor Size (docs/ui/migration.md).

The fix of Fly, which most of the Match tests found, is its own PR,
#2837, named on their lines.

Found after the port (#2838's "Seen elsewhere") and fixed with tests of
their own: a posed text input's and Selectable text's context menu put
the caret by the press's distance from the layout box, a posed
RichText's run menus looked for the run there too, and assistive
technology and tooltips found its links there
(TestTransformedTextInputMenuAt, TestTransformedTextMenuAt,
TestTransformedRichTextLinkBoxes in ui/transform_menu_test.go).

- TestMagicMoveScene (ui/match_bench_test.go): regression fixed → TestMagicMoveScene (ui/match_test.go, in #2837): Fly did not lift elements over the window nor have the other go with them
- TestFlyFromTransformedElements (ui/match_test.go): regression fixed → TestFlyFromTransformedElements (ui/match_test.go, in #2837): a flying element did not come from the other's pose under the poses around it
- TestFlyInItsLayer (ui/match_test.go): regression fixed → TestFlyInItsLayer (ui/match_test.go, in #2837): a flying element painted in its ancestors' clips rather than over its layer (overlay or window)
- TestFlyKeepsItsTheme (ui/match_test.go): regression fixed → TestFlyKeepsItsTheme (ui/match_test.go, in #2837): the copy going with a flying element did not paint in the theme of its Themed
- TestFlyRemovedOnItsWay (ui/match_test.go): regression fixed → TestFlyRemovedOnItsWay (ui/match_test.go, in #2837): removed on its way with the elements around it, it stopped flying and stayed at the size it had
- TestMatchCrossfades (ui/match_test.go): regression fixed → TestMatchCrossfades (ui/match_test.go, in #2837): the other went as its Exit says instead of going with the flying element, fading out under it
- TestMatchHidesItsCopyGoingAway (ui/match_test.go): regression fixed → TestMatchHidesItsCopyGoingAway (ui/match_test.go, in #2837): the page going away showed the element that flies, and the element took its page's opacity
- TestMatchInsideMatch (ui/match_test.go): regression fixed → TestMatchInsideMatch (ui/match_test.go, in #2837): an element of a Match inside one flying did not paint over it, in order
- TestMatchMovesItsTextAsOne (ui/match_test.go): regression fixed → TestMatchMovesItsTextAsOne (ui/match_test.go, in #2837): the other's text, going with the element, was rasterized at its own pixel phase rather than as the element's at rest
- TestMatchMovesTheLook (ui/match_test.go): regression fixed → TestMatchMovesTheLook (ui/match_test.go, in #2837): the look started a frame before the box and did not take the other's corners and opacity
- TestMatchPaintsOverTheWindow (ui/match_test.go): regression fixed → TestMatchPaintsOverTheWindow (ui/match_test.go, in #2837): a flying element was clipped by its scroll container rather than painting over the window
- TestMatchScalesContent (ui/match_test.go): regression fixed → TestMatchScalesContent (ui/match_test.go, in #2837): ScaleContent's corners were not scaled as they show
- TestMatchTakesThePointerWhereItShows (ui/match_test.go): regression fixed → TestMatchPaintsOverTheWindow (ui/match_test.go, in #2837): a flying element did not take the pointer where it painted, out of its clip
- TestMatchWithoutFly (ui/match_test.go): regression fixed → TestMatchWithoutFly (ui/match_test.go, in #2837): a Match without Fly took the other's whole look rather than only its box and colors
- TestMixTransform (ui/match_test.go): regression fixed → TestMatchTurnsTheShortWay (ui/match_test.go): an element of a Match turned from the other's Rotate to its own the long way round (170 to -170 through 0); the rest of it (a turn, a scale, a move field by field) is TestMatchMovesTheLook, and flying from posed elements TestFlyFromTransformedElements. Poses changing on one element still turn as numbers, as AnimatePose did, so that 0 to 360 turns once
- TestMixTransform3D (ui/match_test.go): regression fixed → TestMatchTurnsTheShortWay (ui/match_test.go): RotateY turned the long way round too; the 4×4 decomposition the rest tests no longer exists, Pose's 3D fields interpolating field by field
- TestMorphInsideMatch (ui/match_test.go): regression fixed → TestMorphInsideMatch (ui/match_test.go, in #2837): a morphing text inside a flying element did not move with it
- TestMorphMovesAsOne (ui/match_test.go): regression fixed → TestMorphMovesAsOne (ui/match_test.go, in #2837): the morph ended, at ContentTransition's pace, while the text still flew, and the box settled for frames under a pixel
- TestMorphRemovedOnItsWay (ui/match_test.go): regression fixed → TestMorphRemovedOnItsWay (ui/match_test.go, in #2837): a morphing text removed on its way stopped where it was
- TestRouterTransitionMatch (ui/match_test.go): regression fixed → TestRouterTransitionMatch (ui/match_test.go, in #2837): going back, the kept page's elements of a Match did not come from the page going away
- TestAnimateColor (ui/motion_api_test.go): renamed → TestAnimatedColor (ui/motion_extra_test.go)
- TestAnimateColorInOklab (ui/motion_api_test.go): renamed → TestAnimatedColorInOklab (ui/motion_extra_test.go)
- TestAnimationDelaySettledAndArrived (ui/motion_api_test.go): renamed → TestAnimatedDelaySettledAndArrived (ui/animated_test.go)
- TestCubicBezier (ui/motion_api_test.go): ported → TestCubicBezier (ui/animated_more_test.go)
- TestDragVelocity (ui/motion_api_test.go): regression fixed → TestDragVelocity (ui/draggable_more_test.go): a throw counted the release where the last move was as a move, kept 4 samples and measured from the first when none were recent: 500 DIPs/s let go 5 ms later threw at 400
- TestDraggedBeforeRelease (ui/motion_api_test.go): ported → TestDraggedBeforeRelease (ui/draggable_more_test.go), Dragged and Clicked being OnPress, OnPointer and OnClick
- TestInView (ui/motion_api_test.go): ported → TestInView (ui/inview_ported_test.go)
- TestInViewBuildsAgainAfterScroll (ui/motion_api_test.go): regression fixed → TestInViewBuildsAgainAfterScroll (ui/inview_ported_test.go): a pointer resting over a scroll container's empty room after a scroll had the window ask for frames for ever (setHover(0) cleared and setUnder restored the container under the pointer each frame)
- TestInViewMargin (ui/motion_api_test.go): ported → TestInViewMargin (ui/inview_ported_test.go), InViewMargin being InViewOptions.Margin (its check of no allocations per frame gone with components running once)
- TestInViewMarginRoots (ui/motion_api_test.go): regression fixed → TestInViewMarginRoots (ui/inview_ported_test.go): an Invisible element counted as in view
- TestInViewUnusedBuildsOnce (ui/motion_api_test.go): regression fixed → TestInViewUnusedBuildsOnce (ui/inview_ported_test.go): a scroll under the pointer asked for frames for ever (the same fix as TestInViewBuildsAgainAfterScroll)
- TestJumpHandsItsVelocityOn (ui/motion_api_test.go): renamed → TestAnimatedJumpHandsItsVelocityOn (ui/animated_test.go)
- TestPathTrim (ui/motion_api_test.go): ported → TestPathTrim (ui/path_trim_test.go)
- TestPressedBeforeRelease (ui/motion_api_test.go): ported → TestPressedBeforeRelease (ui/draggable_more_test.go), Pressed and PointerPosition being OnPress and OnPointer
- TestScrollToGivesWayToTheApp (ui/motion_api_test.go): ported → TestScrollToGivesWayToTheApp (ui/scrollto_more_test.go)
- TestScrollToGlides (ui/motion_api_test.go): ported → TestScrollToGlides (ui/scrollto_more_test.go)
- TestSpringDurationAndBounce (ui/motion_api_test.go): ported → TestSpringDurationAndBounce (ui/animated_more_test.go)
- TestSpringTakesAVelocity (ui/motion_api_test.go): renamed → TestAnimatedSpringTakesAVelocity (ui/animated_test.go)
- TestSpringTakesOverACurve (ui/motion_api_test.go): renamed → TestAnimatedSpringTakesOverACurve (ui/animated_test.go)
- TestMotionNonMotionAnimatesWithLessMotion (ui/motion_test.go): renamed → TestAnimatedNonMotionAnimatesWithLessMotion (ui/animated_test.go); its end regression fixed → TestAnimatedDisableAnimations (ui/animated_more_test.go): an Animated ignored DisableAnimations, which also outlived a frame with nothing to lay out or paint
- TestMotionReducedMidFlightAndInfiniteSequences (ui/motion_test.go): renamed → TestAnimatedReducedMidFlightAndInfiniteSequences (ui/animated_test.go)
- TestMotionRejectsInvalidParameters (ui/motion_test.go): renamed → TestAnimatedRejectsInvalidParameters (ui/animated_test.go)
- TestSpringFrameRateIndependenceAndDamping (ui/motion_test.go): renamed → TestSpringFollowsOnePathWhateverTheFrames (ui/transition_test.go)
- TestSpringRetargetKeepsVelocityBetweenFrames (ui/motion_test.go): ported → TestSpringRetargetKeepsVelocityBetweenFrames (ui/animated_more_test.go)
- TestSpringSchedulingWhileOccluded (ui/motion_test.go): regression fixed → TestSpringSchedulingWhileOccluded (ui/animated_more_test.go): a window out of sight drew frames for what moves; they wait for SurfaceShown again
- TestNestedPosesInFramesThatOnlyPaint (ui/pose_test.go): ported → TestNestedPosesInFramesThatOnlyPaint (ui/pose_test.go)
- TestPoseEntersAfterASecondBuild (ui/pose_test.go): ported → TestPoseEntersAfterASecondBuild (ui/pose_test.go), the pose changed in a frame after the first (AnimatePose's entrances are a Style's Enter: TestShowEntersAndExits)
- TestPoseMovesInFramesThatOnlyPaint (ui/pose_test.go): ported → TestPoseMovesInFramesThatOnlyPaint (ui/pose_test.go)
- TestPosePercent (ui/pose_test.go): ported → TestPosePercent (ui/pose_test.go)
- TestPoseWithoutMotion (ui/pose_test.go): ported → TestPoseWithoutMotion (ui/pose_test.go), a Pose's Fade as the Style's Opacity
- TestTimelineAbsolutePlacement (ui/timeline_test.go): ported → TestTimelineAbsolutePlacement (ui/timeline_more_test.go)
- TestTimelineAppliesOptionsInTheFrameTheyChange (ui/timeline_test.go): ported → TestTimelineAppliesOptionsInTheFrameTheyChange (ui/timeline_more_test.go), the old Run counter being a button calling Restart
- TestTimelineArrivesAgainAfterSeekingBack (ui/timeline_test.go): ported → TestTimelineArrivesAgainAfterSeekingBack (ui/timeline_more_test.go), Arrived being a Watch of Settled
- TestTimelineCompletion (ui/timeline_test.go): renamed → TestTimelineTimeProgressAndSettled (ui/timeline_test.go)
- TestTimelineEndsATweenThatTakesNoTime (ui/timeline_test.go): ported → TestTimelineEndsATweenThatTakesNoTime (ui/timeline_more_test.go)
- TestTimelineFollowsAChangedDefinition (ui/timeline_test.go): ported → TestTimelineFollowsAChangedDefinition (ui/timeline_more_test.go), the tween added by a handler as a component runs once
- TestTimelineGoesOnAfterFramesAtRest (ui/timeline_test.go): ported → TestTimelineGoesOnAfterFramesAtRest (ui/timeline_more_test.go)
- TestTimelineGoesWithTheView (ui/timeline_test.go): renamed → TestTimelineGoesWithItsComponent (ui/timeline_test.go)
- TestTimelineLabels (ui/timeline_test.go): renamed → TestTimelineAbsolutePlacementAndLabels (ui/timeline_test.go)
- TestTimelineLessMotionKeepsDirectManipulation (ui/timeline_test.go): ported → TestTimelineLessMotionKeepsDirectManipulation (ui/timeline_more_test.go)
- TestTimelineLessMotionRestarts (ui/timeline_test.go): renamed → TestTimelineLessMotion (ui/timeline_test.go), its Restart at the end
- TestTimelineLessMotionRestsWhereItWould (ui/timeline_test.go): ported → TestTimelineLessMotionRestsWhereItWould (ui/timeline_more_test.go)
- TestTimelineLetsASeekGoWhereItHeld (ui/timeline_test.go): ported → TestTimelineLetsASeekGoWhereItHeld (ui/timeline_more_test.go)
- TestTimelineNilIsSafe (ui/timeline_test.go): not ported: a nil *Timeline came from the old Element.Timeline of a nil element; NewTimeline never returns nil, and no API hands one out
- TestTimelineNonMotionPlaysWithLessMotion (ui/timeline_test.go): renamed → TestTimelineLessMotion (ui/timeline_test.go), its NonMotion timeline of fades
- TestTimelinePausedTimeIsNotPlayedTime (ui/timeline_test.go): ported → TestTimelinePausedTimeIsNotPlayedTime (ui/timeline_more_test.go)
- TestTimelinePlacesRelativeToThePrevious (ui/timeline_test.go): ported → TestTimelinePlacesRelativeToThePrevious (ui/timeline_more_test.go)
- TestTimelinePlaysOnADefinitionThatGoesOn (ui/timeline_test.go): ported → TestTimelinePlaysOnADefinitionThatGoesOn (ui/timeline_more_test.go)
- TestTimelinePlaysOnceAtOnce (ui/timeline_test.go): regression fixed → TestTimelinePlaysOnceAtOnce (ui/timeline_more_test.go): a timeline whose tweens take no time never came to rest and asked for frames for ever
- TestTimelineRepeatForever (ui/timeline_test.go): renamed → TestTimelineRepeatForeverAndDelays (ui/timeline_test.go)
- TestTimelineRestartsWhenRunChanges (ui/timeline_test.go): renamed → TestTimelineRestart (ui/timeline_test.go), Run being Restart
- TestTimelineSeekAndProgressHoldThePlayhead (ui/timeline_test.go): renamed → TestTimelineSeekHoldsThePlayhead (ui/timeline_test.go)
- TestTimelineStartsReversedAtItsStart (ui/timeline_test.go): ported → TestTimelineStartsReversedAtItsStart (ui/timeline_more_test.go), a Run while reversed being Seek to the end and Reverse
- TestTimelineStartsWhereItIsAsked (ui/timeline_test.go): ported → TestTimelineStartsWhereItIsAsked (ui/timeline_more_test.go), the options' Seek and Progress being Seek and SeekProgress as it is made
- TestTimelineTimeAndProgress (ui/timeline_test.go): renamed → TestTimelineTimeProgressAndSettled (ui/timeline_test.go)
- TestTimelineWithoutTweensStops (ui/timeline_test.go): regression fixed → TestTimelineWithoutTweensStops (ui/timeline_more_test.go): a timeline with no tweens never came to rest (the same cause as TestTimelinePlaysOnceAtOnce)
- TestTimelinesOfTwoElements (ui/timeline_test.go): ported → TestTimelinesOfTwoElements (ui/timeline_more_test.go)
- TestInlineTransformMovesGlyphsAndInteraction (ui/transform_test.go): ported → TestInlineTransformMovesGlyphsAndInteraction (ui/transform_test.go), the posed element in the text's lines a Box around a Text (a Text inside a RichText is a run of its words: "Rich text composed of its elements", docs/rfc/porting.md); regression fixed → TestRichTextRunPose (ui/transform_test.go): a run of a RichText with a Pose, as the old test posed its inline text, painted its words, background and lines where the layout put them and took clicks there, not where its pose shows them
- TestNestedTransformsComposeAndReflect (ui/transform_test.go): ported → TestNestedTransformsComposeAndReflect (ui/transform_test.go)
- TestSingularTransformIsInvisibleAndDoesNotHit (ui/transform_test.go): regression fixed → TestSingularTransformIsInvisibleAndDoesNotHit (ui/transform_test.go): an element its pose collapses (Z at its Perspective or past it; a Pose's Scale of 0 is unset) took clicks at its layout box, and so did what is inside it; regression fixed → TestEdgeOnPoseDoesNotHit (ui/transform_test.go): the old test's Scaling(0, 1), a collapse along one axis, is an element turned edge-on in 1.0 (RotateY or RotateX of 90), which took clicks and had an inverse, the cosine of a quarter turn a rounding error from 0
- TestSkewAndPerspectiveTransforms (ui/transform_test.go): ported → TestSkewAndPerspectiveTransforms (ui/transform_test.go), on poseMatrix and BackfaceHidden (ui.RotationY, Perspective and the other 3D constructors are a Pose's fields: docs/ui/migration.md; their panics on invalid arguments went with them)
- TestTransformCaretAccessibilityAndAnchor (ui/transform_test.go): regression fixed → TestTransformCaretAccessibilityAndAnchor (ui/transform_test.go): a posed text input told input methods its caret, and assistive technology its bounds, where the layout put it, not where it shows
- TestTransformRenderingAndHitCoordinates (ui/transform_test.go): ported → TestTransformRenderingAndHitCoordinates (ui/transform_test.go)
- TestTransformUpdatesDamageAndTransitionGeometry (ui/transform_test.go): ported → TestTransformUpdatesDamageAndTransitionGeometry (ui/transform_test.go), the glide read from Bounds (1.0's Position transition shows the element on its way, LayoutBounds being where the layout put it)
- TestTransformedContainerTextSelection (ui/transform_test.go): regression fixed → TestTransformedContainerTextSelection (ui/transform_test.go): a posed Selectable container selected the words under the pointer's unposed point
- TestTransformedCustomCaretAndCapture (ui/transform_test.go): ported → TestTransformedCustomCaretAndCapture (ui/transform_test.go), the custom caret a TextClient's, which tells it in the window (Element.LocalToWindow)
- TestTransformedNativeDragPreviewHotspot (ui/transform_test.go): regression fixed → TestTransformedNativeDragPreviewHotspot (ui/transform_test.go): the picture of a posed element dragged out was cut at its layout box, its hotspot off the press
- TestTransformedNestedClips (ui/transform_test.go): ported → TestTransformedNestedClips (ui/transform_test.go)
- TestTransformedTextInputClientGeometry (ui/transform_test.go): regression fixed → TestTransformedTextInputClientGeometry (ui/transform_test.go): a posed TextInputClient's ranges, caret and character under a point were where the layout put it (the same fix as the caret's)
- TestTransformedViewStaysIdle (ui/transform_test.go): ported → TestTransformedViewStaysIdle (ui/transform_test.go)
- TestTransformsIn3D (ui/transform_test.go): ported → TestTransformsIn3D (ui/transform_test.go) (TestPoseTurnsIn3D in ui/motion_more_test.go has its front and back)
- TestTranslatePercent (ui/transform_test.go): ported → TestTranslatePercent (ui/transform_test.go); its check that Transform(t) replaced a TranslatePercent went with Element.Transform (a Pose: docs/ui/migration.md)
- TestTranslateZShowsAndHitsInPerspective (ui/transform_test.go): ported → TestTranslateZShowsAndHitsInPerspective (ui/transform_test.go)
- TestTranslationAlongZ (ui/transform_test.go): ported → TestTranslationAlongZ (ui/transform_test.go), on poseMatrix (TranslationZ and Translation3D are a Pose's Z: docs/ui/migration.md; an infinite Z shows nothing, where the constructor panicked)
- TestTurnFarFromTheOriginStaysInFront (ui/transform_test.go): ported → TestTurnFarFromTheOriginStaysInFront (ui/transform_test.go), on poseMatrix (its variant composed with ui.Translation3D went with it)
- TestTurningCardFarFromTheOriginShowsAndHits (ui/transform_test.go): ported → TestTurningCardFarFromTheOriginShowsAndHits (ui/transform_test.go)
- TestExitTransitionReleasesGroupLayer (ui/transition_layers_test.go): regression fixed → TestExitTransitionReleasesGroupLayer (ui/transition_layers_test.go): the layer image of an element that left stayed held by the spare scene until another frame painted
- TestTransitionAfterExits (ui/transition_motion_test.go): ported → TestTransitionAfterExits (ui/transition_presence_test.go)
- TestTransitionAfterExitsFocus (ui/transition_motion_test.go): regression fixed → TestTransitionAfterExitsFocus (ui/transition_presence_test.go): an element held back by AfterExits took the focus while unseen (AutoFocus) or never took the focus given it (Focus); it now takes it as it shows, unless the focus moved meanwhile, and comes in in the tick its siblings finish leaving
- TestTransitionBackFollowsNoLayoutTwice (ui/transition_motion_test.go): regression fixed → TestTransitionBackFollowsNoLayoutTwice (ui/transition_presence_test.go): an Enter played only the properties its Transition named; the element coming back a keyed row of a For, as a Show makes a new element rather than reviving the one leaving
- TestTransitionBlurWithoutMotion (ui/transition_motion_test.go): ported → TestTransitionBlurWithoutMotion (ui/transition_presence_test.go)
- TestTransitionChildExitDecidesAsItGoes (ui/transition_motion_test.go): regression fixed → TestTransitionChildExitDecidesAsItGoes (ui/transition_presence_test.go): a ChildExit of a zero Style, 1.0's way of not giving one, sent the children leaving nowhere (gone at once) rather than to their own Exit
- TestTransitionChildFollowsParentSize (ui/transition_motion_test.go): regression fixed → TestTransitionChildFollowsParentSize (ui/transition_presence_test.go): a Size track coming to rest left the node short of its size, so another track started (a stall and a slow tail), and a child with a Position transition slid after each of its parent's sizes rather than going with it
- TestTransitionDelaysChanges (ui/transition_motion_test.go): ported → TestTransitionDelaysChanges (ui/transition_more_test.go)
- TestTransitionEnterCollapsedFollowsTheLayout (ui/transition_motion_test.go): ported → TestTransitionEnterCollapsedFollowsTheLayout (ui/transition_presence_test.go)
- TestTransitionEnterFollowsTheLayout (ui/transition_motion_test.go): regression fixed → TestTransitionEnterFollowsTheLayout (ui/transition_presence_test.go): an Enter or an Exit played only the properties its Transition named (a Transition of Position came in faded and scaled at once)
- TestTransitionEntersAndExitsBlurred (ui/transition_motion_test.go): ported → TestTransitionEntersAndExitsBlurred (ui/transition_presence_test.go)
- TestTransitionEntersScaledAndTurned (ui/transition_motion_test.go): ported → TestTransitionEntersScaledAndTurned (ui/transition_presence_test.go)
- TestTransitionExitDelay (ui/transition_motion_test.go): ported → TestTransitionExitDelay (ui/transition_presence_test.go)
- TestTransitionExitsKeepSiblingOrder (ui/transition_motion_test.go): ported → TestTransitionExitsKeepSiblingOrder (ui/transition_presence_test.go)
- TestTransitionExitsOneFrameApartKeepOrder (ui/transition_motion_test.go): ported → TestTransitionExitsOneFrameApartKeepOrder (ui/transition_presence_test.go)
- TestTransitionMatchesElements (ui/transition_motion_test.go): ported → TestTransitionMatchesElements (ui/transition_presence_test.go)
- TestTransitionMotionPercent (ui/transition_motion_test.go): ported → TestTransitionMotionPercent (ui/transition_presence_test.go)
- TestTransitionSpringKeepsGoing (ui/transition_motion_test.go): ported → TestTransitionSpringKeepsGoing (ui/transition_more_test.go)
- TestTransitionWithoutMotionFades (ui/transition_motion_test.go): regression fixed → TestTransitionWithoutMotionFades (ui/transition_presence_test.go): with less motion, an Exit jumped to its pose and faded there rather than fading in place
- TestAttach (ui/transition_test.go): renamed → TestLayoutAttach (ui/layout_more_test.go)
- TestDuplicateKeys (ui/transition_test.go): renamed → TestKeyGivenTwice (ui/accessprops_test.go) and TestInspectorIssues (ui/inspector_test.go), a key given twice being logged and shown by the inspector rather than a panic (docs/rfc/porting.md)
- TestListDividers (ui/transition_test.go): ported → TestListDividers (ui/transition_more_test.go)
- TestPopoversFollowMovingAnchors (ui/transition_test.go): ported → TestPopoversFollowMovingAnchors (ui/transition_more_test.go)
- TestTransitionAnimatesOneAxis (ui/transition_test.go): ported → TestTransitionAnimatesOneAxis (ui/transition_more_test.go), a Transition naming no property resizing at once, as it animates neither Position nor Size unless named (docs/ui/migration.md, "Silent changes")
- TestTransitionEntersAndExits (ui/transition_test.go): regression fixed → TestTransitionEntersAndExits (ui/transition_more_test.go): a row of a For leaving with Collapse gave up its room at once
- TestTransitionEntersInListRows (ui/transition_test.go): regression fixed → TestTransitionEntersInListRows (ui/transition_list_test.go): every row a List made came in (its first frame's and those scrolled into view), the Enter of an element inside a row never did, and a row collapsing did not move the rows below
- TestTransitionExitKeepsItsSpans (ui/transition_test.go): ported → TestTransitionExitKeepsItsSpans (ui/transition_more_test.go)
- TestTransitionExitPinsMovingGhost (ui/transition_test.go): ported → TestTransitionExitPinsMovingGhost (ui/transition_more_test.go)
- TestTransitionExitTiming (ui/transition_test.go): ported → TestTransitionExitTiming (ui/transition_more_test.go)
- TestTransitionFadesColors (ui/transition_test.go): ported → TestTransitionFadesColors (ui/transition_more_test.go)
- TestTransitionFadesColorsInOklab (ui/transition_test.go): renamed → TestOklabMixesColors (ui/motion_more_test.go)
- TestTransitionFadesShadows (ui/transition_test.go): regression fixed → TestTransitionFadesShadows (ui/transition_more_test.go): a Shadow coming or going faded in place rather than growing from none
- TestTransitionFlipsWithItsAttachment (ui/transition_test.go): regression fixed → TestTransitionFlipsWithItsAttachment (ui/transition_presence_test.go): Motion.Flip had no counterpart (AttachedPlacement reaches a binding after the frame the Enter starts in); Transition.Flip mirrors an attached panel's Enter and Exit again
- TestTransitionHeightFollowsContentWhileWidthFollowsPane (ui/transition_test.go): ported → TestTransitionHeightFollowsContentWhileWidthFollowsPane (ui/transition_more_test.go)
- TestTransitionMovesElements (ui/transition_test.go): ported → TestTransitionMovesElements (ui/transition_more_test.go)
- TestTransitionMovesElementsInPopovers (ui/transition_test.go): ported → TestTransitionMovesElementsInPopovers (ui/transition_more_test.go)
- TestTransitionPinKeepsTextOpaque (ui/transition_test.go): regression fixed → TestTransitionPinKeepsTextOpaque (ui/opaque_test.go): text moving in a transition, by a translation alone, lost the subpixel glyphs it rests with on an opaque background, as all text did (Painter.pin)
- TestTransitionPinsSubtreeToRestingPixels (ui/transition_test.go): ported → TestTransitionPinsSubtreeToRestingPixels (ui/transition_more_test.go)
- TestTransitionResizesAList (ui/transition_test.go): ported → TestTransitionResizesAList (ui/transition_more_test.go)
- TestTransitionResizesAndLaysOutContent (ui/transition_test.go): renamed → TestSizeTransitionLaysOutOnTheWay (ui/transition_test.go)
- TestTransitionWithoutMotion (ui/transition_test.go): ported → TestTransitionWithoutMotion (ui/transition_more_test.go)
