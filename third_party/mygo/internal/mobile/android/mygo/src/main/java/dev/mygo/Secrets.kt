package dev.mygo

import android.app.Activity
import android.content.Context
import android.content.SharedPreferences
import android.hardware.biometrics.BiometricManager
import android.hardware.biometrics.BiometricPrompt
import android.os.Build
import android.os.CancellationSignal
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import android.util.Base64
import java.nio.ByteBuffer
import java.security.KeyFactory
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.MessageDigest
import java.security.PrivateKey
import java.security.spec.MGF1ParameterSpec
import java.security.spec.X509EncodedKeySpec
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean
import javax.crypto.AEADBadTagException
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.OAEPParameterSpec
import javax.crypto.spec.PSource
import javax.crypto.spec.SecretKeySpec

/**
 * Secrets, encrypted with an AES key of Android's keystore, which never
 * leaves it, and kept in the app's shared preferences.
 *
 * A secret of the user's presence is sealed instead for an RSA key of its
 * own in the keystore, which decrypts only once the user authenticated
 * (BiometricPrompt with the key's cipher): an AES key made for it encrypts
 * the secret, and the RSA key's public half, which needs no user, wraps
 * the AES key, so storing it asks no one. Its preference is "p1:" or "p2:"
 * (the presence; base64 has no colon), the RSA key's tag and a colon, and
 * the base64 of the wrapped key's length (2 bytes), the wrapped key, GCM's
 * IV and the sealed secret. Each Set makes a key of a new tag, and deletes
 * the one before only once the new secret is stored: a Set that fails
 * leaves the secret stored before as readable as it was. Making an RSA key
 * takes up to seconds on slow phones, so such a Set answers Pending and
 * makes it on a thread of its own, answering with SecretResult.
 */
object Secrets {
    private const val KEY = "mygo.secrets"

    // The codes of SecretGet's and SecretSet's replies.
    private const val CANCELED = 1L
    private const val INVALIDATED = 2L
    private const val UNSUPPORTED = 3L

    // OAEP with SHA-256, its MGF1 with SHA-1, as every keystore decrypts it.
    private const val RSA = "RSA/ECB/OAEPWithSHA-256AndMGF1Padding"
    private fun oaep() = OAEPParameterSpec("SHA-256", "MGF1", MGF1ParameterSpec.SHA1, PSource.PSpecified.DEFAULT)

