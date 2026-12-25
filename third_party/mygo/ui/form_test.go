package ui

import (
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// textRect returns the text node showing s, as a label beside the control
// it names.
func textRect(t *testing.T, tt *Tester, s string) Rect {
	t.Helper()
	e := tt.e
	var found nodeID
	var walk func(nodeID)
	walk = func(id nodeID) {
		for c := e.n(id).first; c != 0 && found == 0; c = e.n(c).next {
			if e.n(c).kind == kindText && e.texts[c] == s {
				found = c
				return
			}
			walk(c)
		}
	}
	walk(e.root)
	if found == 0 {
		t.Fatalf("no text %q", s)
	}
	return e.absRect(found)
}

// focusedRole reports whether the element with the focus has role and
// label for assistive technology.
func focusedRole(tt *Tester, role AccessRole, label string) bool {
	tree := tt.accessTree()
	for _, n := range tree.Nodes {
		if n.ID == tree.Focus {
			return n.Role == role && n.Label == label
		}
	}
	return false
}

// accessOn turns assistive technology on and returns the window's tree.
func accessOn(tt *Tester) *platform.AccessTree {
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tt.Frame()
	return tt.accessTree()
}

func TestField(t *testing.T) {
	name, email, font := NewSignal(""), NewSignal(""), NewSignal("Arial")
	notify, express := NewSignal(false), NewSignal(false)
	emailError := NewSignal("Enter an email address.")
	tt := NewTester(func() {
		Column().Style(style.Gap(12)).Children(func() {
			Field("Name", func() { TextInput(name).Placeholder("Ada") }).Description("As on your passport.")
			Field("Email", func() { TextInput(email) }).Description("For receipts.").Error(emailError)
			Field("Notifications", func() { Checkbox(notify, "Send emails") })
			Field("Font", func() { Combobox(font, []string{"Arial", "Helvetica"}) })
			Field("Express", func() { Switch(express, "") })
			Button("Cut").Tooltip("Cut the selection")
		})
	}, 500, 700)
	tree := accessOn(tt)
	// The label names the control, and the texts below describe it, the
	// error first.
	if n := accessNode(t, tree, RoleTextField, "Name"); n.Description != "As on your passport." || n.States&platform.AccessInvalid != 0 {
		t.Errorf("Name: %+v", n)
	}
	if n := accessNode(t, tree, RoleTextField, "Email"); n.Description != "Enter an email address.\nFor receipts." ||
		n.States&platform.AccessInvalid == 0 || len(n.ErrorMessage) != 1 || len(n.DescribedBy) != 1 {
		t.Errorf("Email: %+v", n)
	}
	if !tt.HasText("Enter an email address.") || !tt.HasText("For receipts.") {
		t.Errorf("the texts below do not show: %q", tt.Texts())
	}
	// A check box names itself; the field names the group around it.
	accessNode(t, tree, RoleCheckBox, "Send emails")
	accessNode(t, tree, RoleGroup, "Notifications")
	accessNode(t, tree, RoleComboBox, "Font")
	accessNode(t, tree, RoleSwitch, "Express")
	if n := accessNode(t, tree, RoleButton, "Cut"); n.Description != "Cut the selection" {
		t.Errorf("the tooltip does not describe the button: %+v", n)
	}
	// The error goes as it is corrected, and the input is valid again.
	emailError.Set("")
	tt.Frame()
	if n := accessNode(t, tt.accessTree(), RoleTextField, "Email"); n.Description != "For receipts." || n.States&platform.AccessInvalid != 0 || n.ErrorMessage != nil {
		t.Errorf("Email corrected: %+v", n)
	}
	if tt.HasText("Enter an email address.") {
		t.Error("the error still shows")
	}
	// A click on the label focuses the control, or clicks it.
	tt.ClickAt(textRect(t, tt, "Name").Center())
	if !focusedRole(tt, RoleTextField, "Name") {
		t.Error("a click on the label did not focus the input")
	}
	tt.Type("Ada")
	if name.Peek() != "Ada" {
		t.Errorf("typed %q", name.Peek())
	}
	tt.ClickAt(textRect(t, tt, "Notifications").Center())
	if !notify.Peek() {
		t.Error("a click on the label did not check the check box")
	}
	tt.ClickAt(textRect(t, tt, "Express").Center())
	if !express.Peek() {
		t.Error("a click on the label did not turn the switch on")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestFieldDisabled(t *testing.T) {
	name, saved := NewSignal(""), 0
	tt := NewTester(func() {
		Fieldset("Account", func() {
			Field("Name", func() { TextInput(name) })
			Button("Save").OnClick(func() { saved++ })
		}).Disabled(true)
		Button("Other")
	}, 400, 300)
	tt.ClickAt(textRect(t, tt, "Name").Center())
	if tt.e.focused != 0 {
		t.Error("a click on the label focused a disabled input")
	}
	tt.Click("Save")
	if saved != 0 || tt.Focused("Save") {
		t.Errorf("a disabled button: %d clicks, focused %v", saved, tt.Focused("Save"))
	}
	// Tab passes what is inside it.
	tt.Key(0, KeyTab)
	if !tt.Focused("Other") {
		t.Error("Tab did not pass the disabled fieldset")
	}
	if n := accessNode(t, accessOn(tt), RoleGroup, "Account"); n.States&platform.AccessDisabled == 0 {
		t.Errorf("the fieldset: %+v", n)
	}
}

// TestLabelledBy checks that a text the view draws, given to a control
// with LabelledBy, names the control and takes a click to it, as HTML's
// <label for> (#1309).
func TestLabelledBy(t *testing.T) {
	card := NewSignal("")
	agree, off := NewSignal(false), NewSignal(false)
	amount := NewSignal(1.0)
	labels := map[string]Element{}
	text := func(s string) Element {
		l := Text(s)
		labels[s] = l
		return l
	}
	tt := NewTester(func() {
		Column().Style(style.Gap(12)).Children(func() {
			l := text("Card number")
			TextInput(card).Label("Number").LabelledBy(l)
			Row().Style(style.Gap(8)).Children(func() {
				box := Checkbox(agree, "")
				box.LabelledBy(text("I agree")) // a label after its control
			})
			Checkbox(off, "").Disabled(true).LabelledBy(text("Off"))
			NumberInput(amount, 0, 10, 1).LabelledBy(text("Copies"))
		})
	}, 500, 600)
	clickText := func(s string) {
		t.Helper()
		tt.ClickAt(labels[s].Bounds().Center())
	}
	tree := accessOn(tt)
	// The label names the control, in place of its own Label.
	accessNode(t, tree, RoleTextField, "Card number")
	accessNode(t, tree, RoleCheckBox, "I agree")
	accessNode(t, tree, RoleTextField, "Copies")
	clickText("Card number")
	if !tt.Focused("Number") {
		t.Fatal("a click on the label did not focus the input")
	}
	tt.Type("4242")
	if card.Peek() != "4242" {
		t.Errorf("typed %q", card.Peek())
	}
	clickText("I agree")
	if !agree.Peek() {
		t.Error("a click on the label did not check the check box")
	}
	clickText("I agree")
	if agree.Peek() {
		t.Error("a second click on the label did not uncheck the check box")
	}
	// A disabled control takes no click from its label.
	clickText("Off")
	if off.Peek() {
		t.Error("a click on the label checked a disabled check box")
	}
}

func TestFormLayout(t *testing.T) {
	name, email, city := NewSignal(""), NewSignal(""), NewSignal("")
	notify, express := NewSignal(false), NewSignal(false)
	more := NewSignal(false)
	tt := NewTester(func() {
		Form(func() {
			Field("Name", func() { TextInput(name) })
			Field("Email address", func() { TextInput(email) }).Description("For receipts.")
			Field("Notifications", func() { Checkbox(notify, "Send emails") })
			Field("Express", func() { Switch(express, "") }).Description("Ships the next day.")
			Fieldset("Shipping", func() {
				Field("City", func() { TextInput(city) })
			})
			Show(more, func() {
				Field("A much longer label", func() { TextInput(NewSignal("")) })
			})
		}).Style(style.Width(480))
	}, 500, 500)
	tree := accessOn(tt)
	box := func(role AccessRole, name string) platform.RectF {
		return accessNode(t, tree, role, name).Bounds
	}
	find := func(s string) Rect {
		t.Helper()
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q", s)
		}
		return r
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1 }
	// The controls start at one edge, beside the widest label, those of a
	// fieldset too, and the labels end at one.
	nameIn, emailIn, cityIn := box(RoleTextField, "Name"), box(RoleTextField, "Email address"), box(RoleTextField, "City")
	if !near(nameIn.X, emailIn.X) || !near(nameIn.X, cityIn.X) || !near(nameIn.X, box(RoleCheckBox, "Send emails").X) {
		t.Errorf("the controls start at %v, %v, %v", nameIn.X, emailIn.X, cityIn.X)
	}
	nameL, emailL := find("Name"), find("Email address")
	if !near(float64(nameL.X+nameL.W), float64(emailL.X+emailL.W)) || float64(emailL.X+emailL.W) > emailIn.X {
		t.Errorf("the labels end at %v and %v, the inputs start at %v", nameL.X+nameL.W, emailL.X+emailL.W, emailIn.X)
	}
	// Labels are centered on their control.
	for _, c := range []struct {
		label string
		in    platform.RectF
	}{{"Name", nameIn}, {"Email address", emailIn}, {"Express", box(RoleSwitch, "Express")}} {
		if l := find(c.label); math.Abs(float64(l.Y+l.H/2)-(c.in.Y+c.in.H/2)) > 1.5 {
			t.Errorf("%s: the label's center is at %v, the control's at %v", c.label, l.Y+l.H/2, c.in.Y+c.in.H/2)
		}
	}
	// The description sits below its input, in the controls' column.
	if d := find("For receipts."); !near(float64(d.X), emailIn.X) || float64(d.Y) < emailIn.Y+emailIn.H {
		t.Errorf("the description is at %v, the input at %v", d, emailIn)
	}
	// A field coming with a longer label moves the controls.
	more.Set(true)
	tt.Frame()
	tree = tt.accessTree()
	long := find("A much longer label")
	if n := box(RoleTextField, "Name"); n.X <= nameIn.X || !near(n.X, box(RoleTextField, "A much longer label").X) || float64(long.X+long.W) > n.X {
		t.Errorf("with a longer label, the controls start at %v (from %v)", n.X, nameIn.X)
	}
	more.Set(false)
	tt.Frame()
	tree = tt.accessTree()
	if n := box(RoleTextField, "Name"); !near(n.X, nameIn.X) {
		t.Errorf("once it went, the controls start at %v, not %v", n.X, nameIn.X)
	}
}

// TestDescribedBy checks aria-describedby (#1181): a hint the view draws
// describes a field after its own description, a description with a
// link reads as one text, and a Field's description goes to its input.
func TestDescribedBy(t *testing.T) {
	card, email, name := NewSignal(""), NewSignal(""), NewSignal("")
	tt := NewTester(func() {
		Column().Style(style.Gap(8)).Children(func() {
			hint := Text("16 digits")
			TextInput(card).Label("Card").Description("No spaces").DescribedBy(hint).DescribedBy(hint)
			help := Row().Children(func() {
				Text("We never share it.")
				Link("Privacy", "https://example.com/privacy")
			})
			gone := Text("Work address preferred").Hidden(true)
			TextInput(email).Label("Email").DescribedBy(help).DescribedBy(gone)
			Field("Name", func() { TextInput(name) }).DescribedBy(Text("As on your card"))
		})
	}, 400, 500)
	tree := accessOn(tt)
	hint := accessNode(t, tree, RoleText, "16 digits")
	n := accessNode(t, tree, RoleTextField, "Card")
	if n.Description != "No spaces\n16 digits" || !slices.Equal(n.DescribedBy, []uint64{hint.ID}) {
		t.Errorf("the card's description %q, described by %v, want the hint %d", n.Description, n.DescribedBy, hint.ID)
	}
	if n := accessNode(t, tree, RoleTextField, "Email"); n.Description != "We never share it. Privacy" || len(n.DescribedBy) != 1 {
		t.Errorf("the email's description %q, described by %v", n.Description, n.DescribedBy)
	}
	if n := accessNode(t, tree, RoleTextField, "Name"); n.Description != "As on your card" {
		t.Errorf("the field's input's description %q", n.Description)
	}
}

// TestInvalidErrorMessage checks aria-invalid without a message and
// aria-errormessage (#1181): Invalid marks a control without touching
// its description, Invalid(false) leaves Error's mark, and an element
// holding the error is read first, and pointed at, only while the
// control is invalid.
func TestInvalidErrorMessage(t *testing.T) {
	card, email, city := NewSignal(""), NewSignal(""), NewSignal("")
	touched, bad := NewSignal(false), NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Gap(8)).Children(func() {
			TextInput(card).Label("Card").Description("16 digits").Invalid(func() bool { return touched.Get() && card.Get() == "" })
			msg := Text("Enter an email")
			TextInput(email).Label("Email").Description("For receipts").Invalid(bad).ErrorMessage(msg)
			Field("City", func() { TextInput(city) }).Error("Required").Invalid(false)
		})
	}, 400, 400)
	tree := accessOn(tt)
	if n := accessNode(t, tree, RoleTextField, "Card"); n.States&platform.AccessInvalid != 0 {
		t.Errorf("the card is invalid before it was touched")
	}
	n := accessNode(t, tree, RoleTextField, "Email")
	if n.States&platform.AccessInvalid != 0 || n.Description != "For receipts" || n.ErrorMessage != nil {
		t.Errorf("the valid email: %+v", n)
	}
	if n := accessNode(t, tree, RoleTextField, "City"); n.States&platform.AccessInvalid == 0 || n.Description != "Required" {
		t.Errorf("Invalid(false) took Error's mark back: %+v", n)
	}
	touched.Set(true)
	bad.Set(true)
	tt.Frame()
	tree = tt.accessTree()
	if n := accessNode(t, tree, RoleTextField, "Card"); n.States&platform.AccessInvalid == 0 || n.Description != "16 digits" {
		t.Errorf("the empty card touched: %+v", n)
	}
	msg := accessNode(t, tree, RoleText, "Enter an email")
	n = accessNode(t, tree, RoleTextField, "Email")
	if n.States&platform.AccessInvalid == 0 || n.Description != "Enter an email\nFor receipts" || !slices.Equal(n.ErrorMessage, []uint64{msg.ID}) {
		t.Errorf("the invalid email: %+v", n)
	}
	// Its Invalid style: the Danger border.
	if id := tt.find("Email"); tt.e.style(id).BorderColor != style.Palette.Danger {
		t.Errorf("the invalid input's border is %v", tt.e.style(id).BorderColor)
	}
}

