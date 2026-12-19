//go:build windows

package d3d11

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"unsafe"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/gpu/d3d11/device"
)

// The renderers of a process share one Direct3D 11 device and its
// immediate context (#1517): a device costs the driver tens of megabytes,
// which a device for each window would cost each window. So do what never
// changes once made, the shaders, the input layout and the states, while
// each renderer keeps its swap chain and what its frames change: its
// buffers, textures and queries. The Windows compositor borrows the same
// hardware device, which goes with its last borrower.
//
// Renderers draw on the main thread, one frame at a time, so the context
// they share needs no lock of theirs (Frames, which draws on threads of
// its own, has a device of its own: ownDevice), and each frame binds all
// the state it draws with. The device is multithread protected all the same
// (ID3D10Multithread): Direct3D then serializes each call to the context
// with DXGI's calls on the device's swap chains, so that a swap chain may
// present or resize its buffers on another thread while other windows draw.
//
// When the GPU device is removed (a driver update, a GPU reset), a
// renderer's next present fails and the window makes another renderer
// (ui's windowHost.render): the first one made finds the device removed
// and makes a new one, which the renderers made after it share. The others
// find the device they hold replaced as they next draw (Render), and fail
// so that their windows make them again on the new one, as they would on
// a device of their own that failed. A device made with WARP, for want of
// a GPU, is replaced the same way as a renderer is made once the GPU can
// make one again, as ui does from time to time while drawing in software.

// sharedDevice is the device renderers share, with what they draw with
// that never changes.
type sharedDevice struct {
	device, ctx, ctx1, factory uintptr
	warp                       bool
	lease                      *device.Lease // nil for Frames, which own the native objects
	// refs counts the renderers holding the device, and idle those of
	// them that trimmed and drew nothing since (Renderer.TrimIdle), under
	// devices' lock.
	refs, idle int

	vs, ps, layout                             uintptr
	blend, holeBlend, overBlend, overHoleBlend uintptr
	raster, samp                               uintptr
	passVS, downPS, blurPS                     uintptr
	classes                                    [1 << gpu.NumClasses]*classPipe
	compileClasses                             bool
}

// devices holds the device new renderers share, nil before the first or
// after the last renderer released it, or when it was found removed.
var devices struct {
	sync.Mutex
	current *sharedDevice
}

// errDeviceReplaced is Render's error for a renderer whose device another
// one replaced, removed or drawing with WARP.
var errDeviceReplaced = errors.New("d3d11: the device shared by the windows was made again")

// deviceRemoved reports whether the GPU device of d was removed; tests
// replace it.
var deviceRemoved = func(d *sharedDevice) bool {
	const devGetDeviceRemovedReason = 39
	return call(d.device, devGetDeviceRemovedReason) != 0
}

// newDeviceOnGPU makes a device on the GPU only, for one drawing with WARP
// to be replaced; tests replace it.
var newDeviceOnGPU = device.AcquireOnGPU
var newDevice = device.Acquire

// acquireDevice returns the device new renderers share, which the caller
// releases with releaseDevice: the current one, or a new one where there
// is none, it was removed, or it draws with WARP and the GPU can make one
// now.
func acquireDevice() (*sharedDevice, error) {
	awaitPrepared()
	if held := takePrepared(); held != nil {
		// The renderer holds the device in Prepare's place (or the one
		// that replaced it, freeing it), once devices' lock is let go.
		defer releaseDevice(held)
	}
	devices.Lock()
	defer devices.Unlock()
	d := devices.current
	if d != nil && (deviceRemoved(d) || d.lease.Replaced()) {
		d.lease.Invalidate()
		devices.current, d = nil, nil
	}
	if d != nil && d.warp {
		if n, err := newWindowDevice(newDeviceOnGPU()); err == nil {
			devices.current, d = n, n
		}
	}
	if d == nil {
		var err error
		if d, err = newWindowDevice(newDevice()); err != nil {
			return nil, err
		}
		devices.current = d
	}
	d.refs++
	return d, nil
}

// prepared holds the device Prepare makes off the main thread: busy while
// it is made, with the functions to run then, and made, held for the next
// renderer, which takes its count of it (acquireDevice).
var prepared struct {
	sync.Mutex
	busy  bool
	ready []func()
	held  *sharedDevice
	// done is closed once the device made while busy is (or failed to
	// be).
	done chan struct{}
}

