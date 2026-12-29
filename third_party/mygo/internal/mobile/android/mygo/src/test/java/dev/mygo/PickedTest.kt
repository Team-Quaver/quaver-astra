package dev.mygo

import org.junit.Assert.assertEquals
import org.junit.Test

class PickedTest {
    private val known = mapOf("txt" to "text/plain", "log" to "text/plain", "png" to "image/png")

    private fun types(extensions: List<String>, mimeTypes: List<String> = emptyList()) = pickTypes(extensions, mimeTypes, known::get)

    @Test fun typesOfExtensions() {
        assertEquals(emptyList<String>(), types(emptyList()))
        assertEquals(listOf("text/plain", "image/png"), types(listOf("TXT", "log", "png")))
        assertEquals(listOf("image/*", "text/plain"), types(listOf("txt"), listOf("image/*")))
    }

    @Test fun extensionAndroidDoesNotKnow() {
        assertEquals(listOf("*/*"), types(listOf("txt", "mydoc")))
        assertEquals(listOf("*/*"), types(listOf("mydoc"), listOf("image/*")))
    }

    @Test fun filesOfOneName() {
        assertEquals("photo (2).jpg", numberedName("photo.jpg", 2))
        assertEquals("notes.tar (3).gz", numberedName("notes.tar.gz", 3))
        assertEquals("Makefile (2)", numberedName("Makefile", 2))
        assertEquals(".profile (2)", numberedName(".profile", 2))
    }
}
