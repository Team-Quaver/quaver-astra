//go:build linux && !android && (amd64 || arm64 || loong64) && !android

package gamepad

import (
	"cmp"
	"encoding/binary"
	"os"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/wait"
)

// uinput makes virtual input devices.
const (
	uiDevCreate  = 1<<0 | 'U'<<8 | 1 // _IO('U', 1)
	uiDevDestroy = 'U'<<8 | 2
	uiSetEvBit   = 1<<30 | 4<<16 | 'U'<<8 | 100
	uiSetKeyBit  = 1<<30 | 4<<16 | 'U'<<8 | 101
	uiSetAbsBit  = 1<<30 | 4<<16 | 'U'<<8 | 103
)

type uinputSetup struct {
	id   inputID
	name [80]byte
	ff   uint32
}

type uinputAbsSetup struct {
	code uint16
	_    uint16
	info absInfo
}

func uiDevSetup() uintptr { return 1<<30 | unsafe.Sizeof(uinputSetup{})<<16 | 'U'<<8 | 3 }
func uiAbsSetup() uintptr { return 1<<30 | unsafe.Sizeof(uinputAbsSetup{})<<16 | 'U'<<8 | 4 }

// A virtual pad, made with uinput, reads as the kernel's drivers report
// pads: its buttons by place, sticks, triggers and hat. It needs
// /dev/uinput and /dev/input, as in the Linux test container
// (MYGO_UINPUT=1).
func TestEvdev(t *testing.T) {
	if os.Getenv("MYGO_UINPUT") == "" {
		t.Skip("MYGO_UINPUT not set")
	}
	// A DualSense reports its left button, Square, as BTN_WEST; an Xbox
	// controller its left one, X, as BTN_X, BTN_NORTH's code.
	usual := evdevLayout{rx: absRX, ry: absRY, lt: absZ, rt: absRZ}
	t.Run("PlayStation", func(t *testing.T) { testEvdev(t, 0x054c, btnWest, usual) })
	t.Run("Xbox", func(t *testing.T) { testEvdev(t, 0x045e, btnNorth, usual) })
	t.Run("Steam Deck", func(t *testing.T) {
		testEvdev(t, 0x28de, btnNorth, evdevLayout{rx: absRX, ry: absRY, lt: absHat2Y, rt: absHat2X})
	})
	// Pads over Bluetooth, without a driver of their own: Xbox, SteelSeries.
	hid := evdevLayout{rx: absZ, ry: absRZ, lt: absBrake, rt: absGas, numbered: true}
	t.Run("Xbox over Bluetooth", func(t *testing.T) { testEvdev(t, 0x045e, btnNorth, hid) })
	t.Run("HID", func(t *testing.T) { testEvdev(t, 0x1038, btnNorth, hid) })
	// 8BitDo's have X on top, under their own vendor ID or, the older ones,
	// another's.
	t.Run("8BitDo", func(t *testing.T) { testEvdev(t, 0x2dc8, btnWest, hid) })
	hid.name = "8Bitdo SFC30 GamePad"
	t.Run("8BitDo of old", func(t *testing.T) { testEvdev(t, 0x2810, btnWest, hid) })
}

// An evdevLayout is where a pad has its right stick and its triggers,
// whether its buttons are numbered through, BTN_C too, and its name, if not
// "Virtual Pad".
type evdevLayout struct {
	rx, ry, lt, rt uint16
	numbered       bool
	name           string
}

