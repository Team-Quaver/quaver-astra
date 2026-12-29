package ui

import (
	"slices"
	"strings"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// What names, describes and invalidates an element for assistive
// technology beyond its own Label: a text the view draws naming it
// (LabelledBy), describing it (Description, DescribedBy) or holding its
// error (ErrorMessage), and whether its value is valid (Invalid). Forms
// (Form, Field, Fieldset) are made of these. They live in an accessRel,
// the node's rel, which the engine reaches through an interface, so that
// apps without them link none of it.

// accessRel is what names, describes and invalidates a node.
type accessRel struct {
	e  *engine
	id nodeID
	// label names the node (LabelledBy); labelOwn says only by its Label,
	// as the row around a NumberInput's input does.
	label    Element
	labelOwn bool
	// descs describe it, a line each call of Description gives, in the
	// order of the calls, loose the one line of the calls made outside
	// any component; describedBy and errorMessage are the elements whose
	// texts describe it and hold its error.
	descs                     []*string
	loose                     *string
	describedBy, errorMessage []Element
	// err is the message of its Error, read first while it is invalid.
	err string
	// invalid holds what marks it invalid (invalidSet and the others).
	invalid uint8
	// check is the message of the node's own check of what is typed into
	// it, as a DecimalInput's, "" while what is typed is fine: a Field
	// shows it below its control.
	check *Signal[string]
	// checkShown says a Field shows check below the control, which then
	// holds it (ErrorMessage).
	checkShown bool
	// active is the child assistive technology has the focus on while the
	// node has the keyboard's, as a calendar's day under the keys.
	active Element
}

// activeHolder is what has assistive technology focus a child of the
// focused element: its active descendant.
type activeHolder interface{ activeNode() nodeID }

func (r *accessRel) activeNode() nodeID { return r.active.node() }

// What marks an element invalid: Invalid, a Field's Error, and its own
// check of what is typed into it.
const (
	invalidSet uint8 = 1 << iota
	invalidError
	invalidCheck
	// invalidMsg is Element.Error's.
	invalidMsg
)

// relOf returns the accessRel of id, made on first use.
func (e *engine) relOf(id nodeID) *accessRel {
	x := e.x(id)
	r, _ := x.acc.rel.(*accessRel)
	if r == nil {
		r = &accessRel{e: e, id: id}
		x.accOf().rel = r
	}
	return r
}

// setInvalid turns a source of the node's invalidity on or off.
func (r *accessRel) setInvalid(bit uint8, on bool) {
	if on {
		r.invalid |= bit
	} else {
		r.invalid &^= bit
	}
	if r.e.n(r.id).flags&flagRemoved != 0 {
		return
	}
	r.e.setState(r.id, stateInvalid, r.invalid != 0)
	r.e.mark(r.id, dirtyAccess)
}

// describe tells assistive technology the node's name from its label,
// whether it is invalid, and its description: its error first, while it
// is invalid, then its tooltip, its Description and the texts describing
// it, one a line.
func (r *accessRel) describe(an *platform.AccessNode) {
	e := r.e
	if id := r.label.node(); id != 0 {
		if s := e.accessText(id); s != "" && (!r.labelOwn || e.ext[id].label != "") {
			an.Label = s
		}
	}
	var parts []string
	if r.invalid != 0 {
		an.States |= platform.AccessInvalid
		if r.invalid&invalidMsg != 0 && r.err != "" {
			parts = append(parts, r.err)
		}
		for _, m := range r.errorMessage {
			if id := m.node(); id != 0 && e.shown(id) {
				if s := e.accessText(id); s != "" {
					parts = append(parts, s)
					an.ErrorMessage = append(an.ErrorMessage, uint64(id))
				}
			}
		}
	}
	if r.invalid&invalidCheck != 0 && r.check != nil && !r.checkShown {
		// The control's own message, which no Field shows.
		if s := r.check.Peek(); s != "" {
			parts = append(parts, s)
		}
	}
	if an.Description != "" {
		parts = append(parts, an.Description)
	}
	for _, d := range r.descs {
		if *d != "" {
			parts = append(parts, *d)
		}
	}
	for _, d := range r.describedBy {
		if id := d.node(); id != 0 && e.shown(id) {
			if s := e.accessText(id); s != "" {
				parts = append(parts, s)
				an.DescribedBy = append(an.DescribedBy, uint64(id))
			}
		}
	}
	an.Description = strings.Join(parts, "\n")
}

// accessName returns the name assistive technology reads for id: what
// labels it (LabelledBy, a Field's label), its Label, or the texts inside
// it.
func (e *engine) accessName(id nodeID) string {
	if x := e.ext[id]; x != nil {
		if r, _ := x.acc.rel.(*accessRel); r != nil {
			if l := r.label.node(); l != 0 {
				if s := e.accessText(l); s != "" && (!r.labelOwn || e.ext[l].label != "") {
					return s
				}
			}
		}
	}
	return e.accessText(id)
}

// accessText returns what an element says when it names or describes
// another: its Label, or the texts inside it, as a sentence with a link
// in it, read as one.
func (e *engine) accessText(id nodeID) string {
	if x := e.ext[id]; x != nil && x.label != "" {
		return x.label
	}
	n := e.n(id)
	if n.kind == kindText {
		return e.readText(id)
	}
	var parts []string
	for c := n.first; c != 0; c = e.n(c).next {
		if e.n(c).flags&(flagHidden|flagExiting) != 0 {
			continue
		}
		if s := e.accessText(c); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " ")
}

// fieldGroup is a widget whose element is one control of several parts
// taking the focus, as a TimeInput's, which a Field's label names whole.
type fieldGroup interface{ fieldGroup() }

// isControl reports whether id is what a label names: an element that
// takes the focus, or a group of them, as a list or a TimeInput.
func (e *engine) isControl(id nodeID) bool {
	n := e.n(id)
	if n.flags&(flagFocusable|flagTextInput) != 0 {
		return true
	}
	x := e.ext[id]
	if x == nil {
		return false
	}
	switch x.role {
	case RoleRadioGroup, RoleToolbar, RoleList, RoleTable, RoleTree, RoleTabList, RoleGrid:
		return true
	}
	_, ok := x.widget.(fieldGroup)
	return ok
}

// fieldControl returns the first control inside id, in tree order, or 0.
func (e *engine) fieldControl(id nodeID) nodeID {
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		if e.isControl(c) {
			return c
		}
		if f := e.fieldControl(c); f != 0 {
			return f
		}
	}
	return 0
}