// Prepare reports whether the device renderers share is made, so that a
// renderer made now draws at once. Where it is not, it makes it on another
// goroutine, and ready, unless nil, runs there once it is, or failed to be
// (a renderer made then makes it again, or reports why it cannot).
//
// The first D3D11CreateDevice of a process takes 30 to 80 ms on most
// machines, and up to a second on some drivers (#2688), all of which a
// window's first frame would otherwise wait out on the main thread before
// the window shows. Only the device is made there, which Direct3D lets any
// thread make (the device is not single-threaded): the swap chains, of the
// windows, are made on the main thread with the renderers' first frames.
func Prepare(ready func()) bool {
	devices.Lock()
	made := devices.current != nil
	devices.Unlock()
	if made {
		return true
	}
	prepared.Lock()
	defer prepared.Unlock()
	if prepared.held != nil {
		return true
	}
	if ready != nil {
		prepared.ready = append(prepared.ready, ready)
	}
	if !prepared.busy {
		prepared.busy, prepared.done = true, make(chan struct{})
		go prepareDevice()
	}
	return false
}

// prepareDevice makes the device for Prepare, without holding devices'
// lock meanwhile: the renderers drawing on a device found removed check
// it as they draw.
func prepareDevice() {
	d, err := newWindowDevice(newDevice())
	if err == nil {
		devices.Lock()
		if devices.current == nil {
			devices.current = d
			d.refs++
		} else {
			// A renderer made one meanwhile, on the main thread.
			d.free()
			d = nil
		}
		devices.Unlock()
	}
	prepared.Lock()
	prepared.held = d
	ready, done := prepared.ready, prepared.done
	prepared.ready, prepared.busy, prepared.done = nil, false, nil
	prepared.Unlock()
	close(done)
	for _, f := range ready {
		f()
	}
}

// awaitPrepared returns once the device Prepare is making, if it is, is
// made, for the renderer the caller makes to draw on it rather than make
// another meanwhile: the first renderer of a window whose frames show
// through DirectComposition (a material, a web view) is made with its
// first frame, which does not wait for Prepare as other windows' do, and
// making the device twice at once, each building the shaders and states,
// delayed the window (#3162). The goroutine making the device needs
// nothing of the main thread, and the device it makes is no later than
// one made here instead would be.
func awaitPrepared() {
	prepared.Lock()
	done := prepared.done
	prepared.Unlock()
	if done != nil {
		awaitingPrepared()
		<-done
	}
}

// awaitingPrepared tells that a renderer waits for the device Prepare is
// making; tests replace it.
var awaitingPrepared = func() {}

// takePrepared returns the device Prepare made, with the count it holds of
// it, for the renderer the caller makes; nil when there is none.
func takePrepared() *sharedDevice {
	prepared.Lock()
	defer prepared.Unlock()
	d := prepared.held
	prepared.held = nil
	return d
}

func newWindowDevice(lease *device.Lease, err error) (*sharedDevice, error) {
	if err != nil {
		return nil, err
	}
	return newSharedDevice(lease.Device, lease.Context, lease.Software, lease)
}

// ownDevice returns a device of the caller's own, which no other renderer
// shares, for a renderer drawing on a thread of its own, as Frames does
// for videos, on as many threads as a render draws frames at once: the
// immediate context of a shared device is drawn with on the main thread
// alone. Multithread protection serializes each call to it, not the
// calls that set a frame's state and draw with it, which would interleave
// with another thread's. The caller releases it with releaseDevice.
func ownDevice() (*sharedDevice, error) {
	dev, ctx, warp, err := device.New()
	if err != nil {
		return nil, err
	}
	d, err := newSharedDevice(dev, ctx, warp, nil)
	if err != nil {
		return nil, err
	}
	d.refs = 1
	return d, nil
}

// releaseDevice lets go of d, freeing it with the last renderer holding it.
func releaseDevice(d *sharedDevice) {
	devices.Lock()
	defer devices.Unlock()
	if d.refs--; d.refs > 0 {
		return
	}
	if devices.current == d {
		devices.current = nil
	}
	d.free()
}

// idled counts a renderer of d as idle, and reports whether all are.
func (d *sharedDevice) idled() bool {
	devices.Lock()
	defer devices.Unlock()
	d.idle++
	return d.idle >= d.refs
}

// busy counts a renderer of d that was idle as drawing again.
func (d *sharedDevice) busy() {
	devices.Lock()
	defer devices.Unlock()
	d.idle--
}

// trim has the driver free what it keeps for drawing on d, its own memory
// of the frames drawn, which it would keep for those to come: what
// Microsoft asks of apps no longer drawing (IDXGIDevice3::Trim, Windows
// 8.1 and later). The context must have let go of what it bound first
// (ClearState).
func (d *sharedDevice) trim() {
	var dxgiDev3 uintptr
	if failed(call(d.device, 0, uintptr(unsafe.Pointer(&iidIDXGIDevice3)), uintptr(unsafe.Pointer(&dxgiDev3)))) {
		return
	}
	call(dxgiDev3, dxgiDevTrim)
	free(&dxgiDev3)
}

// replaced reports whether renderers made now share another device than d.
func (d *sharedDevice) replaced() bool {
	devices.Lock()
	defer devices.Unlock()
	return devices.current != d || d.lease.Replaced()
}

