package dev.mygo

// An input method counts the text around the selection in Ints, and asks
// for all of it with Int.MAX_VALUE: WeType's swipe up from backspace to
// clear deletes that many code points. Added to an offset, the count
// overflows to a negative Int and the range runs backwards, so these work
// in Longs and clamp to the document's ends.

/** Where the n UTF-16 units before a start, not before the document's start. */
internal fun startBefore(a: Int, n: Int): Int = maxOf(0L, a.toLong() - maxOf(0, n)).toInt()

/** Where the n UTF-16 units after b end, not past the document's length. */
internal fun endAfter(b: Int, n: Int, length: Int): Int = minOf(length.toLong(), b.toLong() + maxOf(0, n)).toInt()

/**
 * The UTF-16 units the n code points before a take, which text(from, to)
 * reads the document for.
 */
internal fun codePointUnitsBefore(a: Int, n: Int, text: (Int, Int) -> String): Int {
    if (n <= 0 || a <= 0) return 0
    // A code point is one unit or two: as many as there are units takes
    // them all, with nothing to read.
    if (n >= a) return a
    val head = text(maxOf(0L, a - 2L * n).toInt(), a)
    return head.length - head.offsetByCodePoints(head.length, -minOf(n, head.codePointCount(0, head.length)))
}

/** The UTF-16 units the n code points after b take, of a document of length units. */
internal fun codePointUnitsAfter(b: Int, n: Int, length: Int, text: (Int, Int) -> String): Int {
    if (n <= 0 || b >= length) return 0
    if (n >= length - b) return length - b
    val tail = text(b, minOf(length.toLong(), b + 2L * n).toInt())
    return tail.offsetByCodePoints(0, minOf(n, tail.codePointCount(0, tail.length)))
}
