//go:build windows

// Package d3d11 draws scenes with Direct3D 11 into a window through a DXGI
// flip model swap chain, called through syscall like the rest of the
// Windows backend (no cgo). Every op of a scene is an instanced quad drawn
// by a shader of its batch's classes (classes.hlsl) or the general one
// (shader.hlsl), compiled ahead of time into shaders.go;
// clips are scissor rectangles, with the innermost rounded clip computed
// in the shader. The swap chain is the window's, opaque, or with
// NewComposed shown on it through DirectComposition, with its alpha.
package d3d11

//go:generate go run gen.go

import (
	"errors"
	"fmt"
	"image"
	"os"
	"syscall"
	"time"
	"unsafe"
	"weak"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/gpu/d3d11/device"
	"github.com/egoist/mygo/internal/pacing"
	"github.com/egoist/mygo/internal/scene"
)

var (
	dwmapi                          = syscall.NewLazyDLL(device.SystemDir() + `\dwmapi.dll`)
	procDwmFlush                    = dwmapi.NewProc("DwmFlush")
	procDwmGetCompositionTimingInfo = dwmapi.NewProc("DwmGetCompositionTimingInfo")
	user32                          = syscall.NewLazyDLL(device.SystemDir() + `\user32.dll`)
	procSetTimer                    = user32.NewProc("SetTimer")
	procKillTimer                   = user32.NewProc("KillTimer")
	procInvalidateRect              = user32.NewProc("InvalidateRect")
)

