//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/internal/platform"
)

// File dialogs are GtkFileDialogs, which go through the desktop portal's
// file chooser where there is one; message boxes GtkMessageDialogs, as
// GtkAlertDialog makes, with what an alert has not (a title of its own, a
// checkbox, destructive buttons), and which end as their parent goes.
// GTK 4 shows them asynchronously: each method runs the main loop until
// the dialog is done (runModal), as GTK 3's gtk_dialog_run did, and Quit
// dismisses it.

var (
	dialogsOnce                     sync.Once
	gtkFileDialogNew                func() ptr
	gtkFileDialogSetTitle           func(d ptr, title *byte)
	gtkFileDialogSetAcceptLabel     func(d ptr, label *byte)
	gtkFileDialogSetInitialFolder   func(d, folder ptr)
	gtkFileDialogSetInitialName     func(d ptr, name *byte)
	gtkFileDialogSetFilters         func(d, filters ptr)
	gtkFileDialogOpen               func(d, parent, cancellable, cb, data ptr)
	gtkFileDialogOpenFinish         func(d, res ptr, gerr *ptr) ptr
	gtkFileDialogOpenMultiple       func(d, parent, cancellable, cb, data ptr)
	gtkFileDialogOpenMultipleFinish func(d, res ptr, gerr *ptr) ptr
	gtkFileDialogSelectFolder       func(d, parent, cancellable, cb, data ptr)
	gtkFileDialogSelectFolderFinish func(d, res ptr, gerr *ptr) ptr
	gtkFileDialogSelectFolders      func(d, parent, cancellable, cb, data ptr)
	gtkFileDialogSelectFoldersFin   func(d, res ptr, gerr *ptr) ptr
	gtkFileDialogSave               func(d, parent, cancellable, cb, data ptr)
	gtkFileDialogSaveFinish         func(d, res ptr, gerr *ptr) ptr
	gtkFileFilterNew                func() ptr
	gtkFileFilterGetType            func() uintptr
	gtkFileFilterSetName            func(f ptr, name *byte)
	gtkFileFilterAddPattern         func(f ptr, pattern *byte)
	gtkFileFilterAddMimeType        func(f ptr, mime *byte)
	gListStoreNew                   func(t uintptr) ptr
	gListStoreAppend                func(s, item ptr)
	gFileGetPath                    func(f ptr) ptr
	gCancellableNew                 func() ptr
	gCancellableCancel              func(c ptr)
	gtkMessageDialogNew             func(parent ptr, flags, kind, buttons int32, format, arg *byte) ptr
	gtkMessageDialogSecondaryText   func(d ptr, format, arg *byte)
	gtkMessageDialogGetMessageArea  func(d ptr) ptr
	gtkDialogAddButton              func(d ptr, label *byte, response int32) ptr
	gtkDialogSetDefaultResponse     func(d ptr, response int32)
	gtkCheckButtonNewWithLabel      func(label *byte) ptr
	gtkCheckButtonGetActive         func(b ptr) bool
	gtkCheckButtonSetActive         func(b ptr, v bool)
)

