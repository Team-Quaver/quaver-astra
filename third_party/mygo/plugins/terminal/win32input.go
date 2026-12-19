package terminal

import (
	"bytes"
	"fmt"
	"unicode"
	"unicode/utf16"

	"github.com/egoist/mygo/plugins/terminal/internal/vt"
)

// ConPTY asks for win32-input-mode (DEC private mode 9001, "\x1b[?9001h")
// as it starts, as Windows Terminal answers it: keys then go to the
// program as the console's input records, which keep what VT sequences
// lose, such as Shift on Enter. win32InputMode follows the mode through
// the program's output, across writes, and leaves out what is inside
// control strings (OSC, DCS, SOS, PM and APC), which never set it.
type win32InputMode struct {
	on    bool
	state inputState
	// param is the CSI parameter being read, private whether the CSI
	// began with '?', and saw9001 whether a parameter before was 9001.
	param   int
	private bool
	saw9001 bool
}

// inputState is where win32InputMode is in the output.
type inputState uint8

const (
	inGround    inputState = iota // text
	inEscape                      // after ESC
	inCSI                         // after ESC [
	inString                      // in DCS, SOS, PM or APC
	inStringEsc                   // after ESC in one: ST if '\' follows
	inOSC                         // in OSC, which BEL ends too
	inOSCEsc                      // after ESC in an OSC
)

// track follows the mode through p, output of the program.
func (m *win32InputMode) track(p []byte) {
	for len(p) > 0 {
		if m.state == inGround {
			// Most output is text: skip to the next ESC.
			i := bytes.IndexByte(p, 0x1b)
			if i < 0 {
				return
			}
			p = p[i:]
		}
		m.step(p[0])
		p = p[1:]
	}
}

func (m *win32InputMode) step(b byte) {
	const can, sub, bel = 0x18, 0x1a, 0x07
	switch m.state {
	case inGround:
		if b == 0x1b {
			m.state = inEscape
		}
	case inEscape:
		m.state = inGround
		switch b {
		case 0x1b:
			m.state = inEscape
		case '[':
			m.state = inCSI
			m.param, m.private, m.saw9001 = 0, false, false
		case 'P', 'X', '^', '_':
			m.state = inString
		case ']':
			m.state = inOSC
		case 'c': // RIS resets the terminal, and the mode with it
			m.on = false
		}
	case inCSI:
		switch {
		case b == 0x1b:
			m.state = inEscape
		case b == can || b == sub:
			m.state = inGround
		case b == '?':
			m.private = m.param == 0 && !m.saw9001
		case b >= '0' && b <= '9':
			m.param = min(m.param*10+int(b-'0'), 10000)
		case b == ';':
			m.saw9001 = m.saw9001 || m.param == 9001
			m.param = 0
		case b >= 0x40 && b <= 0x7e: // the final byte
			if m.private && (m.saw9001 || m.param == 9001) && (b == 'h' || b == 'l') {
				m.on = b == 'h'
			}
			m.state = inGround
		case b >= 0x20: // an intermediate byte: another sequence
			m.private = false
		}
	case inString, inOSC:
		switch {
		case b == can || b == sub || m.state == inOSC && b == bel:
			m.state = inGround
		case b == 0x1b:
			m.state++ // inStringEsc, inOSCEsc
		}
	case inStringEsc, inOSCEsc:
		switch {
		case b == '\\' || b == can || b == sub || m.state == inOSCEsc && b == bel:
			m.state = inGround
		case b != 0x1b:
			m.state-- // back in the string
		}
	}
}