var procDCompositionCreateDevice = syscall.NewLazyDLL(device.SystemDir() + `\dcomp.dll`).NewProc("DCompositionCreateDevice")

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	iidIDXGIDevice     = guid{0x54ec77fa, 0x1377, 0x44e6, [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	iidIDXGIDevice1    = guid{0x77db970f, 0x6276, 0x48ba, [8]byte{0xba, 0x28, 0x07, 0x01, 0x43, 0xb4, 0x39, 0x2c}}
	iidIDXGIDevice3    = guid{0x6007896c, 0x3244, 0x4afd, [8]byte{0xbf, 0x18, 0xa6, 0xd3, 0xbe, 0xda, 0x50, 0x23}}
	iidIDXGIFactory2   = guid{0x50c83a1c, 0xe072, 0x4c48, [8]byte{0x87, 0xb0, 0x36, 0x30, 0xfa, 0x36, 0xa6, 0xd0}}
	iidIDXGISwapChain2 = guid{0xa8be2ac4, 0x199f, 0x4946, [8]byte{0xb3, 0x31, 0x79, 0x59, 0x9f, 0xb9, 0x8d, 0xe7}}
	iidID3D11Texture2D = guid{0x6f15aaf2, 0xd208, 0x4e89, [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	// ID3D11DeviceContext1 (Direct3D 11.1), whose ClearView clears a
	// rectangle.
	iidID3D11DeviceContext1 = guid{0xbb2c6faa, 0xb5fb, 0x4082, [8]byte{0x8e, 0x6b, 0x38, 0x8b, 0x8c, 0xfa, 0x90, 0xe1}}
)

var iidIDCompositionDevice = guid{0xc37ea93a, 0xe7aa, 0x450d, [8]byte{0xb1, 0x6f, 0x97, 0x46, 0xcb, 0x04, 0x07, 0xf3}}

// Vtable indices, from the Windows SDK headers.
const (
	release = 2

	// ID3D11Device
	devCreateBuffer             = 3
	devCreateTexture2D          = 5
	devCreateShaderResourceView = 7
	devCreateRenderTargetView   = 9
	devCreateInputLayout        = 11
	devCreateVertexShader       = 12
	devCreatePixelShader        = 15
	devCreateBlendState         = 20
	devCreateRasterizerState    = 22
	devCreateSamplerState       = 23
	devCreateQuery              = 24
	devGetFeatureLevel          = 37

	// ID3D11DeviceContext
	viewGetResource            = 7 // ID3D11View
	ctxVSSetConstantBuffers    = 7
	ctxPSSetShaderResources    = 8
	ctxPSSetShader             = 9
	ctxPSSetSamplers           = 10
	ctxVSSetShader             = 11
	ctxMap                     = 14
	ctxUnmap                   = 15
	ctxPSSetConstantBuffers    = 16
	ctxIASetInputLayout        = 17
	ctxIASetVertexBuffers      = 18
	ctxDrawInstanced           = 21
	ctxIASetPrimitiveTopology  = 24
	ctxBegin                   = 27
	ctxEnd                     = 28
	ctxGetData                 = 29
	ctxOMSetRenderTargets      = 33
	ctxOMSetBlendState         = 35
	ctxRSSetState              = 43
	ctxRSSetViewports          = 44
	ctxRSSetScissorRects       = 45
	ctxCopySubresourceRegion   = 46
	ctxUpdateSubresource       = 48
	ctxClearRenderTargetView   = 50
	ctxClearState              = 110
	ctxFlush                   = 111
	ctx1ClearView              = 132 // ID3D11DeviceContext1
	dxgiDevGetAdapter          = 7
	dxgiDevSetMaxLatency       = 12 // IDXGIDevice1::SetMaximumFrameLatency
	dxgiDevTrim                = 17 // IDXGIDevice3::Trim
	dxgiGetParent              = 6
	factoryMakeWindowAssoc     = 8
	factoryCreateSwapChainHwnd = 15
	factoryCreateSwapChainComp = 24 // CreateSwapChainForComposition
	scPresent                  = 8
	scPresent1                 = 22 // IDXGISwapChain1
	scSetBackgroundColor       = 25 // IDXGISwapChain1
	scGetBuffer                = 9
	scResizeBuffers            = 13
	scSetSourceSize            = 29 // IDXGISwapChain2
	scSetMaxLatency            = 31 // IDXGISwapChain2
	scLatencyWaitable          = 33 // IDXGISwapChain2::GetFrameLatencyWaitableObject

	// IDCompositionDevice, IDCompositionTarget and IDCompositionVisual
	dcompCommit           = 3
	dcompCreateTarget     = 6 // CreateTargetForHwnd
	dcompCreateVisual     = 7
	dcompTargetSetRoot    = 3
	dcompVisualSetContent = 15 // the overload taking an IUnknown
)

const (
	formatR32G32B32A32Float = 2
	formatR8G8B8A8Unorm     = 28
	formatB8G8R8A8Unorm     = 87
	formatR8Unorm           = 61

	usageDefault = 0
	usageDynamic = 2

	bindVertexBuffer   = 0x1
	bindConstantBuffer = 0x4
	bindShaderResource = 0x8
	bindRenderTarget   = 0x20

	cpuAccessWrite  = 0x10000
	mapWriteDiscard = 4

	topologyTriangleStrip = 5
)

// ptr turns an address from native code into a pointer.
func ptr(a uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

// call calls method i of a COM object; the pointers passed as uintptr stay
// valid until it returns.
//
//go:uintptrescapes
func call(obj uintptr, i int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(ptr(obj))
	fn := *(*uintptr)(unsafe.Add(ptr(vtbl), i*int(unsafe.Sizeof(uintptr(0)))))
	var a [16]uintptr
	a[0] = obj
	n := copy(a[1:], args)
	r, _, _ := syscall.SyscallN(fn, a[:n+1]...)
	return r
}

// ctxCall calls method i of a device context, as call, without moving
// what the arguments point to onto the heap: the frame's dozens of calls
// allocate nothing. A device context calls no Go code back, and ctxCall
// grows no stack (go:nosplit), so a local whose address is passed stays
// in place until the call returns; what is on the heap must be held
// elsewhere meanwhile.
//
//go:nosplit
func ctxCall(ctx uintptr, i int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(ptr(ctx))
	fn := *(*uintptr)(unsafe.Add(ptr(vtbl), i*int(unsafe.Sizeof(uintptr(0)))))
	var a [12]uintptr
	a[0] = ctx
	n := copy(a[1:], args)
	r, _, _ := syscall.SyscallN(fn, a[:n+1]...)
	return r
}

func failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

func free(obj *uintptr) {
	if *obj != 0 {
		call(*obj, release)
		*obj = 0
	}
}

type bufferDesc struct {
	ByteWidth, Usage, BindFlags, CPUAccessFlags, MiscFlags, StructureByteStride uint32
}

type subresourceData struct {
	SysMem                   uintptr
	SysMemPitch, SysMemSlice uint32
}

type texture2DDesc struct {
	Width, Height, MipLevels, ArraySize, Format uint32
	SampleCount, SampleQuality                  uint32
	Usage, BindFlags, CPUAccessFlags, MiscFlags uint32
}

type inputElement struct {
	SemanticName         *byte
	SemanticIndex        uint32
	Format               uint32
	InputSlot            uint32
	AlignedByteOffset    uint32
	InputSlotClass       uint32
	InstanceDataStepRate uint32
}

type rtBlend struct {
	BlendEnable                                 int32
	SrcBlend, DestBlend, BlendOp                uint32
	SrcBlendAlpha, DestBlendAlpha, BlendOpAlpha uint32
	WriteMask                                   uint8
	_                                           [3]byte
}

type blendDesc struct {
	AlphaToCoverage, IndependentBlend int32
	RenderTarget                      [8]rtBlend
}

type rasterizerDesc struct {
	FillMode, CullMode   uint32
	FrontCCW             int32
	DepthBias            int32
	DepthBiasClamp       float32
	SlopeScaledDepthBias float32
	DepthClip, Scissor   int32
	Multisample, AALines int32
}

type samplerDesc struct {
	Filter                       uint32
	AddressU, AddressV, AddressW uint32
	MipLODBias                   float32
	MaxAnisotropy                uint32
	ComparisonFunc               uint32
	BorderColor                  [4]float32
	MinLOD, MaxLOD               float32
}

type viewport struct{ X, Y, W, H, MinDepth, MaxDepth float32 }

type box struct{ Left, Top, Front, Right, Bottom, Back uint32 }

type mapped struct {
	Data                 uintptr
	RowPitch, DepthPitch uint32
}

// presentParameters is DXGI_PRESENT_PARAMETERS.
type presentParameters struct {
	DirtyRectsCount uint32
	DirtyRects      *gpu.Scissor // RECTs
	ScrollRect      uintptr
	ScrollOffset    uintptr
}

type swapChainDesc1 struct {
	Width, Height, Format          uint32
	Stereo                         int32
	SampleCount, SampleQuality     uint32
	BufferUsage, BufferCount       uint32
	Scaling, SwapEffect, AlphaMode uint32
	Flags                          uint32
}

type texture struct {
	bgra     bool // uploaded directly from a video plane
	tex, srv uintptr
	rtv      uintptr // of a texture drawn into
	// chroma is the texture of the chroma of a frame of video in NV12,
	// whose luma this is (see video.go), or nil.
	chroma    *texture
	w, h      int
	gen, ver  uint64
	lastFrame uint64
	// source belongs to uploads of RGBA images. Holding it weakly lets
	// an idle renderer recognize textures that cannot be used again.
	source weak.Pointer[scene.Image]
}

// canvasTexture is the texture a canvas (scene.NewCanvas) is drawn into,
// in the back buffer's format, and what drawing it keeps, for as long as
// the canvas lives.
type canvasTexture struct {
	texture
	b      gpu.Builder
	canvas weak.Pointer[scene.Image]
}

type imageBlurKey struct {
	image, version, generation uint64
	size                       image.Point
	blur                       scene.Backdrop
}

type blurredTexture struct {
	texture
	key imageBlurKey
}

// Renderer draws scenes into a window.
type Renderer struct {
	hwnd uintptr
	// dev is the device the renderers share (shared.go), whose objects
	// device, ctx, ctx1, factory, the shaders, the input layout, the states
	// and classes are, held by dev, never released by the renderer.
	dev       *sharedDevice
	device    uintptr
	ctx       uintptr
	factory   uintptr
	swapChain uintptr
	rtv       uintptr
	w, h      int  // the size drawn, which the swap chain shows
	warp      bool // the device is WARP, Windows' software rasterizer
	// maxTexture is the most pixels a side of the device's textures:
	// 16,384 at feature level 11_0, 8,192 at 10_x.
	maxTexture int

	// composed tells that the swap chain shows on the window through
	// DirectComposition, with its alpha, as the content of visual, the
	// root of dcomp's target for the window.
	composed              bool
	dcomp, target, visual uintptr

	// swapChain2 is the swap chain's IDXGISwapChain2 (Windows 8.1), bw×bh
	// the size of its buffers, larger than w×h while resizing, and
	// resizedAt when the window last changed size. unscaled tells that the
	// window's swap chain shows its buffers unscaled (DXGI_SCALING_NONE).
	swapChain2 uintptr
	bw, bh     int
	unscaled   bool
	resizing   bool
	resizedAt  time.Time
	// bg is the background the window's swap chain shows beyond its
	// frame (setBackground), once bgSet.
	bg    scene.Color
	bgSet bool
	// lat is the swap chain's frame latency object (latency.go), pending
	// tells that the frame drawn presents once it is signaled, through
	// post, presentLater, and failed is why that failed; wake is what Ready
	// was given meanwhile, or while refreshing tells that a frame that
	// changed nothing waits for the display's next refresh (waitRefresh).
	lat          latency
	pending      bool
	refreshing   bool
	post         func(func())
	presentLater func()
	// refreshedLater posts refreshed (awaitDisplay), once refresher, whose
	// thread runs awaitLater, waited for the display's refresh.
	refreshedLater func()
	refresher      refresher
	awaitLater     func()
	failed         error
	wake           func()
	// cost is what the last frames cost (latency.go), and wakeLater runs wake on
	// the main thread, once the screen has room for the frame Ready held back.
	cost      frameCost
	wakeLater func()
	// uncapped tells that frames present without waiting for the display
	// (uncapped.go), and tearing that they present with tearing. While the
	// window changes size, uncapped, unpresented tells that the frame drawn
	// waits to present, as Present would have waited (holdFrame), since
	// heldAt, refused how many times Present said so this frame, and
	// noWaitRefused that the swap chain took no DXGI_PRESENT_DO_NOT_WAIT.
	// gaveUp tells that a frame waited maxHeld and DXGI has taken none at
	// once since (presentHeld), and recovering that the frame presented
	// paced after the swap chain settled, as gaveUp. aside names the call
	// to the swap chain that may wait, Present or ResizeBuffers, which
	// another goroutine makes meanwhile (goAside), asideEnded closing once
	// it returned; putOff tells that the frame was put off for it, and
	// afterAside names the call that the frame drawn followed, asideDone
	// the one that ended last. readingPeriod tells that a goroutine reads
	// the refresh period.
	uncapped, tearing  bool
	unpresented        bool
	heldAt             time.Time
	refused            int
	noWaitRefused      bool
	gaveUp, recovering bool
	aside              string
	asideEnded         chan struct{}
	putOff             bool
	afterAside         string
	asideDone          string
	readingPeriod      bool

	vs, ps, layout      uintptr
	blend, raster, samp uintptr
	// holeBlend takes the coverage of holes (scene.OpHole) away.
	holeBlend uintptr
	// overBlend and overHoleBlend are blend and holeBlend for pixel shaders
	// writing one color (classes.hlsl), which blend by its alpha.
	overBlend, overHoleBlend uintptr
	// classes holds what the batches of each set of classes (gpu.Batch.Classes)
	// draw with, made as first drawn, the device's, and compileClasses that it
	// compiles classes.hlsl, as shaders.go is older.
	classes        *[1 << gpu.NumClasses]*classPipe
	compileClasses bool
	cbuf           uintptr
	instBuf        uintptr
	instCap        int

	mask, color texture
	images      map[uint64]*texture
	video       videoState
	frame       uint64
	swept       uint64 // the frame of the last sweep
	// idle tells that TrimIdle gave back what frames took, since the
	// last frame drawn (sharedDevice.idle).
	idle bool
	// canvases are the textures canvases are drawn into, and drawing the
	// render target drawn into now: the back buffer's, or a canvas's.
	canvases map[uint64]*canvasTexture
	drawing  uintptr
	// atlases are the atlases of the frame being drawn, which mask and
	// color hold: a canvas's scene may draw from its own (scene.Scene.Own).
	atlases [2]*scene.Atlas

	// The passes computing the backdrops of effects: their shaders and
	// constants, grab, which holds the area of the frame read, and
	// backdrop, the textures they draw into, the second only along rows.
	passVS, downPS, blurPS, passCB uintptr
	grab                           texture
	backdrop                       [2]texture
	// effects are the pixel shaders of the effects drawn, made as first
	// drawn.
	effects map[*scene.Effect]*effectShader
	// shaderCB holds the uniforms of the shader being drawn (package
	// ui/shader), of shaderCBSize bytes, laid out in shaderBytes.
	shaderCB     uintptr
	shaderCBSize int
	shaderBytes  []byte
	// stops is the texture of the stops of gradients (register t10), and
	// stopsSRV the scene drawn's view of it, 0 for none; blurred are the
	// textures of the images the frame draws blurred, the first used of
	// them, and blurTmp the textures their passes go through.
	stops    texture
	stopsSRV uintptr
	blurred  []blurredTexture
	used     int
	blurTmp  [2]texture

	b gpu.Builder

	// Frames draw only what changed since the last one, as the swap chain
	// flips in sequence: DXGI then keeps what its buffers hold, and copies
	// into the one presented what the last frame changed outside the dirty
	// rectangle given (Present1). ctx1 is the context's
	// ID3D11DeviceContext1, whose ClearView clears the rectangle; diff
	// finds what changed, and pipelines what the ops draw with; held tells
	// that the swap chain shows the last frame drawn. part is the part of
	// the frame drawn, and redrew how much of it was, for FrameInfo;
	// params is what Present1 is given of part.
	ctx1      uintptr
	diff      scene.Differ
	pipelines gpu.Pipelines
	held      bool
	// shownOnce tells that a frame was presented, the first of which
	// waited until the GPU had drawn it (awaitFirst), and shownAt when the
	// last one presented, which tells a frame following a rest (afterRest).
	shownOnce bool
	shownAt   time.Time
	part      gpu.Part
	params    presentParameters
	redrew    redrawn
	// built holds the methods the builder reads textures with, bound
	// once rather than in each frame (buildScene).
	built struct {
		image, chroma func(*scene.Image) uintptr
		blurred       func(*scene.Image, scene.Backdrop) uintptr
	}
}

// redrawn is how much of a frame was drawn.
type redrawn int8

const (
	redrewWhole redrawn = iota
	redrewPart
	redrewNothing
)

// noPartial draws every frame whole, for measurements that compare.
var noPartial = os.Getenv("MYGO_PARTIAL") == "0"

// New creates a renderer drawing into the window hwnd, on the GPU or, when
// there is none, with Windows' software rasterizer (WARP). Its frames are
// opaque: what they leave transparent shows black.
func New(hwnd uintptr) (*Renderer, error) { return newRenderer(hwnd, false, false) }

// NewComposed creates a renderer whose frames show on the window hwnd
// through DirectComposition, premultiplied by their alpha, over what is
// behind the window's content: in a window without a redirection bitmap
// (WS_EX_NOREDIRECTIONBITMAP), its system backdrop, as Mica.
func NewComposed(hwnd uintptr) (*Renderer, error) { return newRenderer(hwnd, true, false) }

// newRenderer creates a renderer of hwnd, on the device renderers share,
// or on one of its own when own (ownDevice).
func newRenderer(hwnd uintptr, composed, own bool) (*Renderer, error) {
	if hwnd == 0 {
		return nil, errors.New("d3d11: no window")
	}
	r := &Renderer{hwnd: hwnd, composed: composed, uncapped: pacing.Uncapped, images: map[uint64]*texture{}}
	acquire := acquireDevice
	if own {
		acquire = ownDevice
	}
	d, err := acquire()
	if err != nil {
		return nil, err
	}
	r.useDevice(d)
	if err := r.init(); err != nil {
		r.Release()
		return nil, err
	}
	return r, nil
}

func (r *Renderer) init() error {
	// Quads reach a pixel out of their shapes, glyphs half a pixel more, as
	// they draw at whole pixels.
	r.diff.Reach = 2
	// The window's swap chain presents with tearing, uncapped, where the
	// system can (uncapped.go).
	r.tearing = r.uncapped && !r.composed && tearingSupported(r.factory)
	r.b.Classes = true
	cd := bufferDesc{ByteWidth: 16, Usage: usageDefault, BindFlags: bindConstantBuffer}
	if failed(call(r.device, devCreateBuffer, uintptr(unsafe.Pointer(&cd)), 0, uintptr(unsafe.Pointer(&r.cbuf)))) {
		return errors.New("d3d11: cannot create the constant buffer")
	}
	cd.ByteWidth = uint32(unsafe.Sizeof(gpu.Pass{}))
	if failed(call(r.device, devCreateBuffer, uintptr(unsafe.Pointer(&cd)), 0, uintptr(unsafe.Pointer(&r.passCB)))) {
		return errors.New("d3d11: cannot create the constant buffer of passes")
	}
	return nil
}

// Resizing the buffers of a swap chain, as each step of a resize would,
// takes DWM longer than a frame for a window about as large as a 4K
// screen. So while the window changes size, the swap chain has three
// buffers, a quarter larger than the window, and shows the window's size
// of them (SetSourceSize): they are resized only when the window outgrows
// them, and a frame is free to draw while DWM holds two. A frame
// settleDelay after the last change, which the settle timer asks for,
// gives the swap chain two buffers of the window's size again. A swap chain
// that does not stretch its frames over the window, for composition or
// unscaled (#855), stretches the size it shows over its buffers' instead,
// which would magnify the frames (#892): it shows its buffers whole, and
// the window clips what is beyond the frame, which the frame leaves
// transparent, or fills with the content's background for an unscaled
// window's swap chain (clearWhole), as it shows where the window grows
// before the frame of its new size presents.
const (
	resizeBuffers = 3
	settleTimer   = 0x6d79 // the timer's ID on the window
)

var settleDelay = time.Second

// resize makes the swap chain show w×h pixels.
func (r *Renderer) resize(w, h int) error {
	if r.swapChain != 0 && w == r.w && h == r.h {
		if r.settleDue() {
			r.resizing = false
			return r.buffers(w, h, w, h, 2)
		}
		return nil
	}
	if r.swapChain == 0 || r.swapChain2 == 0 {
		return r.buffers(w, h, w, h, 2)
	}
	r.resizedAt = time.Now()
	r.armSettle()
	if r.resizing && w <= r.bw && h <= r.bh {
		if err := r.setSourceSize(r.shown(w, h, r.bw, r.bh)); err != nil {
			return err
		}
		r.w, r.h = w, h
		return nil
	}
	r.resizing = true
	return r.buffers(w, h, w+w/4+64, h+h/4+64, resizeBuffers)
}

// settleDue reports whether the next frame, of the size the swap chain
// shows, settles it: settleDelay/2 after the window last changed size.
func (r *Renderer) settleDue() bool {
	return r.resizing && time.Since(r.resizedAt) >= settleDelay/2
}

// buffers makes the swap chain n buffers of bw×bh pixels, which shows w×h
// of them.
func (r *Renderer) buffers(w, h, bw, bh, n int) error {
	free(&r.rtv)
	r.held = false
	if r.uncapped {
		// A frame replaces the one queued rather than wait for the screen
		// to give a buffer back (uncapped.go).
		n = max(n, uncappedBuffers)
	}
	if r.swapChain == 0 {
		desc := swapChainDesc1{Width: uint32(bw), Height: uint32(bh), Format: formatB8G8R8A8Unorm, SampleCount: 1,
			BufferUsage: 0x20, BufferCount: uint32(n), Scaling: scalingStretch, SwapEffect: 3 /* flip sequential */, Flags: r.swapChainFlags()}
		if r.composed {
			if err := r.composeSwapChain(desc); err != nil {
				return err
			}
		} else {
			// The window's swap chain shows its frame unscaled, from the
			// top left corner, and its background beyond (setBackground):
			// where the window grew before the frame of its new size
			// presents, DWM shows the content's background, not black,
			// nor the last frame stretched.
			create := func() uintptr {
				desc.Scaling = scalingNone
				hr := call(r.factory, factoryCreateSwapChainHwnd, r.device, r.hwnd, uintptr(unsafe.Pointer(&desc)), 0, 0, uintptr(unsafe.Pointer(&r.swapChain)))
				r.unscaled = !failed(hr)
				if failed(hr) {
					desc.Scaling = scalingStretch
					hr = call(r.factory, factoryCreateSwapChainHwnd, r.device, r.hwnd, uintptr(unsafe.Pointer(&desc)), 0, 0, uintptr(unsafe.Pointer(&r.swapChain)))
				}
				return hr
			}
			hr := create()
			if failed(hr) && r.tearing {
				// A swap chain refused with tearing is made without.
				r.tearing = false
				desc.Flags = r.swapChainFlags()
				hr = create()
			}
			if failed(hr) {
				return fmt.Errorf("d3d11: cannot create the swap chain: %#x", uint32(hr))
			}
			const noAltEnter = 2
			call(r.factory, factoryMakeWindowAssoc, r.hwnd, noAltEnter)
		}
		call(r.swapChain, 0, uintptr(unsafe.Pointer(&iidIDXGISwapChain2)), uintptr(unsafe.Pointer(&r.swapChain2)))
		if r.swapChain2 != 0 && desc.Flags&swapChainWaitable != 0 {
			// One frame waits ahead of the screen, which the frame
			// latency object tells room for.
			call(r.swapChain2, scSetMaxLatency, 1)
			r.lat.handle = call(r.swapChain2, scLatencyWaitable)
		}
	} else {
		if r.uncapped {
			r.unbindBuffers()
		}
		if r.gaveUp {
			// After a frame DXGI did not take, ResizeBuffers may wait for
			// DWM: another goroutine calls it, and the frame is put off
			// (uncapped.go).
			r.resizeAside(w, h, bw, bh, n)
			return errAside
		}
		if hr := resizeBuffersCall(r.swapChain, uintptr(n), uintptr(bw), uintptr(bh), uintptr(r.swapChainFlags())); failed(hr) {
			return fmt.Errorf("d3d11: cannot resize the swap chain: %#x", uint32(hr))
		}
	}
	return r.viewBuffers(w, h, bw, bh)
}

// viewBuffers has the swap chain, its buffers bw×bh pixels, show w×h of
// them, and makes the view the frames draw into.
func (r *Renderer) viewBuffers(w, h, bw, bh int) error {
	if err := r.setSourceSize(r.shown(w, h, bw, bh)); err != nil {
		return err
	}
	r.bw, r.bh = bw, bh
	var back uintptr
	if hr := call(r.swapChain, scGetBuffer, 0, uintptr(unsafe.Pointer(&iidID3D11Texture2D)), uintptr(unsafe.Pointer(&back))); failed(hr) {
		return fmt.Errorf("d3d11: no back buffer: %#x", uint32(hr))
	}
	defer free(&back)
	if hr := call(r.device, devCreateRenderTargetView, back, 0, uintptr(unsafe.Pointer(&r.rtv))); failed(hr) {
		return fmt.Errorf("d3d11: cannot create the render target view: %#x", uint32(hr))
	}
	r.w, r.h = w, h
	return nil
}

// DXGI_SCALING: how a window's swap chain shows a frame of another size
// than the window.
const (
	scalingStretch = 0
	scalingNone    = 1
)

// setBackground makes the window's swap chain show c beyond its buffers
// (IDXGISwapChain1::SetBackgroundColor), where the window is larger than
// them, as it grows until the frame of its size presents: the content's
// background (scene.Scene.Background), opaque, or black without one. A swap
// chain for composition has none. It costs a comparison but when c
// changes, and reports whether it did.
func (r *Renderer) setBackground(c scene.Color) bool {
	if r.composed || r.swapChain == 0 || r.bgSet && c == r.bg {
		return false
	}
	r.bg, r.bgSet = c, true
	rgba := r.background()
	call(r.swapChain, scSetBackgroundColor, uintptr(unsafe.Pointer(&rgba)))
	return true
}

// background is the content's background (setBackground) over black, as
// the window's swap chain shows it.
func (r *Renderer) background() [4]float32 {
	rgba := r.bg.Premul(1)
	rgba[3] = 1
	return rgba
}

// shown is the size of the part at the top left of bw×bh buffers that the
// swap chain shows for a frame of w×h: the frame, which a window's swap
// chain that stretches stretches over the window, or the buffers whole when
// the swap chain does not stretch its frames over the window, as one for
// composition, or an unscaled one, which would stretch the part over the
// buffers' size, magnifying the frame (#892).
func (r *Renderer) shown(w, h, bw, bh int) (int, int) {
	if r.composed || r.unscaled {
		return bw, bh
	}
	return w, h
}

// beyondFrame returns the parts of bw×bh buffers beyond a frame of w×h at
// their top left, n of them: the strip at its right, as tall as the
// buffers, and the one under it. None is when the frame fills the buffers.
func beyondFrame(w, h, bw, bh int) (parts [2]gpu.Scissor, n int) {
	if w < bw {
		parts[n] = gpu.Scissor{Left: int32(w), Right: int32(bw), Bottom: int32(bh)}
		n++
	}
	if h < bh {
		parts[n] = gpu.Scissor{Top: int32(h), Right: int32(min(w, bw)), Bottom: int32(bh)}
		n++
	}
	return parts, n
}

// clearWhole clears rtv for a frame drawn whole, with clear. What the
// window's unscaled swap chain shows of its buffers beyond the frame, where
// the window grows before the frame of its new size presents, it fills
// with the content's opaque background: not black, nor what an earlier,
// larger frame left there. Without ClearView, it clears the frame with the
// background too, which the content fills it with anyway.
func (r *Renderer) clearWhole(rtv uintptr, s *scene.Scene, clear [4]float32) {
	beyond := rtv == r.rtv && r.unscaled && r.bg.A == 255 && (s.Width < r.bw || s.Height < r.bh)
	bg := r.background()
	if beyond && r.ctx1 == 0 {
		clear = bg
	}
	ctxCall(r.ctx, ctxClearRenderTargetView, rtv, uintptr(unsafe.Pointer(&clear[0])))
	if beyond && r.ctx1 != 0 {
		parts, n := beyondFrame(s.Width, s.Height, r.bw, r.bh)
		ctxCall(r.ctx1, ctx1ClearView, rtv, uintptr(unsafe.Pointer(&bg[0])), uintptr(unsafe.Pointer(&parts[0])), uintptr(n))
	}
}

// setSourceSize makes the swap chain show the w×h pixels at the top left
// of its buffers (shown), unless it is for composition, which shows them
// whole.
func (r *Renderer) setSourceSize(w, h int) error {
	if r.swapChain2 == 0 || r.composed {
		return nil
	}
	if hr := call(r.swapChain2, scSetSourceSize, uintptr(w), uintptr(h)); failed(hr) {
		return fmt.Errorf("d3d11: cannot set the swap chain's source size: %#x", uint32(hr))
	}
	return nil
}

// composeSwapChain creates a swap chain for DirectComposition, whose
// pixels are premultiplied by their alpha, and shows it on the window: the
// content of the visual at the root of a target for the window, on a
// DirectComposition device of the renderer's own. The swap chain's frames
// show as it presents them, with no commit.
func (r *Renderer) composeSwapChain(desc swapChainDesc1) error {
	if err := procDCompositionCreateDevice.Find(); err != nil {
		return fmt.Errorf("d3d11: no DirectComposition: %w", err)
	}
	var dxgiDev uintptr
	if failed(call(r.device, 0, uintptr(unsafe.Pointer(&iidIDXGIDevice)), uintptr(unsafe.Pointer(&dxgiDev)))) {
		return errors.New("d3d11: no DXGI device")
	}
	hr, _, _ := procDCompositionCreateDevice.Call(dxgiDev, uintptr(unsafe.Pointer(&iidIDCompositionDevice)), uintptr(unsafe.Pointer(&r.dcomp)))
	free(&dxgiDev)
	if failed(hr) {
		return fmt.Errorf("d3d11: cannot create the DirectComposition device: %#x", uint32(hr))
	}
	// A swap chain for composition flips in sequence and stretches, the
	// only ways it takes.
	desc.SwapEffect, desc.AlphaMode = 3 /* flip sequential */, 1 /* premultiplied */
	if hr := call(r.factory, factoryCreateSwapChainComp, r.device, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&r.swapChain))); failed(hr) {
		return fmt.Errorf("d3d11: cannot create the swap chain for composition: %#x", uint32(hr))
	}
	if hr := call(r.dcomp, dcompCreateTarget, r.hwnd, 1, uintptr(unsafe.Pointer(&r.target))); failed(hr) {
		return fmt.Errorf("d3d11: cannot compose the window: %#x", uint32(hr))
	}
	if hr := call(r.dcomp, dcompCreateVisual, uintptr(unsafe.Pointer(&r.visual))); failed(hr) {
		return fmt.Errorf("d3d11: cannot create the visual: %#x", uint32(hr))
	}
	if hr := call(r.visual, dcompVisualSetContent, r.swapChain); failed(hr) {
		return fmt.Errorf("d3d11: cannot show the swap chain in the visual: %#x", uint32(hr))
	}
	if hr := call(r.target, dcompTargetSetRoot, r.visual); failed(hr) {
		return fmt.Errorf("d3d11: cannot show the visual on the window: %#x", uint32(hr))
	}
	if hr := call(r.dcomp, dcompCommit); failed(hr) {
		return fmt.Errorf("d3d11: cannot commit the composition: %#x", uint32(hr))
	}
	return nil
}

// Composed reports whether the frames show through DirectComposition, with
// their alpha (NewComposed).
func (r *Renderer) Composed() bool { return r.composed }

// Software reports whether the renderer draws with WARP, on the CPU, for
// want of a GPU.
func (r *Renderer) Software() bool { return r.warp }

// settling holds the windows whose settle timer is armed; settleProc is
// the timers' callback, made once.
var (
	settling   = map[uintptr]bool{}
	settleProc uintptr
)

// armSettle has the window ask for a frame settleDelay from now, unless
// it changes size again before.
func (r *Renderer) armSettle() {
	if settleProc == 0 {
		settleProc = syscall.NewCallback(func(hwnd, msg, id, ms uintptr) uintptr {
			procKillTimer.Call(hwnd, id)
			if settling[hwnd] {
				delete(settling, hwnd)
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		})
	}
	settling[r.hwnd] = true
	procSetTimer.Call(r.hwnd, settleTimer, uintptr(settleDelay/time.Millisecond), settleProc)
}

// releaseWait is how long Release waits at most for a call to the swap
// chain that another goroutine makes (goAside).
const releaseWait = 2 * time.Second

// Release frees the renderer's GPU objects.
func (r *Renderer) Release() {
	// The thread waiting for the display ends once its wait does.
	r.refresher.stop()
	if ended := r.asideEnded; ended != nil {
		// The call another goroutine makes to the swap chain returns
		// before the swap chain goes. DXGI may send the window a message
		// meanwhile, which the main thread does not take while it waits
		// here: past releaseWait, the GPU objects are left to the
		// process's end rather than the main thread wait on.
		r.asideEnded, r.aside = nil, ""
		select {
		case <-ended:
		case <-time.After(releaseWait):
			if settling[r.hwnd] {
				delete(settling, r.hwnd)
				procKillTimer.Call(r.hwnd, settleTimer)
			}
			return
		}
	}
	r.pending, r.refreshing, r.wake, r.unpresented = false, false, nil, false
	r.gaveUp = false
	r.lat.release()
	r.cost.release()
	r.b.Release()
	if settling[r.hwnd] {
		delete(settling, r.hwnd)
		procKillTimer.Call(r.hwnd, settleTimer)
	}
	if r.ctx != 0 {
		ctxCall(r.ctx, ctxClearState)
		ctxCall(r.ctx, ctxFlush)
	}
	for _, t := range r.images {
		freeTexture(t)
	}
	r.images = nil
	r.releaseShared()
	r.sweepShared(true)
	for _, t := range r.canvases {
		freeCanvas(t)
	}
	r.canvases = nil
	for _, t := range []*texture{&r.mask, &r.color} {
		free(&t.srv)
		free(&t.tex)
	}
	for _, p := range r.effects {
		free(&p.ps)
	}
	free(&r.shaderCB)
	for i := range r.blurred {
		t := &r.blurred[i]
		free(&t.rtv)
		free(&t.srv)
		free(&t.tex)
	}
	r.blurred = nil
	for _, t := range []*texture{&r.grab, &r.backdrop[0], &r.backdrop[1], &r.blurTmp[0], &r.blurTmp[1], &r.stops} {
		free(&t.rtv)
		free(&t.srv)
		free(&t.tex)
	}
	// The target goes first: a window has one at most, which another
	// renderer of it then makes.
	for _, p := range []*uintptr{&r.visual, &r.target, &r.dcomp, &r.rtv, &r.swapChain2, &r.swapChain, &r.instBuf, &r.cbuf, &r.passCB} {
		free(p)
	}
	r.dropDevice()
}

// newTexture creates a texture of w×h pixels from pix.
func (r *Renderer) newTexture(t *texture, w, h int, format uint32, pix []byte, bpp int) error {
	free(&t.srv)
	free(&t.tex)
	desc := texture2DDesc{Width: uint32(w), Height: uint32(h), MipLevels: 1, ArraySize: 1, Format: format, SampleCount: 1, Usage: usageDefault, BindFlags: bindShaderResource}
	var init *subresourceData
	if len(pix) >= w*h*bpp {
		init = &subresourceData{SysMem: uintptr(unsafe.Pointer(&pix[0])), SysMemPitch: uint32(w * bpp)}
	}
	if hr := call(r.device, devCreateTexture2D, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(init)), uintptr(unsafe.Pointer(&t.tex))); failed(hr) {
		return fmt.Errorf("d3d11: cannot create a %dx%d texture: %#x", w, h, uint32(hr))
	}
	if hr := call(r.device, devCreateShaderResourceView, t.tex, 0, uintptr(unsafe.Pointer(&t.srv))); failed(hr) {
		return fmt.Errorf("d3d11: cannot create a texture view: %#x", uint32(hr))
	}
	t.w, t.h = w, h
	return nil
}

// syncAtlas uploads what changed in an atlas.
func (r *Renderer) syncAtlas(t *texture, a *scene.Atlas, format uint32) error {
	if a == nil {
		return nil
	}
	if t.tex == 0 || t.gen != a.Generation() || t.w != a.W || t.h != a.H {
		if err := r.newTexture(t, a.W, a.H, format, a.Pix, a.BPP); err != nil {
			return err
		}
		t.gen, t.ver = a.Generation(), a.Version()
		return nil
	}
	rects, full := a.Changes(t.gen, t.ver)
	if full {
		call(r.ctx, ctxUpdateSubresource, t.tex, 0, 0, uintptr(unsafe.Pointer(&a.Pix[0])), uintptr(a.W*a.BPP), 0)
	}
	for _, rc := range rects {
		b := box{Left: uint32(rc.Min.X), Top: uint32(rc.Min.Y), Front: 0, Right: uint32(rc.Max.X), Bottom: uint32(rc.Max.Y), Back: 1}
		src := a.Pix[(rc.Min.Y*a.W+rc.Min.X)*a.BPP:]
		call(r.ctx, ctxUpdateSubresource, t.tex, 0, uintptr(unsafe.Pointer(&b)), uintptr(unsafe.Pointer(&src[0])), uintptr(a.W*a.BPP), 0)
	}
	t.ver = a.Version()
	return nil
}

// imageView returns the texture view of an image, uploading it when new or
// changed.
func (r *Renderer) imageView(img *scene.Image) uintptr {
	if img.Scene != nil {
		// A canvas, drawn before the scene showing it.
		if c := r.canvases[img.ID()]; c != nil {
			return c.srv
		}
		return 0
	}
	if s := img.Surface; s != nil && s.Native == 0 && s.Format == scene.SurfaceBGRA && s.Planes[0].Pix != nil &&
		img.W <= r.maxTexture && img.H <= r.maxTexture {
		return r.bgraView(img, s.Planes[0])
	}
	if s := img.Surface; s != nil && (s.Native != 0 || s.Format == scene.SurfaceNV12 &&
		s.Planes[1].Pix != nil && img.W <= r.maxTexture && img.H <= r.maxTexture) {
		return r.surfaceView(img, s)
	}
	t := r.images[img.ID()]
	if t != nil && (t.chroma != nil || t.bgra) {
		// It showed a frame of video in planes, and no longer does.
		freeTexture(t)
		delete(r.images, img.ID())
		t = nil
	}
	// An image larger than textures can be goes to a smaller one.
	w, h := gpu.TextureSize(img.W, img.H, r.maxTexture)
	if t == nil {
		pix := gpu.TexturePixels(img, w, h)
		if pix == nil {
			return 0
		}
		t = &texture{source: weak.Make(img)}
		if err := r.newTexture(t, w, h, formatR8G8B8A8Unorm, pix, 4); err != nil {
			return 0
		}
		t.ver = img.Version()
		r.images[img.ID()] = t
		img.Uploaded()
	} else if t.w != w || t.h != h {
		if pix := gpu.TexturePixels(img, w, h); pix != nil {
			if err := r.newTexture(t, w, h, formatR8G8B8A8Unorm, pix, 4); err != nil {
				return 0
			}
			t.ver = img.Version()
			img.Uploaded()
		}
	} else if t.ver != img.Version() {
		if pix := gpu.TexturePixels(img, w, h); pix != nil {
			call(r.ctx, ctxUpdateSubresource, t.tex, 0, 0, uintptr(unsafe.Pointer(&pix[0])), uintptr(w*4), 0)
			t.ver = img.Version()
			img.Uploaded()
		}
	}
	t.lastFrame = r.frame
	return t.srv
}

// Render draws s into the window and presents it.
func (r *Renderer) Render(s *scene.Scene) error {
	if r.dev.replaced() {
		// Another renderer made the device anew (shared.go): this one is
		// made again on it.
		return errDeviceReplaced
	}
	if s.Width <= 0 || s.Height <= 0 {
		return nil
	}
	if r.pending {
		// A frame not paced by the display, as a resize's, draws after
		// the one waiting to present.
		r.presentPending()
	}
	if err := r.failed; err != nil {
		r.failed = nil
		return err
	}
	// A frame DXGI could not present yet while the window changes size,
	// uncapped, gives way to this one, drawn whole as it never showed
	// (holdFrame).
	r.unpresented, r.heldAt, r.refused = false, time.Time{}, 0
	r.putOff = r.aside != ""
	r.recovering = r.uncapped && !r.resizing && r.gaveUp
	if r.putOff {
		// Another goroutine presents or resizes the buffers, waiting on
		// DXGI: the frame is put off until it is done, which asks for one
		// (uncapped.go).
		r.afterAside = ""
		return nil
	}
	r.afterAside, r.asideDone = r.asideDone, ""
	resized := r.swapChain != 0 && (s.Width != r.w || s.Height != r.h)
	started := r.cost.start // drawFrame consumes it.
	drawn, err := r.drawFrame(s)
	r.recovering = r.uncapped && !r.resizing && r.gaveUp
	if err == errAside {
		// Resizing the buffers may wait on DXGI: another goroutine does,
		// and the frame is put off (uncapped.go).
		r.putOff = true
		return nil
	}
	if err != nil {
		return err
	}
	if !drawn {
		if !r.presentsUncapped() {
			r.waitRefresh()
		}
		return nil
	}
	// A frame of a new size is presented at once (sync interval 0), not
	// after the frame queued before it, which would miss the next
	// composition, and waits until the compositor shows it: the window
	// takes its next size, as the user drags its border, with the frame of
	// that size, rather than show older frames stretched to it (waitShown).
	// Uncapped, every frame presents at once, and the next follows, but
	// while the window changes size, or DXGI takes no frame at once after
	// one it held maxHeld, when each frame waits for the composition that
	// shows it, and the frame of a new size for DWM at most two refreshes,
	// none of them waiting in Present long (uncapped.go).
	sync := uintptr(1)
	if resized || r.presentsUncapped() {
		r.cost.deadline = time.Time{}
		sync = 0
	} else if r.uncapped {
		if err := r.present(0); err != nil {
			return r.holdFrame(err)
		}
		r.waitComposed()
		return nil
	} else if r.presentLater != nil {
		r.cost.read(r.ctx)
		if r.cost.fits() && r.lat.ready() && !r.afterRest() {
			// A frame following a rest still presents with sync interval 1.
			// Presented with sync interval 0, the GPU may wait for the buffer
			// before it draws; that wait is pacing, not frame cost, so only
			// the time after the frame's first draw counts (latency.go,
			// countAfterFirst).
			r.cost.countAfterFirst()
			if err := r.present(0); err != nil {
				return err
			}
			r.paceNext(started)
			return nil
		}
		r.cost.deadline = time.Time{}
		if !r.lat.ready() {
			// The screen has no room for the frame yet: it presents once it
			// has, while the main thread does something else, and the GPU
			// draws it.
			ctxCall(r.ctx, ctxFlush)
			// Drawn while the screen had no room, the GPU may wait for the
			// buffer before it draws; that wait is pacing, not frame cost
			// (latency.go, countAfterFirst), and counted it would keep frames
			// that fit from ever building once the screen has room.
			// presentPending presents it with sync interval 0 as well.
			r.cost.countAfterFirst()
			r.pending = true
			r.lat.waitThen(r.presentLater)
			return nil
		}
	}
	if err := r.present(sync); err != nil {
		return r.holdFrame(err)
	}
	if resized {
		r.waitShown()
	}
	return nil
}

// draw draws s whole into the swap chain's back buffer, without
// presenting it, for tests and RenderOffscreen.
func (r *Renderer) draw(s *scene.Scene) error {
	r.held = false
	_, err := r.drawFrame(s)
	return err
}

// drawFrame draws s into the swap chain's back buffer, only where it
// changed since the last frame when the swap chain shows that one, and
// reports whether it drew: a frame that changed nothing draws nothing.
func (r *Renderer) drawFrame(s *scene.Scene) (bool, error) {
	defer r.releaseShared()
	if r.idle {
		r.idle = false
		r.dev.busy()
	}
	r.frame++
	r.used = 0
	if err := r.resize(s.Width, s.Height); err != nil {
		return false, err
	}
	if r.setBackground(s.Background) {
		// What the buffers hold beyond the frame takes the new background
		// (clearWhole).
		r.held = false
	}
	var damage []image.Rectangle
	known := false
	if r.ctx1 != 0 {
		damage, known = r.diff.Diff(s)
		known = known && r.held
		if known && len(damage) == 0 {
			// The swap chain shows the frame already.
			r.redrew = redrewNothing
			return false, nil
		}
	}
	if err := r.syncAtlas(&r.mask, s.MaskAtlas, formatR8Unorm); err != nil {
		return false, err
	}
	if err := r.syncAtlas(&r.color, s.ColorAtlas, formatR8G8B8A8Unorm); err != nil {
		return false, err
	}
	r.atlases = [2]*scene.Atlas{s.MaskAtlas, s.ColorAtlas}
	if err := r.drawCanvases(s); err != nil {
		return false, err
	}
	r.drawing = r.rtv
	built, err := r.buildScene(s, &r.b)
	if err != nil {
		return false, err
	}
	var part *gpu.Part
	r.redrew = redrewWhole
	if r.ctx1 != 0 {
		damage = r.pipelines.Damage(&r.b, r.batchKey, &r.diff, damage, known)
		if known && r.part.Set(damage, s.Width, s.Height, func(d []image.Rectangle) []image.Rectangle { return r.diff.AddBackdrops(s, d) }) {
			if len(r.part.Rects) == 0 {
				// What changed is outside the frame: the swap chain shows
				// it already.
				r.redrew = redrewNothing
				r.diff.Remember(s)
				r.pipelines.Remember()
				return false, nil
			}
			part, r.redrew = &r.part, redrewPart
			r.b.BoundBatches(r.diff.Bounds())
		}
	}
	r.held = false
	if err := r.drawBuilt(built, &r.b, r.rtv, part); err != nil {
		return false, err
	}
	if r.ctx1 != 0 {
		r.diff.Remember(s)
		r.pipelines.Remember()
	}
	return true, nil
}

// batchKey returns what batch i of the frame built draws with: its pixel
// shader and blending (gpu.Pipelines).
func (r *Renderer) batchKey(i int) uint64 {
	bt := &r.b.Batches[i]
	_, ps, _ := r.pipeline(bt)
	key := uint64(ps) << 1
	if bt.Hole {
		key |= 1
	}
	return key
}

// drawCanvases draws the canvases s draws anew or shows into their
// textures, unless they hold their versions already.
func (r *Renderer) drawCanvases(s *scene.Scene) (err error) {
	s.EachCanvas(func(c *scene.Image) {
		if err == nil {
			err = r.drawCanvas(c)
		}
	})
	return err
}

func (r *Renderer) drawCanvas(c *scene.Image) error {
	if c.W > r.maxTexture || c.H > r.maxTexture {
		return nil // larger than textures can be: it shows nothing
	}
	if r.canvases == nil {
		r.canvases = map[uint64]*canvasTexture{}
	}
	t := r.canvases[c.ID()]
	if t == nil {
		t = &canvasTexture{canvas: weak.Make(c)}
		t.b.Classes, t.b.NoClasses = r.b.Classes, r.b.NoClasses
		r.canvases[c.ID()] = t
	}
	t.lastFrame = r.frame // drawn or shown: the sweep keeps a transient canvas's texture
	if t.tex != 0 && t.w == c.W && t.h == c.H && t.ver == c.Version() {
		return nil
	}
	if t.tex == 0 || t.w != c.W || t.h != c.H {
		if err := r.newTarget(&t.texture, c.W, c.H, true); err != nil {
			return err
		}
		t.lastFrame = r.frame // newTarget clears the texture's state
	}
	cs := c.Scene
	cs.Width, cs.Height = c.W, c.H
	// A canvas that keeps its glyphs (scene.Scene.Own) draws them from
	// atlases of its own, in textures made for this drawing.
	frame := [2]texture{r.mask, r.color}
	defer func() {
		for i, a := range [2]*texture{&r.mask, &r.color} {
			if a.tex != frame[i].tex {
				free(&a.srv)
				free(&a.tex)
			}
			*a = frame[i]
		}
	}()
	if a := cs.MaskAtlas; a != nil && a != r.atlases[0] {
		r.mask = texture{}
		if err := r.syncAtlas(&r.mask, a, formatR8Unorm); err != nil {
			return err
		}
	}
	if a := cs.ColorAtlas; a != nil && a != r.atlases[1] {
		r.color = texture{}
		if err := r.syncAtlas(&r.color, a, formatR8G8B8A8Unorm); err != nil {
			return err
		}
	}
	if err := r.drawScene(cs, &t.b, t.rtv); err != nil {
		return err
	}
	t.ver = c.Version()
	t.gen = r.frame
	return nil
}

func freeCanvas(t *canvasTexture) {
	free(&t.rtv)
	free(&t.srv)
	free(&t.tex)
	t.b.Release()
}

// drawScene draws s into the render target rtv with b.
func (r *Renderer) drawScene(s *scene.Scene, b *gpu.Builder, rtv uintptr) error {
	r.drawing = rtv
	built, err := r.buildScene(s, b)
	if err != nil {
		return err
	}
	return r.drawBuilt(built, b, rtv, nil)
}

// buildScene builds the instances of s with b, with the textures they
// read, for the render target r.drawing, and returns the scene built.
func (r *Renderer) buildScene(s *scene.Scene, b *gpu.Builder) (*scene.Scene, error) {
	if b == &r.b {
		// The frames' builder replays what did not change since the last
		// frame, as the Differ finds it (gpu.Builder.Differ).
		b.Differ = &r.diff
	}
	if r.built.image == nil {
		r.built.image, r.built.chroma, r.built.blurred = r.imageView, r.chromaView, r.blurImage
	}
	b.BlurredImage, b.Chroma = r.built.blurred, r.built.chroma
	s = b.Build(s, r.built.image)
	b.BlurredImage, b.Chroma = nil, nil
	if err := r.syncStops(b); err != nil {
		return nil, err
	}
	if err := r.fitBackdrop(b); err != nil {
		return nil, err
	}
	return s, nil
}

// drawBuilt draws s, built with b (buildScene), into the render target
// rtv, whole or, unless part is nil, only within its rectangles, keeping
// what rtv holds elsewhere.
func (r *Renderer) drawBuilt(s *scene.Scene, b *gpu.Builder, rtv uintptr, part *gpu.Part) error {
	r.drawing = rtv
	if part != nil && len(part.Rects) == 0 {
		return nil
	}

	whole := [1]gpu.Scissor{{Right: int32(s.Width), Bottom: int32(s.Height)}}
	areas := whole[:]
	if part != nil {
		areas = part.Rects
	}
	// Upload the instances, growing the buffer as needed: in a frame
	// drawn in part, those of the batches that draw in it alone, where
	// they are in the buffer, whose rest the batches skipped do not read.
	if n := len(b.Instances); n > 0 {
		if n > r.instCap {
			free(&r.instBuf)
			capacity := max(n*3/2, 1024)
			bd := bufferDesc{ByteWidth: uint32(capacity * gpu.InstanceSize), Usage: usageDynamic, BindFlags: bindVertexBuffer, CPUAccessFlags: cpuAccessWrite}
			if hr := call(r.device, devCreateBuffer, uintptr(unsafe.Pointer(&bd)), 0, uintptr(unsafe.Pointer(&r.instBuf))); failed(hr) {
				r.instCap = 0
				return fmt.Errorf("d3d11: cannot create the instance buffer: %#x", uint32(hr))
			}
			r.instCap = capacity
		}
		var m mapped
		if hr := ctxCall(r.ctx, ctxMap, r.instBuf, 0, mapWriteDiscard, 0, uintptr(unsafe.Pointer(&m))); failed(hr) {
			return fmt.Errorf("d3d11: cannot map the instance buffer: %#x", uint32(hr))
		}
		dst := unsafe.Slice((*gpu.Instance)(ptr(m.Data)), n)
		if part == nil {
			copy(dst, b.Instances)
		} else {
			from, to := 0, 0 // the run of instances to copy next
			for i := range b.Batches {
				bt := &b.Batches[i]
				if bt.Count == 0 || !meets(b.Within(i, bt.Scissor), areas) {
					continue
				}
				if bt.Start != to {
					copy(dst[from:to], b.Instances[from:to])
					from = bt.Start
				}
				to = bt.Start + bt.Count
			}
			copy(dst[from:to], b.Instances[from:to])
		}
		ctxCall(r.ctx, ctxUnmap, r.instBuf, 0)
	}
	globals := [4]float32{float32(s.Width), float32(s.Height), 0, 0}
	ctxCall(r.ctx, ctxUpdateSubresource, r.cbuf, 0, 0, uintptr(unsafe.Pointer(&globals[0])), 0, 0)

	ctx := r.ctx
	ctxCall(ctx, ctxOMSetRenderTargets, 1, uintptr(unsafe.Pointer(&rtv)), 0)
	clear := s.Clear.Premul(1)
	if part != nil {
		ctxCall(r.ctx1, ctx1ClearView, rtv, uintptr(unsafe.Pointer(&clear[0])), uintptr(unsafe.Pointer(&areas[0])), uintptr(len(areas)))
	} else {
		r.clearWhole(rtv, s, clear)
	}
	if rtv == r.rtv {
		if q := r.cost.begin(ctx); q != nil {
			defer r.cost.end(ctx, q)
		}
	}
	ctxCall(ctx, ctxRSSetState, r.raster)
	ctxCall(ctx, ctxIASetPrimitiveTopology, topologyTriangleStrip)
	r.bindState(s, 0)
	bound, vs, ps, blend, shaders := uintptr(0), r.vs, r.ps, r.blend, false
	mask, scissor := ^uintptr(0), gpu.Scissor{} // what no batch has, to bind the first's
	for i := range b.Batches {
		bt := &b.Batches[i]
		within := bt.Scissor
		if part != nil {
			// Where its instances draw (gpu.Builder.BoundBatches).
			within = b.Within(i, within)
		}
		if bt.Count == 0 || !meets(within, areas) {
			continue
		}
		wantVS, want, wantBlend := r.pipeline(bt)
		if want == 0 {
			continue
		}
		if bt.Backdrop != 0 {
			// The effect shows what is drawn so far.
			r.readBackdrop(b.Backdrops[bt.Backdrop-1])
			r.bindState(s, r.backdrop[0].srv)
			bound, vs, ps, blend, mask, scissor = 0, r.vs, r.ps, r.blend, ^uintptr(0), gpu.Scissor{}
		}
		if wantVS != vs {
			vs = wantVS
			ctxCall(ctx, ctxVSSetShader, vs, 0, 0)
		}
		if want != ps {
			ps = want
			ctxCall(ctx, ctxPSSetShader, ps, 0, 0)
		}
		if wantBlend != blend {
			blend = wantBlend
			ctxCall(ctx, ctxOMSetBlendState, blend, 0, 0xffffffff)
		}
		if bt.Image != 0 && bt.Image != bound {
			bound = bt.Image
			ctxCall(ctx, ctxPSSetShaderResources, 2, 1, uintptr(unsafe.Pointer(&bound)))
			if bt.Chroma != 0 {
				chroma := bt.Chroma
				ctxCall(ctx, ctxPSSetShaderResources, 11, 1, uintptr(unsafe.Pointer(&chroma)))
			}
		}
		if bt.ClipMask != mask {
			mask = bt.ClipMask
			ctxCall(ctx, ctxPSSetShaderResources, 5, 1, uintptr(unsafe.Pointer(&mask)))
		}
		if bt.Shader != nil {
			if err := r.bindShader(*bt); err != nil {
				return err
			}
			shaders = true
		}
		// Drawn once in each rectangle of the part it meets, which are
		// apart from each other.
		for _, a := range areas {
			sc := within.Intersect(a) // a D3D11_RECT
			if sc.Empty() {
				continue
			}
			if sc != scissor {
				scissor = sc
				ctxCall(ctx, ctxRSSetScissorRects, 1, uintptr(unsafe.Pointer(&sc)))
			}
			ctxCall(ctx, ctxDrawInstanced, 4, uintptr(bt.Count), 0, uintptr(bt.Start))
			if rtv == r.rtv {
				r.cost.firstDraw(ctx)
			}
		}
	}
	if shaders {
		// Images may be drawn into next, as canvases.
		var none [4]uintptr
		ctxCall(ctx, ctxPSSetShaderResources, 6, 4, uintptr(unsafe.Pointer(&none[0])))
	}
	return nil
}

// classPipe is what the batches of some classes draw with: its shaders, 0
// when they could not be made, as then the general shader draws them.
type classPipe struct {
	vs, ps uintptr
	// dual tells that its pixel shader writes a second color, for dual-source
	// blending.
	dual bool
}

// pipeline returns the shaders and the blending batch bt draws with: its
// classes', the general shader's, or its effect's, whose pixel shader is 0 when
// it does not compile.
func (r *Renderer) pipeline(bt *gpu.Batch) (vs, ps, blend uintptr) {
	vs, ps, blend = r.vs, r.ps, r.blend
	if bt.Hole {
		blend = r.holeBlend
	}
	if bt.Effect != nil {
		return vs, r.effectShader(bt.Effect), blend
	}
	cl := bt.Classes()
	if cl&(1<<gpu.ClassGeneral) != 0 || cl >= 1<<gpu.NumClasses {
		return vs, ps, blend
	}
	p := r.classes[cl]
	if p == nil {
		p = r.classPipeFor(cl)
	}
	if p.ps == 0 {
		return vs, ps, blend
	}
	if !p.dual {
		blend = r.overBlend
		if bt.Hole {
			blend = r.overHoleBlend
		}
	}
	return p.vs, p.ps, blend
}

// classPipeFor returns the shaders drawing the classes cl, the first of
// classShaders that holds them, making them when no set of classes drew with
// them yet.
func (r *Renderer) classPipeFor(cl uint32) *classPipe {
	for i := range classShaders {
		s := &classShaders[i]
		if cl&^s.classes != 0 {
			continue
		}
		p := r.classes[s.classes]
		if p == nil {
			p = &classPipe{dual: s.classes&(1<<gpu.ClassSubpixel) != 0}
			vs, ps, err := s.vs, s.ps, error(nil)
			if r.compileClasses {
				vs, ps, err = compileClass(s.classes)
			}
			if err == nil && (failed(call(r.device, devCreateVertexShader, uintptr(unsafe.Pointer(&vs[0])), uintptr(len(vs)), 0, uintptr(unsafe.Pointer(&p.vs)))) ||
				failed(call(r.device, devCreatePixelShader, uintptr(unsafe.Pointer(&ps[0])), uintptr(len(ps)), 0, uintptr(unsafe.Pointer(&p.ps))))) {
				free(&p.vs)
				p.ps = 0
			}
			r.classes[s.classes] = p
		}
		r.classes[cl] = p
		return p
	}
	p := &classPipe{}
	r.classes[cl] = p
	return p
}

// bindShader binds what the shader of batch b reads: its uniforms, laid
// out as its effect says, in the constant buffer of register b2, which
// grows as needed, and its images in registers t6 to t9, its backdrop as
// one of them when it reads it.
func (r *Renderer) bindShader(b gpu.Batch) error {
	r.shaderBytes = b.Effect.Shader.Pack(r.shaderBytes, b.Uniforms)
	if n := len(r.shaderBytes); n > 0 {
		if n > r.shaderCBSize {
			free(&r.shaderCB)
			r.shaderCBSize = 0
			bd := bufferDesc{ByteWidth: uint32(n), Usage: usageDynamic, BindFlags: bindConstantBuffer, CPUAccessFlags: cpuAccessWrite}
			if hr := call(r.device, devCreateBuffer, uintptr(unsafe.Pointer(&bd)), 0, uintptr(unsafe.Pointer(&r.shaderCB))); failed(hr) {
				return fmt.Errorf("d3d11: cannot create the constant buffer of shaders: %#x", uint32(hr))
			}
			r.shaderCBSize = n
		}
		var m mapped
		if hr := ctxCall(r.ctx, ctxMap, r.shaderCB, 0, mapWriteDiscard, 0, uintptr(unsafe.Pointer(&m))); failed(hr) {
			return fmt.Errorf("d3d11: cannot map the constant buffer of shaders: %#x", uint32(hr))
		}
		copy(unsafe.Slice((*byte)(ptr(m.Data)), n), r.shaderBytes)
		ctxCall(r.ctx, ctxUnmap, r.shaderCB, 0)
		ctxCall(r.ctx, ctxPSSetConstantBuffers, 2, 1, uintptr(unsafe.Pointer(&r.shaderCB)))
	}
	views := b.Textures
	if b.Backdrop != 0 {
		// A shader reading its backdrop reads it as its image
		// BackdropImage.
		views[gpu.BackdropImage] = r.backdrop[0].srv
	}
	ctxCall(r.ctx, ctxPSSetShaderResources, 6, 4, uintptr(unsafe.Pointer(&views[0])))
	return nil
}

// effectShader is the pixel shader of an effect, or why it has none.
type effectShader struct {
	ps  uintptr
	err error
}

// effectShader returns the pixel shader of e: that e compiled ahead of
// time, unless it was compiled from another source, as when the
// renderer's head or tail changed since, which it then compiles. It is 0
// for an effect that does not compile, which draws nothing.
func (r *Renderer) effectShader(e *scene.Effect) uintptr {
	if p := r.effects[e]; p != nil {
		return p.ps
	}
	p := &effectShader{}
	if r.effects == nil {
		r.effects = map[*scene.Effect]*effectShader{}
	}
	r.effects[e] = p
	code := e.HLSL.Compiled
	if len(code) == 0 || e.HLSL.Sum != gpu.SourceSum(EffectSource(e.HLSL.Source)) {
		code, p.err = compileEffectCode(e.HLSL.Source)
	}
	if p.err == nil {
		if hr := call(r.device, devCreatePixelShader, uintptr(unsafe.Pointer(&code[0])), uintptr(len(code)), 0, uintptr(unsafe.Pointer(&p.ps))); failed(hr) {
			p.err = fmt.Errorf("d3d11: cannot create the pixel shader of the effect %s: %#x", e.Name, uint32(hr))
		}
	} else {
		p.err = fmt.Errorf("d3d11: the effect %s: %w", e.Name, p.err)
	}
	if p.err != nil {
		// Shown once, as frames go on without the effect.
		fmt.Fprintln(os.Stderr, p.err)
	}
	return p.ps
}

// bindState sets the state the instances of s draw with, into the back
// buffer, with the backdrop of an effect.
func (r *Renderer) bindState(s *scene.Scene, backdrop uintptr) {
	ctx := r.ctx
	ctxCall(ctx, ctxOMSetRenderTargets, 1, uintptr(unsafe.Pointer(&r.drawing)), 0)
	vp := viewport{W: float32(s.Width), H: float32(s.Height), MaxDepth: 1}
	ctxCall(ctx, ctxRSSetViewports, 1, uintptr(unsafe.Pointer(&vp)))
	ctxCall(ctx, ctxOMSetBlendState, r.blend, 0, 0xffffffff)
	ctxCall(ctx, ctxIASetInputLayout, r.layout)
	stride, offset := uint32(gpu.InstanceSize), uint32(0)
	ctxCall(ctx, ctxIASetVertexBuffers, 0, 1, uintptr(unsafe.Pointer(&r.instBuf)), uintptr(unsafe.Pointer(&stride)), uintptr(unsafe.Pointer(&offset)))
	ctxCall(ctx, ctxVSSetShader, r.vs, 0, 0)
	ctxCall(ctx, ctxVSSetConstantBuffers, 0, 1, uintptr(unsafe.Pointer(&r.cbuf)))
	ctxCall(ctx, ctxPSSetShader, r.ps, 0, 0)
	ctxCall(ctx, ctxPSSetSamplers, 0, 1, uintptr(unsafe.Pointer(&r.samp)))
	views := [4]uintptr{r.mask.srv, r.color.srv, 0, backdrop}
	ctxCall(ctx, ctxPSSetShaderResources, 0, 4, uintptr(unsafe.Pointer(&views[0])))
	ctxCall(ctx, ctxPSSetShaderResources, 10, 1, uintptr(unsafe.Pointer(&r.stopsSRV)))
}

// syncStops uploads the stops of the gradients b built into r.stops,
// whose view r.stopsSRV then is, or 0 for none.
func (r *Renderer) syncStops(b *gpu.Builder) error {
	r.stopsSRV = 0
	w, h := b.StopsSize()
	if w == 0 {
		return nil
	}
	data := b.Stops
	for len(data) < 4*w*h {
		data = append(data, 0)
	}
	b.Stops = data[:len(b.Stops)]
	bytes := unsafe.Slice((*byte)(unsafe.Pointer(&data[0])), 4*len(data))
	if r.stops.tex == 0 || r.stops.w != w || r.stops.h != h {
		if err := r.newTexture(&r.stops, w, h, formatR32G32B32A32Float, bytes, 16); err != nil {
			return err
		}
	} else {
		call(r.ctx, ctxUpdateSubresource, r.stops.tex, 0, 0, uintptr(unsafe.Pointer(&bytes[0])), uintptr(w*16), 0)
	}
	r.stopsSRV = r.stops.srv
	return nil
}

// blurImage computes the area of img that bk says blurred
// (gpu.Builder.BlurredImage) into a texture of the frame's own, as
// internal/raster computes it, and returns its view, or 0. drawScene sets
// again the state its passes change.
func (r *Renderer) blurImage(img *scene.Image, bk scene.Backdrop) uintptr {
	if img.W > r.maxTexture || img.H > r.maxTexture {
		return 0 // its texture is smaller than bk's pixels say
	}
	src := r.imageView(img)
	w, h := bk.Size()
	if src == 0 || w <= 0 || h <= 0 {
		return 0
	}
	// Reuse the blur of a current bitmap upload or renderer-owned
	// canvas. A canvas recreated after a sweep has a new generation.
	var source *texture
	switch {
	case img.Scene != nil:
		if c := r.canvases[img.ID()]; c != nil {
			source = &c.texture
		}
	case img.GPU == nil && img.Surface == nil:
		source = r.images[img.ID()]
	}
	var key imageBlurKey
	if source != nil && source.srv == src && source.ver == img.Version() && source.w == img.W && source.h == img.H {
		key = imageBlurKey{image: img.ID(), version: source.ver, generation: source.gen, size: image.Pt(source.w, source.h), blur: bk}
	}
	if r.used == len(r.blurred) {
		r.blurred = append(r.blurred, blurredTexture{})
	}
	out := &r.blurred[r.used]
	r.used++
	if key.image != 0 && out.key == key {
		return out.srv
	}
	out.key = imageBlurKey{}
	for i := range r.blurTmp {
		if t := &r.blurTmp[i]; t.w < w || t.h < h {
			if r.newTarget(t, max(w, t.w), max(h, t.h), true) != nil {
				return 0
			}
		}
	}
	if out.tex == 0 || out.w != w || out.h != h {
		if r.newTarget(&out.texture, w, h, true) != nil {
			return 0
		}
	}
	ctx := r.ctx
	// No texture drawn into may be bound for reading.
	var none [5]uintptr
	ctxCall(ctx, ctxPSSetShaderResources, 0, 5, uintptr(unsafe.Pointer(&none[0])))
	ctxCall(ctx, ctxOMSetBlendState, 0, 0, 0xffffffff)
	ctxCall(ctx, ctxRSSetState, r.raster)
	ctxCall(ctx, ctxIASetPrimitiveTopology, topologyTriangleStrip)
	ctxCall(ctx, ctxIASetInputLayout, 0)
	ctxCall(ctx, ctxVSSetShader, r.passVS, 0, 0)
	ctxCall(ctx, ctxPSSetConstantBuffers, 1, 1, uintptr(unsafe.Pointer(&r.passCB)))
	if bk.Radius == 0 {
		r.pass(r.downPS, src, &out.texture, w, h, gpu.ImageDownPass(bk))
	} else {
		r.pass(r.downPS, src, &r.blurTmp[0], w, h, gpu.ImageDownPass(bk))
		r.pass(r.blurPS, r.blurTmp[0].srv, &r.blurTmp[1], w, h, gpu.ImageBlurPass(bk, [2]int32{1, 0}))
		r.pass(r.blurPS, r.blurTmp[1].srv, &out.texture, w, h, gpu.ImageBlurPass(bk, [2]int32{0, 1}))
	}
	out.key = key
	return out.srv
}

// readBackdrop computes the backdrop bk of what the target drawn holds,
// into r.backdrop[0]: it copies the area into grab, averages its squares
// and blurs them.
func (r *Renderer) readBackdrop(bk scene.Backdrop) {
	ctx := r.ctx
	// No texture drawn into may be bound for reading.
	var none [5]uintptr
	ctxCall(ctx, ctxPSSetShaderResources, 0, 5, uintptr(unsafe.Pointer(&none[0])))
	var back uintptr
	call(r.drawing, viewGetResource, uintptr(unsafe.Pointer(&back)))
	from := box{Left: uint32(bk.Area.Min.X), Top: uint32(bk.Area.Min.Y), Right: uint32(bk.Area.Max.X), Bottom: uint32(bk.Area.Max.Y), Back: 1}
	ctxCall(ctx, ctxCopySubresourceRegion, r.grab.tex, 0, 0, 0, 0, back, 0, uintptr(unsafe.Pointer(&from)))
	if r.drawing == r.rtv {
		r.cost.firstDraw(ctx)
	}
	free(&back)
	ctxCall(ctx, ctxOMSetBlendState, 0, 0, 0xffffffff)
	ctxCall(ctx, ctxIASetInputLayout, 0)
	ctxCall(ctx, ctxVSSetShader, r.passVS, 0, 0)
	ctxCall(ctx, ctxPSSetConstantBuffers, 1, 1, uintptr(unsafe.Pointer(&r.passCB)))
	w, h := bk.Size()
	r.pass(r.downPS, r.grab.srv, &r.backdrop[0], w, h, gpu.DownPass(bk, [2]int32{int32(bk.Area.Min.X), int32(bk.Area.Min.Y)}))
	if bk.Radius > 0 {
		r.pass(r.blurPS, r.backdrop[0].srv, &r.backdrop[1], w, h, gpu.BlurPass(bk, [2]int32{1, 0}))
		r.pass(r.blurPS, r.backdrop[1].srv, &r.backdrop[0], w, h, gpu.BlurPass(bk, [2]int32{0, 1}))
	}
}

// pass draws ps into the w×h texels at the start of dst, reading src.
func (r *Renderer) pass(ps, src uintptr, dst *texture, w, h int, p gpu.Pass) {
	ctx := r.ctx
	ctxCall(ctx, ctxUpdateSubresource, r.passCB, 0, 0, uintptr(unsafe.Pointer(&p)), 0, 0)
	ctxCall(ctx, ctxOMSetRenderTargets, 1, uintptr(unsafe.Pointer(&dst.rtv)), 0)
	vp := viewport{W: float32(dst.w), H: float32(dst.h), MaxDepth: 1}
	ctxCall(ctx, ctxRSSetViewports, 1, uintptr(unsafe.Pointer(&vp)))
	sc := gpu.Scissor{Right: int32(w), Bottom: int32(h)}
	ctxCall(ctx, ctxRSSetScissorRects, 1, uintptr(unsafe.Pointer(&sc)))
	ctxCall(ctx, ctxPSSetShader, ps, 0, 0)
	ctxCall(ctx, ctxPSSetShaderResources, 4, 1, uintptr(unsafe.Pointer(&src)))
	ctxCall(ctx, ctxDrawInstanced, 4, 1, 0, 0)
	var none uintptr
	ctxCall(ctx, ctxPSSetShaderResources, 4, 1, uintptr(unsafe.Pointer(&none)))
}

// fitBackdrop makes the textures of backdrops as large as the scene built
// needs, and the texture the area read is copied to.
func (r *Renderer) fitBackdrop(b *gpu.Builder) error {
	w, h := b.BackdropSize()
	aw, ah := 0, 0
	for _, bk := range b.Backdrops {
		aw, ah = max(aw, bk.Area.Dx()), max(ah, bk.Area.Dy())
	}
	// Somewhat larger, so that a pane growing does not make them again
	// every frame.
	if aw > r.grab.w || ah > r.grab.h {
		if err := r.newTarget(&r.grab, max(aw+aw/4, r.grab.w), max(ah+ah/4, r.grab.h), false); err != nil {
			return err
		}
	}
	if w > r.backdrop[0].w || h > r.backdrop[0].h {
		w, h = max(w+w/4, r.backdrop[0].w), max(h+h/4, r.backdrop[0].h)
		for i := range r.backdrop {
			if err := r.newTarget(&r.backdrop[i], w, h, true); err != nil {
				return err
			}
		}
	}
	return nil
}

// newTarget makes t a w×h texture of the back buffer's format, which
// shaders read and, when drawn, draw into.
func (r *Renderer) newTarget(t *texture, w, h int, drawn bool) error {
	free(&t.rtv)
	free(&t.srv)
	free(&t.tex)
	*t = texture{}
	desc := texture2DDesc{Width: uint32(w), Height: uint32(h), MipLevels: 1, ArraySize: 1, Format: formatB8G8R8A8Unorm, SampleCount: 1,
		Usage: usageDefault, BindFlags: bindShaderResource}
	if drawn {
		desc.BindFlags |= bindRenderTarget
	}
	if hr := call(r.device, devCreateTexture2D, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&t.tex))); failed(hr) {
		return fmt.Errorf("d3d11: cannot create a %dx%d backdrop texture: %#x", w, h, uint32(hr))
	}
	if hr := call(r.device, devCreateShaderResourceView, t.tex, 0, uintptr(unsafe.Pointer(&t.srv))); failed(hr) {
		return fmt.Errorf("d3d11: cannot create a backdrop texture view: %#x", uint32(hr))
	}
	if drawn {
		if hr := call(r.device, devCreateRenderTargetView, t.tex, 0, uintptr(unsafe.Pointer(&t.rtv))); failed(hr) {
			return fmt.Errorf("d3d11: cannot create a backdrop render target: %#x", uint32(hr))
		}
	}
	t.w, t.h = w, h
	return nil
}