func loadDialogs() {
	dialogsOnce.Do(func() {
		t, o, g := libGTK, libGIO, libGIO
		mustBind(t, &gtkFileDialogNew, "gtk_file_dialog_new")
		mustBind(t, &gtkFileDialogSetTitle, "gtk_file_dialog_set_title")
		mustBind(t, &gtkFileDialogSetAcceptLabel, "gtk_file_dialog_set_accept_label")
		mustBind(t, &gtkFileDialogSetInitialFolder, "gtk_file_dialog_set_initial_folder")
		mustBind(t, &gtkFileDialogSetInitialName, "gtk_file_dialog_set_initial_name")
		mustBind(t, &gtkFileDialogSetFilters, "gtk_file_dialog_set_filters")
		mustBind(t, &gtkFileDialogOpen, "gtk_file_dialog_open")
		mustBind(t, &gtkFileDialogOpenFinish, "gtk_file_dialog_open_finish")
		mustBind(t, &gtkFileDialogOpenMultiple, "gtk_file_dialog_open_multiple")
		mustBind(t, &gtkFileDialogOpenMultipleFinish, "gtk_file_dialog_open_multiple_finish")
		mustBind(t, &gtkFileDialogSelectFolder, "gtk_file_dialog_select_folder")
		mustBind(t, &gtkFileDialogSelectFolderFinish, "gtk_file_dialog_select_folder_finish")
		mustBind(t, &gtkFileDialogSelectFolders, "gtk_file_dialog_select_multiple_folders")
		mustBind(t, &gtkFileDialogSelectFoldersFin, "gtk_file_dialog_select_multiple_folders_finish")
		mustBind(t, &gtkFileDialogSave, "gtk_file_dialog_save")
		mustBind(t, &gtkFileDialogSaveFinish, "gtk_file_dialog_save_finish")
		mustBind(t, &gtkFileFilterNew, "gtk_file_filter_new")
		mustBind(t, &gtkFileFilterGetType, "gtk_file_filter_get_type")
		mustBind(t, &gtkFileFilterSetName, "gtk_file_filter_set_name")
		mustBind(t, &gtkFileFilterAddPattern, "gtk_file_filter_add_pattern")
		mustBind(t, &gtkFileFilterAddMimeType, "gtk_file_filter_add_mime_type")
		mustBind(o, &gListStoreNew, "g_list_store_new")
		mustBind(o, &gListStoreAppend, "g_list_store_append")
		mustBind(g, &gFileGetPath, "g_file_get_path")
		mustBind(g, &gCancellableNew, "g_cancellable_new")
		mustBind(g, &gCancellableCancel, "g_cancellable_cancel")
		mustBind(t, &gtkMessageDialogNew, "gtk_message_dialog_new")
		mustBind(t, &gtkMessageDialogSecondaryText, "gtk_message_dialog_format_secondary_text")
		mustBind(t, &gtkMessageDialogGetMessageArea, "gtk_message_dialog_get_message_area")
		mustBind(t, &gtkDialogAddButton, "gtk_dialog_add_button")
		mustBind(t, &gtkDialogSetDefaultResponse, "gtk_dialog_set_default_response")
		mustBind(t, &gtkCheckButtonNewWithLabel, "gtk_check_button_new_with_label")
		mustBind(t, &gtkCheckButtonGetActive, "gtk_check_button_get_active")
		mustBind(t, &gtkCheckButtonSetActive, "gtk_check_button_set_active")
	})
}

type dialogs struct{ b *Backend }

func parentWindow(pw platform.Window) ptr {
	if w, ok := pw.(*window); ok && w != nil && !w.closed && !w.popover {
		return w.win
	}
	return 0
}

// fileDialogParent returns a GtkWindow that GtkFileDialog can safely pass
// to the desktop portal's xdg-foreign exporter (exportableWindow), omitting
// layer-shell surfaces that would trigger a fatal Wayland protocol error.
func fileDialogParent(pw platform.Window) ptr {
	if w, ok := pw.(*window); ok {
		return w.exportableWindow()
	}
	return 0
}

// await runs an asynchronous dialog: start begins it with a cancellable
// and the async call's data, and finish takes its result. The main loop
// runs until it is done; Quit cancels it.
func (b *Backend) awaitDialog(start func(cancellable, data ptr), finish func(res ptr)) {
	cancellable := gCancellableNew()
	defer gObjectUnref(cancellable)
	done := false
	id := pending.add(func(source, res ptr) {
		finish(res)
		done = true
	})
	start(cancellable, id)
	b.runModal(func() bool { return done }, func() { gCancellableCancel(cancellable) })
}

