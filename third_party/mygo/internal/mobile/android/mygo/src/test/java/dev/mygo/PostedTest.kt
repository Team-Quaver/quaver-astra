package dev.mygo

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PostedTest {
    private fun message(text: String, mainFrame: Boolean = true, app: Boolean = true) =
        (Posted.of(text, mainFrame, app) as? Posted.Message)?.text

    private fun result(text: String, mainFrame: Boolean = true) =
        (Posted.of(text, mainFrame, app = false) as? Posted.AsyncResult)?.let { Triple(it.req, it.result, it.error) }

    private fun body(text: String, mainFrame: Boolean = false, app: Boolean = true) =
        (Posted.of(text, mainFrame, app) as? Posted.Body)?.let { it.id to it.base64 }

    @Test fun runtimeMessagesOnlyFromTheMainFrame() {
        assertEquals("secret{\"t\":\"dom-ready\"}", message("secret{\"t\":\"dom-ready\"}", app = false))
        assertNull(message("secret{\"t\":\"dom-ready\"}", mainFrame = false))
    }

    @Test fun evalResultsOnlyFromTheMainFrame() {
        assertEquals(Triple(7L, "\"real\"", ""), result("\u0000r7v\"real\""))
        assertNull(result("\u0000r7v\"forged\"", mainFrame = false))
    }

    @Test fun evalErrors() {
        assertEquals(Triple(12L, "", "boom"), result("\u0000r12eboom"))
        assertEquals(Triple(12L, "", "Uncaught SyntaxError: x"), result("\u0000r12eSyntaxError: x"))
        assertEquals(Triple(3L, "", ""), result("\u0000r3e"))
        assertEquals(Triple(3L, "e", ""), result("\u0000r3ve"))
    }

    @Test fun malformedEvalResults() {
        assertNull(result("\u0000r"))
        assertNull(result("\u0000rv1"))
        assertNull(result("\u0000rxv1"))
        assertNull(result("\u0000r12"))
    }

    @Test fun bodiesOnlyFromTheAppsOrigins() {
        assertEquals("k1" to "aGk=", body("\u0000bk1:aGk="))
        assertNull(body("\u0000bk1:aGk=", mainFrame = true, app = false))
        assertNull(body("\u0000b:aGk="))
        assertNull(body("\u0000bk1"))
    }

    @Test fun unknownHostMessages() {
        assertNull(Posted.of("\u0000x1", mainFrame = true, app = true))
    }

    @Test fun appHosts() {
        val schemes = setOf("mygo", "app")
        assertTrue(Schemes.appHost("https", "mygo.localhost", schemes))
        assertTrue(Schemes.appHost("https", "files.app.localhost", schemes))
        assertFalse(Schemes.appHost("http", "mygo.localhost", schemes))
        assertFalse(Schemes.appHost("https", "other.localhost", schemes))
        assertFalse(Schemes.appHost("https", "notapp.localhost", schemes))
        assertFalse(Schemes.appHost("https", "mygo.localhost.example.com", schemes))
        assertFalse(Schemes.appHost(null, null, schemes))
    }

    @Test fun originRules() {
        assertEquals(
            setOf("https://mygo.localhost", "https://*.mygo.localhost", "https://b.a.localhost", "https://*.b.a.localhost"),
            Schemes.origins(setOf("mygo", "b.a", "my+app", "-x", "a..b", "")),
        )
        assertEquals(emptySet<String>(), Schemes.origins(emptySet()))
    }

    @Test fun bodyArrivingAfterItsRequest() {
        val waiting = Schemes.bodyOf("late")
        Schemes.putBody("late", "aGk=")
        assertEquals("aGk=", waiting.getNow(null))
        Schemes.putBody("early", "eW8=")
        assertEquals("eW8=", Schemes.bodyOf("early").getNow(null))
    }

    @Test fun bodiesThatNeverCameDoNotDropOneAwaited() {
        val waiting = Schemes.bodyOf("awaited")
        for (i in 0 until 80) Schemes.putBody("unclaimed$i", "")
        Schemes.putBody("awaited", "aGk=")
        assertEquals("aGk=", waiting.getNow(null))
    }
}
