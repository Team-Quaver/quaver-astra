package ui

import "github.com/egoist/mygo/internal/platform"

// What an on-screen keyboard shows for a text input, as a phone's: its
// keys, its return key, how it capitalizes and corrects, and what the
// system offers to fill in. macOS and Windows also use ASCII keyboard
// kinds to start an input in alphanumeric mode and restore the user's
// input mode on blur.
type (
	// KeyboardKind is the keys an on-screen keyboard shows. Its method is:
	//
	//	ASCII() bool // whether the kind starts in alphanumeric mode on macOS and Windows
	KeyboardKind = platform.KeyboardKind
	// ReturnKeyKind is what its return key says.
	ReturnKeyKind = platform.ReturnKeyKind
	// CapitalizeKind is what it capitalizes as the user types.
	CapitalizeKind = platform.CapitalizeKind
	// AutofillKind is what the system offers to fill in, as a password
	// from the user's keychain or a code from a message.
	AutofillKind = platform.AutofillKind
)

const (
	KeyboardDefault = platform.KeyboardDefault
	KeyboardEmail   = platform.KeyboardEmail
	KeyboardNumber  = platform.KeyboardNumber
	KeyboardDecimal = platform.KeyboardDecimal
	KeyboardPhone   = platform.KeyboardPhone
	KeyboardURL     = platform.KeyboardURL
	KeyboardSearch  = platform.KeyboardSearch
	// KeyboardASCII requests a keyboard capable of entering ASCII characters.
	KeyboardASCII = platform.KeyboardASCII

	ReturnDefault = platform.ReturnDefault
	ReturnDone    = platform.ReturnDone
	ReturnGo      = platform.ReturnGo
	ReturnNext    = platform.ReturnNext
	ReturnSearch  = platform.ReturnSearch
	ReturnSend    = platform.ReturnSend

	CapitalizeDefault    = platform.CapitalizeDefault
	CapitalizeNone       = platform.CapitalizeNone
	CapitalizeWords      = platform.CapitalizeWords
	CapitalizeSentences  = platform.CapitalizeSentences
	CapitalizeCharacters = platform.CapitalizeCharacters

	AutofillNone        = platform.AutofillNone
	AutofillUsername    = platform.AutofillUsername
	AutofillPassword    = platform.AutofillPassword
	AutofillNewPassword = platform.AutofillNewPassword
	AutofillOneTimeCode = platform.AutofillOneTimeCode
	AutofillEmail       = platform.AutofillEmail
	AutofillName        = platform.AutofillName
	AutofillPhone       = platform.AutofillPhone
	AutofillAddress     = platform.AutofillAddress
	AutofillPostalCode  = platform.AutofillPostalCode
	AutofillCreditCard  = platform.AutofillCreditCard
)

// textTraits are the traits the input tells the system.
func (ed *textEdit) textTraits() platform.TextTraits {
	t := ed.traits
	t.Multiline, t.Secure = ed.multi, ed.password
	return t
}

// Keyboard sets the keys an on-screen keyboard shows for the input, as
// an email address's or a number's. On macOS and Windows, KeyboardASCII,
// KeyboardEmail, KeyboardURL, KeyboardNumber, KeyboardDecimal and
// KeyboardPhone start in alphanumeric mode with the input method available.
// The user's input mode is restored on blur.
func (t *TextInputElement) Keyboard(k KeyboardKind) *TextInputElement {
	t.ed.traits.Keyboard = k
	return t
}

// ReturnKey sets what the return key of an on-screen keyboard says.
func (t *TextInputElement) ReturnKey(k ReturnKeyKind) *TextInputElement {
	t.ed.traits.ReturnKey = k
	return t
}

// Capitalize sets what an on-screen keyboard capitalizes as the user
// types.
func (t *TextInputElement) Capitalize(k CapitalizeKind) *TextInputElement {
	t.ed.traits.Capitalize = k
	return t
}

// Autocorrect turns an on-screen keyboard's corrections on or off.
func (t *TextInputElement) Autocorrect(on bool) *TextInputElement {
	t.ed.traits.Autocorrect = autocorrect(on)
	return t
}

// Autofill sets what the system offers to fill the input with.
func (t *TextInputElement) Autofill(k AutofillKind) *TextInputElement {
	t.ed.traits.Autofill = k
	return t
}

// Keyboard sets the keys an on-screen keyboard shows for the area, and
// chooses the initial input mode on macOS and Windows as
// [TextInputElement.Keyboard] does.
func (t *TextAreaElement) Keyboard(k KeyboardKind) *TextAreaElement {
	t.ed.traits.Keyboard = k
	return t
}

// ReturnKey sets what the return key of an on-screen keyboard says; in
// an area it still starts a new line, unless OnTextKey takes it.
func (t *TextAreaElement) ReturnKey(k ReturnKeyKind) *TextAreaElement {
	t.ed.traits.ReturnKey = k
	return t
}

// Autofill sets what the system offers to fill the area with, as an
// address.
func (t *TextAreaElement) Autofill(k AutofillKind) *TextAreaElement {
	t.ed.traits.Autofill = k
	return t
}

// Capitalize sets what an on-screen keyboard capitalizes as the user
// types.
func (t *TextAreaElement) Capitalize(k CapitalizeKind) *TextAreaElement {
	t.ed.traits.Capitalize = k
	return t
}

// Autocorrect turns an on-screen keyboard's corrections on or off.
func (t *TextAreaElement) Autocorrect(on bool) *TextAreaElement {
	t.ed.traits.Autocorrect = autocorrect(on)
	return t
}

func autocorrect(on bool) platform.AutocorrectKind {
	if on {
		return platform.AutocorrectOn
	}
	return platform.AutocorrectOff
}