// fileDialog returns a GtkFileDialog with the options shared by opening
// and saving.
func fileDialog(title, accept, defaultPath string, filters []platform.FileFilter, save bool) ptr {
	loadDialogs()
	d := gtkFileDialogNew()
	gtkFileDialogSetTitle(d, textCS(title))
	if accept != "" {
		gtkFileDialogSetAcceptLabel(d, textCS(accept))
	}
	if defaultPath != "" {
		folder := defaultPath
		if st, err := os.Stat(defaultPath); err != nil || !st.IsDir() {
			folder = filepath.Dir(defaultPath)
			if save {
				gtkFileDialogSetInitialName(d, textCS(filepath.Base(defaultPath)))
			}
		}
		f := gFileNewForPath(cs(folder))
		gtkFileDialogSetInitialFolder(d, f)
		gObjectUnref(f)
	}
	if len(filters) > 0 {
		store := gListStoreNew(gtkFileFilterGetType())
		for _, f := range filters {
			filter := gtkFileFilterNew()
			name := f.Name
			if name == "" {
				name = strings.Join(append(slices.Clip(f.Extensions), f.MIMETypes...), ", ")
			}
			gtkFileFilterSetName(filter, textCS(name))
			for _, e := range f.Extensions {
				e = strings.TrimPrefix(e, ".")
				if e == "*" {
					gtkFileFilterAddPattern(filter, cs("*"))
					continue
				}
				gtkFileFilterAddPattern(filter, cs("*."+e))
				if up := strings.ToUpper(e); up != e {
					gtkFileFilterAddPattern(filter, cs("*."+up))
				}
			}
			// GTK matches "kind/*" itself, and the portal's file chooser
			// takes the types as they are.
			for _, m := range f.MIMETypes {
				gtkFileFilterAddMimeType(filter, cs(m))
			}
			gListStoreAppend(store, filter)
			gObjectUnref(filter)
		}
		gtkFileDialogSetFilters(d, store)
		gObjectUnref(store)
	}
	return d
}

// filePath returns the path of a GFile, which it releases.
func filePath(f ptr) string {
	if f == 0 {
		return ""
	}
	defer gObjectUnref(f)
	return takeStr(gFileGetPath(f))
}