func testEvdev(t *testing.T, vendor uint16, west uint16, l evdevLayout) {
	fd, err := syscall.Open("/dev/uinput", syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Skip(err)
	}
	defer syscall.Close(fd)
	set := func(req uintptr, v int) {
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(v)); e != 0 {
			t.Fatalf("ioctl %#x %d: %v", req, v, e)
		}
	}
	set(uiSetEvBit, evKey)
	set(uiSetEvBit, evAbs)
	for _, k := range []int{btnSouth, btnEast, btnNorth, btnWest, btnTL, btnTR, btnSelect, btnStart, btnMode, btnThumbL, btnThumbR} {
		set(uiSetKeyBit, k)
	}
	if l.numbered {
		set(uiSetKeyBit, btnC)
	}
	axes := map[uint16]absInfo{
		absX: {minimum: -32768, maximum: 32767}, absY: {minimum: -32768, maximum: 32767},
		l.rx: {minimum: -32768, maximum: 32767}, l.ry: {minimum: -32768, maximum: 32767},
		l.lt: {maximum: 255}, l.rt: {maximum: 255},
		absHat0X: {minimum: -1, maximum: 1}, absHat0Y: {minimum: -1, maximum: 1},
	}
	for code, info := range axes {
		set(uiSetAbsBit, int(code))
		s := uinputAbsSetup{code: code, info: info}
		if !ioctl(fd, uiAbsSetup(), unsafe.Pointer(&s)) {
			t.Fatal("UI_ABS_SETUP")
		}
	}
	setup := uinputSetup{id: inputID{bustype: 3, vendor: vendor, product: 0x0ce6}}
	name := cmp.Or(l.name, "Virtual Pad")
	copy(setup.name[:], name)
	if !ioctl(fd, uiDevSetup(), unsafe.Pointer(&setup)) {
		t.Fatal("UI_DEV_SETUP")
	}
	set(uiDevCreate, 0)
	// Destroyed by the test, unless it fails first.
	defer syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uiDevDestroy, 0)

	var pad *Pad
	wait.Until(t, "the virtual pad", func() bool {
		scanned = time.Time{}
		for _, p := range Pads() {
			if p.Name() == name {
				pad = p
			}
		}
		return pad != nil
	})
	emit := func(typ, code uint16, value int32) {
		var e [24]byte
		binary.LittleEndian.PutUint16(e[16:], typ)
		binary.LittleEndian.PutUint16(e[18:], code)
		binary.LittleEndian.PutUint32(e[20:], uint32(value))
		if _, err := syscall.Write(fd, e[:]); err != nil {
			t.Fatal(err)
		}
	}
	emit(evKey, btnSouth, 1)
	emit(evKey, west, 1)
	emit(evAbs, absX, 32767)
	emit(evAbs, l.ry, -32768)
	emit(evAbs, l.rt, 255)
	emit(evAbs, absHat0Y, -1)
	emit(0, 0, 0) // SYN_REPORT
	// State drains what the kernel passed on so far: wait until it has.
	wait.Until(t, "the report read", func() bool { return pad.State().Axes[LeftX] >= 0.99 })
	s := pad.State()
	for _, b := range []Button{South, West, RightTrigger, Up} {
		if !s.Pressed(b) {
			t.Errorf("button %d not pressed: %v", b, s.Buttons)
		}
	}
	for _, b := range []Button{East, North, LeftTrigger, Down} {
		if s.Pressed(b) {
			t.Errorf("button %d pressed: %v", b, s.Buttons)
		}
	}
	if s.Axes[LeftX] < 0.99 || s.Axes[RightY] > -0.99 || s.Axes[LeftY] < -0.01 || s.Axes[LeftY] > 0.01 {
		t.Errorf("axes %v", s.Axes)
	}
	emit(evKey, btnSouth, 0)
	emit(0, 0, 0)
	wait.Until(t, "South released", func() bool { return !pad.State().Pressed(South) })
	set(uiDevDestroy, 0)
	wait.Until(t, "the pad disconnected once destroyed", func() bool { pad.State(); return !pad.Connected() })
}

