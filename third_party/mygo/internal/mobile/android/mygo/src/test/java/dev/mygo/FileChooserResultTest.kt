package dev.mygo

import android.app.Activity
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertNull
import org.junit.Test

class FileChooserResultTest {
    @Test fun singleFileInClipDataOnly() {
        val picked = fileChooserResult(
            Activity.RESULT_OK,
            clipUris = { listOf("content://myfiles/1") },
            parseResult = { null },
        )
        assertArrayEquals(arrayOf("content://myfiles/1"), picked)
    }

    @Test fun multipleFilesInClipDataOnly() {
        val picked = fileChooserResult(
            Activity.RESULT_OK,
            clipUris = { listOf("content://myfiles/1", "content://myfiles/2") },
            parseResult = { null },
        )
        assertArrayEquals(arrayOf("content://myfiles/1", "content://myfiles/2"), picked)
    }

    @Test fun clipDataPreferredOverSingleDataUri() {
        val picked = fileChooserResult(
            Activity.RESULT_OK,
            clipUris = { listOf("content://provider/1", "content://provider/2") },
            parseResult = { throw AssertionError("parseResult should not be used when clipData has URIs") },
        )
        assertArrayEquals(arrayOf("content://provider/1", "content://provider/2"), picked)
    }

    @Test fun nullItemsInClipDataAreSkipped() {
        val picked = fileChooserResult(
            Activity.RESULT_OK,
            clipUris = { listOf(null, "content://myfiles/1", null, "content://myfiles/2") },
            parseResult = { null },
        )
        assertArrayEquals(arrayOf("content://myfiles/1", "content://myfiles/2"), picked)
    }

    @Test fun fallsBackToParseResultWhenClipDataEmptyOrHasNoUris() {
        val fromEmpty = fileChooserResult(
            Activity.RESULT_OK,
            clipUris = { emptyList() },
            parseResult = { arrayOf("content://documents/1") },
        )
        assertArrayEquals(arrayOf("content://documents/1"), fromEmpty)

        val fromNullOnly = fileChooserResult(
            Activity.RESULT_OK,
            clipUris = { listOf<String?>(null, null) },
            parseResult = { arrayOf("content://documents/1") },
        )
        assertArrayEquals(arrayOf("content://documents/1"), fromNullOnly)
    }

    @Test fun cancelledResultIgnoresClipData() {
        val picked = fileChooserResult<String>(
            Activity.RESULT_CANCELED,
            clipUris = { throw AssertionError("clipData must not be read when result is not RESULT_OK") },
            parseResult = { null },
        )
        assertNull(picked)
    }

    @Test fun noClipDataAndNoParsedResultReturnsNull() {
        val picked = fileChooserResult<String>(
            Activity.RESULT_OK,
            clipUris = { emptyList() },
            parseResult = { null },
        )
        assertNull(picked)
    }
}
