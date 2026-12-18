package dev.mygo

import java.net.URI
import java.net.URISyntaxException

// Android can repeat EXTRA_TEXT and data in ClipData. Keep the order in
// which each distinct value first appeared in this intent.
internal class SharedText(extra: Any?, data: String?) {
    private val texts = linkedMapOf<String, String?>()
    private val links = linkedSetOf<String>()

    init {
        if (extra is List<*>) {
            for (item in extra) add(item as? CharSequence, null)
        }
        add(extra as? CharSequence, data)
    }

    fun add(text: CharSequence?, uri: String?) {
        val link = webLink(uri)
        if (link != null) links.add(link)
        val value = text?.toString() ?: return
        if (value.isNotBlank() && texts[value] == null) texts[value] = link
    }

    private fun webLink(raw: String?): String? {
        if (raw == null) return null
        val uri = try {
            URI(raw)
        } catch (_: URISyntaxException) {
            return null
        }
        if (!uri.scheme.equals("https", true) && !uri.scheme.equals("http", true)) return null
        return raw.takeUnless { uri.host.isNullOrEmpty() }
    }

    fun send(emit: (String, String) -> Unit) {
        for ((text, paired) in texts) {
            val link = if (texts.size == 1) links.firstOrNull() else paired
            emit(text, link.orEmpty())
            if (link != null) links.remove(link)
            links.remove(text.trim())
        }
        for (link in links) emit("", link)
    }
}
