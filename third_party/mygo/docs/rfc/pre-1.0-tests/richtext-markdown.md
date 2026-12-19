# Pre-1.0 tests: rich text and Markdown

The tests of the rich text editor (ui/richtext: blocks, long paragraphs
laid out in chunks, the editor's pointer, keys, caret and scrolling,
paragraphs' metrics), of Markdown views (ui/markdown: link colors,
reveal, copying as Markdown, tasks, anchors) and of the review of lists
following their end and of nested rich text (ui/review_follow_test.go)
that the 1.0 rewrite deleted, and what became of each. Old files are at
53e31139c.

Recorded decisions applied: ui.RichText is composition-based, and
Markdown's `Revealed` is a method of the view it returns
(`ViewElement.Revealed`, docs/ui/markdown.md).

- TestBlockAccessible (ui/richtext/block_test.go): ported → TestBlockAccessible (ui/richtext/block_more_test.go)
- TestBlockCaretStepsOverTheAttachment (ui/richtext/block_test.go): regression fixed → TestBlockCaretStepsOverTheAttachment (ui/richtext/block_more_test.go): Return with the caret after a block's attachment moved the focus into its element
- TestBlockClippedToTheClip (ui/richtext/block_test.go): regression fixed → TestBlockClippedToTheClip, TestBlocksFollowTheClipScrolling, TestBlocksKeepTheirPlacesAfterAJump (ui/richtext/block_test.go): an editor as tall as its text in a scroll container made the elements of all its blocks (its List windowed by its own box only); the List now makes the rows MadeWhileShown marks, the blocks, only within a screen of what the clips around it show, as pre-1.0 built them by the painter's clip, keeping their heights by key
- TestBlockDeletesItsParagraph (ui/richtext/block_test.go): regression fixed → TestBlockDeletesItsParagraph (ui/richtext/block_more_test.go): an element deleting its own paragraph took the focus with it, the keys going nowhere
- TestBlockEscapeInAControl (ui/richtext/block_test.go): regression fixed → TestBlockEscapeInAControl (ui/richtext/block_more_test.go): a press in a block's element left the caret where it was, so Escape gave the text the keys with the caret elsewhere
- TestBlockEscapeOnAButton (ui/richtext/block_test.go): regression fixed → TestBlockEscapeOnAButton (ui/richtext/block_more_test.go): the same, from a button of the element
- TestBlockHeightFallback (ui/richtext/block_test.go): not ported: 1.0's editor measures a block's element as it places its row, in the frame that shows it, so no frame shows the paragraph before it is laid out for Attachment.Height to size; the sentence saying so is taken out of Attachment's documentation
- TestBlockKeptInTextOrder (ui/richtext/block_test.go): ported → TestBlockKeptInTextOrder (ui/richtext/block_more_test.go)
- TestBlockNotInTableRow (ui/richtext/block_test.go): ported → TestBlockNotInTableRow (ui/richtext/block_more_test.go)
- TestBlockOnKeyFirst (ui/richtext/block_test.go): ported → TestBlockOnKeyFirst (ui/richtext/block_more_test.go)
- TestBlockOnlyInView (ui/richtext/block_test.go): ported → TestBlockOnlyInView (ui/richtext/block_more_test.go)
- TestBlockPressDoesNotScroll (ui/richtext/block_test.go): ported → TestBlockPressDoesNotScroll (ui/richtext/block_more_test.go)
- TestBlockReturnWithASelection (ui/richtext/block_test.go): regression fixed → TestBlockReturnWithASelection (ui/richtext/block_more_test.go): Return over a selection moved the focus into the block's element rather than replace the selection
- TestBlockTabAndReturnAfterTheAttachment (ui/richtext/block_test.go): ported → TestBlockTabAndReturnAfterTheAttachment (ui/richtext/block_more_test.go)
- TestBlockUndo (ui/richtext/block_test.go): ported → TestBlockUndo (ui/richtext/block_more_test.go)
- TestBlockWheelGoesOn (ui/richtext/block_test.go): ported → TestBlockWheelGoesOn (ui/richtext/block_more_test.go)
- TestBlockWheelScrollsTheText (ui/richtext/block_test.go): ported → TestBlockWheelScrollsTheText (ui/richtext/block_more_test.go)
- TestChunkedAccessAndBoundsForRange (ui/richtext/chunk_test.go): ported → TestChunkedAccessAndBoundsForRange (ui/richtext/chunk_more_test.go)
- TestChunkedCaretAndPositionParity (ui/richtext/chunk_test.go): ported → TestChunkedCaretAndPositionParity (ui/richtext/chunk_more_test.go)
- TestChunkedFarScrollDownAndBackUp (ui/richtext/chunk_test.go): ported → TestChunkedFarScrollDownAndBackUp (ui/richtext/chunk_more_test.go)
- TestChunkedFirstLineIndentAndEdit (ui/richtext/chunk_test.go): ported → TestChunkedFirstLineIndentAndEdit (ui/richtext/chunk_more_test.go)
- TestChunkedIMEComposition (ui/richtext/chunk_test.go): renamed → TestChunkedComposition (ui/richtext/ime_test.go)
- TestChunkedLeftRightBackspaceDeleteAtEdge (ui/richtext/chunk_test.go): renamed → TestChunkedLeftRightBackspaceAtEdge (ui/richtext/chunk_test.go), Delete at the edge ported → TestChunkedSelectionPaintingAndBoundsAtEdge (ui/richtext/chunk_more_test.go)
- TestChunkedLiveResize (ui/richtext/chunk_test.go): ported → TestChunkedCaretAndPositionParity (ui/richtext/chunk_more_test.go), which resizes the window through several widths
- TestChunkedMixedCJKMultiWidthParity (ui/richtext/chunk_test.go): ported → TestChunkedCaretAndPositionParity (ui/richtext/chunk_more_test.go), its "mixed" text at several widths
- TestChunkedScrollbarStabilityWhileHeightsSettle (ui/richtext/chunk_test.go): ported → TestChunkedScrollbarStabilityWhileHeightsSettle (ui/richtext/chunk_more_test.go)
- TestChunkedSelectAllStaysBounded (ui/richtext/chunk_test.go): ported → TestChunkedSelectAllStaysBounded (ui/richtext/chunk_more_test.go)
- TestChunkedSelectionGesturesAndFindJump (ui/richtext/chunk_test.go): ported → TestChunkedSelectionGesturesAndFindJump (ui/richtext/chunk_more_test.go)
- TestChunkedSelectionPaintingAndBoundsAtEdge (ui/richtext/chunk_test.go): ported → TestChunkedSelectionPaintingAndBoundsAtEdge (ui/richtext/chunk_more_test.go)
- TestChunkedSelectionRectsAcrossEdges (ui/richtext/chunk_test.go): ported → TestChunkedCaretAndPositionParity (ui/richtext/chunk_more_test.go), whose sameAsWhole checks the selections across each chunk's edge, the rich text with emoji included
- TestChunkedSplitJoinAndUndo (ui/richtext/chunk_test.go): ported → TestChunkedSplitJoinAndUndo (ui/richtext/chunk_more_test.go)
- TestChunkedUnbreakableWordAndAttachments (ui/richtext/chunk_test.go): ported → TestChunkedUnbreakableWordAndAttachments (ui/richtext/chunk_more_test.go)
- TestChunkedUnsupportedParagraphsFallBackToWholeLayout (ui/richtext/chunk_test.go): regression fixed → TestChunkedUnsupportedParagraphsFallBackToWholeLayout (ui/richtext/chunk_more_test.go): a long paragraph written right to left was laid out in chunks, each taking its direction from its own first letter
- TestAttachmentLinkBounds (ui/richtext/editor_test.go): ported → TestAttachmentLinkBounds (ui/richtext/editor_more_test.go)
- TestHideMarker (ui/richtext/editor_test.go): ported → TestHideMarker (ui/richtext/editor_more_test.go)
- TestRichTextArrowsThroughTwoPlaces (ui/richtext/editor_test.go): regression fixed → TestRichTextArrowsThroughTwoPlaces (ui/richtext/editor_more_test.go): the editor dropped the padding of runs (EditorOptions.Spans and a run's own), so a padded code run had no room beside it and its edges no second place for the caret
- TestRichTextCaretShowsAtTheRight (ui/richtext/editor_test.go): ported → TestRichTextCaretShowsAtTheRight (ui/richtext/editor_more_test.go)
- TestRichTextCursor (ui/richtext/editor_test.go): ported → TestRichTextCursor (ui/richtext/editor_more_test.go)
- TestRichTextKeyboardMovesSelection (ui/richtext/editor_test.go): renamed → TestSetTextSelection (ui/richtext/ime_test.go)
- TestRichTextKeyboardSelectionForgetsColumn (ui/richtext/editor_test.go): ported → TestRichTextKeyboardSelectionForgetsColumn (ui/richtext/editor_more_test.go)
- TestRichTextLinkCanceledPress (ui/richtext/editor_test.go): ported → TestRichTextLinkCanceledPress (ui/richtext/editor_more_test.go)
- TestRichTextMenu (ui/richtext/editor_test.go): renamed → TestRichTextEditMenu (ui/richtext/command_test.go)
- TestRichTextTaskBoxOnly (ui/richtext/editor_test.go): ported → TestRichTextTaskBoxOnly (ui/richtext/editor_more_test.go)
- TestRichTextVerticalPastRoom (ui/richtext/editor_test.go): ported → TestRichTextVerticalPastRoom (ui/richtext/editor_more_test.go)
- TestScrollbarOnHover (ui/richtext/editor_test.go): ported → TestScrollbarOnHover (ui/richtext/editor_more_test.go)
- TestTallEditorInScroll (ui/richtext/editor_test.go): ported → TestTallEditorInScroll (ui/richtext/editor_more_test.go)
- TestTallEditorNewLook (ui/richtext/editor_test.go): ported → TestTallEditorNewLook (ui/richtext/editor_more_test.go)
- TestVisibleParagraphsPerEditor (ui/richtext/editor_test.go): ported → TestVisibleParagraphsPerEditor (ui/richtext/editor_more_test.go)
- TestPasteFromMarkdownView (ui/richtext/markdown_parse_test.go): ported → TestPasteFromMarkdownView (ui/richtext/markdown_view_paste_test.go)
- TestHeadingLineHeight (ui/richtext/metrics_test.go): ported → TestHeadingLineHeight (ui/richtext/paragraph_more_test.go)
- TestSpaceTakesAwayCodePadding (ui/richtext/metrics_test.go): renamed → TestSpaceAboveCode (ui/richtext/options_test.go)
- TestCaretRect (ui/richtext/paragraph_test.go): ported → TestCaretRect (ui/richtext/paragraph_more_test.go)
- TestCodeBlockSpaceOutside (ui/richtext/paragraph_test.go): renamed → TestSpaceMarginOutsideCode (ui/richtext/options_test.go)
- TestQuotationHeadingRoomInside (ui/richtext/paragraph_test.go): regression fixed → TestQuotationHeadingRoomInside (ui/richtext/paragraph_more_test.go): a heading starting a quotation left its margin between the paragraph before and the bar
- TestVisibleParagraphsBeforeEditor (ui/richtext/paragraph_test.go): ported → TestVisibleParagraphsBeforeEditor (ui/richtext/paragraph_more_test.go)
- TestVisibleParagraphsGutter (ui/richtext/paragraph_test.go): ported → TestVisibleParagraphsGutter (ui/richtext/paragraph_more_test.go), the gutter following the editor's TrackScroll, which reads as the last frame showed it
- TestALongStepUndoesAsARegion (ui/richtext/scroll_test.go): ported → TestALongStepUndoesAsARegion (ui/richtext/scroll_more_test.go)
- TestAMoveAcrossTheTopOfTheViewKeepsIt (ui/richtext/scroll_test.go): regression fixed → TestAMoveAcrossTheTopOfTheViewKeepsIt (ui/richtext/scroll_more_test.go): undoing a move of a paragraph across the top of the view moved what was in view by a paragraph, the paragraphs' ids not following their text and the caret's reveal letting go of the line the editor held
- TestScrollToParagraph (ui/richtext/scroll_test.go): regression fixed → TestScrollToParagraph (ui/richtext/scroll_more_test.go): ScrollToParagraph lined up a paragraph's row, its room above included, not its lines; ListElement.Reveal of a part above its row's top put the row's top at the top
- TestScrolledTextStaysInBox (ui/richtext/scroll_test.go): ported → TestScrolledTextStaysInBox (ui/richtext/scroll_more_test.go)
- TestWhatIsPutAtTheStartOfTheAnchor (ui/richtext/scroll_test.go): regression fixed → TestWhatIsPutAtTheStartOfTheAnchor (ui/richtext/scroll_more_test.go): a paragraph split at its start gave its id, and its row, to what came before it, and the paragraph left by deleting the one before it whole took that one's, so blocks were made again and the view jumped by a paragraph (also TestAParagraphKeepsItsRow)
- TestThemeChangeLaysOut (ui/richtext/theme_test.go): renamed → TestThemeChangeShows (ui/richtext/theme_test.go)
- TestViewCopyMentionEntity (ui/markdown/alerts_mentions_test.go): renamed → TestCopyMarkdownMentionEntity (ui/markdown/copy_test.go)
- TestViewCodeLinkStreaming (ui/markdown/codelink_test.go): ported → TestViewCodeLinkStreaming (ui/markdown/view_more_test.go)
- TestViewFrontmatterArrowRTL (ui/markdown/frontmatter_test.go): renamed → TestViewFrontmatterLooks (ui/markdown/frontmatter_test.go)
- TestLinkColorDraws (ui/markdown/linkcolor_test.go): regression fixed → TestLinkColorDraws (ui/markdown/linkcolor_test.go): a LinkColor reading a signal kept the colors it gave first, as the view asked it only as its source changed, untracked
- TestLinkColorFollows (ui/markdown/linkcolor_test.go): regression fixed → TestLinkColorFollows (ui/markdown/linkcolor_test.go): the same, with Resolve's links
- TestLinkColorNone (ui/markdown/linkcolor_test.go): ported → TestLinkColorNone (ui/markdown/linkcolor_test.go)
- TestRevealedBySentence (ui/markdown/revealed_test.go): ported → TestRevealedBySentence (ui/markdown/revealed_more_test.go)
- TestRevealedChat (ui/markdown/revealed_test.go): renamed → TestRevealed (ui/markdown/view_test.go)
- TestRevealedGrows (ui/markdown/revealed_test.go): ported → TestRevealedGrows (ui/markdown/revealed_more_test.go)
- TestRevealedOtherElement (ui/markdown/revealed_test.go): dropped: Revealed is a method of the view View and Stream return (ViewElement.Revealed, docs/ui/markdown.md), so no other element has one to ask
- TestRevealedWithoutFade (ui/markdown/revealed_test.go): ported → TestRevealedWithoutFade (ui/markdown/revealed_more_test.go)
- TestReviewByLineFramesForever (ui/markdown/review_view_test.go): ported → TestReviewByLineFramesForever (ui/markdown/review_more_test.go)
- TestReviewCopyMarkdownCodeChunk (ui/markdown/review_view_test.go): renamed → TestCopyMarkdownCodeChunk (ui/markdown/copy_test.go)
- TestReviewCopyMarkdownCodeTab (ui/markdown/review_view_test.go): renamed → TestCopyMarkdownCodeTab (ui/markdown/copy_test.go)
- TestReviewCopyMarkdownEndBeforeEmphasis (ui/markdown/review_view_test.go): renamed → TestCopyMarkdownEndBeforeEmphasis (ui/markdown/copy_test.go)
- TestReviewCopyMarkdownEndBeforeEmphasisDrag (ui/markdown/review_view_test.go): renamed → TestCopyMarkdownEndBeforeEmphasisDrag (ui/markdown/copy_test.go)
- TestReviewCopyMarkdownEntity (ui/markdown/review_view_test.go): renamed → TestCopyMarkdownEntity (ui/markdown/copy_test.go)
- TestReviewCopyMarkdownEscape (ui/markdown/review_view_test.go): renamed → TestCopyMarkdownEscape (ui/markdown/copy_test.go)
- TestReviewCopyMarkdownInsideCodeSpan (ui/markdown/review_view_test.go): renamed → TestCopyMarkdownInsideCodeSpan (ui/markdown/copy_test.go)
- TestReviewCopyMarkdownParagraphEnd (ui/markdown/review_view_test.go): renamed → TestCopyMarkdownParagraphEnd (ui/markdown/copy_test.go)
- TestReviewCopyMarkdownTableCell (ui/markdown/review_view_test.go): renamed → TestCopyMarkdownTableCell (ui/markdown/copy_test.go)
- TestReviewHeadingColorFollowsText (ui/markdown/review_view_test.go): ported → TestReviewHeadingColorFollowsText (ui/markdown/review_more_test.go)
- TestReviewSchemelessLinkOpens (ui/markdown/review_view_test.go): ported → TestReviewSchemelessLinkOpens (ui/markdown/review_more_test.go)
- TestReviewStaleParaAfterRefDefined (ui/markdown/review_view_test.go): ported → TestReviewStaleParaAfterRefDefined (ui/markdown/review_more_test.go)
- TestTaskClickReportsLineAndState (ui/markdown/task_test.go): ported → TestTaskClickReportsLineAndState (ui/markdown/task_more_test.go)
- TestTaskKeysToggle (ui/markdown/task_test.go): regression fixed → TestTaskKeysToggle (ui/markdown/task_more_test.go): Space on a task's check box lost it the focus, as the view took the app's edit for another document and made the box anew, and the next Tab started over
- TestTaskNameFollowsItsText (ui/markdown/task_test.go): ported → TestTaskNameFollowsItsText (ui/markdown/task_more_test.go)
- TestTasksWithoutOnTaskAreReadOnly (ui/markdown/task_test.go): regression fixed → TestTasksWithoutOnTaskAreReadOnly (ui/markdown/task_more_test.go): a view without OnTask had check boxes that are neither focusable nor read-only to assistive technology
- TestViewOnLinkSetsAnchor (ui/markdown/view_anchor_test.go): ported → TestViewOnLinkSetsAnchor (ui/markdown/view_more_test.go)
- TestFadeReplayed (ui/markdown/view_test.go): ported → TestFadeReplayed (ui/markdown/view_more_test.go)
- TestInlineCodeSizeWithoutTheme (ui/markdown/view_test.go): ported → TestInlineCodeSizeWithoutTheme (ui/markdown/view_more_test.go)
- TestLegacyCodeSizeStillSetsInlineSize (ui/markdown/view_test.go): ported → TestLegacyCodeSizeStillSetsInlineSize (ui/markdown/view_more_test.go)
- TestViewTableHeaderLinks (ui/markdown/view_test.go): ported → TestViewTableHeaderLinks (ui/markdown/view_more_test.go)
- TestListFollowGlideHugStreams (ui/review_follow_test.go): regression fixed → TestListFollowGlideHugStreams (ui/list_follow_more_test.go): a list as high as its rows stayed as high as their first estimates (also TestListAsHighAsItsRows)
- TestListFollowGlideKeepsRowsThatStay (ui/review_follow_test.go): regression fixed → TestListFollowGlideKeepsRowsThatStay (ui/list_follow_more_test.go): FollowAnimation glided only lists of one RowHeight, measured rows coming and growing with no glide, and glided no list its rows fit, nor down
- TestReviewFollowGlideOnShrink (ui/review_follow_test.go): ported → TestListFollowEndAsTheListGetsShorter (ui/list_follow_more_test.go)
- TestReviewFollowGlideOnWindowResize (ui/review_follow_test.go): ported → TestListFollowEndAsTheWindowGetsShorter (ui/list_follow_more_test.go)
- TestReviewFollowRemoveDuringGlide (ui/review_follow_test.go): ported → TestListFollowGlideLastRowRemoved (ui/list_follow_more_test.go)
- TestReviewFollowScrollDownDuringGlide (ui/review_follow_test.go): ported → TestListFollowGlideScrolledTowardTheEnd (ui/list_follow_more_test.go)
- TestReviewFollowShrinkDuringGlide (ui/review_follow_test.go): regression fixed → TestListFollowGlideLastRowShrinks (ui/list_follow_more_test.go): the last row shrinking back during a glide let the rows above it jump down, as the glide never went down
- TestReviewFollowStaticContainers (ui/review_follow_test.go): ported → TestListFollowGlideStaticContainers (ui/list_follow_more_test.go)
- TestReviewFollowStreamInvariants (ui/review_follow_test.go): ported → TestListFollowGlideStreams (ui/list_follow_more_test.go)
- TestReviewNestedInlineSpans (ui/review_follow_test.go): regression fixed → TestRichTextNested (ui/richtext_compose_test.go): a RichText inside a RichText showed none of its text, its runs outside any paragraph
- TestReviewSelectionGrowAndCopyData (ui/review_follow_test.go): ported → TestSelectableCopyDataAsTheTextsGrow (ui/textselect_test.go)