// controlOf returns the element that a name, a description and validity
// given to id are of: id when it is a control, else the first control
// inside it, as the input of a NumberInput's row.
func (e *engine) controlOf(id nodeID) nodeID {
	if e.isControl(id) {
		return id
	}
	if c := e.fieldControl(id); c != 0 {
		return c
	}
	return id
}

// focusIn returns what a click on a label of id focuses: id, or in a
// group of controls the one chosen, else the first.
func (e *engine) focusIn(id nodeID) nodeID {
	if e.n(id).flags&(flagFocusable|flagTextInput) != 0 {
		return id
	}
	var first, chosen nodeID
	var walk func(nodeID)
	walk = func(id nodeID) {
		for c := e.n(id).first; c != 0 && chosen == 0; c = e.n(c).next {
			n := e.n(c)
			if n.flags&(flagHidden|flagDisabled) != 0 {
				continue
			}
			if n.flags&(flagFocusable|flagTextInput) != 0 {
				if first == 0 {
					first = c
				}
				if n.state&stateChecked != 0 {
					chosen = c
				}
			}
			walk(c)
		}
	}
	walk(id)
	if chosen != 0 {
		return chosen
	}
	return first
}

// toggles reports whether a click on a label of id clicks it, as on a
// check box, a switch or a radio button, rather than focusing it.
func (e *engine) toggles(id nodeID) bool {
	if x := e.ext[id]; x != nil {
		switch x.role {
		case RoleCheckBox, RoleSwitch, RoleRadio:
			return true
		}
	}
	return false
}

// labelClicks has a click on label go to ctrl, as HTML's <label for>:
// it focuses ctrl, or what is chosen in it, and clicks it when it
// toggles. A disabled control takes nothing.
func (e *engine) labelClicks(label Element, ctrl Element) {
	id := label.node()
	if id == 0 {
		return
	}
	e.x(id).onClick = func() {
		c := ctrl.node()
		if c == 0 || e.disabledIn(c, 0) {
			return
		}
		if e.toggles(c) {
			e.activate(c)
			e.setFocus(c, false)
			return
		}
		if f := e.focusIn(c); f != 0 {
			e.setFocus(f, false)
		}
	}
	e.n(id).flags |= flagClickable
}

