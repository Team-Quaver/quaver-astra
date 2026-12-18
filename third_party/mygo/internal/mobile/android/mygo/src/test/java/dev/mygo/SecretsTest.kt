package dev.mygo

import android.content.SharedPreferences
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SecretsTest {
    @Test fun preferenceOfAPresence() {
        val stored = Secrets.bound(2, "1f2e", "AAEC/w==")
        assertEquals("p2:1f2e:AAEC/w==", stored)
        assertEquals(2L, Secrets.presenceOf(stored))
        assertEquals("1f2e", Secrets.tagOf(stored))
        assertEquals("AAEC/w==", Secrets.sealedOf(stored))
        assertEquals(1L, Secrets.presenceOf(Secrets.bound(1, "a", "")))
    }

    @Test fun plainPreferenceHasNoPresence() {
        // Base64 of a plain secret: no colon, whatever its first letters.
        for (plain in listOf("p1AbCd==", "p2", "", "AAAA", "p1:")) assertEquals(plain, 0L, Secrets.presenceOf(plain))
    }

    @Test fun keyBeforeDeletedOnceCommitted() {
        val prefs = FakePrefs(mutableMapOf("k" to "p1:old:AAAA"))
        val dropped = mutableListOf<String>()
        assertTrue(Secrets.replace(prefs, "k", "p2:new:BBBB") { dropped += it })
        assertEquals("p2:new:BBBB", prefs.values["k"])
        assertEquals(listOf("p1:old:AAAA"), dropped)
    }

    @Test fun failedCommitKeepsKeyBefore() {
        val prefs = FakePrefs(mutableMapOf("k" to "p1:old:AAAA"), commits = false)
        val dropped = mutableListOf<String>()
        assertFalse(Secrets.replace(prefs, "k", "p2:new:BBBB") { dropped += it })
        assertEquals("p1:old:AAAA", prefs.values["k"])
        assertFalse(Secrets.replace(prefs, "k", null) { dropped += it })
        assertEquals("p1:old:AAAA", prefs.values["k"])
        assertFalse(Secrets.replace(prefs, "new", "p1:new:CCCC") { dropped += it })
        assertNull(prefs.values["new"])
        assertEquals(emptyList<String>(), dropped)
    }

    @Test fun keyDeletedBestEffort() {
        val prefs = FakePrefs(mutableMapOf("k" to "p1:old:AAAA"))
        assertTrue(Secrets.replace(prefs, "k", "plain") { throw IllegalStateException("keystore") })
        assertEquals("plain", prefs.values["k"])
    }

    @Test fun plainBeforeHasNoKey() {
        val prefs = FakePrefs(mutableMapOf("k" to "AAAA"))
        val dropped = mutableListOf<String>()
        assertTrue(Secrets.replace(prefs, "k", null) { dropped += it })
        assertNull(prefs.values["k"])
        assertEquals(emptyList<String>(), dropped)
    }

    /**
     * Preferences in memory, whose commit writes, or fails as a full disk:
     * as Android's, the memory changed all the same.
     */
    private class FakePrefs(val values: MutableMap<String, String>, val commits: Boolean = true) : SharedPreferences {
        override fun getString(key: String, defValue: String?): String? = values[key] ?: defValue
        override fun contains(key: String) = key in values
        override fun getAll(): Map<String, *> = values
        override fun getStringSet(key: String, defValues: Set<String>?) = defValues
        override fun getInt(key: String, defValue: Int) = defValue
        override fun getLong(key: String, defValue: Long) = defValue
        override fun getFloat(key: String, defValue: Float) = defValue
        override fun getBoolean(key: String, defValue: Boolean) = defValue
        override fun registerOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener) {}
        override fun unregisterOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener) {}

        override fun edit(): SharedPreferences.Editor = object : SharedPreferences.Editor {
            val puts = mutableMapOf<String, String?>()
            override fun putString(key: String, value: String?) = apply { puts[key] = value }
            override fun remove(key: String) = apply { puts[key] = null }
            override fun commit(): Boolean {
                for ((k, v) in puts) if (v == null) values.remove(k) else values[k] = v
                return commits
            }
            override fun apply() {
                commit()
            }
            override fun putStringSet(key: String, values: Set<String>?) = this
            override fun putInt(key: String, value: Int) = this
            override fun putLong(key: String, value: Long) = this
            override fun putFloat(key: String, value: Float) = this
            override fun putBoolean(key: String, value: Boolean) = this
            override fun clear() = this
        }
    }
}