// filePaths returns the paths of a GListModel of GFiles, which it
// releases.
func filePaths(list ptr) []string {
	if list == 0 {
		return nil
	}
	defer gObjectUnref(list)
	items, release := listModel(list)
	defer release()
	var paths []string
	for _, f := range items {
		if p := takeStr(gFileGetPath(f)); p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// ShowOpenDialog shows the file dialog of opening files or folders. GTK's
// file dialog shows hidden files as the user last chose
// (ShowHiddenFiles is the user's to toggle).
func (d dialogs) ShowOpenDialog(parent platform.Window, o *platform.OpenDialogOptions, cb func([]string, error)) {
	tx := platform.CurrentTexts()
	title := tx.Open
	if o.OpenDirectories {
		title = tx.SelectFolder
	}
	if o.Title != "" {
		title = o.Title
	}
	dlg := fileDialog(title, o.ButtonLabel, o.DefaultPath, o.Filters, false)
	defer gObjectUnref(dlg)
	start, finish := gtkFileDialogOpen, gtkFileDialogOpenFinish
	multiple := o.Multiple
	switch {
	case o.OpenDirectories && multiple:
		start, finish = gtkFileDialogSelectFolders, gtkFileDialogSelectFoldersFin
	case o.OpenDirectories:
		start, finish = gtkFileDialogSelectFolder, gtkFileDialogSelectFolderFinish
	case multiple:
		start, finish = gtkFileDialogOpenMultiple, gtkFileDialogOpenMultipleFinish
	}
	var paths []string
	d.b.awaitDialog(func(cancellable, data ptr) {
		start(dlg, fileDialogParent(parent), cancellable, cbAsyncReady, data)
	}, func(res ptr) {
		var gerr ptr
		r := finish(dlg, res, &gerr)
		if gerr != 0 {
			gErrorFree(gerr) // dismissed
		}
		if multiple {
			paths = filePaths(r)
		} else if p := filePath(r); p != "" {
			paths = []string{p}
		}
	})
	cb(paths, nil)
}

func (d dialogs) ShowSaveDialog(parent platform.Window, o *platform.SaveDialogOptions, cb func(string, error)) {
	tx := platform.CurrentTexts()
	title := o.Title
	if title == "" {
		title = tx.Save
	}
	dlg := fileDialog(title, o.ButtonLabel, o.DefaultPath, o.Filters, true)
	defer gObjectUnref(dlg)
	path := ""
	d.b.awaitDialog(func(cancellable, data ptr) {
		gtkFileDialogSave(dlg, fileDialogParent(parent), cancellable, cbAsyncReady, data)
	}, func(res ptr) {
		var gerr ptr
		f := gtkFileDialogSaveFinish(dlg, res, &gerr)
		if gerr != 0 {
			gErrorFree(gerr)
		}
		path = filePath(f)
	})
	cb(path, nil)
}

// ShowMessageBox shows a GtkMessageDialog, as GtkAlertDialog would, but
// one the backend owns: a dialog of a window is destroyed with it, without
// a response, which GtkAlertDialog never answers then, leaving its task
// and the modal loop waiting for good.
func (d dialogs) ShowMessageBox(parent platform.Window, o *platform.MessageBoxOptions, cb func(platform.MessageBoxResult, error)) {
	loadDialogs()
	cb(d.messageDialog(parent, o), nil)
}

// messageDialog shows a message box as a GtkMessageDialog, which has a
// title of its own, a checkbox and destructive buttons, and returns once
// it is answered, dismissed, or destroyed with its parent.
func (d dialogs) messageDialog(parent platform.Window, o *platform.MessageBoxOptions) platform.MessageBoxResult {
	kind := int32(4) // GTK_MESSAGE_OTHER
	switch o.Type {
	case "info":
		kind = 0
	case "warning":
		kind = 1
	case "question":
		kind = 2
	case "error":
		kind = 3
	}
	message := o.Message
	if message == "" {
		message = o.Title
	}
	dlg := gtkMessageDialogNew(parentWindow(parent), 1|2, kind, 0, cs("%s"), textCS(message)) // MODAL | DESTROY_WITH_PARENT, BUTTONS_NONE
	if o.Detail != "" {
		gtkMessageDialogSecondaryText(dlg, cs("%s"), textCS(o.Detail))
	}
	if o.Title != "" && o.Message != "" {
		gtkWindowSetTitle(dlg, textCS(o.Title))
	}
	for i, label := range o.Buttons {
		btn := gtkDialogAddButton(dlg, textCS(label), int32(i))
		if slices.Contains(o.DestructiveIDs, i) {
			gtkWidgetAddCSSClass(btn, cs("destructive-action"))
		}
	}
	if len(o.Buttons) == 0 {
		gtkDialogAddButton(dlg, cs(platform.CurrentTexts().OK), 0)
	}
	gtkDialogSetDefaultResponse(dlg, int32(o.DefaultID))
	var check ptr
	if o.CheckboxLabel != "" {
		check = gtkCheckButtonNewWithLabel(textCS(o.CheckboxLabel))
		gtkCheckButtonSetActive(check, o.CheckboxChecked)
		gtkBoxAppend(gtkMessageDialogGetMessageArea(dlg), check)
	}
	res := platform.MessageBoxResult{Response: o.CancelID, CheckboxChecked: o.CheckboxChecked}
	done, destroyed := false, false
	answered := connectInt(dlg, "response", func(r int32) {
		if r >= 0 {
			res.Response = int(r)
		} // else Escape or the window's close button
		if check != 0 {
			res.CheckboxChecked = gtkCheckButtonGetActive(check)
		}
		done = true
	})
	defer handlers.drop(answered)
	// GTK destroys the dialog with its parent, without a response: it is
	// dismissed, and its widgets are gone.
	gone := connectFunc(dlg, "destroy", func(ptr) { done, destroyed = true, true })
	defer handlers.drop(gone)
	gtkWindowPresent(dlg)
	d.b.runModal(func() bool { return done }, func() { done = true })
	if !destroyed {
		gtkWindowDestroy(dlg)
	}
	return res
}