// newSharedDevice makes what renderers draw with on the device dev, whose
// immediate context is ctx. On failure it releases the lease or the device
// and context the caller gave it.
func newSharedDevice(dev, ctx uintptr, warp bool, lease *device.Lease) (*sharedDevice, error) {
	d := &sharedDevice{device: dev, ctx: ctx, warp: warp, lease: lease}
	if err := d.init(); err != nil {
		d.free()
		return nil, err
	}
	return d, nil
}

func (d *sharedDevice) init() error {
	if d.lease == nil || d.warp {
		device.ProtectContext(d.device)
	}
	// The factory that made the device's adapter makes the swap chains.
	var dxgiDev, adapter uintptr
	if failed(call(d.device, 0, uintptr(unsafe.Pointer(&iidIDXGIDevice)), uintptr(unsafe.Pointer(&dxgiDev)))) {
		return errors.New("d3d11: no DXGI device")
	}
	defer free(&dxgiDev)
	// One frame queued ahead of the screen, not three: a frame shows the
	// input of when it was drawn while frames follow each other, as when
	// scrolling or animating.
	var dxgiDev1 uintptr
	if !failed(call(d.device, 0, uintptr(unsafe.Pointer(&iidIDXGIDevice1)), uintptr(unsafe.Pointer(&dxgiDev1)))) {
		call(dxgiDev1, dxgiDevSetMaxLatency, 1)
		free(&dxgiDev1)
	}
	if noPartial || failed(call(d.ctx, 0, uintptr(unsafe.Pointer(&iidID3D11DeviceContext1)), uintptr(unsafe.Pointer(&d.ctx1)))) {
		d.ctx1 = 0
	}
	if failed(call(dxgiDev, dxgiDevGetAdapter, uintptr(unsafe.Pointer(&adapter)))) {
		return errors.New("d3d11: no adapter")
	}
	defer free(&adapter)
	if failed(call(adapter, dxgiGetParent, uintptr(unsafe.Pointer(&iidIDXGIFactory2)), uintptr(unsafe.Pointer(&d.factory)))) {
		return errors.New("d3d11: DXGI 1.2 is required")
	}

	// The shaders compiled ahead of time, or from shader.hlsl when they are
	// older or a test asks (compileShaders), as the device is made.
	code, err := shaderCode()
	if err != nil {
		return err
	}
	d.compileClasses = sourceSum() != shaderSum || compileShaders
	vsCode := code.vs
	for _, s := range []struct {
		code []byte
		out  *uintptr
		vtbl int
		name string
	}{{code.vs, &d.vs, devCreateVertexShader, "vertex"}, {code.ps, &d.ps, devCreatePixelShader, "pixel"},
		{code.passVS, &d.passVS, devCreateVertexShader, "pass vertex"}, {code.down, &d.downPS, devCreatePixelShader, "down"},
		{code.blur, &d.blurPS, devCreatePixelShader, "blur"}} {
		if len(s.code) == 0 || failed(call(d.device, s.vtbl, uintptr(unsafe.Pointer(&s.code[0])), uintptr(len(s.code)), 0, uintptr(unsafe.Pointer(s.out)))) {
			return fmt.Errorf("d3d11: cannot create the %s shader", s.name)
		}
	}
	names := []string{"RECT", "RADII", "INNER", "COLOR", "COLOR", "COLOR", "GRAD", "UV", "CLIP", "CLIPR", "PARAMS", "TRANSFORM", "TRANSFORM", "TRANSFORM"}
	indices := []uint32{0, 0, 0, 0, 1, 2, 0, 0, 0, 0, 0, 0, 1, 2}
	elems := make([]inputElement, len(names))
	cstr := make([][]byte, len(names))
	for i, n := range names {
		cstr[i] = append([]byte(n), 0)
		elems[i] = inputElement{SemanticName: &cstr[i][0], SemanticIndex: indices[i], Format: formatR32G32B32A32Float,
			AlignedByteOffset: uint32(16 * i), InputSlotClass: 1, InstanceDataStepRate: 1}
	}
	if failed(call(d.device, devCreateInputLayout, uintptr(unsafe.Pointer(&elems[0])), uintptr(len(elems)),
		uintptr(unsafe.Pointer(&vsCode[0])), uintptr(len(vsCode)), uintptr(unsafe.Pointer(&d.layout)))) {
		return errors.New("d3d11: cannot create the input layout")
	}

	// Dual-source blending: the destination times one minus the shader's
	// second color, the source's alpha of each channel (D3D11_BLEND_ONE,
	// D3D11_BLEND_INV_SRC1_COLOR and D3D11_BLEND_INV_SRC1_ALPHA).
	bd := blendDesc{}
	bd.RenderTarget[0] = rtBlend{BlendEnable: 1, SrcBlend: 2, DestBlend: 17, BlendOp: 1, SrcBlendAlpha: 2, DestBlendAlpha: 19, BlendOpAlpha: 1, WriteMask: 0xf}
	if failed(call(d.device, devCreateBlendState, uintptr(unsafe.Pointer(&bd)), uintptr(unsafe.Pointer(&d.blend)))) {
		return errors.New("d3d11: cannot create the blend state")
	}
	// Holes take none of the source (D3D11_BLEND_ZERO).
	bd.RenderTarget[0].SrcBlend, bd.RenderTarget[0].SrcBlendAlpha = 1, 1
	if failed(call(d.device, devCreateBlendState, uintptr(unsafe.Pointer(&bd)), uintptr(unsafe.Pointer(&d.holeBlend)))) {
		return errors.New("d3d11: cannot create the blend state of holes")
	}
	// One color: its alpha is the source's (D3D11_BLEND_INV_SRC_ALPHA).
	bd.RenderTarget[0].SrcBlend, bd.RenderTarget[0].DestBlend, bd.RenderTarget[0].SrcBlendAlpha, bd.RenderTarget[0].DestBlendAlpha = 2, 6, 2, 6
	if failed(call(d.device, devCreateBlendState, uintptr(unsafe.Pointer(&bd)), uintptr(unsafe.Pointer(&d.overBlend)))) {
		return errors.New("d3d11: cannot create the blend state of one color")
	}
	bd.RenderTarget[0].SrcBlend, bd.RenderTarget[0].SrcBlendAlpha = 1, 1
	if failed(call(d.device, devCreateBlendState, uintptr(unsafe.Pointer(&bd)), uintptr(unsafe.Pointer(&d.overHoleBlend)))) {
		return errors.New("d3d11: cannot create the blend state of holes of one color")
	}
	rd := rasterizerDesc{FillMode: 3, CullMode: 1, DepthClip: 1, Scissor: 1}
	if failed(call(d.device, devCreateRasterizerState, uintptr(unsafe.Pointer(&rd)), uintptr(unsafe.Pointer(&d.raster)))) {
		return errors.New("d3d11: cannot create the rasterizer state")
	}
	sd := samplerDesc{Filter: 0x15, AddressU: 3, AddressV: 3, AddressW: 3, ComparisonFunc: 1, MaxLOD: math.MaxFloat32}
	if failed(call(d.device, devCreateSamplerState, uintptr(unsafe.Pointer(&sd)), uintptr(unsafe.Pointer(&d.samp)))) {
		return errors.New("d3d11: cannot create the sampler")
	}
	return nil
}