// Ready reports whether a frame following the last one can draw at once,
// as none waits to present (latency.go); otherwise wake runs, on the main
// thread, once it has.
func (r *Renderer) Ready(wake func()) bool {
	if r.pending || r.refreshing || r.aside != "" {
		r.wake = wake
		return false
	}
	if r.presentLater != nil && r.cost.fits() && !r.lat.ready() {
		r.wake = wake
		r.lat.waitThen(r.wakeLater)
		return false
	}
	r.cost.start = time.Now()
	return true
}

// SetPost gives the renderer post, which runs a function on the main
// thread from any goroutine: a frame drawn while the screen has no room
// for it presents once it has, through post, rather than block in Present.
// Without it, frames block.
func (r *Renderer) SetPost(post func(func())) {
	r.post = post
	r.presentLater = func() { post(r.presentPending) }
	r.wakeLater = func() { post(r.woke) }
	r.refreshedLater = func() { post(r.refreshed) }
	r.awaitLater = r.refresher.await
	r.cost.readPeriod()
	if !r.cost.makeQueries(r.device) {
		// Nothing tells what frames cost: they build ahead.
		r.cost.estimate = time.Hour
	}
}

// presentPending presents the frame drawn while the screen had no room
// for it, waiting for room when called before the thread waiting for
// it is done.
//
// It presents with sync interval 0: the frame waited for room on the
// latency object already, so it shows at the next composition. With
// interval 1 Present waits for a vertical blank after that room came, a
// refresh the screen shows nothing new in, and the object signals again
// only a refresh after that: frames drawn as fast as the main thread can
// went two refreshes apart and never got back to building once the screen
// has room.
func (r *Renderer) presentPending() {
	if !r.pending {
		return
	}
	r.pending = false
	if err := r.present(0); err != nil && r.failed == nil {
		r.failed = err // the next frame finds it
	}
	if r.cost.fits() {
		// Woken now, the next frame builds before the screen has room, and
		// waits to present too, and so would every one after it.
		r.waitComposed()
		return
	}
	r.woke()
}

