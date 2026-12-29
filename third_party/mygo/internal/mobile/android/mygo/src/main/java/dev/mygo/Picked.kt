package dev.mygo

/**
 * The MIME types the system's picker offers for a dialog's extensions and
 * types: every file when Android knows no type for one of the extensions, as
 * an app's own, whose files the picker would not let the user choose.
 */
internal fun pickTypes(extensions: List<String>, mimeTypes: List<String>, typeOf: (String) -> String?): List<String> {
    val types = LinkedHashSet(mimeTypes)
    for (e in extensions) types.add(typeOf(e.lowercase()) ?: return listOf("*/*"))
    return types.toList()
}

/** The name of the nth file called name, which keeps its extension: "a (2).txt". */
internal fun numberedName(name: String, n: Int): String {
    val dot = name.lastIndexOf('.')
    return if (dot > 0) "${name.substring(0, dot)} ($n)${name.substring(dot)}" else "$name ($n)"
}