func (d *sharedDevice) free() {
	if d.ctx != 0 {
		call(d.ctx, ctxClearState)
		call(d.ctx, ctxFlush)
	}
	for _, s := range classShaders {
		if p := d.classes[s.classes]; p != nil {
			free(&p.vs)
			free(&p.ps)
		}
	}
	d.classes = [len(d.classes)]*classPipe{}
	for _, p := range []*uintptr{&d.samp, &d.raster, &d.overHoleBlend, &d.overBlend, &d.holeBlend, &d.blend, &d.layout,
		&d.blurPS, &d.downPS, &d.passVS, &d.ps, &d.vs, &d.factory, &d.ctx1} {
		free(p)
	}
	if d.lease != nil {
		d.lease.Release()
		d.lease = nil
		d.ctx, d.device = 0, 0
		return
	}
	free(&d.ctx)
	free(&d.device)
}

// useDevice has r draw on d, with what d holds.
func (r *Renderer) useDevice(d *sharedDevice) {
	r.dev = d
	r.device, r.ctx, r.ctx1, r.factory, r.warp = d.device, d.ctx, d.ctx1, d.factory, d.warp
	r.maxTexture = 8192
	if r.device != 0 && uint32(call(r.device, devGetFeatureLevel)) >= 0xb000 { // 11_0
		r.maxTexture = 16384
	}
	r.vs, r.ps, r.layout = d.vs, d.ps, d.layout
	r.blend, r.holeBlend, r.overBlend, r.overHoleBlend = d.blend, d.holeBlend, d.overBlend, d.overHoleBlend
	r.raster, r.samp = d.raster, d.samp
	r.passVS, r.downPS, r.blurPS = d.passVS, d.downPS, d.blurPS
	r.classes, r.compileClasses = &d.classes, d.compileClasses
}

// dropDevice has r let go of its device, which it no longer draws on.
func (r *Renderer) dropDevice() {
	if r.dev == nil {
		return
	}
	d := r.dev
	if r.idle {
		r.idle = false
		d.busy()
	}
	r.useDevice(&sharedDevice{})
	r.dev, r.classes = nil, nil
	releaseDevice(d)
}