// woke runs what Ready was given.
func (r *Renderer) woke() {
	if w := r.wake; w != nil {
		r.wake = nil
		r.cost.start = time.Now()
		w()
	}
}

// awaitRefresh returns once the display's next refresh shows; tests
// replace it. DwmFlush may return at once when DWM has nothing to
// compose, or wait until it next has, so the wait lasts at least
// least and at most most. A zero upper bound asks for the timer alone.
var awaitRefresh = func(least, most time.Duration) {
	start := time.Now()
	if most != 0 {
		awaitComposed(most)
	}
	if d := least - time.Since(start); d > 0 {
		sleepFor(d)
	}
}

// dwmFlushCall returns once DWM composed (DwmFlush); tests replace it.
// SyscallN, not Call: making Call's error allocates.
var dwmFlushCall = func() { syscall.SyscallN(procDwmFlush.Addr()) }

// waitShown has a frame of a new size wait for DWM to show it (Render):
// paced, on the main thread until it has; uncapped, at most two refreshes,
// the call made on another thread (uncapped.go).
func (r *Renderer) waitShown() {
	if !r.uncapped {
		dwmFlushCall()
		return
	}
	awaitRefresh(0, 2*r.cost.refreshPeriod())
}

// minRefresh is the default 60 Hz refresh period when the display's rate
// is not known (latency.go).
const minRefresh = time.Second / 60

