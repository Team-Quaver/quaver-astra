package dev.mygo

import org.junit.Assert.assertEquals
import org.junit.Test

class TextAroundTest {
    private val doc = "hello 😀 world"
    private val text = { a: Int, b: Int ->
        assert(a in 0..b && b <= doc.length) { "read $a to $b" }
        doc.substring(a, b)
    }

    // An input method asks for all the text with Int.MAX_VALUE, which
    // overflowed added to an offset: the range ran backwards.
    @Test fun allOfIt() {
        val max = Int.MAX_VALUE
        assertEquals(0, startBefore(5, max))
        assertEquals(doc.length, endAfter(5, max, doc.length))
        assertEquals(doc.length, endAfter(doc.length, max, doc.length))
        assertEquals(5, codePointUnitsBefore(5, max, text))
        assertEquals(doc.length - 5, codePointUnitsAfter(5, max, doc.length, text))
        assertEquals(doc.length, codePointUnitsBefore(doc.length, max, text))
        // More than half of Int.MAX_VALUE overflowed doubled.
        assertEquals(doc.length, codePointUnitsBefore(doc.length, max / 2 + 1, text))
        assertEquals(doc.length, codePointUnitsAfter(0, max / 2 + 1, doc.length, text))
    }

    @Test fun someOfIt() {
        assertEquals(3, startBefore(5, 2))
        assertEquals(7, endAfter(5, 2, doc.length))
        // The emoji is two units, one code point.
        val after = doc.indexOf(' ', 6)
        assertEquals(3, codePointUnitsBefore(after, 2, text))
        assertEquals(3, codePointUnitsAfter(5, 2, doc.length, text))
        assertEquals(0, codePointUnitsBefore(after, 0, text))
        assertEquals(0, codePointUnitsAfter(doc.length, 4, doc.length, text))
    }

    @Test fun negativeCountsAreNone() {
        assertEquals(5, startBefore(5, -1))
        assertEquals(5, endAfter(5, -1, doc.length))
        assertEquals(0, codePointUnitsBefore(5, -1, text))
        assertEquals(0, codePointUnitsAfter(5, -1, doc.length, text))
    }
}
