//go:build windows

package device

import (
	"sync"
	"syscall"
	"unsafe"
)

// Lease keeps a device and its immediate context alive until Release.
// Window renderers and the Windows compositor share a hardware device.
// Leases for software devices each own an independent device.
type Lease struct {
	Device, Context uintptr
	Software        bool
	hardware        *sharedHardware
}

type sharedHardware struct {
	device, context uintptr
	refs            int
}

var hardwarePool struct {
	sync.Mutex
	current *sharedHardware
}

// Acquire borrows the window hardware device or makes one. If hardware
// creation fails, it makes a WARP device.
func Acquire() (*Lease, error) {
	if d, err := AcquireOnGPU(); err == nil {
		return d, nil
	}
	return AcquireWARP()
}

// AcquireWARP makes a lease for an independent software device.
func AcquireWARP() (*Lease, error) {
	dev, ctx, _, err := create(0, warp)
	if err != nil {
		return nil, err
	}
	return &Lease{Device: dev, Context: ctx, Software: true}, nil
}

// AcquireOnGPU borrows the window hardware device, without a software
// fallback. A removed device stays alive until its borrowers release it.
func AcquireOnGPU() (*Lease, error) {
	hardwarePool.Lock()
	defer hardwarePool.Unlock()
	d := hardwarePool.current
	const getDeviceRemovedReason = 39 // ID3D11Device
	if d != nil && int32(deviceCall(d.device, getDeviceRemovedReason)) < 0 {
		hardwarePool.current, d = nil, nil
	}
	if d == nil {
		dev, ctx, err := NewOnGPU()
		if err != nil {
			return nil, err
		}
		ProtectContext(dev)
		d = &sharedHardware{device: dev, context: ctx}
		hardwarePool.current = d
	}
	d.refs++
	return &Lease{Device: d.device, Context: d.context, hardware: d}, nil
}

// Invalidate retires the hardware device after a borrower detects removal.
func (l *Lease) Invalidate() {
	if l.hardware == nil {
		return
	}
	hardwarePool.Lock()
	defer hardwarePool.Unlock()
	if hardwarePool.current == l.hardware {
		hardwarePool.current = nil
	}
}

// Replaced reports whether a borrower retired the shared hardware device.
func (l *Lease) Replaced() bool {
	if l.hardware == nil {
		return false
	}
	hardwarePool.Lock()
	defer hardwarePool.Unlock()
	return hardwarePool.current != l.hardware
}

// Release drops this lease. The last lease releases the native objects.
func (l *Lease) Release() {
	hardwarePool.Lock()
	defer hardwarePool.Unlock()
	if l.Device == 0 {
		return
	}
	dev, ctx := l.Device, l.Context
	l.Device, l.Context = 0, 0
	if d := l.hardware; d != nil {
		if d.refs--; d.refs > 0 {
			return
		}
		if hardwarePool.current == d {
			hardwarePool.current = nil
		}
	}
	const release = 2 // IUnknown
	deviceCall(ctx, release)
	deviceCall(dev, release)
}

// ProtectContext serializes immediate context calls with DXGI operations
// that can run on another thread.
func ProtectContext(dev uintptr) {
	// DXGI may present or resize on another thread. The immediate context's
	// drawing and uploads stay on the main thread.
	iid := struct {
		a    uint32
		b, c uint16
		d    [8]byte
	}{0x9b7e4e00, 0x342c, 0x4106, [8]byte{0xa1, 0x9f, 0x4f, 0x27, 0x04, 0xf6, 0x89, 0xf0}} // IID_ID3D10Multithread
	var mt uintptr
	const queryInterface, release, setMultithreadProtected = 0, 2, 5
	if int32(deviceCall(dev, queryInterface, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&mt)))) >= 0 {
		deviceCall(mt, setMultithreadProtected, 1)
		deviceCall(mt, release)
	}
}

// Keep Go storage passed as a COM out-parameter alive until the call returns.
//
//go:uintptrescapes
func deviceCall(object uintptr, index int, args ...uintptr) uintptr {
	vtable := *(*uintptr)(*(*unsafe.Pointer)(unsafe.Pointer(&object)))
	method := *(*uintptr)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&vtable)), index*int(unsafe.Sizeof(object))))
	result, _, _ := syscall.SyscallN(method, append([]uintptr{object}, args...)...)
	return result
}