// TestDecimalInputError checks that a DecimalInput shows its fault by
// more than a color: assistive technology reads the input invalid, with
// why, and a Field shows why below it.
func TestDecimalInputError(t *testing.T) {
	plain, fielded := NewSignal("1.00"), NewSignal("1.00")
	tt := NewTester(func() {
		Column().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
			DecimalInput(plain, "0", "100", "0.01").Label("Amount")
			Field("Price", func() { DecimalInput(fielded, "0", "100", "0.01") })
		})
	}, 400, 300)
	tree := accessOn(tt)
	if n := accessNode(t, tree, RoleTextField, "Price"); n.States&platform.AccessInvalid != 0 || n.Description != "" {
		t.Fatalf("the valid price: %+v", n)
	}
	retype(t, tt, "Amount", "1.005")
	price := func(s string) {
		t.Helper()
		tt.e.setFocus(nodeID(accessNode(t, tt.accessTree(), RoleTextField, "Price").ID), false)
		tt.Frame()
		tt.Key(Cmd, KeyA)
		tt.Type(s)
	}
	price("500")
	tree = tt.accessTree()
	if n := accessNode(t, tree, RoleTextField, "Amount"); n.States&platform.AccessInvalid == 0 || n.Description != "Use at most 2 decimal places" {
		t.Errorf("the amount: %+v", n)
	}
	if n := accessNode(t, tree, RoleTextField, "Price"); n.States&platform.AccessInvalid == 0 || n.Description != "Enter 100.00 or less" || len(n.ErrorMessage) != 1 {
		t.Errorf("the price: %+v", n)
	}
	if !tt.HasText("Enter 100.00 or less") || tt.HasText("Use at most 2 decimal places") {
		t.Errorf("the field shows %q", tt.Texts())
	}
	price("50")
	if tt.HasText("Enter 100.00 or less") || fielded.Peek() != "50.00" {
		t.Errorf("corrected, the field shows %q, the value %q", tt.Texts(), fielded.Peek())
	}
}

// TestFormBudget checks that an error coming to a field of a long form
// lays out and paints that field alone.
func TestFormBudget(t *testing.T) {
	errs := make([]*Signal[string], 50)
	for i := range errs {
		errs[i] = NewSignal("")
	}
	tt := NewTester(func() {
		ScrollView().Children(func() {
			Form(func() {
				for i := range errs {
					Field("Field", func() { TextInput(NewSignal("")) }).Error(errs[i])
				}
			})
		})
	}, 500, 2000)
	before := tt.Stats()
	errs[3].Set("Required")
	tt.Frame()
	s := tt.Stats()
	if d := s.Bindings - before.Bindings; d > 4 {
		t.Errorf("an error ran %d bindings", d)
	}
	if d := s.Shaped - before.Shaped; d > 1 {
		t.Errorf("an error shaped %d texts", d)
	}
	if d := s.Made - before.Made; d != 0 {
		t.Errorf("an error made %d nodes", d)
	}
	if d := s.Arranged - before.Arranged; d > 8 {
		t.Errorf("an error arranged %d nodes", d)
	}
}