// LabelledBy has label, a text the view draws as the element's caption,
// name the element for assistive technology, in place of its Label, as
// ARIA's aria-labelledby does, and gives a click on label to the element,
// as HTML's <label for> does: the click focuses it, as a text input, or in
// a group of controls the one chosen, else the first, and clicks a check
// box, a switch or a radio button. On an element holding a control, as a
// NumberInput's row, it names the control.
//
//	label := ui.Text("Card number").Style(muted)
//	ui.TextInput(card).LabelledBy(label)
func (el Element) LabelledBy(label Element) Element {
	id := el.node()
	if id == 0 || label.node() == 0 || label.id == id {
		return el
	}
	e := el.c.e
	ctrl := e.controlOf(id)
	r := e.relOf(ctrl)
	r.label, r.labelOwn = label, false
	e.mark(ctrl, dirtyAccess)
	e.labelClicks(label, Element{c: el.c, id: ctrl, gen: e.n(ctrl).gen})
	return el
}

// Description tells assistive technology more about the element than its
// name, as help text it reads after it. It takes a string, or a function,
// signal or memo giving one, which it follows. Each call a component
// makes adds a line, read in the order of the calls, until that
// component goes; a call made outside any, as in an event handler,
// replaces what the last such call gave. On an element holding a
// control, as a NumberInput's row, it describes the control.
func (el Element) Description[V StringValue](v V) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	r := e.relOf(e.controlOf(id))
	// A component's call has a line of its own, which only its binding
	// writes and which goes with the component; with no component to
	// take it away, the calls made outside any share one.
	var line *string
	if reactive.CurrentOwner() == nil {
		if r.loose == nil {
			r.loose = new(string)
			r.descs = append(r.descs, r.loose)
		}
		line = r.loose
	} else {
		line = new(string)
		r.descs = append(r.descs, line)
		OnCleanup(func() {
			if i := slices.Index(r.descs, line); i >= 0 {
				r.descs = slices.Delete(r.descs, i, i+1)
				if el.node() != 0 {
					e.mark(r.id, dirtyAccess)
				}
			}
		})
	}
	bindString(v, func(s string) {
		*line = s
		if el.node() != 0 {
			e.mark(r.id, dirtyAccess)
		}
	})
	return el
}

// Invalid marks the element's value as not valid while v is true, as
// ARIA's aria-invalid: assistive technology reads it as invalid, and the
// element shows its Invalid style, as a text input its border in the
// theme's Danger color. It takes a bool, or a function, signal or memo
// giving one. A message holding why goes with ErrorMessage; a Field's
// Error marks its control too, as does a control's own check of what is
// typed into it (DecimalInput), each apart: Invalid(false) leaves them.
//
//	ui.TextInput(card).Label("Card number").
//		Invalid(func() bool { return touched.Get() && card.Get() == "" })
type invalidBinding struct {
	eff   reactive.RunnerEffect
	r     *accessRel
	src   unsafe.Pointer
	srcK  uint8
	last  bool
	wrote bool
}

func bindInvalid(r *accessRel, srcK uint8, src unsafe.Pointer) {
	b := &invalidBinding{r: r, srcK: srcK, src: src}
	reactive.InitRunnerEffect(&b.eff, b)
}

func (b *invalidBinding) RunEffect() {
	on := readBoolSrc(b.srcK, b.src)
	if b.wrote && on == b.last {
		return
	}
	u := reactive.EnterUntrack()
	defer reactive.ExitUntrack(u)
	b.r.setInvalid(invalidSet, on)
	b.last, b.wrote = on, true
}

func (el Element) Invalid[V BoolValue](v V) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	r := e.relOf(e.controlOf(id))
	if _, ok := any((*V)(nil)).(*bool); ok {
		r.setInvalid(invalidSet, *(*bool)(unsafe.Pointer(&v)))
		return el
	}
	bindInvalidAny(r, v)
	return el
}

