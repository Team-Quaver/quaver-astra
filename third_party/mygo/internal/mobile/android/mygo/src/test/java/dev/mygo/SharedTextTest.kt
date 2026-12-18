package dev.mygo

import org.junit.Assert.assertEquals
import org.junit.Test

class SharedTextTest {
    private val link = "https://example.org/post"
    private val other = "https://example.org/other"

    @Test fun fileBeforeTextAndLink() {
        val share = SharedText("  ", "content://provider/file")
        share.add(null, "file:///tmp/file")
        share.add(" caption ", "https://")
        share.add(null, link)
        assertEquals(listOf(" caption " to link), delivered(share))
    }

    @Test fun listAndClipRepresentTheSameShare() {
        val share = SharedText(arrayListOf("one", null, " ", StringBuilder("two")), null)
        share.add("one", "content://provider/file")
        share.add("three", null)
        assertEquals(listOf("one" to "", "two" to "", "three" to ""), delivered(share))
    }

    @Test fun linkStaysWithItsClipItem() {
        val share = SharedText(listOf("one", "two"), null)
        share.add("one", "content://provider/file")
        share.add("two", link)
        assertEquals(listOf("one" to "", "two" to link), delivered(share))
    }

    @Test fun linksAndCaption() {
        val share = SharedText("title", link)
        share.add("title", link)
        share.add(null, "HTTP://example.org/other")
        assertEquals(listOf("title" to link, "" to "HTTP://example.org/other"), delivered(share))
    }

    @Test fun linkRepeatedAsText() {
        val share = SharedText(link, link)
        share.add(link, link)
        assertEquals(listOf(link to link), delivered(share))
    }

    @Test fun matchingDataLinkComesBeforeClipLinks() {
        val share = SharedText(link, link)
        share.add(null, other)
        assertEquals(listOf(link to link, "" to other), delivered(share))
    }

    @Test fun matchingFirstClipLinkComesBeforeLaterLinks() {
        val share = SharedText(link, null)
        share.add(null, link)
        share.add(null, other)
        assertEquals(listOf(link to link, "" to other), delivered(share))
    }

    @Test fun laterLinkAlreadyInTextIsNotSentSeparately() {
        val text = " $link "
        val first = "https://example.org/one"
        val second = "https://example.org/two"
        val share = SharedText(text, other)
        share.add(null, first)
        share.add(text, link)
        share.add(null, other)
        share.add(null, second)
        assertEquals(listOf(text to other, "" to first, "" to second), delivered(share))
    }

    @Test fun linkInAnotherTextStaysWithItsClipItem() {
        val share = SharedText(listOf(link, "caption"), null)
        share.add("caption", link)
        share.add(link, other)
        assertEquals(listOf(link to other, "caption" to link), delivered(share))
    }

    @Test fun fileBeforeLinksWithoutText() {
        val share = SharedText(null, "content://provider/file")
        share.add(null, "file:///tmp/file")
        share.add(null, link)
        share.add(null, link)
        assertEquals(listOf("" to link), delivered(share))
    }

    @Test fun filesAlone() {
        val share = SharedText(null, "content://provider/file")
        share.add(null, "file:///tmp/file")
        assertEquals(emptyList<Pair<String, String>>(), delivered(share))
    }

    private fun delivered(share: SharedText) = buildList {
        share.send { text, link -> add(text to link) }
    }
}