// waitRefresh has the frame following one that changed nothing, which
// presents nothing to wait for, wait for the display's next refresh as a
// frame presented would (Ready), a thread waiting for it meanwhile:
// otherwise frames that change nothing, as an animation's moving less than
// a pixel, follow each other as fast as the main thread draws them.
func (r *Renderer) waitRefresh() {
	r.cost.deadline = time.Time{}
	p := r.cost.refreshPeriod()
	r.awaitDisplay(p/2, 4*p)
}

// paceNext gives a frame taking at least 45% of a refresh the rest of the
// period to wait, instead of waiting for DWM and missing the next composition.
// Ready and refreshed still require room on the swap chain. Lighter frames
// wait for composition to sample input as late as possible.
func (r *Renderer) paceNext(start time.Time) {
	if start.IsZero() || r.lat.handle == 0 || r.cost.period == 0 || r.cost.estimate < r.cost.pacingThreshold() {
		r.waitComposed()
		return
	}
	if left := time.Until(r.cost.nextStart(start)); left > 0 {
		r.awaitDisplay(left, 0)
	}
}

// SkipFrame tells that a frame the display paces changed nothing, and was
// not rendered, as the toolkit's frames are when a frame loop changes
// nothing it shows: the next frame waits for the display's next refresh,
// as one following a frame rendered that changed nothing does (Render),
// rather than follow at once (#3359).
func (r *Renderer) SkipFrame() {
	if r.pending || r.aside != "" || r.presentsUncapped() {
		// The next frame waits for this one's present or the call made
		// aside, or, uncapped, follows at once.
		return
	}
	r.waitRefresh()
}