func bindInvalidAny(r *accessRel, v any) {
	if k, p, ok := boolSrc(v); ok {
		bindInvalid(r, k, p)
		return
	}
	if !bindAsync(v, func(on bool) { r.setInvalid(invalidSet, on) }) {
		r.setInvalid(invalidSet, anyBool(v))
	}
}

// DescribedBy has desc, an element the view draws, as a hint below a
// field or a help text beside it, describe the element to assistive
// technology, as ARIA's aria-describedby does: screen readers read desc's
// text after the element's name and value, after its Description. The
// text is desc's Label, else the texts inside it, as a sentence with a
// link in it, read as one; a hidden desc says nothing. Call it once for
// each element describing it, in the order to read them.
//
//	hint := ui.Text("16 digits, no spaces").Style(muted)
//	ui.TextInput(card).Label("Card number").DescribedBy(hint)
func (el Element) DescribedBy(desc Element) Element {
	id := el.node()
	if id == 0 || desc.node() == 0 {
		return el
	}
	e := el.c.e
	r := e.relOf(e.controlOf(id))
	if desc.id != r.id && !slices.Contains(r.describedBy, desc) {
		r.describedBy = append(r.describedBy, desc)
		e.mark(r.id, dirtyAccess)
	}
	return el
}

// ErrorMessage has msg, an element the view draws holding the message of
// the element's error, tell assistive technology why its value is not
// valid, as ARIA's aria-errormessage does: while the element is invalid
// (Invalid, a Field's Error), screen readers read msg's text with it,
// first in its description, and those that follow the relation go to
// msg. While it is valid, or msg is hidden, msg says nothing of it, so the
// view may keep msg made, empty or hidden.
//
//	in := ui.TextInput(email).Label("Email").Invalid(bad)
//	in.ErrorMessage(ui.Text(emailError).Style(s.TextColor(s.Palette.Danger)))
func (el Element) ErrorMessage(msg Element) Element {
	id := el.node()
	if id == 0 || msg.node() == 0 {
		return el
	}
	e := el.c.e
	r := e.relOf(e.controlOf(id))
	if msg.id != r.id && !slices.Contains(r.errorMessage, msg) {
		r.errorMessage = append(r.errorMessage, msg)
		e.mark(r.id, dirtyAccess)
	}
	return el
}

// formLook is the look of forms, fields and fieldsets, made as the first of them is
// (lazy).
type formLook struct {
	formStyle        style.Attr
	formFieldStyle   style.Attr
	formRowStyle     style.Attr
	formLabelStyle   style.Attr
	formControlStyle style.Attr
	formBelowStyle   style.Attr
	fieldStyle       style.Attr
	fieldLabelStyle  style.Attr
	fieldTextStyle   style.Attr
	fieldErrorStyle  style.Attr
	fieldsetStyle    style.Attr
	fieldsetLegend   style.Attr
}

var formLookOf lazy[formLook]

func formLooks() *formLook {
	return formLookOf.get(func() formLook {
		return formLook{
			formStyle:        style.Gap(12),
			formFieldStyle:   style.Attr{},
			formRowStyle:     style.Of(style.Direction(style.Horizontal), style.Align(style.Start), style.Gap(12)),
			formLabelStyle:   style.Of(style.Direction(style.Horizontal), style.Justify(style.End), style.NoShrink(true)),
			formControlStyle: style.Of(style.Grow(1), style.MinWidth(0), style.Gap(6)),
			formBelowStyle:   style.Of(style.Grow(1), style.MinWidth(0)),
			fieldStyle:       style.Gap(6),
			fieldLabelStyle:  style.FontWeight(style.Medium),
			fieldTextStyle:   style.Of(style.FontSize(12), style.TextColor(style.Palette.TextMuted)),
			fieldErrorStyle:  style.Of(style.FontSize(12), style.TextColor(style.Palette.Danger)),
			fieldsetStyle:    style.Of(style.Gap(12), style.NoShrink(true)),
			fieldsetLegend:   style.FontWeight(style.Semibold),
		}
	})
}

// formState is a Form's: the boxes of its fields' labels, which are as
// wide as the widest.
type formState struct {
	e      *engine
	labels []nodeID
}

// formLabel sizes a box of a form's label column: as wide as the widest
// label of its form, as high as what it holds.
type formLabel struct {
	f  *formState
	id nodeID
}

