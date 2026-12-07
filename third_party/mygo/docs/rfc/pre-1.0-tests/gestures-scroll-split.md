# Pre-1.0 tests: gestures, scrolling and split views

The tests of Draggable, pointers and fingers the system takes away, the
fingers elements hear, scroll views and bringing elements into view,
scroll bars and their axes, snapping, the wheel, zooming and pinching,
and split views and their limits that the 1.0 rewrite deleted, and what
became of each. Old files are at 53e31139c: ui/draggable_test.go,
ui/pointer_cancel_test.go, ui/scroll_test.go, ui/scrollbar_axes_test.go,
ui/scrollbars_test.go, ui/snap_test.go, ui/split_limits_test.go,
ui/split_second_test.go, ui/split_test.go, ui/touch_cancel_test.go,
ui/touch_test.go, ui/touches_test.go, ui/wheel_test.go and
ui/zoom_test.go.

Recorded decisions applied: scroll bars show only on hover or drag, as
main did; Context.Key went (porting.md), and with it what tested it.
HandleInput's InputScroll and InputZoom are OnScroll and OnPinch, and
Touches, the fingers down at each build, is OnTouch.

- TestDraggableBounds (ui/draggable_test.go): regression fixed → TestDraggableBounds (ui/draggable_more_test.go): an offset the app set past the bounds was not held within them
- TestDraggableCatchesItMoving (ui/draggable_test.go): ported → TestDraggableCatchesItMoving (ui/draggable_more_test.go)
- TestDraggableFollowsThePointer (ui/draggable_test.go): ported → TestDraggableFollowsThePointer (ui/draggable_more_test.go)
- TestDraggableGoesToRestInFramesThatOnlyPaint (ui/draggable_test.go): renamed → TestDraggableThrowsToASnap (ui/draggable_test.go)
- TestDraggableInATransformedParent (ui/draggable_test.go): ported → TestDraggableInATransformedParent (ui/draggable_more_test.go)
- TestDraggableThrowsToSnapPoints (ui/draggable_test.go): ported → TestDraggableThrowsToSnapPoints (ui/draggable_more_test.go)
- TestDraggableWithAPose (ui/draggable_test.go): ported → TestDraggableWithAPose (ui/draggable_more_test.go)
- TestDraggableWithoutMotion (ui/draggable_test.go): ported → TestDraggableWithoutMotion (ui/draggable_more_test.go)
- TestFlingVelocity (ui/draggable_test.go): ported → TestFlingVelocity (ui/draggable_more_test.go)
- TestDragCanceledOnBlur (ui/pointer_cancel_test.go): regression fixed → TestDragCanceledOnBlur (ui/pointer_cancel_test.go): the window losing the keyboard left a list's reorder dragging
- TestPointerCancelClicksNothing (ui/pointer_cancel_test.go): ported → TestPointerCancelClicksNothing (ui/pointer_cancel_test.go)
- TestPointerCancelDraggableGoesBack (ui/pointer_cancel_test.go): ported → TestPointerCancelDraggableGoesBack (ui/pointer_cancel_test.go)
- TestPointerCancelDropsNothing (ui/pointer_cancel_test.go): ported → TestPointerCancelDropsNothing (ui/pointer_cancel_test.go)
- TestPointerCancelEndsNoDrag (ui/pointer_cancel_test.go): ported → TestPointerCancelEndsNoDrag (ui/pointer_cancel_test.go)
- TestPointerCancelOnBlur (ui/pointer_cancel_test.go): regression fixed → TestPointerCancelOnBlur (ui/pointer_cancel_test.go): the window losing the keyboard kept the press, which a stray release then clicked
- TestPointerCancelReachesHandleInput (ui/pointer_cancel_test.go): regression fixed → TestPointerCancelReachesHandleInput (ui/pointer_cancel_test.go): a cancel told button 0 whatever was pressed, and observers saw none
- TestScrollbarDragCanceledOnBlur (ui/pointer_cancel_test.go): regression fixed → TestScrollbarDragCanceledOnBlur (ui/pointer_cancel_test.go): a scroll bar's thumb went on following the pointer after the window lost the keyboard
- TestScrollIntoView (ui/scroll_test.go): ported → TestScrollIntoView (ui/scroll_test.go)
- TestScrollIntoViewAlign (ui/scroll_test.go): regression fixed → TestScrollIntoViewAlign (ui/scroll_test.go): right to left, Start and End sideways lined the box up at the wrong sides
- TestScrollIntoViewNested (ui/scroll_test.go): ported → TestScrollIntoViewNested (ui/scroll_test.go)
- TestScrollIntoViewOptionsPanic (ui/scroll_test.go): regression fixed → TestScrollIntoViewOptionsPanic (ui/scroll_test.go): a negative duration did not panic as it was given (its "two options" case is gone with the variadic options, ScrollIntoView taking one value, and its "alignment" one with style.Align, whose values out of range act as Start)
- TestScrollIntoViewSmooth (ui/scroll_test.go): regression fixed → TestScrollIntoViewSmooth (ui/scroll_test.go): a wheel's notch did not take over from the glide
- TestScrollIntoViewSmoothList (ui/scroll_test.go): regression fixed → TestScrollIntoViewSmoothList (ui/scroll_test.go): in a List it ignored Align and Animation, and stopped at the list
- TestScrollIntoViewSmoothNested (ui/scroll_test.go): ported → TestScrollIntoViewSmoothNested (ui/scroll_test.go)
- TestScrollIntoViewSmoothSideways (ui/scroll_test.go): ported → TestScrollIntoViewSmoothSideways (ui/scroll_test.go)
- TestScrollIntoViewSmoothSnaps (ui/scroll_test.go): ported → TestScrollIntoViewSmoothSnaps (ui/scroll_test.go), to the place 1.0 lines up in a container that snaps, in place of the alignment ("Snapping what comes into view", docs/rfc/porting.md)
- TestTabScrollsTheFocusIntoView (ui/scroll_test.go): ported → TestTabScrollsTheFocusIntoView (ui/scroll_test.go)
- TestTrackScroll (ui/scroll_test.go): ported → TestTrackScroll (ui/scroll_test.go)
- TestTrackScrollFollowsTheEnd (ui/scroll_test.go): ported → TestTrackScrollFollowsTheEnd (ui/scroll_test.go), the view's follow written as a Watch of MaxY
- TestTrackScrollList (ui/scroll_test.go): ported → TestTrackScrollList (ui/scroll_test.go)
- TestTrackScrollPerPage (ui/scroll_test.go): renamed → TestTrackScrollRestores (ui/scrollstate_test.go)
- TestTrackScrollSettles (ui/scroll_test.go): ported → TestTrackScrollSettles (ui/scroll_test.go)
- TestScrollbarAxes (ui/scrollbar_axes_test.go): regression fixed → TestScrollbarAxes (ui/scrollbars_test.go): the bar shown grew into the corner of the one ScrollbarAxes hid
- TestScrollbarAxesCancelBeforePainting (ui/scrollbar_axes_test.go): ported → TestScrollbarAxesCancelBeforePainting (ui/scrollbars_test.go)
- TestScrollbarAxesDuringDrag (ui/scrollbar_axes_test.go): regression fixed → TestScrollbarAxesDuringDrag (ui/scrollbars_test.go): the bar hidden under a still pointer kept the arrow, not the content's cursor
- TestScrollbarAxesOverrides (ui/scrollbar_axes_test.go): ported → TestScrollbarAxesOverrides (ui/scrollbars_test.go)
- TestTableScrollbarAxes (ui/scrollbar_axes_test.go): regression fixed → TestTableScrollbarAxes (ui/scrollbars_test.go): a Table's ScrollbarAxes reached its own node, not its rows, and did nothing
- TestScrollbarInCachedLayer (ui/scrollbars_test.go): ported → TestScrollbarInCachedLayer (ui/scrollbars_test.go)
- TestScrollbarsFinalFluentValueKeepsVisibleThumbDrag (ui/scrollbars_test.go): ported → TestScrollbarsFinalFluentValueKeepsVisibleThumbDrag (ui/scrollbars_test.go)
- TestScrollbarsHiddenCancelsActiveDragWithoutContentClick (ui/scrollbars_test.go): regression fixed → TestScrollbarsHiddenCancelsActiveDragWithoutContentClick (ui/scrollbars_test.go): bars hidden during a thumb's drag left the pointer the arrow
- TestScrollbarsHiddenListKeepsAccessibleRowScrolling (ui/scrollbars_test.go): ported → TestScrollbarsHiddenListKeepsAccessibleRowScrolling (ui/scrollbars_test.go)
- TestScrollbarsHiddenPreservesKeyboardAndAccessibilityReveal (ui/scrollbars_test.go): ported → TestScrollbarsHiddenPreservesKeyboardAndAccessibilityReveal (ui/scrollbars_test.go)
- TestScrollbarsHiddenPreservesScrollingAndContentInput (ui/scrollbars_test.go): ported → TestScrollbarsHiddenPreservesScrollingAndContentInput (ui/scrollbars_test.go)
- TestScrollbarsPolicyChangesOnlyIndicatorPixels (ui/scrollbars_test.go): ported → TestScrollbarsPolicyChangesOnlyIndicatorPixels (ui/scrollbars_test.go)
- TestScrollbarsPolicyDoesNotInheritAndDoesNotHideNeighbor (ui/scrollbars_test.go): ported → TestScrollbarsPolicyDoesNotInheritAndDoesNotHideNeighbor (ui/scrollbars_test.go)
- TestScrollbarsPolicyResetsByOmissionWithoutRelayout (ui/scrollbars_test.go): ported → TestScrollbarsPolicyResetsByOmissionWithoutRelayout (ui/scrollbars_test.go), shown again by a signal, components running once
- TestTableScrollbars (ui/scrollbars_test.go): regression fixed → TestTableScrollbars (ui/scrollbars_test.go): a Table's Scrollbars and KeepScrollbars reached its own node, not its rows
- TestSnapWheelAndKeysGoToNext (ui/snap_test.go): renamed → TestSnapWheelGoesToNext and TestSnapKeysGoToNext (ui/snap_test.go)
- TestSplitLimitsAllocs (ui/split_limits_test.go): ported → TestSplitLimitsAllocs (ui/split_more_test.go)
- TestSplitLimitsConflict (ui/split_limits_test.go): regression fixed → TestSplitLimitsConflict (ui/split_more_test.go): a Split's panes were sized by flex styles, which lost what SplitLimits says where limits and the room conflict (a minimum over its maximum, minimums over the room, room past both maximums)
- TestSplitLimitsDrag (ui/split_limits_test.go): regression fixed → TestSplitLimitsDrag (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitLimitsKeys (ui/split_limits_test.go): ported → TestSplitLimitsKeys (ui/split_more_test.go)
- TestSplitLimitsPercent (ui/split_limits_test.go): regression fixed → TestSplitLimitsPercent (ui/split_more_test.go): a Split's panes were sized by flex styles, which lost what SplitLimits says where limits and the room conflict (a percent split past first's maximum left the room empty; second's minimum did not hold)
- TestSplitLimitsReset (ui/split_limits_test.go): regression fixed → TestSplitLimitsReset (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitLimitsResize (ui/split_limits_test.go): regression fixed → TestSplitLimitsResize (ui/split_more_test.go): a Split's panes were sized by flex styles, which lost what SplitLimits says where limits and the room conflict (with SecondMax, first did not give way to second's minimum and the panes overflowed)
- TestSplitLimitsSecond (ui/split_limits_test.go): regression fixed → TestSplitLimitsSecond (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitLimitsSecondMax (ui/split_limits_test.go): regression fixed → TestSplitLimitsSecondMax (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitLimitsSecondPastMaximums (ui/split_limits_test.go): regression fixed → TestSplitLimitsSecondPastMaximums (ui/split_more_test.go): a Split's panes were sized by flex styles, which lost what SplitLimits says where limits and the room conflict (Second past both maximums: second short of its maximum)
- TestSplitLimitsSecondUnderMinimums (ui/split_limits_test.go): regression fixed → TestSplitLimitsSecondUnderMinimums (ui/split_more_test.go): a Split's panes were sized by flex styles, which lost what SplitLimits says where limits and the room conflict (Second under both minimums: first under its minimum, the divider told at the wrong place)
- TestSplitLimitsThroughTheFacade (ui/split_limits_test.go): regression fixed → TestSplitLimitsThroughTheFacade (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it; limits set and taken away by an Effect, components running once
- TestSplitLimitsVerticalDrag (ui/split_limits_test.go): regression fixed → TestSplitLimitsVerticalDrag (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitSecond (ui/split_second_test.go): regression fixed → TestSplitSecond (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitSecondGap (ui/split_second_test.go): regression fixed → TestSplitSecondGap (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitSecondKeepsOvershoot (ui/split_second_test.go): regression fixed → TestSplitSecondKeepsOvershoot (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitSecondPercent (ui/split_second_test.go): regression fixed → TestSplitSecondPercent (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitSecondReset (ui/split_second_test.go): regression fixed → TestSplitSecondReset (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitSecondShrinks (ui/split_second_test.go): regression fixed → TestSplitSecondShrinks (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitSecondSideways (ui/split_second_test.go): regression fixed → TestSplitSecondSideways (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitSecondThroughTheFacade (ui/split_second_test.go): regression fixed → TestSplitSecondThroughTheFacade (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitSecondVertical (ui/split_second_test.go): regression fixed → TestSplitSecondVertical (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it
- TestSplitGap (ui/split_test.go): regression fixed → TestSplitGap (ui/split_more_test.go): a Split's handle took its place only a frame after the split was laid out, so a press missed it (no resize cursor or accent over the gap)
- TestSplitGapDynamic (ui/split_test.go): ported → TestSplitGapDynamic (ui/split_more_test.go), the gap set by an Effect; its last step, omitting SplitGap to get the line back, has no 1.0 form (components run once, and Gap has no unset)
- TestSplitGapSamePassAndKey (ui/split_test.go): ported → TestSplitGapSamePassAndKey (ui/split_more_test.go); its Context.Key panic dropped: Context.Key went (porting.md, "Context.Key went: Element.Key ... names an element for automation")
- TestSplitGapZeroAndPercent (ui/split_test.go): regression fixed → TestSplitGapZeroAndPercent and TestSplitGapZeroAccessBounds (ui/split_more_test.go): Gap(0) showed no accent line on hover or drag, and its divider was 0 DIPs wide for assistive technology; its clipped/off-screen divider checks not ported, see Seen elsewhere
- TestBackGestureCommits (ui/touch_cancel_test.go): ported → TestBackGestureCommits (ui/touch_cancel_test.go)
- TestFingerShowsNoHoverBars (ui/touch_cancel_test.go): regression fixed → TestFingerShowsNoHoverBars (ui/touch_cancel_test.go): where fingers are, a mouse over a scroll container showed no bars
- TestPullToRefreshGoesWithIt (ui/touch_cancel_test.go): ported → TestPullToRefreshGoesWithIt (ui/touch_cancel_test.go), the other container put in place by Show
- TestTapCatchingBounceLetsItGo (ui/touch_cancel_test.go): ported → TestTapCatchingBounceLetsItGo (ui/touch_cancel_test.go)
- TestTouchCancelLongPressesNothing (ui/touch_cancel_test.go): ported → TestTouchCancelLongPressesNothing (ui/touch_cancel_test.go)
- TestTouchCancelRefreshesNothing (ui/touch_cancel_test.go): ported → TestTouchCancelRefreshesNothing (ui/touch_cancel_test.go)
- TestTouchCancelStaysOnPage (ui/touch_cancel_test.go): renamed → TestRouterSwipeCanceled (ui/router_swipe_test.go)
- TestTouchCancelThrowsNothing (ui/touch_cancel_test.go): ported → TestTouchCancelThrowsNothing (ui/touch_cancel_test.go)
- TestTouchStretch (ui/touch_cancel_test.go): renamed → TestTouchStretches (ui/touch_test.go)
- TestKeyboardRevealsFocus (ui/touch_test.go): regression fixed → TestKeyboardRevealsFocus (ui/touch_more_test.go): the keyboard coming up left the focused input under it, scrolling into view counting what a container has under the bottom inset as in view
- TestScrollUnderBottomInset (ui/touch_test.go): ported → TestScrollUnderBottomInset (ui/touch_more_test.go)
- TestTouchDraggableAroundClickable (ui/touch_test.go): regression fixed → TestTouchDraggableAroundClickable (ui/touch_more_test.go): a finger did not drag a Draggable around what takes presses inside it
- TestTouchDraggableAxisInScroll (ui/touch_test.go): ported → TestTouchDraggableAxisInScroll (ui/touch_more_test.go)
- TestTouchEdgeSwipeNowhere (ui/touch_test.go): renamed → TestRouterSwipeNowhere (ui/router_swipe_test.go)
- TestTouchEditMenuGoes (ui/touch_test.go): ported → TestTouchEditMenuGoes (ui/touch_more_test.go), the input holding text (1.0 offers no command over an empty input with nothing to paste, as the system's menus), its going by Show
- TestTouchEditMenuGoesWithDialog (ui/touch_test.go): ported → TestTouchEditMenuGoesWithDialog (ui/touch_more_test.go), the input holding text, as above
- TestTouchFlingSurvivesFrameTooSoon (ui/touch_test.go): ported → TestTouchFlingSurvivesFrameTooSoon (ui/touch_more_test.go)
- TestTouchPansAfterCatchingFling (ui/touch_test.go): ported → TestTouchPansAfterCatchingFling (ui/touch_more_test.go)
- TestTouchesContact (ui/touches_test.go): regression fixed → TestTouchesContact and TestTouchesScaled (ui/touches_test.go): on a scaled element, OnTouch told the finger's place and contact in window DIPs, not the element's units (the zoomed part held)
- TestTouchesDisabled (ui/touches_test.go): ported → TestTouchesDisabled (ui/touches_test.go), OnTouch
- TestTouchesFiveFingerTap (ui/touches_test.go): ported → TestTouchesFiveFingerTap (ui/touches_test.go), OnTouch
- TestTouchesTapBetweenBuilds (ui/touches_test.go): ported → TestTouchesTapBetweenBuilds (ui/touches_test.go): OnTouch hears each finger as it comes, components running once, so no build comes between; checks the order heard, the platform's ID given again
- TestTouchesUnasked (ui/touches_test.go): ported → TestTouchesUnasked (ui/touches_test.go)
- TestPointerScrollConsumed (ui/wheel_test.go): ported → TestPointerScrollConsumed (ui/wheel_more_test.go)
- TestPointerScrollSwipe (ui/wheel_test.go): regression fixed → TestPointerScrollSwipe (ui/wheel_more_test.go): a touchpad's swipe over what scrolled down with it was reported taken, so it never went back
- TestWheelGlides (ui/wheel_test.go): regression fixed → TestWheelGlides and TestPointerRestingOverScrollAsksNoFrames (ui/wheel_more_test.go): a pointer resting over a scroll container's content that takes no hover asked for a frame every frame (TestWheelNotchGlides in ui/wheel_test.go checks the glide too)
- TestWheelInnerAtEnd (ui/wheel_test.go): ported → TestWheelInnerAtEnd (ui/wheel_more_test.go)
- TestWheelListScrollTakesOver (ui/wheel_test.go): ported → TestWheelListScrollTakesOver (ui/wheel_more_test.go)
- TestWheelMomentumReachesInput (ui/wheel_test.go): ported → TestWheelMomentumReachesInput (ui/wheel_more_test.go), HandleInput's InputScroll as OnScroll
- TestWheelReducedMotion (ui/wheel_test.go): ported → TestWheelReducedMotion (ui/wheel_more_test.go)
- TestWheelRevealTakesOver (ui/wheel_test.go): regression fixed → TestWheelRevealTakesOver (ui/wheel_more_test.go): ScrollIntoView, or ScrollTo, while a wheel's notches glided was carried on past by the glide
- TestWheelReverseAtEnd (ui/wheel_test.go): ported → TestWheelReverseAtEnd (ui/wheel_more_test.go)
- TestChartZoomsAndPans (ui/zoom_test.go): ported → TestChartZoomsAndPans (ui/zoom_more_test.go), with OnScroll and OnPinch
- TestScrollHandlerAroundContainer (ui/zoom_test.go): regression fixed → TestScrollHandlerAroundContainer (ui/zoom_more_test.go): a handler around a scroll container never heard the wheel, which the container took first
- TestScrollPassesToOuterHandler (ui/zoom_test.go): ported → TestScrollPassesToOuterHandler (ui/zoom_more_test.go)
- TestZoomLeftToContainer (ui/zoom_test.go): regression fixed → TestZoomLeftToContainer (ui/zoom_more_test.go): a pinch of scale 1 that turned nothing came to OnPinch
- TestZoomPassesToOuterHandler (ui/zoom_test.go): ported → TestZoomPassesToOuterHandler (ui/zoom_more_test.go), an inner element hearing no pinches for a handler leaving them: OnPinch takes every pinch it hears