// afterRest reports whether the display went without a frame since the last
// one presented, this frame coming more than two refreshes after it: the
// first frame of a drag after the window sat idle, or one after the main
// thread stalled. Presented with sync interval 0, such a frame shows a
// refresh late: the window manager composed nothing meanwhile, so the flip
// waits for its next composition, and every frame built after that one
// comes late too, missing the composition after it, two refreshes or more
// apart for as long as it goes on. Presented with sync interval 1, it takes
// the display's next vertical blank, and the frames after it build and
// present on the display's pace again (Render).
func (r *Renderer) afterRest() bool {
	return !r.shownAt.IsZero() && time.Since(r.shownAt) > 2*r.cost.refreshPeriod()
}

// waitComposed has the frame following one presented with sync interval 0 wait
// for the composition that shows it (Ready): at least half a refresh, in case
// DWM has nothing to compose and returns at once, whatever the display's rate,
// and at most two, so that a composition missed never stops an animation.
func (r *Renderer) waitComposed() {
	r.cost.deadline = time.Time{}
	period := r.cost.refreshPeriod()
	r.awaitDisplay(period/2, 2*period)
}

// awaitDisplay has the renderer's thread waiting for the display (waiter.go)
// wait for its next refresh, within its bounds, and tell Ready's caller on the
// main thread.
func (r *Renderer) awaitDisplay(least, most time.Duration) {
	if r.post == nil || r.refreshing {
		return
	}
	r.refreshing = true
	f := &r.refresher
	f.mu.Lock()
	f.least, f.most, f.then = least, most, r.refreshedLater
	f.mu.Unlock()
	if !f.wake(r.awaitLater) {
		// No thread: a goroutine waits.
		later := r.refreshedLater
		go func() {
			awaitRefresh(least, most)
			later()
		}()
	}
}