func (l formLabel) measureContent(maxW, maxH float32) (float32, float32) {
	e := l.f.e
	var w float32
	for _, b := range l.f.labels {
		if t := e.n(b).first; t != 0 && e.shown(b) {
			tw, _ := e.measure(t, inf, inf)
			w = max(w, tw)
		}
	}
	var h float32
	if t := e.n(l.id).first; t != 0 {
		_, h = e.measure(t, inf, maxH)
	}
	return w, h
}

// formRow lines up a field's label with the first line of its control,
// as it did before 1.0: laid out from the top of the row, the one whose
// first line is higher moves down to the other's. A control without text,
// as a switch or a row of swatches, takes the baseline of a line of the
// label's text centered on it.
type formRow struct {
	e  *engine
	id nodeID
}

func (r formRow) alignChildren() {
	e := r.e
	// The metrics of the label's line.
	var asc, desc float32
	if box := e.n(r.id).first; box != 0 {
		if t := e.n(box).first; t != 0 {
			asc, desc, _ = e.text.Metrics(e.textStyleOf(t).ts)
		}
	}
	if asc == 0 {
		return
	}
	var top float32
	for c := e.firstKid(r.id); c != 0; c = e.nextKid(c, r.id) {
		if b, _, ok := r.at(c, asc, desc); ok {
			top = max(top, e.n(c).y+b)
		}
	}
	for c := e.firstKid(r.id); c != 0; c = e.nextKid(c, r.id) {
		if b, _, ok := r.at(c, asc, desc); ok {
			e.place(c, e.n(c).x, top-b)
		}
	}
}

// at returns how far below the top of id the baseline its row
// lines up on is: that of its first line of text, or, where a control
// comes first, a line centered on it, so that a control without text
// lines up with its label rather than with a description under it. In a
// row, whose children sit side by side, text comes before what is drawn
// beside it, as a status dot or an icon. text reports whether the
// baseline is that of a text.
func (r formRow) at(id nodeID, asc, desc float32) (b float32, text, ok bool) {
	e := r.e
	n := e.n(id)
	if n.flags&(flagHidden|flagExiting) != 0 || e.style(id).outOfFlow() {
		return 0, false, false
	}
	if n.kind == kindText || n.flags&(flagFocusable|flagClickable|flagTextInput) != 0 || n.first == 0 {
		if b, ok := r.textBaseline(id); ok {
			return b, true, true
		}
		if h := n.h; h > 0 {
			return h/2 + (asc-desc)/2, false, true
		}
		return 0, false, false
	}
	s := e.style(id)
	row := s.Direction == style.Horizontal && !s.isGrid()
	var first float32
	found := false
	for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
		cn := e.n(c)
		b, text, ok := r.at(c, asc, desc)
		if !ok {
			continue
		}
		if text || !row {
			return cn.y + b, text, true
		}
		if !found {
			first, found = cn.y+b, true
		}
	}
	return first, false, found
}

// textBaseline returns how far below the top of id the baseline of its
// first line of text is, as laid out, and false for one without text.
func (r formRow) textBaseline(id nodeID) (float32, bool) {
	e := r.e
	n := e.n(id)
	if n.flags&(flagHidden|flagExiting) != 0 {
		return 0, false
	}
	if n.kind == kindText {
		l, _, rr, _ := e.style(id).edges()
		if tl := e.shape(id, max(n.w-l-rr, 0)); tl == nil || len(tl.Lines) == 0 || tl.Lines[0].End == tl.Lines[0].Start {
			return 0, false
		}
		return e.baselineOf(id)
	}
	if x := e.ext[id]; x != nil {
		if b, ok := x.widget.(baseliner); ok {
			return b.firstBaseline()
		}
	}
	for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
		if e.style(c).outOfFlow() {
			continue
		}
		if b, ok := r.textBaseline(c); ok {
			return e.n(c).y + b, true
		}
	}
	return 0, false
}

// relabel lays the form's labels out anew, as one comes or goes.
func (f *formState) relabel() {
	for _, b := range f.labels {
		f.e.mark(b, dirtyLayout)
	}
}

