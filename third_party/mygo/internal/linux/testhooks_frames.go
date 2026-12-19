//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

// TestSurfaceOnScreen returns, as a PNG, what GTK draws of the content of
// a window showing native UI: its frames, and the pages of its web views,
// rendered by the window's renderer as it renders them to the screen, in
// the screen's pixels, as GTK 3's gdk_pixbuf_get_from_window read them. A
// renderer renders a texture at scale 1: the widget's paintable, drawn at
// its size in device pixels, scales its frames up to theirs.
func TestSurfaceOnScreen(handle uintptr) []byte {
	w := windowByHandle(handle)
	if w == nil || w.surface == nil {
		return nil
	}
	var paintableNew func(widget ptr) ptr
	var snapshotNew func() ptr
	var paintableSnapshot func(paintable, snapshot ptr, width, height float64)
	var freeToNode func(snapshot ptr) ptr
	var renderNodeUnref func(node ptr)
	var getRenderer func(native ptr) ptr
	var renderTexture func(renderer, node ptr, viewport *grapheneRect) ptr
	if !bind(libGTK, &paintableNew, "gtk_widget_paintable_new") || !bind(libGTK, &snapshotNew, "gtk_snapshot_new") ||
		!bind(libGTK, &paintableSnapshot, "gdk_paintable_snapshot") || !bind(libGTK, &freeToNode, "gtk_snapshot_free_to_node") ||
		!bind(libGTK, &renderNodeUnref, "gsk_render_node_unref") || !bind(libGTK, &getRenderer, "gtk_native_get_renderer") ||
		!bind(libGTK, &renderTexture, "gsk_renderer_render_texture") {
		return nil
	}
	content := w.contentWidget()
	renderer := getRenderer(w.win)
	scale := w.surface.scale()
	width, height := float64(gtkWidgetGetWidth(content))*scale, float64(gtkWidgetGetHeight(content))*scale
	if renderer == 0 || width <= 0 || height <= 0 {
		return nil
	}
	paintable := paintableNew(content)
	defer gObjectUnref(paintable)
	snapshot := snapshotNew()
	paintableSnapshot(paintable, snapshot, width, height)
	node := freeToNode(snapshot)
	if node == 0 {
		return nil
	}
	defer renderNodeUnref(node)
	texture := renderTexture(renderer, node, &grapheneRect{Width: float32(width), Height: float32(height)})
	if texture == 0 {
		return nil
	}
	defer gObjectUnref(texture)
	return pngFromTexture(texture)
}