// refresher waits for the display on a thread of its own (awaitDisplay):
// within least and most, then posting then.
type refresher struct {
	waiter
	least, most time.Duration
	then        func()
}

// await is what the refresher's thread runs each time it is woken.
func (f *refresher) await() {
	f.mu.Lock()
	least, most, then := f.least, f.most, f.then
	f.mu.Unlock()
	awaitRefresh(least, most)
	then()
}

// refreshed runs on the main thread once the refresh waitRefresh waited
// for came.
func (r *Renderer) refreshed() {
	if !r.refreshing {
		return
	}
	r.refreshing = false
	if r.unpresented && !r.presentHeld() || r.aside != "" {
		// The frame after waits for the frame to present, or for the call
		// another goroutine makes (goAside).
		return
	}
	if r.wake != nil && r.presentLater != nil && r.cost.fits() && !r.lat.ready() {
		// It still builds once the screen has room.
		r.lat.waitThen(r.wakeLater)
		return
	}
	r.woke()
}

// dxgiStatusOccluded is DXGI_STATUS_OCCLUDED, which Present returns, as a
// success, when the window shows nowhere.
const dxgiStatusOccluded = 0x087A0001

// The first frame a renderer presents waits until the GPU has drawn it,
// awaitFirstMost at most: it is what the window shows as it does, as it
// becomes visible or DWM uncloaks it once the frame was presented
// (FirstFrame). DWM shows a frame of the swap chain once the GPU has drawn
// it, and the window's own pixels, its background, until then: a first
// frame heavy for the GPU, or a GPU busy with others' work, showed the
// window blank for as long, the background flashing in before the
// content (#3746). The frames after it show over the last one.
const (
	queryEvent       = 0 // D3D11_QUERY_EVENT
	getDataNoFlush   = 1 // D3D11_ASYNC_GETDATA_DONOTFLUSH
	sFalse           = 1 // S_FALSE, which GetData returns until the GPU is there
	awaitFirstMost   = 250 * time.Millisecond
	awaitFirstPollAt = time.Millisecond
)