// Form returns a column of the fields fn makes (Field, Fieldset), whose
// labels sit in a column of their own beside the controls, as in macOS's
// forms: aligned to the end, as wide as the widest, and level with the
// first line of their control, or centered on a control without text. A
// Field's description and error go below its
// control, in the controls' column.
//
//	ui.Form(func() {
//		ui.Field("Name", func() { ui.TextInput(app.name) })
//		ui.Field("Size", func() { ui.Select(app.size, sizes) })
//	})
func Form(fn func()) Element {
	c := here()
	el := c.add(kindBox).baseStyle(formLooks().formStyle)
	c.e.x(el.id).widget = &formState{e: c.e}
	c.e.n(el.id).grp |= groupManaged
	return el.Children(fn)
}

// formOf returns the Form that what is made now goes into, or nil.
func (c *Context) formOf() *formState {
	e := c.e
	for p := c.parent; p != 0; p = e.n(p).parent {
		if x := e.ext[p]; x != nil {
			if f, ok := x.widget.(*formState); ok {
				return f
			}
		}
	}
	return nil
}

// FieldElement is a Field.
type FieldElement struct {
	Element
	// control is the field's control, which its label names and its
	// texts describe; below holds the texts under it.
	control Element
	below   Element
	form    *formState
}

// Field returns a field: a label above the control that fn makes, or
// beside it in a Form. The label names the control for assistive
// technology, unless the control names itself, as a check box with its
// own text does, when it names the field around it; a click on the label
// focuses the control, or clicks a check box, a switch or a radio button.
// Description and Error add texts below the control, which describe it:
//
//	ui.Field("Email", func() {
//		ui.TextInput(app.email)
//	}).Description("For receipts.").Error(app.emailError)
//
// The control is the first element fn makes that takes the focus, or a
// group of them, as a list or a TimeInput. A control that checks what is
// typed into it, as a DecimalInput, shows its message below it too.
func Field(label string, fn func()) *FieldElement {
	c := here()
	e := c.e
	f := &FieldElement{form: c.formOf()}
	var text, content Element
	if form := f.form; form != nil {
		f.Element = c.add(kindBox).baseStyle(formLooks().formFieldStyle)
		f.Children(func() {
			row := Row().baseStyle(formLooks().formRowStyle)
			e.x(row.id).widget = formRow{e, row.id}
			row.Children(func() {
				box := Row().baseStyle(formLooks().formLabelStyle)
				e.x(box.id).widget = formLabel{form, box.id}
				box.Children(func() { text = Text(label) })
				form.labels = append(form.labels, box.id)
				form.relabel()
				OnCleanup(func() {
					form.labels = slices.DeleteFunc(form.labels, func(id nodeID) bool { return id == box.id })
					form.relabel()
				})
				content = c.add(kindBox).baseStyle(formLooks().formControlStyle)
				content.Children(fn)
			})
		})
	} else {
		f.Element = c.add(kindBox).baseStyle(formLooks().fieldStyle)
		f.Children(func() {
			text = Text(label).Style(formLooks().fieldLabelStyle)
			content = c.add(kindBox).baseStyle(formLooks().fieldStyle)
			content.Children(fn)
		})
		f.below = content
	}
	ctrl := e.fieldControl(content.id)
	if ctrl == 0 {
		return f
	}
	f.control = Element{c: c, id: ctrl, gen: e.n(ctrl).gen}
	if e.namesItself(ctrl) {
		f.Role(RoleGroup).Label(label)
	} else {
		x := e.x(ctrl)
		x.label, x.named = label, true
		e.mark(ctrl, dirtyAccess)
	}
	e.labelClicks(text, f.control)
	if r, _ := e.x(ctrl).acc.rel.(*accessRel); r != nil && r.check != nil {
		// What the control's own check says.
		r.checkShown = true
		f.Error(r.check)
	}
	return f
}

// namesItself reports whether a control has a name of its own, as a
// check box with its own text has, rather than a value: a Label that is
// not its placeholder's.
func (e *engine) namesItself(id nodeID) bool {
	x := e.ext[id]
	if x == nil || x.label == "" {
		return false
	}
	if _, ok := x.widget.(*textEdit); ok && !x.named {
		return false
	}
	return true
}

// Control returns the field's control, which its label names: the first
// element of fn's that takes the focus, or a group of them.
func (f *FieldElement) Control() Element { return f.control }

