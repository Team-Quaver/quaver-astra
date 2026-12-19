//go:build windows && (amd64 || arm64)

package windows

import (
	"testing"
	"unsafe"
)

func TestForeignContentSize(t *testing.T) {
	// 1. Nil content safely returns (0, 0).
	if w, h := (&window{}).contentSize(); w != 0 || h != 0 {
		t.Fatalf("nil contentSize = (%d, %d), want (0, 0)", w, h)
	}

	// 2. A non-IDXGISwapChain1 COM object (e.g. IDCompositionVisual) safely returns (0, 0) via QueryInterface.
	var dcomp, vis uintptr
	if err := procDCompositionCreateDevice2.Find(); err == nil {
		if hr, _, _ := procDCompositionCreateDevice2.Call(0, uintptr(unsafe.Pointer(&iidIDCompositionDevice)), uintptr(unsafe.Pointer(&dcomp))); !failed(hr) {
			defer release(dcomp)
			if !failed(comCall(dcomp, dcompDevCreateVisual, uintptr(unsafe.Pointer(&vis)))) && vis != 0 {
				defer release(vis)
				if w, h := (&window{content: vis}).contentSize(); w != 0 || h != 0 {
					t.Fatalf("non-swapchain contentSize = (%d, %d), want (0, 0)", w, h)
				}
			}
		}
	}

	// 3. A real IDXGISwapChain1 (CreateSwapChainForComposition) returns its exact physical size and updates after ResizeBuffers.
	d3d11CreateDevice := systemDLL("d3d11.dll").NewProc("D3D11CreateDevice")
	createDXGIFactory2 := systemDLL("dxgi.dll").NewProc("CreateDXGIFactory2")
	if err := d3d11CreateDevice.Find(); err != nil {
		t.Skip("d3d11.dll unavailable")
	}
	if err := createDXGIFactory2.Find(); err != nil {
		t.Skip("dxgi.dll unavailable")
	}

	const (
		driverHardware = 1
		driverWarp     = 5
		sdkVersion     = 7
		bgraSupport    = 0x20
	)
	var dev, ctx uintptr
	hr, _, _ := d3d11CreateDevice.Call(0, driverHardware, 0, bgraSupport, 0, 0, sdkVersion, uintptr(unsafe.Pointer(&dev)), 0, uintptr(unsafe.Pointer(&ctx)))
	if failed(hr) {
		hr, _, _ = d3d11CreateDevice.Call(0, driverWarp, 0, bgraSupport, 0, 0, sdkVersion, uintptr(unsafe.Pointer(&dev)), 0, uintptr(unsafe.Pointer(&ctx)))
	}
	if failed(hr) {
		t.Skipf("D3D11CreateDevice failed: %#x", uint32(hr))
	}
	defer release(ctx)
	defer release(dev)

	iidIDXGIFactory2 := guid("50c83a1c-e072-4c48-87b0-3630fa36a6d0")
	var factory uintptr
	hr, _, _ = createDXGIFactory2.Call(0, uintptr(unsafe.Pointer(&iidIDXGIFactory2)), uintptr(unsafe.Pointer(&factory)))
	if failed(hr) {
		t.Fatalf("CreateDXGIFactory2 failed: %#x", uint32(hr))
	}
	defer release(factory)

	type swapChainDesc1 struct {
		Width, Height uint32
		Format        uint32
		Stereo        int32
		SampleCount   uint32
		SampleQuality uint32
		BufferUsage   uint32
		BufferCount   uint32
		Scaling       uint32
		SwapEffect    uint32
		AlphaMode     uint32
		Flags         uint32
	}
	desc := swapChainDesc1{
		Width:       320,
		Height:      180,
		Format:      28, // DXGI_FORMAT_R8G8B8A8_UNORM
		SampleCount: 1,
		BufferUsage: 0x20, // DXGI_USAGE_RENDER_TARGET_OUTPUT
		BufferCount: 2,
		Scaling:     0, // DXGI_SCALING_STRETCH
		SwapEffect:  3, // DXGI_SWAP_EFFECT_FLIP_SEQUENTIAL
		AlphaMode:   1, // DXGI_ALPHA_MODE_PREMULTIPLIED
	}
	const factoryCreateSwapChainForComposition = 24
	const swapChainResizeBuffers = 13
	var sc uintptr
	if hr := comCall(factory, factoryCreateSwapChainForComposition, dev, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&sc))); failed(hr) {
		t.Fatalf("CreateSwapChainForComposition failed: %#x", uint32(hr))
	}
	defer release(sc)

	w := &window{content: sc}
	if gotW, gotH := w.contentSize(); gotW != 320 || gotH != 180 {
		t.Fatalf("initial contentSize = (%d, %d), want (320, 180)", gotW, gotH)
	}
	if hr := comCall(sc, swapChainResizeBuffers, 0, 640, 360, 28, 0); failed(hr) {
		t.Fatalf("ResizeBuffers failed: %#x", uint32(hr))
	}
	if gotW, gotH := w.contentSize(); gotW != 640 || gotH != 360 {
		t.Fatalf("resized contentSize = (%d, %d), want (640, 360)", gotW, gotH)
	}
}