// awaitFirst waits until the GPU has drawn what r submitted so far,
// awaitFirstMost at most, and reports whether it has; tests replace it.
var awaitFirst = (*Renderer).awaitDrawn

func (r *Renderer) awaitDrawn() bool {
	if r.device == 0 || r.ctx == 0 {
		return false
	}
	desc := [2]uint32{queryEvent, 0}
	var q uintptr
	if failed(call(r.device, devCreateQuery, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(&q)))) {
		return false
	}
	defer free(&q)
	ctxCall(r.ctx, ctxEnd, q)
	ctxCall(r.ctx, ctxFlush)
	for deadline := time.Now().Add(awaitFirstMost); time.Now().Before(deadline); {
		switch hr := ctxCall(r.ctx, ctxGetData, q, 0, 0, getDataNoFlush); {
		case hr == 0:
			return true
		case hr != sFalse:
			// The device is gone, which the next frame finds.
			return false
		}
		time.Sleep(awaitFirstPollAt)
	}
	return false
}

// present shows the back buffer, after sync vertical blanks, once the
// screen has room for it: what the frame drew, when it drew in part, and
// DXGI the rest of the last frame.
func (r *Renderer) present(sync uintptr) error {
	r.lat.take()
	if r.presentFlags(sync)&presentDoNotWait != 0 {
		return r.showSoon(sync)
	}
	return r.show(sync)
}

// show presents the back buffer, its token taken, or none needed. With
// DXGI_PRESENT_DO_NOT_WAIT (presentFlags), it returns errStillDrawing when
// Present would have waited, and the frame is not presented.
func (r *Renderer) show(sync uintptr) error {
	params := r.presentParams()
	flags := r.presentFlags(sync)
	hr := presentCall(r.swapChain, sync, flags, params)
	if flags&presentDoNotWait != 0 && uint32(hr) == dxgiErrorInvalidCall {
		// A swap chain that takes no DXGI_PRESENT_DO_NOT_WAIT presents
		// as without it, from now on.
		r.noWaitRefused = true
		hr = presentCall(r.swapChain, sync, flags&^presentDoNotWait, params)
	}
	if uint32(hr) == dxgiErrorWasStillDrawing {
		return errStillDrawing
	}
	if failed(hr) {
		return fmt.Errorf("d3d11: present failed: %#x", uint32(hr))
	}
	r.shownAt = time.Now()
	// A frame presented while the window shows nowhere, as the first of a
	// window made hidden, may not be what the window shows once it does:
	// the next frame draws whole.
	r.held = r.ctx1 != 0 && uint32(hr) != dxgiStatusOccluded
	if !r.shownOnce {
		r.shownOnce = true
		awaitFirst(r)
	}
	if r.gaveUp && !r.resizing && r.refused == 0 {
		// DXGI took a frame at once, the swap chain settled: frames
		// present uncapped again (uncapped.go).
		r.gaveUp = false
	}
	if r.frame-r.swept >= sweepEvery {
		r.swept = r.frame
		r.sweep()
		switch {
		case !r.uncapped:
			r.cost.readPeriod()
		case !r.resizing:
			// Uncapped, the main thread makes no call to DWM that may
			// wait (uncapped.go).
			r.readPeriodAside()
		}
	}
	return nil
}

// presentParams returns what Present1 is given of the part of the frame
// drawn, nil when it drew whole.
func (r *Renderer) presentParams() *presentParameters {
	if r.redrew != redrewPart {
		return nil
	}
	r.params = presentParameters{DirtyRectsCount: uint32(len(r.part.Rects)), DirtyRects: unsafe.SliceData(r.part.Rects)}
	return &r.params
}

// resizeBuffersCall calls ResizeBuffers; tests replace it.
var resizeBuffersCall = func(swapChain, n, w, h, flags uintptr) uintptr {
	return call(swapChain, scResizeBuffers, n, w, h, 0, flags)
}

// presentCall calls Present, or Present1 with params when the frame drew
// in part; tests replace it.
var presentCall = func(swapChain, sync, flags uintptr, params *presentParameters) uintptr {
	if params != nil {
		return call(swapChain, scPresent1, sync, flags, uintptr(unsafe.Pointer(params)))
	}
	return call(swapChain, scPresent, sync, flags)
}

// FrameInfo describes the last frame for MYGO_FRAME_STATS.
func (r *Renderer) FrameInfo() string {
	info := r.b.Summary()
	switch {
	case r.putOff:
		info = "put off while " + r.aside + " waits on another thread"
	case r.redrew == redrewPart:
		info = fmt.Sprintf("redrew %s, %s", r.part.String(), info)
	case r.redrew == redrewNothing:
		info = "unchanged"
	}
	paced := true
	switch {
	case r.uncapped && r.resizing:
		info += ", paced while resizing"
	case r.recovering:
		info += ", paced until DXGI takes a frame at once"
	case r.tearing:
		info += ", tearing allowed"
		paced = false
	default:
		paced = false
	}
	if paced {
		if r.refused > 0 {
			info += fmt.Sprintf(", Present still drawing %d times", r.refused)
		}
		if r.unpresented {
			info += ", presenting once DXGI can"
		}
	}
	if r.afterAside != "" {
		info += ", after " + r.afterAside + " waited on another thread"
	}
	return info
}

// sweepEvery is how many frames go by between sweeps. show sweeps once
// that many went by since the last sweep, rather than at each multiple of
// it: frames that change nothing count too and present nothing, so an
// animation that changes every other frame could present none of the
// multiples, and never sweep.
const sweepEvery = 120

// TrimIdle gives back what drawing frames took, once the window drew
// nothing for a while (ui's idle pass, as Metal's and Vulkan's renderers
// trim themselves): the textures of images, canvases, glyph atlases and
// blurs, the instance buffer, and what the frame builder and the damage
// tracking keep, as large as the largest frame drawn. The next frame makes
// what it draws with again, and draws whole. Once every window on the
// device is idle, the driver frees what it keeps for drawing too
// (IDXGIDevice3::Trim). It runs on the main thread, like Render and
// Release.
func (r *Renderer) TrimIdle() {
	if r.dev == nil || r.idle {
		return
	}
	for id, t := range r.images {
		freeTexture(t)
		delete(r.images, id)
	}
	for id, t := range r.canvases {
		freeCanvas(t)
		delete(r.canvases, id)
	}
	for i := range r.blurred {
		freeTarget(&r.blurred[i].texture)
	}
	r.blurred, r.used = nil, 0
	for _, t := range []*texture{&r.mask, &r.color, &r.grab, &r.backdrop[0], &r.backdrop[1], &r.blurTmp[0], &r.blurTmp[1]} {
		freeTarget(t)
	}
	free(&r.instBuf)
	r.instCap = 0
	r.b.Release()
	r.b.Classes = true // Release empties the builder
	r.diff.Release()
	r.held = false
	r.idle = true
	if r.dev.idled() {
		// Direct3D frees objects once the context lets go of them, which
		// an idle window would not have it do: ClearState unbinds them,
		// which each frame binds again, and Flush submits their release.
		ctxCall(r.ctx, ctxClearState)
		ctxCall(r.ctx, ctxFlush)
		r.dev.trim()
		return
	}
	ctxCall(r.ctx, ctxFlush)
}

// freeTarget frees a texture and its views, and forgets its size, so that
// the next frame makes it again.
func freeTarget(t *texture) {
	free(&t.rtv)
	free(&t.srv)
	free(&t.tex)
	*t = texture{}
}

// collected reports whether t is the texture of an RGBA image collected
// since, which no frame can draw again. Frames of video in planes have no
// source.
func (t *texture) collected() bool {
	return !t.bgra && t.chroma == nil && t.source.Value() == nil
}

// sweep frees the textures of images no frame drew for a while or
// collected since, and those of canvases gone, or transient and not drawn
// this frame.
func (r *Renderer) sweep() {
	for id, t := range r.images {
		if r.frame-t.lastFrame > 240 || t.collected() {
			freeTexture(t)
			delete(r.images, id)
		}
	}
	r.sweepShared(false)
	for id, t := range r.canvases {
		if c := t.canvas.Value(); c == nil || c.Transient && t.lastFrame != r.frame {
			freeCanvas(t)
			delete(r.canvases, id)
		}
	}
}

// meets reports whether sc meets one of areas.
func meets(sc gpu.Scissor, areas []gpu.Scissor) bool {
	for _, a := range areas {
		if !sc.Intersect(a).Empty() {
			return true
		}
	}
	return false
}
