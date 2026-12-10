package ui

import "github.com/egoist/mygo/internal/l10n"

// EditItems adds the editing commands of the text the menu opened on, as
// its own menu has them: the platform's text fields' for a text input
// (Cut, Copy, Paste, Select All…), Copy and Select All for a text that can
// be selected, or a container's whose texts share a selection. Each is
// enabled as its command would act now, and does it on that text. On an
// element with a TextClient or a TextInputClient taking the Edit menu's
// commands (Command), it adds a text input's. It adds nothing to a menu
// that opened on no text:
//
//	message.Selectable().ContextMenu(func(m *ui.Menu) {
//		m.Item("Reply").OnClick(reply)
//		m.Separator()
//		m.EditItems()
//	})
func (m *Menu) EditItems() {
	cm, readOnly, selectable := m.textCommander()
	if cm == nil {
		return
	}
	for _, name := range editItems(readOnly, selectable) {
		if name == "" {
			m.Separator()
			continue
		}
		m.Item(editLabel(name)).Disabled(!cm.Command(name, false)).OnClick(func() { cm.Command(name, true) })
	}
}

// textCommander returns what takes the editing commands of the text the
// menu opened on: the element's, or that of the element with the focus
// inside it; and whether the text is read only, or text that can only be
// selected.
func (m *Menu) textCommander() (cm commander, readOnly, selectable bool) {
	e := m.e
	if e == nil || m.owner == 0 {
		return nil, false, false
	}
	of := func(id nodeID) commander {
		x := e.ext[id]
		if x == nil {
			return nil
		}
		if sc := x.selecting(); sc != nil {
			selectable = true
			return sc
		}
		switch w := x.widget.(type) {
		case *textEdit:
			readOnly = w.readOnly
			return w
		case textClient:
			c, _ := w.tc.(commander)
			return c
		case *clientEditor:
			c, _ := w.c.(commander)
			return c
		case commander:
			selectable = true
			return w
		}
		return nil
	}
	owner := m.owner
	if e.n(owner).kind == kindRun {
		// A run of a RichText: its paragraph's, or, in a Selectable
		// container, the container's selection, as a link's menu copies
		// the selection the right click on it keeps.
		owner = e.paraOf(e.n(owner).parent)
		if owner != 0 && !e.textNode(owner).selectable && !e.textNode(owner).unselectable {
			if sc := e.selScopeAround(owner); sc != nil {
				return sc, false, true
			}
		}
	}
	if c := of(owner); c != nil {
		return c, readOnly, selectable
	}
	for f := e.focused; f != 0; f = e.n(f).parent {
		if f == owner {
			return of(e.focused), readOnly, selectable
		}
	}
	return nil, false, false
}

// editLabel returns the label of an editing command's item, in the app's
// language.
func editLabel(name string) string {
	switch name {
	case "undo":
		return l10n.Undo()
	case "cut":
		return l10n.Cut()
	case "copy":
		return l10n.Copy()
	case "paste":
		return l10n.Paste()
	case "delete":
		return l10n.Delete()
	}
	return l10n.SelectAll()
}