    private fun keyStore() = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }

    /**
     * Where the prompt's callbacks run: not the UI thread, which may be
     * waiting for Go (a handler of an event the host waits for) while Go
     * waits for the answer.
     */
    private val prompts by lazy { Executors.newSingleThreadExecutor() }

    /**
     * Where a Set of the user's presence makes its RSA key, which takes
     * from a fraction of a second to seconds: not the UI thread. One at a
     * time, in the order they came.
     */
    private val keys by lazy { Executors.newSingleThreadExecutor() }

    private fun key(): SecretKey {
        val ks = keyStore()
        (ks.getEntry(KEY, null) as? KeyStore.SecretKeyEntry)?.let { return it.secretKey }
        val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        gen.init(
            KeyGenParameterSpec.Builder(KEY, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .build()
        )
        return gen.generateKey()
    }

    private fun prefs(c: Context) = c.getSharedPreferences(KEY, Context.MODE_PRIVATE)
    private fun name(service: String, account: String) = service + "\u0000" + account

    /** The presence a stored secret was sealed for, 0 for none. */
    internal fun presenceOf(stored: String): Long =
        if (stored.length > 3 && stored[0] == 'p' && stored[2] == ':') (stored[1] - '0').toLong() else 0L

    /** The tag of the key of a stored secret of the user's presence. */
    internal fun tagOf(stored: String): String = stored.substring(3, stored.indexOf(':', 3).coerceAtLeast(3))

    /** What follows the tag of a stored secret of the user's presence. */
    internal fun sealedOf(stored: String): String = stored.substring(stored.indexOf(':', 3) + 1)

    /** The preference of a secret of presence, sealed for the key of tag. */
    internal fun bound(presence: Long, tag: String, sealed: String): String = "p$presence:$tag:$sealed"

    /**
     * Stores value under name, or removes it (null), and once that is on
     * the disk deletes the key of the secret of the user's presence it
     * replaced, as dropKey does, which may fail: nothing names that key
     * any longer. False when the preference wasn't written, and nothing
     * was replaced: a commit that fails has changed the preferences in
     * memory all the same, so the one before is put back there. The write
     * is a commit: apply writes later, and a process that ended first
     * would come back to the preference before, whose key is gone.
     */
    @Synchronized
    internal fun replace(prefs: SharedPreferences, name: String, value: String?, dropKey: (String) -> Unit): Boolean {
        val old = prefs.getString(name, null)
        if (old == null && value == null) return true
        val edit = prefs.edit()
        if (value == null) edit.remove(name) else edit.putString(name, value)
        if (!edit.commit()) {
            // What the disk still has; this commit may fail too.
            prefs.edit().apply { if (old == null) remove(name) else putString(name, old) }.commit()
            return false
        }
        if (old != null && presenceOf(old) != 0L) runCatching { dropKey(old) }
        return true
    }

    /** The alias of the keystore's key of a secret of the user's presence, of tag. */
    private fun alias(name: String, tag: String): String =
        "$KEY." + MessageDigest.getInstance("SHA-256").digest(name.toByteArray()).joinToString("") { "%02x".format(it) } + "." + tag

    /** Who unlocks a secret's key: biometry, or (1) the passcode in its place. */
    private fun keyAuthenticators(presence: Long): Int =
        if (presence == 2L) KeyProperties.AUTH_BIOMETRIC_STRONG
        else KeyProperties.AUTH_BIOMETRIC_STRONG or KeyProperties.AUTH_DEVICE_CREDENTIAL

    /** The prompt's authenticators for a key's (keyAuthenticators). */
    private fun authenticators(presence: Long): Int =
        if (presence == 2L) BiometricManager.Authenticators.BIOMETRIC_STRONG
        else BiometricManager.Authenticators.BIOMETRIC_STRONG or BiometricManager.Authenticators.DEVICE_CREDENTIAL

    /** Deletes the key of a secret of the user's presence stored as stored. */
    private fun deleteKey(name: String, stored: String) {
        val ks = keyStore()
        val a = alias(name, tagOf(stored))
        if (ks.containsAlias(a)) ks.deleteEntry(a)
    }

    /**
     * Holds the lock of replace up to the prompt: a Set on the keys thread
     * can't delete the key between the preference read and the cipher
     * made with it.
     */
    @Synchronized
    fun get(c: Context, activity: Activity?, call: SecretGetCall): SecretGetReply {
        val r = SecretGetReply()
        val n = name(call.service, call.account)
        val stored = prefs(c).getString(n, null) ?: return r
        val presence = presenceOf(stored)
        if (presence != 0L) return getBound(c, activity, call, alias(n, tagOf(stored)), presence, sealedOf(stored), r)
        try {
            val data = Base64.decode(stored, Base64.NO_WRAP)
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, data, 0, 12))
            r.value = cipher.doFinal(data, 12, data.size - 12)
            r.found = true
        } catch (e: AEADBadTagException) {
            // Sealed for another key: restored from another device's backup.
            r.code = INVALIDATED
        } catch (e: Exception) {
            r.error = "mygo: keystore: ${e.message}"
        }
        return r
    }

    /** Asks the user, and answers with SecretResult once they did. */
    private fun getBound(
        c: Context, activity: Activity?, call: SecretGetCall, keyAlias: String, presence: Long, stored: String, r: SecretGetReply,
    ): SecretGetReply {
        if (Build.VERSION.SDK_INT < 30) {
            r.error = "mygo: keystore: a secret of the user's presence needs Android 11"
            r.code = UNSUPPORTED
            return r
        }
        val a = activity ?: run {
            r.error = "mygo: keystore: a secret of the user's presence is read with the app on screen"
            return r
        }
        val rsa = Cipher.getInstance(RSA)
        val data: ByteBuffer
        try {
            data = ByteBuffer.wrap(Base64.decode(stored, Base64.NO_WRAP))
            // Gone with the screen lock, or never here: a backup's.
            val key = keyStore().getKey(keyAlias, null) as? PrivateKey ?: run {
                r.code = INVALIDATED
                return r
            }
            rsa.init(Cipher.DECRYPT_MODE, key, oaep())
        } catch (e: KeyPermanentlyInvalidatedException) {
            r.code = INVALIDATED
            return r
        } catch (e: Exception) {
            r.error = "mygo: keystore: ${e.message}"
            return r
        }
        val answered = AtomicBoolean()
        fun answer(value: ByteArray, found: Boolean, error: String, code: Long) {
            if (answered.compareAndSet(false, true)) Go.send(Event.secretResult(call.req, value, found, error, code))
        }
        try {
            val title = call.prompt.ifEmpty { c.applicationInfo.loadLabel(c.packageManager).toString() }
            val b = BiometricPrompt.Builder(a).setTitle(title).setAllowedAuthenticators(authenticators(presence))
            if (presence == 2L) {
                b.setNegativeButton(c.getString(android.R.string.cancel), prompts) { _, _ -> answer(ByteArray(0), false, "", CANCELED) }
            }
            b.build().authenticate(BiometricPrompt.CryptoObject(rsa), CancellationSignal(), prompts, object : BiometricPrompt.AuthenticationCallback() {
                override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) {
                    try {
                        val wrapped = ByteArray(data.short.toInt()).also { data.get(it) }
                        val aes = SecretKeySpec(result.cryptoObject!!.cipher!!.doFinal(wrapped), "AES")
                        val iv = ByteArray(12).also { data.get(it) }
                        val gcm = Cipher.getInstance("AES/GCM/NoPadding")
                        gcm.init(Cipher.DECRYPT_MODE, aes, GCMParameterSpec(128, iv))
                        answer(gcm.doFinal(data.array(), data.position(), data.remaining()), true, "", 0)
                    } catch (e: Exception) {
                        answer(ByteArray(0), false, "mygo: keystore: ${e.message}", 0)
                    }
                }

                override fun onAuthenticationError(code: Int, msg: CharSequence) {
                    when (code) {
                        // The negative button answers itself.
                        BiometricPrompt.BIOMETRIC_ERROR_USER_CANCELED, BiometricPrompt.BIOMETRIC_ERROR_CANCELED,
                        BiometricPrompt.BIOMETRIC_ERROR_TIMEOUT ->
                            answer(ByteArray(0), false, "", CANCELED)
                        else -> answer(ByteArray(0), false, "mygo: keystore: $msg", 0)
                    }
                }
            })
        } catch (e: Exception) {
            // As without the USE_BIOMETRIC permission.
            r.error = "mygo: keystore: ${e.message}"
            return r
        }
        r.pending = true
        return r
    }

    fun set(c: Context, call: SecretSetCall): SecretSetReply {
        val r = SecretSetReply()
        val n = name(call.service, call.account)
        if (call.presence != 0L) {
            if (Build.VERSION.SDK_INT < 30) {
                r.error = "mygo: keystore: a secret of the user's presence needs Android 11"
                r.code = UNSUPPORTED
                return r
            }
            // Answered with SecretResult once its key is made.
            keys.execute {
                // Answered whatever happens: Go waits for it.
                val e = try {
                    setBound(c, call, n, SecretSetReply())
                } catch (t: Throwable) {
                    SecretSetReply(error = "mygo: keystore: $t")
                }
                Go.send(Event.secretResult(call.req, ByteArray(0), false, e.error, e.code))
            }
            r.pending = true
            return r
        }
        try {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.ENCRYPT_MODE, key())
            val data = cipher.iv + cipher.doFinal(call.value)
            if (!replace(prefs(c), n, Base64.encodeToString(data, Base64.NO_WRAP)) { deleteKey(n, it) }) {
                r.error = "mygo: keystore: cannot write the secret to the app's preferences"
            }
        } catch (e: Exception) {
            r.error = "mygo: keystore: ${e.message}"
        }
        return r
    }

    /** Stores a secret of the user's presence. Android 11, not the UI thread. */
    @androidx.annotation.RequiresApi(30)
    private fun setBound(c: Context, call: SecretSetCall, n: String, r: SecretSetReply): SecretSetReply {
        // What the key's generation would fail on, said as iOS and macOS do.
        val can = runCatching { (c.getSystemService(BiometricManager::class.java) ?: error("no BiometricManager")).canAuthenticate(authenticators(call.presence)) }
        if (can.exceptionOrNull() is SecurityException) {
            r.error = "mygo: keystore: a secret of the user's presence needs the USE_BIOMETRIC permission (android.permissions)"
            return r
        }
        if (can.getOrNull() != BiometricManager.BIOMETRIC_SUCCESS) {
            r.error = "mygo: keystore: the device can't confirm the user: " + when (can.getOrNull()) {
                BiometricManager.BIOMETRIC_ERROR_NONE_ENROLLED ->
                    if (call.presence == 2L) "no biometry is enrolled" else "no screen lock is set"
                BiometricManager.BIOMETRIC_ERROR_NO_HARDWARE -> "no biometric hardware"
                BiometricManager.BIOMETRIC_ERROR_HW_UNAVAILABLE -> "the biometric hardware is unavailable"
                null -> can.exceptionOrNull()?.message ?: "unknown"
                else -> "BiometricManager says ${can.getOrNull()}"
            }
            return r
        }
        val tag = java.lang.Long.toHexString(java.security.SecureRandom().nextLong())
        val keyAlias = alias(n, tag)
        try {
            val gen = KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_RSA, "AndroidKeyStore")
            gen.initialize(
                KeyGenParameterSpec.Builder(keyAlias, KeyProperties.PURPOSE_DECRYPT)
                    .setKeySize(2048)
                    .setDigests(KeyProperties.DIGEST_SHA256)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_RSA_OAEP)
                    .setUserAuthenticationRequired(true)
                    .setUserAuthenticationParameters(0, keyAuthenticators(call.presence))
                    .setInvalidatedByBiometricEnrollment(call.presence == 2L)
                    .build()
            )
            // A copy of the public key encrypts outside the keystore, which
            // would ask for the user.
            val publicKey = KeyFactory.getInstance("RSA").generatePublic(X509EncodedKeySpec(gen.generateKeyPair().public.encoded))
            val aes = KeyGenerator.getInstance("AES").apply { init(256) }.generateKey()
            val wrapped = Cipher.getInstance(RSA).apply { init(Cipher.ENCRYPT_MODE, publicKey, oaep()) }.doFinal(aes.encoded)
            val gcm = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, aes) }
            val sealed = gcm.doFinal(call.value)
            val data = ByteBuffer.allocate(2 + wrapped.size + gcm.iv.size + sealed.size)
                .putShort(wrapped.size.toShort()).put(wrapped).put(gcm.iv).put(sealed).array()
            if (!replace(prefs(c), n, bound(call.presence, tag, Base64.encodeToString(data, Base64.NO_WRAP))) { deleteKey(n, it) }) {
                throw IllegalStateException("cannot write the secret to the app's preferences")
            }
        } catch (e: Exception) {
            // As without a screen lock, or without biometry enrolled.
            runCatching { keyStore().let { if (it.containsAlias(keyAlias)) it.deleteEntry(keyAlias) } }
            r.error = "mygo: keystore: ${e.message}"
        }
        return r
    }

    fun delete(c: Context, call: SecretDeleteCall): SecretDeleteReply {
        val n = name(call.service, call.account)
        val r = SecretDeleteReply()
        if (!replace(prefs(c), n, null) { deleteKey(n, it) }) r.error = "mygo: keystore: cannot remove the secret from the app's preferences"
        return r
    }
}
