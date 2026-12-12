//go:build windows

package device

import (
	"os"
	"syscall"
	"testing"
	"unsafe"
)

// IID_IDXGIDevice
var iidIDXGIDevice = [16]byte{0xfa, 0x77, 0xec, 0x54, 0x77, 0x13, 0xe6, 0x44, 0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}

// call calls method i of the COM interface obj.
func call(obj uintptr, i int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(*(*unsafe.Pointer)(unsafe.Pointer(&obj)))
	fn := *(*uintptr)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&vtbl)), i*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// TestNew checks that New gives a device and a context, and that the device
// is a DXGI device, which DirectComposition needs.
func TestNew(t *testing.T) {
	device, context, software, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer call(device, 2)
	defer call(context, 2)
	if device == 0 || context == 0 {
		t.Fatalf("device %#x, context %#x", device, context)
	}
	var dxgi uintptr
	if hr := call(device, 0, uintptr(unsafe.Pointer(&iidIDXGIDevice)), uintptr(unsafe.Pointer(&dxgi))); int32(uint32(hr)) < 0 {
		t.Fatalf("the device is no DXGI device: %#x", uint32(hr))
	}
	call(dxgi, 2)
	t.Logf("software (WARP): %v", software)
}

// TestDisplayAdapter checks that New makes the device on the adapter of the
// primary display, when DXGI names one and the user chose no GPU for the
// test binary.
func TestDisplayAdapter(t *testing.T) {
	if userChoseGPU() {
		t.Skip("the user chose a GPU for this binary")
	}
	adapter := displayAdapter()
	if adapter == 0 {
		t.Skip("no adapter shows the primary display")
	}
	want := adapterLUID(t, adapter)
	call(adapter, 2)
	device, context, software, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer call(device, 2)
	defer call(context, 2)
	if software {
		t.Fatal("New made a WARP device where a display adapter exists")
	}
	var dxgi, got uintptr
	if hr := call(device, 0, uintptr(unsafe.Pointer(&iidIDXGIDevice)), uintptr(unsafe.Pointer(&dxgi))); int32(uint32(hr)) < 0 {
		t.Fatalf("the device is no DXGI device: %#x", uint32(hr))
	}
	defer call(dxgi, 2)
	const getAdapter = 7 // IDXGIDevice
	if hr := call(dxgi, getAdapter, uintptr(unsafe.Pointer(&got))); int32(uint32(hr)) < 0 {
		t.Fatalf("GetAdapter: %#x", uint32(hr))
	}
	defer call(got, 2)
	if l := adapterLUID(t, got); l != want {
		t.Fatalf("device on adapter %#x, the primary display's is %#x", l, want)
	}
}

// adapterLUID returns the LUID of an IDXGIAdapter.
func adapterLUID(t *testing.T, adapter uintptr) uint64 {
	t.Helper()
	var desc struct { // DXGI_ADAPTER_DESC
		description                 [128]uint16
		vendor, device, subSys, rev uint32
		video, system, shared       uintptr
		luid                        uint64
	}
	const getDesc = 8 // IDXGIAdapter
	if hr := call(adapter, getDesc, uintptr(unsafe.Pointer(&desc))); int32(uint32(hr)) < 0 {
		t.Fatalf("GetDesc: %#x", uint32(hr))
	}
	t.Logf("adapter %q, vendor %#x", syscall.UTF16ToString(desc.description[:]), desc.vendor)
	return desc.luid
}

// TestGPUPreference checks which UserGpuPreferences values are the user's
// choice of a GPU.
func TestGPUPreference(t *testing.T) {
	for v, want := range map[string]bool{
		"":                 false,
		"GpuPreference=0;": false,
		"GpuPreference=1;": true,
		"GpuPreference=2;": true,
		"SwapEffectUpgradeEnable=1;GpuPreference=2;": true,
		"AutoHDREnable=1;GpuPreference=0;":           false,
		"SwapEffectUpgradeEnable=1;":                 false,
	} {
		if got := gpuPreferenceSet(v); got != want {
			t.Errorf("gpuPreferenceSet(%q) = %v, want %v", v, got, want)
		}
	}
}

// TestUserChoseGPU checks that a GPU chosen for the binary in Windows'
// graphics settings is read, and that New then lets Windows choose.
func TestUserChoseGPU(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	if userChoseGPU() {
		t.Skip("the user chose a GPU for this binary")
	}
	var key syscall.Handle
	path := syscall.StringToUTF16Ptr(`Software\Microsoft\DirectX\UserGpuPreferences`)
	var disposition uint32
	if r, _, _ := procRegCreateKeyEx.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(path)), 0, 0, 0, syscall.KEY_SET_VALUE, 0, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&disposition))); r != 0 {
		t.Skipf("RegCreateKeyEx: %d", r)
	}
	defer syscall.RegCloseKey(key)
	if disposition == 1 { // REG_CREATED_NEW_KEY
		defer procRegDeleteKey.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(path)))
	}
	name := syscall.StringToUTF16Ptr(exe)
	value, _ := syscall.UTF16FromString("GpuPreference=1;")
	if r, _, _ := procRegSetValueEx.Call(uintptr(key), uintptr(unsafe.Pointer(name)), 0, syscall.REG_SZ, uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)*2)); r != 0 {
		t.Fatalf("RegSetValueEx: %d", r)
	}
	defer procRegDeleteValue.Call(uintptr(key), uintptr(unsafe.Pointer(name)))
	if !userChoseGPU() {
		t.Fatal("GpuPreference=1; was not read as the user's choice")
	}
	device, context, _, err := New()
	if err != nil {
		t.Fatal(err)
	}
	call(context, 2)
	call(device, 2)
}

var (
	advapi32           = syscall.NewLazyDLL(SystemDir() + `\advapi32.dll`)
	procRegCreateKeyEx = advapi32.NewProc("RegCreateKeyExW")
	procRegSetValueEx  = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValue = advapi32.NewProc("RegDeleteValueW")
	procRegDeleteKey   = advapi32.NewProc("RegDeleteKeyW")
)