func TestEvdevLayouts(t *testing.T) {
	keysWithC := make([]byte, keyMax/8+1)
	keysWithC[btnC/8] |= 1 << (btnC % 8)
	keysNoC := make([]byte, keyMax/8+1)

	for _, tc := range []struct {
		name   string
		vendor uint16
		title  string
		drv    string
		keys   []byte
		want   bool
	}{
		{"PlayStation", 0x054c, "DualSense", "playstation", keysNoC, false},
		{"Xbox USB", 0x045e, "Xbox Controller", "xpad", keysNoC, true},
		{"Steam Deck", 0x28de, "Steam Deck", "hid-steam", keysNoC, true},
		{"Xbox over Bluetooth", 0x045e, "Xbox Wireless Controller", "", keysWithC, true},
		{"HID SteelSeries", 0x1038, "Stratus Duo", "", keysWithC, true},
		{"8BitDo", 0x2dc8, "8BitDo Pro 2", "", keysWithC, false},
		{"8BitDo of old", 0x2810, "8Bitdo SFC30 GamePad", "", keysWithC, false},
		{"8BitDo XInput", 0x045e, "8BitDo Ultimate", "", keysWithC, true},
	} {
		if got := isXboxLayout(tc.vendor, tc.title, tc.drv, tc.keys); got != tc.want {
			t.Errorf("%s: isXboxLayout = %v, want %v", tc.name, got, tc.want)
		}
	}

	readEvents := func(t *testing.T, d *evdevPad, events [][3]int32) State {
		t.Helper()
		var fds [2]int
		if err := syscall.Pipe(fds[:]); err != nil {
			t.Fatal(err)
		}
		defer syscall.Close(fds[0])
		defer syscall.Close(fds[1])
		if err := syscall.SetNonblock(fds[0], true); err != nil {
			t.Fatal(err)
		}
		d.fd = fds[0]
		d.buf = make([]byte, 24*64)
		for _, ev := range events {
			var b [24]byte
			binary.LittleEndian.PutUint16(b[16:], uint16(ev[0]))
			binary.LittleEndian.PutUint16(b[18:], uint16(ev[1]))
			binary.LittleEndian.PutUint32(b[20:], uint32(ev[2]))
			if _, err := syscall.Write(fds[1], b[:]); err != nil {
				t.Fatal(err)
			}
		}
		var s State
		if !d.read(&s) {
			t.Fatal("evdevPad.read returned false")
		}
		return s
	}

	t.Run("Steam Deck hat2 triggers", func(t *testing.T) {
		d := &evdevPad{xbox: true}
		d.hasAbs[absHat2Y] = true
		d.abs[absHat2Y] = absInfo{minimum: 0, maximum: 255}
		d.hasAbs[absHat2X] = true
		d.abs[absHat2X] = absInfo{minimum: 0, maximum: 255}
		s := readEvents(t, d, [][3]int32{
			{evAbs, absHat2Y, 255},
			{evAbs, absHat2X, 128},
		})
		if s.Buttons[LeftTrigger] < 0.99 || s.Buttons[RightTrigger] < 0.49 || s.Buttons[RightTrigger] > 0.51 {
			t.Fatalf("triggers = (%v, %v), want (~1, ~0.5)", s.Buttons[LeftTrigger], s.Buttons[RightTrigger])
		}
	})

	t.Run("Bluetooth HID brake/gas triggers and X/Y", func(t *testing.T) {
		d := &evdevPad{xbox: true, rightOnZ: true}
		d.hasAbs[absZ] = true
		d.abs[absZ] = absInfo{minimum: -32768, maximum: 32767}
		d.hasAbs[absRZ] = true
		d.abs[absRZ] = absInfo{minimum: -32768, maximum: 32767}
		d.hasAbs[absBrake] = true
		d.abs[absBrake] = absInfo{minimum: 0, maximum: 1023}
		d.hasAbs[absGas] = true
		d.abs[absGas] = absInfo{minimum: 0, maximum: 1023}
		s := readEvents(t, d, [][3]int32{
			{evKey, btnNorth, 1},
			{evAbs, absRZ, -32768},
			{evAbs, absBrake, 1023},
			{evAbs, absGas, 1023},
		})
		if !s.Pressed(West) || s.Pressed(North) {
			t.Errorf("X/Y buttons wrong: West=%v North=%v", s.Buttons[West], s.Buttons[North])
		}
		if s.Axes[RightY] > -0.99 {
			t.Errorf("RightY = %v, want -1", s.Axes[RightY])
		}
		if s.Buttons[LeftTrigger] < 0.99 || s.Buttons[RightTrigger] < 0.99 {
			t.Errorf("triggers = (%v, %v), want (~1, ~1)", s.Buttons[LeftTrigger], s.Buttons[RightTrigger])
		}
	})

	t.Run("signed hat2 is not a trigger", func(t *testing.T) {
		d := &evdevPad{}
		d.hasAbs[absHat2X] = true
		d.abs[absHat2X] = absInfo{minimum: -1, maximum: 1}
		d.hasAbs[absHat2Y] = true
		d.abs[absHat2Y] = absInfo{minimum: -1, maximum: 1}
		s := readEvents(t, d, [][3]int32{
			{evAbs, absHat2X, 0},
			{evAbs, absHat2Y, 0},
		})
		if s.Buttons[LeftTrigger] != 0 || s.Buttons[RightTrigger] != 0 {
			t.Fatalf("signed hat2 read as triggers: (%v, %v)", s.Buttons[LeftTrigger], s.Buttons[RightTrigger])
		}
	})
}
