package dev.mygo

import android.view.View
import android.view.accessibility.AccessibilityEvent
import android.view.accessibility.AccessibilityNodeInfo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AccessibilityTest {
    private fun node(
        id: Long,
        role: Long = 2L,
        label: String = "",
        x: Double = 0.0,
        y: Double = 0.0,
        w: Double = 100.0,
        h: Double = 40.0,
        states: Long = 1L,
        actions: Long = 3L,
    ) = Node(id, 0L, role, label, "", "", x, y, w, h, states, actions)

    @Test fun hitTestPicksInnermostVisibleNode() {
        val group = node(id = 1, role = 30, label = "Controls", x = 0.0, y = 0.0, w = 300.0, h = 100.0)
        val first = node(id = 2, role = 2, label = "Play", x = 10.0, y = 10.0, w = 80.0, h = 40.0)
        val second = node(id = 3, role = 2, label = "Stop", x = 110.0, y = 10.0, w = 80.0, h = 40.0)
        val offscreen = node(id = 4, role = 2, label = "Hidden", x = 10.0, y = 10.0, w = 80.0, h = 40.0, states = 1024L)
        val nodes = listOf(group, first, second, offscreen)

        assertEquals(2, Node.hitTest(nodes, 50.0, 25.0))
        assertEquals(3, Node.hitTest(nodes, 150.0, 25.0))
        assertEquals(1, Node.hitTest(nodes, 250.0, 80.0))
        assertEquals(View.NO_ID, Node.hitTest(nodes, 350.0, 25.0))
        assertEquals(View.NO_ID, Node.hitTest(nodes, -1.0, 25.0))
    }

    @Test fun hitTestSkipsEmptyNodes() {
        val empty = node(id = 5, x = 10.0, y = 10.0, w = 0.0, h = 40.0)
        assertEquals(View.NO_ID, Node.hitTest(listOf(empty), 10.0, 20.0))
    }

    @Test fun actionNamesMapAndroidActionsToGo() {
        assertEquals("press", Node.actionName(AccessibilityNodeInfo.ACTION_CLICK))
        assertEquals("focus", Node.actionName(AccessibilityNodeInfo.ACTION_FOCUS))
        assertEquals("increment", Node.actionName(AccessibilityNodeInfo.ACTION_SCROLL_FORWARD))
        assertEquals("decrement", Node.actionName(AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD))
        assertEquals("scrollIntoView", Node.actionName(Node.ACTION_SHOW_ON_SCREEN_ID))
        assertEquals("expand", Node.actionName(AccessibilityNodeInfo.ACTION_EXPAND))
        assertEquals("collapse", Node.actionName(AccessibilityNodeInfo.ACTION_COLLAPSE))
        assertNull(Node.actionName(AccessibilityNodeInfo.ACTION_COPY))
    }

    @Test fun classNamesMatchRoles() {
        assertEquals("android.widget.TextView", node(id = 1, role = 1).className)
        assertEquals("android.widget.Button", node(id = 2, role = 2).className)
        assertEquals("android.widget.Button", node(id = 3, role = 16).className)
        assertEquals("android.widget.Button", node(id = 4, role = 28).className)
        assertEquals("android.widget.Button", node(id = 5, role = 33).className)
        assertEquals("android.widget.CheckBox", node(id = 6, role = 4).className)
        assertEquals("android.widget.CheckBox", node(id = 7, role = 41).className)
        assertEquals("android.widget.RadioButton", node(id = 8, role = 5).className)
        assertEquals("android.widget.RadioButton", node(id = 9, role = 42).className)
        assertEquals("android.widget.EditText", node(id = 10, role = 9).className)
    }

    @Test fun decodeReadsNodesAndSkipsUnnamedGroups() {
        val w = WireWriter()
        // Unnamed group: skipped
        w.int(1); w.int(0); w.int(0); w.string(""); w.string(""); w.string("")
        w.float(0.0); w.float(0.0); w.float(300.0); w.float(200.0); w.int(0); w.int(0); w.int(0)
        // Button: kept
        w.int(4); w.int(1); w.int(2); w.string("Play"); w.string(""); w.string("Starts song")
        w.float(10.0); w.float(20.0); w.float(80.0); w.float(40.0); w.int(1); w.int(3); w.int(0)

        val decoded = Node.decode(w.toByteArray())
        assertEquals(1, decoded.size)
        assertEquals(4L, decoded[0].id)
        assertEquals("Play", decoded[0].label)
        assertEquals("Starts song", decoded[0].hint)
        assertEquals(3L, decoded[0].actions)
    }

    @Test fun hitTestRowAndInnerButtonStops() {
        val row = node(id = 2, role = 27, label = "One 3:45 Like One", x = 0.0, y = 0.0, w = 360.0, h = 48.0, states = 0L, actions = 32L)
        val like = node(id = 6, role = 2, label = "Like One", x = 280.0, y = 4.0, w = 72.0, h = 40.0)
        val nodes = listOf(row, like)

        assertEquals(2, Node.hitTest(nodes, 40.0, 24.0))
        assertEquals(6, Node.hitTest(nodes, 310.0, 24.0))
    }

    @Test fun checkedAndSelectedStates() {
        for (role in longArrayOf(4, 5, 6, 31, 41, 42)) {
            val off = node(id = 1, role = role, states = 1L)
            assertTrue("role $role should be checkable", off.isCheckable)
            assertFalse("role $role unchecked", off.isChecked)
            assertFalse("role $role unselected", off.isSelected)

            val on = node(id = 2, role = role, states = 1L or 4L)
            assertTrue("role $role should be checkable", on.isCheckable)
            assertTrue("role $role checked", on.isChecked)
            assertFalse("role $role checked is not selected", on.isSelected)

            val selected = node(id = 3, role = role, states = 16L)
            assertTrue("role $role should be checkable", selected.isCheckable)
            assertFalse("role $role selected is not checked", selected.isChecked)
            assertTrue("role $role explicitly selected", selected.isSelected)
        }

        // Tabs, rows, list items, tree items, cells and headers carry their
        // chosen state in AccessChecked (4) after ui.platformChoice or
        // mobile.BottomBar, and TalkBack announces them through isSelected.
        for (role in longArrayOf(18, 22, 23, 24, 26, 27, 49)) {
            val off = node(id = 1, role = role, states = 1L)
            assertFalse("role $role is not checkable", off.isCheckable)
            assertFalse("role $role unchosen is not checked", off.isChecked)
            assertFalse("role $role unchosen is not selected", off.isSelected)

            val chosen = node(id = 2, role = role, states = 1L or 4L)
            assertFalse("role $role is not checkable", chosen.isCheckable)
            assertFalse("role $role chosen is not checked", chosen.isChecked)
            assertTrue("role $role chosen via AccessChecked is selected", chosen.isSelected)

            val selected = node(id = 3, role = role, states = 16L)
            assertFalse("role $role is not checkable", selected.isCheckable)
            assertFalse("role $role selected is not checked", selected.isChecked)
            assertTrue("role $role chosen via AccessSelected is selected", selected.isSelected)
        }

        val buttonOff = node(id = 1, role = 2, states = 1L)
        assertFalse(buttonOff.isCheckable)
        assertFalse(buttonOff.isChecked)
        assertFalse(buttonOff.isSelected)

        val buttonSelected = node(id = 2, role = 2, states = 16L)
        assertFalse(buttonSelected.isCheckable)
        assertFalse(buttonSelected.isChecked)
        assertTrue(buttonSelected.isSelected)

        val buttonChecked = node(id = 3, role = 2, states = 4L)
        assertFalse(buttonChecked.isCheckable)
        assertFalse(buttonChecked.isChecked)
        assertTrue(buttonChecked.isSelected)
    }

    @Test fun contentChangedEventMarksSubtreeWhenEnabled() {
        val sent = mutableListOf<Pair<Int, Int>>()
        notifyAccessibilityContentChanged(enabled = true) { eventType, changeTypes ->
            sent.add(eventType to changeTypes)
        }
        assertEquals(
            listOf(AccessibilityEvent.TYPE_WINDOW_CONTENT_CHANGED to AccessibilityEvent.CONTENT_CHANGE_TYPE_SUBTREE),
            sent,
        )
    }

    @Test fun contentChangedEventSkippedWhenDisabled() {
        var called = false
        notifyAccessibilityContentChanged(enabled = false) { _, _ -> called = true }
        assertFalse(called)
    }
}