// win32Keys are the virtual-key codes of the keys whose codes aren't
// their letter, digit or function key's.
var win32Keys = map[vt.Key]uint16{
	vt.KeyEnter: 0x0d, vt.KeyEscape: 0x1b, vt.KeyBackspace: 0x08,
	vt.KeyTab: 0x09, vt.KeySpace: 0x20, vt.KeyDelete: 0x2e, vt.KeyInsert: 0x2d,
	vt.KeyHome: 0x24, vt.KeyEnd: 0x23, vt.KeyPageUp: 0x21, vt.KeyPageDown: 0x22,
	vt.KeyArrowLeft: 0x25, vt.KeyArrowUp: 0x26, vt.KeyArrowRight: 0x27, vt.KeyArrowDown: 0x28,
	vt.KeyMinus: 0xbd, vt.KeyEqual: 0xbb, vt.KeyComma: 0xbc, vt.KeyPeriod: 0xbe,
	vt.KeySlash: 0xbf, vt.KeySemicolon: 0xba, vt.KeyQuote: 0xde,
	vt.KeyBracketLeft: 0xdb, vt.KeyBracketRight: 0xdd, vt.KeyBackslash: 0xdc,
	vt.KeyBackquote: 0xc0, vt.KeyContextMenu: 0x5d,
}

// Control key states of a KEY_EVENT_RECORD.
const (
	win32LeftAlt  = 0x02
	win32LeftCtrl = 0x08
	win32Shift    = 0x10
	win32Enhanced = 0x100 // the navigation keys apart from the keypad's
)

// encodeWin32Key encodes k as win32-input-mode does a KEY_EVENT_RECORD,
// "ESC [ Vk ; Sc ; Uc ; Kd ; Cs ; Rc _", one for each UTF-16 unit of the
// character the key types (a pair for one past the BMP).
func encodeWin32Key(k vt.KeyEvent) []byte {
	vk := win32Keys[k.Key]
	switch {
	case k.Key >= vt.KeyA && k.Key <= vt.KeyZ:
		vk = uint16('A') + uint16(k.Key-vt.KeyA)
	case k.Key >= vt.KeyDigit0 && k.Key <= vt.KeyDigit9:
		vk = uint16('0') + uint16(k.Key-vt.KeyDigit0)
	case k.Key >= vt.KeyF1 && k.Key < vt.KeyF1+12:
		vk = 0x70 + uint16(k.Key-vt.KeyF1)
	}
	text := k.Text
	if text == "" {
		ch := k.Unshifted
		switch k.Key {
		case vt.KeyEscape:
			ch = 0x1b
		case vt.KeyBackspace:
			ch = '\b'
		}
		if k.Mods&(vt.ModCtrl|vt.ModAlt) == vt.ModCtrl|vt.ModAlt {
			ch = 0 // AltGr, or Ctrl+Alt: no character
		}
		if k.Mods&vt.ModShift != 0 && ch >= 'a' && ch <= 'z' {
			ch = unicode.ToUpper(ch)
		}
		text = string(ch)
	}
	if k.Mods&vt.ModCtrl != 0 && k.Mods&vt.ModAlt == 0 {
		// The control characters Ctrl types, as the console gives them.
		switch {
		case k.Key >= vt.KeyA && k.Key <= vt.KeyZ:
			text = string(rune(k.Key-vt.KeyA) + 1)
		case k.Key == vt.KeySpace || k.Key == vt.KeyDigit2:
			text = "\x00"
		case k.Key == vt.KeyBracketLeft:
			text = "\x1b"
		case k.Key == vt.KeyBackslash:
			text = "\x1c"
		case k.Key == vt.KeyBracketRight:
			text = "\x1d"
		case k.Key == vt.KeyDigit6:
			text = "\x1e"
		case k.Key == vt.KeyMinus || k.Key == vt.KeySlash:
			text = "\x1f"
		case k.Key == vt.KeyEnter:
			text = "\n"
		case k.Key == vt.KeyBackspace:
			text = "\x7f"
		}
	}
	state := 0
	if k.Mods&vt.ModShift != 0 {
		state |= win32Shift
	}
	if k.Mods&vt.ModCtrl != 0 {
		state |= win32LeftCtrl
	}
	if k.Mods&vt.ModAlt != 0 {
		state |= win32LeftAlt
	}
	if vk >= 0x21 && vk <= 0x2e {
		state |= win32Enhanced
	}
	down := 1
	if k.Action == vt.KeyRelease {
		down = 0
	}
	var b []byte
	for _, ch := range utf16.Encode([]rune(text)) {
		b = fmt.Appendf(b, "\x1b[%d;0;%d;%d;%d;1_", vk, ch, down, state)
	}
	return b
}