// text shows v below the control while it is not empty.
func (f *FieldElement) text(v any, st style.Attr) Element {
	c := f.c
	if c == nil || !f.Valid() {
		return Element{}
	}
	if f.below.node() == 0 {
		// Below the control, in the controls' column of a form.
		c.in(f.id, 0, func() {
			Row().baseStyle(formLooks().formRowStyle, style.Align(style.Start)).Children(func() {
				box := Row().baseStyle(formLooks().formLabelStyle)
				c.e.x(box.id).widget = formLabel{f.form, box.id}
				f.below = c.add(kindBox).baseStyle(formLooks().formBelowStyle)
			})
		})
	}
	if f.form != nil {
		// Spaced from what is above it only while it shows: a field
		// with nothing below its control is as high as its row.
		st = style.Of(st, style.Padding(6, 0, 0, 0))
	}
	var t Element
	c.in(f.below.id, 0, func() {
		switch x := v.(type) {
		case string:
			t = Text(x).Style(st).Hidden(x == "")
		case func() string:
			t = Text(x).Style(st).Hidden(func() bool { return x() == "" })
		case *Signal[string]:
			t = Text(x).Style(st).Hidden(func() bool { return x.Get() == "" })
		case *Memo[string]:
			t = Text(x).Style(st).Hidden(func() bool { return x.Get() == "" })
		default:
			if get, ok := asyncRead(x).(func() string); ok {
				t = Text(get).Style(st).Hidden(func() bool { return get() == "" })
			}
		}
	})
	return t
}

// Description shows v below the field's control, in muted text, and has
// it describe the control to assistive technology (DescribedBy). It takes
// a string, or a function, signal or memo giving one, which it follows,
// and shows nothing while it is empty.
func (f *FieldElement) Description[V StringValue](v V) *FieldElement {
	if t := f.text(v, formLooks().fieldTextStyle); t.Valid() && f.control.Valid() {
		f.control.DescribedBy(t)
	}
	return f
}

// Error shows v below the field's control in the theme's Danger color
// while it is not empty, and marks the control invalid then, the message
// read first in its description (Invalid, ErrorMessage), as a text input
// its border in the Danger color. It takes a string, or a function,
// signal or memo giving one, which it follows.
func (f *FieldElement) Error[V StringValue](v V) *FieldElement {
	t := f.text(v, formLooks().fieldErrorStyle)
	if !t.Valid() || !f.control.Valid() {
		return f
	}
	f.control.ErrorMessage(t)
	e := f.c.e
	r := e.relOf(f.control.id)
	bindString(v, func(s string) { r.setInvalid(invalidError, s != "") })
	return f
}

// Invalid marks the field's control invalid while v is true, as
// Element.Invalid does.
func (f *FieldElement) Invalid[V BoolValue](v V) *FieldElement {
	if f.control.Valid() {
		f.control.Invalid(v)
	}
	return f
}

// DescribedBy has desc describe the field's control, as
// Element.DescribedBy does.
func (f *FieldElement) DescribedBy(desc Element) *FieldElement {
	if f.control.Valid() {
		f.control.DescribedBy(desc)
	}
	return f
}

// ErrorMessage has msg hold the message of the field's control's error,
// as Element.ErrorMessage does.
func (f *FieldElement) ErrorMessage(msg Element) *FieldElement {
	if f.control.Valid() {
		f.control.ErrorMessage(msg)
	}
	return f
}

// Style sets the field's style, as Element.Style does.
func (f *FieldElement) Style(attrs ...style.Attr) *FieldElement {
	f.Element.Style(attrs...)
	return f
}

// Fieldset returns a group of the fields fn makes, under legend, which
// names the group for assistive technology. Disabled disables them all:
// what is inside a disabled element takes no presses, and Tab passes it.
// In a Form, their labels line up with those of the other fields.
//
//	ui.Fieldset("Shipping", func() {
//		ui.Field("Address", func() { ui.TextInput(app.address) })
//	})
func Fieldset(legend string, fn func()) Element {
	c := here()
	el := c.add(kindBox)
	st := formLooks().fieldsetStyle
	if c.e.n(el.id).prev != 0 {
		// Apart from what is above it, as a section.
		st = style.Of(st, style.Padding(12, 0, 0, 0))
	}
	el = el.baseStyle(st).Role(RoleGroup).Label(legend)
	return el.Children(func() {
		Text(legend).Style(formLooks().fieldsetLegend)
		fn()
	})
}
