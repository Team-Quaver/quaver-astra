//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// The renderers of a process share one Vulkan instance, physical device,
// logical device and queue, as Direct3D's renderers share a device
// (d3d11/shared.go): a device costs the driver tens of megabytes. So do
// what never changes once made: the shader modules, the sampler, the
// layouts, the general pipelines and the pipeline cache; each renderer
// keeps its command buffers, its memory and its images. Submitting to the
// queue takes the device's lock, as renderers of other threads (Frames)
// submit too; everything else Vulkan synchronizes itself, or belongs to
// one renderer. The device goes with its last renderer; the instance stays
// (makeInstance).
//
// Vulkan draws on the GPU only: unless MYGO_GPU=1, a system with no GPU
// device (gpuDeviceIn, as internal/linux's OpenGL probe finds) does not
// load the Vulkan loader at all, so that Mesa's lavapipe, which draws on
// the CPU, slower than MyGo's own CPU renderer, and costs as much memory
// as a driver, never loads; and a device Vulkan says is a CPU is refused.
// MYGO_GPU_DEVICE picks a device among several, by its index in Vulkan's
// order or by a part of its name; otherwise the first GPU in Vulkan's
// order, the one GTK composites with (pickDevice).

// ErrNoGPU is the error of renderers made where Vulkan has no device on a
// GPU: surfaces draw in memory then, on the CPU.
var ErrNoGPU = errors.New("vulkan: no GPU")

// device is the device renderers share, with what they draw with that
// never changes.
type device struct {
	refs int

	instance uintptr
	inst     instanceFuncs
	phys     uintptr
	dev      uintptr
	vk       deviceFuncs
	queue    uintptr
	family   uint32
	// queueMu serializes the submissions to the queue.
	queueMu sync.Mutex

	name     string
	software bool // a CPU, as lavapipe
	dual     bool // dual-source blending
	// dmabuf tells that the device exports images as DMA-BUFs with DRM
	// format modifiers.
	dmabuf bool
	// nv12 are the DRM format modifiers of frames of video in DMA-BUFs
	// that the device imports, found once asked for (video.go).
	nv12      []uint64
	nv12Once  sync.Once
	semaphore bool // VK_KHR_external_semaphore_fd
	// syncFile tells that semaphores export and import sync files, with
	// which a window's DMA-BUFs carry the GPU's fences (syncfile.go).
	syncFile bool
	// foreign tells that images go to the toolkit through
	// VK_QUEUE_FAMILY_FOREIGN_EXT, rather than VK_QUEUE_FAMILY_EXTERNAL.
	foreign bool
	// demote tells that shaders may demote invocations to helpers
	// (SPV_EXT_demote_to_helper_invocation), which those of package
	// ui/shader discard with where they can (Demote).
	demote   bool
	mem      physicalDeviceMemoryProperties
	align    uint64 // of the offsets into buffers the shaders read
	atom     uint64 // nonCoherentAtomSize
	maxImage int
	uuid     [16]byte

	sampler                     uintptr
	setLayouts                  [3]uintptr
	passSetLayout               uintptr
	layout, passLayout          uintptr
	vs, fs, passVS, down, blur  uintptr
	cache                       uintptr
	cacheLoaded, cacheSaveDirty bool

	// mu guards the pipelines below, made as first used, and the cache
	// file's writes.
	mu        sync.Mutex
	pipelines map[pipeKey]uintptr
	passPipes map[passKey]uintptr
	warmer    warmer
}

// devices holds the device new renderers share, nil before the first and
// after the last renderer released it.
var devices struct {
	sync.Mutex
	current *device
	// kept holds a reference to current that Demote kept, which the next
	// renderer takes over.
	kept *device
}

// acquireDevice returns the device new renderers share, which the caller
// releases with release; with software, a device drawing on the CPU will
// do, where there is none on a GPU (plugins/render, when asked for the
// GPU whatever it is).
func acquireDevice(software bool) (*device, error) {
	return acquireDeviceFor(software, "", nil)
}

// acquireDeviceFor is acquireDevice with the window's display backend
// ("wayland", "x11", or "") and the toolkit's offered DMA-BUF formats,
// used when creating the shared instance and choosing among multiple GPUs.
func acquireDeviceFor(software bool, backend string, formats []platform.DMABUFFormat) (*device, error) {
	devices.Lock()
	defer devices.Unlock()
	software = software || os.Getenv("MYGO_GPU") == "1"
	if d := devices.current; d != nil && (!d.software || software) {
		if devices.kept == d {
			devices.kept = nil // its reference is the caller's now
		} else {
			d.refs++
		}
		return d, nil
	} else if d != nil {
		// The current device draws on the CPU, which this renderer may
		// not: Vulkan has none on a GPU, as the current one's choice found.
		return nil, ErrNoGPU
	}
	if !software && !hasGPU() {
		return nil, ErrNoGPU
	}
	d, err := makeDevice(software, backend, formats)
	if err != nil {
		return nil, err
	}
	d.refs = 1
	devices.current = d
	return d, nil
}

// Demote reports whether the device the renderers draw with demotes
// fragment shader invocations to helpers (SPV_EXT_demote_to_helper_invocation,
// core in Vulkan 1.3), which the SPIR-V of a shader of package ui/shader
// may then use where it discards: false where there is no device, or it
// has none. It makes the device, the first time, as a renderer would.
func Demote() bool {
	d, err := acquireDevice(false)
	if err != nil {
		return false
	}
	defer d.keep()
	return d.demote
}

// keep releases d as release does, but keeps the device made for a
// while, as a renderer is likely to take it soon after.
func (d *device) keep() {
	devices.Lock()
	if d.refs > 1 || devices.kept != nil {
		devices.Unlock()
		d.release()
		return
	}
	devices.kept = d // the reference stays, dropped by the next acquire
	devices.Unlock()
}

// release lets go of the device, freeing it with its last renderer.
func (d *device) release() {
	devices.Lock()
	defer devices.Unlock()
	if d.refs--; d.refs > 0 {
		return
	}
	if devices.current == d {
		devices.current = nil
	}
	d.destroy()
}

// hasGPU reports whether the system has a device Vulkan could draw on
// (gpuDeviceIn).
func hasGPU() bool { return gpuDeviceIn("/", os.Getenv("GALLIUM_DRIVER")) }

// displayOnly are DRM drivers that only show what the CPU drew.
var displayOnly = map[string]bool{
	"simpledrm": true, "simple-framebuffer": true, "bochs": true, "bochs-drm": true, "cirrus": true,
	"cirrus-qemu": true, "vboxvideo": true, "hyperv_drm": true, "ast": true, "mgag200": true, "udl": true,
	"vkms": true,
}

// gpuDeviceIn reports whether the system under root has a device Vulkan
// could draw on: NVIDIA's, or a render node of a DRM driver with 3D, or
// WSL's GPU when GALLIUM_DRIVER=d3d12 (Mesa's Dozen) has it draw there.
// It is internal/linux's probe of OpenGL's devices.
func gpuDeviceIn(root, gallium string) bool {
	if m, _ := filepath.Glob(filepath.Join(root, "dev", "nvidia*")); len(m) > 0 {
		return true
	}
	nodes, _ := filepath.Glob(filepath.Join(root, "sys", "class", "drm", "renderD*"))
	for _, node := range nodes {
		driver, err := os.Readlink(filepath.Join(node, "device", "driver"))
		if err != nil || !displayOnly[filepath.Base(driver)] {
			return true // a GPU's, or one to probe
		}
	}
	if _, err := os.Stat(filepath.Join(root, "dev", "dxg")); err == nil {
		return gallium == "d3d12"
	}
	return false
}

// candidate is a physical device a renderer could draw with.
type candidate struct {
	phys           uintptr
	index          int
	name           string
	kind           uint32
	api            uint32
	family         uint32
	exts           map[string]bool
	dual           bool
	dynamic        bool // dynamic rendering, in Vulkan 1.3 or by extension
	demote         bool // demoting to helper invocations
	matchesToolkit bool // shares a non-linear DMA-BUF modifier with the toolkit
	props          physicalDeviceProperties
	usable         string // why not, when not empty
	core13         bool
	dmabufExts     []string
}

// makeDevice makes a shared device for acquireDevice; tests replace it.
var makeDevice = newDevice

func newDevice(software bool, backend string, formats []platform.DMABUFFormat) (*device, error) {
	if err := load(); err != nil {
		return nil, err
	}
	d := &device{pipelines: map[pipeKey]uintptr{}, passPipes: map[passKey]uintptr{}}
	if err := d.init(software, backend, formats); err != nil {
		d.destroy()
		return nil, err
	}
	return d, nil
}

// The process has one Vulkan instance, made with its first device and
// kept until it exits: devices come and go, the instance stays. GTK's
// Vulkan renderer has an instance of its own in the process, and NVIDIA's
// driver keeps process-wide state its instances set up and tear down
// (the libwayland entry points of its Wayland WSI): an instance made on
// another thread while GTK realized a window on the main thread had GTK
// call a NULL pointer (#2965), and destroying an instance breaks the WSI
// of the others there. So the instance is made on the thread that first
// asks for a device, which is the main thread for windows (Prepare, New),
// where GTK makes and uses its own; Prepare has GTK make its own first.
// The instance costs the driver little: the device is what is heavy.
var instance struct {
	once   sync.Once
	handle uintptr
	funcs  instanceFuncs
	api    uint32 // the version devices are made for
	err    error
}

// makeInstance makes the process's Vulkan instance, the first time, on the
// calling thread, and reports why it could not. backend names the display
// backend GTK opened ("wayland", "x11", or ""); when empty it is inferred
// from the environment.
func makeInstance(backend string) error {
	instance.once.Do(func() {
		if instance.err = load(); instance.err != nil {
			return
		}
		if backend == "" {
			backend = surfaceBackend(nil, os.Getenv)
		}
		instance.handle, instance.api, instance.err = createInstance(&instance.funcs, backend)
	})
	return instance.err
}

// surfaceBackend returns the windowing system GTK uses ("wayland" or
// "x11"), or "" when headless. Where p reports GTK's actual display
// backend it wins; otherwise GDK_BACKEND and the display environment
// variables are read in GDK's order.
func surfaceBackend(p platform.DMABUFPresenter, getenv func(string) string) string {
	if db, ok := p.(interface{ DisplayBackend() string }); ok {
		if b := db.DisplayBackend(); b != "" {
			return b
		}
	}
	hasWayland := getenv("WAYLAND_DISPLAY") != "" || getenv("WAYLAND_SOCKET") != ""
	hasX11 := getenv("DISPLAY") != ""
	backends := getenv("GDK_BACKEND")
	if backends == "" {
		backends = "wayland,x11"
	}
	for b := range strings.SplitSeq(backends, ",") {
		switch strings.TrimSpace(b) {
		case "wayland":
			if hasWayland {
				return "wayland"
			}
		case "x11":
			if hasX11 {
				return "x11"
			}
		case "*":
			if hasWayland {
				return "wayland"
			}
			if hasX11 {
				return "x11"
			}
		}
	}
	return ""
}

// availableInstanceExtensions returns the instance extensions the Vulkan
// loader and its implicit layers advertise.
func availableInstanceExtensions() map[string]bool {
	var n uint32
	if int32(call(loader.enumerateInstanceExts, 0, uintptr(unsafe.Pointer(&n)), 0)) < 0 || n == 0 {
		return nil
	}
	exts := make([]extensionProperties, n)
	if int32(call(loader.enumerateInstanceExts, 0, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&exts[0])))) < 0 {
		return nil
	}
	avail := make(map[string]bool, n)
	for _, e := range exts[:n] {
		avail[gostr(e.name[:])] = true
	}
	return avail
}

// instanceExtensions returns the window-system instance extensions to
// enable so Mesa's device-select layer orders GPUs the same way as GTK's
// Vulkan instance (gdk_display_create_vulkan_instance enables
// VK_KHR_surface plus VK_KHR_wayland_surface on Wayland or
// VK_KHR_xlib_surface on X11). Without VK_KHR_wayland_surface, Mesa skips
// querying the Wayland compositor's main device and falls back to
// boot_vga, which picks the wrong GPU on hybrid laptops whose compositor
// runs on the discrete GPU (#4773).
func instanceExtensions(available map[string]bool, backend string) []string {
	if !available["VK_KHR_surface"] {
		return nil
	}
	var wsi string
	switch backend {
	case "wayland":
		wsi = "VK_KHR_wayland_surface"
	case "x11":
		wsi = "VK_KHR_xlib_surface"
	default:
		return nil
	}
	if !available[wsi] {
		return nil
	}
	return []string{"VK_KHR_surface", wsi}
}

// createInstance makes a Vulkan instance, loading its functions into f,
// and returns it with the API version devices are made for.
func createInstance(f *instanceFuncs, backend string) (uintptr, uint32, error) {
	if loader.enumerateInstanceVer == 0 {
		return 0, 0, errors.New("vulkan: the loader has Vulkan 1.0 alone")
	}
	var v uint32
	call(loader.enumerateInstanceVer, uintptr(unsafe.Pointer(&v)))
	if v < apiVersion11 {
		return 0, 0, errors.New("vulkan: the loader has Vulkan 1.0 alone")
	}
	api := min(v&^0xFFF, apiVersion13)
	app := applicationInfo{sType: stApplicationInfo, engineName: cstr("MyGo"), apiVersion: api}
	ci := instanceCreateInfo{sType: stInstanceCreateInfo, app: &app}
	exts := instanceExtensions(availableInstanceExtensions(), backend)
	names := make([]unsafe.Pointer, len(exts))
	for i, e := range exts {
		names[i] = unsafe.Pointer(cstr(e))
	}
	if len(names) > 0 {
		ci.extCount = uint32(len(names))
		ci.exts = unsafe.Pointer(&names[0])
	}
	var handle uintptr
	if err := check("vkCreateInstance", call(loader.createInstance, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&handle)))); err != nil {
		return 0, 0, err
	}
	if err := f.load(handle); err != nil {
		return 0, 0, err
	}
	return handle, api, nil
}

// init makes the device of d, on the process's instance, which destroy
// frees, made or not.
func (d *device) init(software bool, backend string, formats []platform.DMABUFFormat) error {
	if err := makeInstance(backend); err != nil {
		return err
	}
	d.instance, d.inst = instance.handle, instance.funcs
	c, err := d.choose(software, instance.api, formats)
	if err != nil {
		return err
	}
	if err := d.create(c); err != nil {
		return err
	}
	return d.setup()
}

// nonLinearModifiers returns the non-linear, non-invalid DRM format
// modifiers offered by the toolkit for 8-bit color frames (AR24/XR24).
// GPUs of different vendors share only linear (0), so a shared non-linear
// modifier identifies a GPU that shares tiled buffers with the toolkit.
func nonLinearModifiers(formats []platform.DMABUFFormat) map[uint64]bool {
	var mods map[uint64]bool
	for _, f := range formats {
		if f.Fourcc != fourccARGB8888 && f.Fourcc != fourccXRGB8888 {
			continue
		}
		if f.Modifier == 0 || f.Modifier == modifierInvalid {
			continue
		}
		if mods == nil {
			mods = map[uint64]bool{}
		}
		mods[f.Modifier] = true
	}
	return mods
}

// choose picks the physical device to draw with.
func (d *device) choose(software bool, api uint32, toolkitFormats []platform.DMABUFFormat) (*candidate, error) {
	var n uint32
	call(d.inst.enumeratePhysicalDevices, d.instance, uintptr(unsafe.Pointer(&n)), 0)
	if n == 0 {
		return nil, ErrNoGPU
	}
	phys := make([]uintptr, n)
	if err := check("vkEnumeratePhysicalDevices", call(d.inst.enumeratePhysicalDevices, d.instance, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&phys[0])))); err != nil {
		return nil, err
	}
	var cands []*candidate
	for i, p := range phys[:n] {
		cands = append(cands, d.examine(i, p, api))
	}
	pick := os.Getenv("MYGO_GPU_DEVICE")
	if pick == "" {
		if toolkitMods := nonLinearModifiers(toolkitFormats); len(toolkitMods) > 0 {
			usableGPUs := 0
			for _, c := range cands {
				if c.usable == "" && c.kind != physicalDeviceTypeCPU {
					usableGPUs++
				}
			}
			if usableGPUs > 1 && d.inst.getPhysicalDeviceFormatProperties2 != 0 && d.inst.getPhysicalDeviceImageFormatProperties2 != 0 {
				const usage = imageUsageColor | imageUsageSampled
				for _, c := range cands {
					if c.usable != "" || c.kind == physicalDeviceTypeCPU || len(c.dmabufExts) == 0 {
						continue
					}
					for _, m := range physModifiers(&d.inst, c.phys, formatB8G8R8A8Unorm, usage) {
						if toolkitMods[m.mod] {
							c.matchesToolkit = true
							break
						}
					}
				}
			}
		}
	}
	return pickDevice(cands, pick, software)
}

// pickDevice picks the device to draw with among cands, in Vulkan's
// order, with pick the device MYGO_GPU_DEVICE asks for: its index or a
// part of its name. It takes the first GPU that can draw, preferring one
// that shares a non-linear DMA-BUF modifier with the toolkit when more
// than one GPU is present, so that the toolkit composites frames drawn on
// its own GPU. A frame drawn on another GPU would cross between the two
// in every frame GTK composites, in the one format GPUs of different
// vendors share (linear), which NVIDIA's driver fails to import from an
// Intel GPU (#2981) and Hyprland rejects for offload on NVIDIA (#4773).
// Enabling the display backend's surface instance extension has Mesa's
// device-select layer put the compositor's GPU first in both GTK's and
// MyGo's lists; matching non-linear modifiers guards against cases where
// the layer is disabled or GTK composites on GL instead of Vulkan. A
// device drawing on the CPU (lavapipe) is taken only with software, and
// only where there is no GPU.
func pickDevice(cands []*candidate, pick string, software bool) (*candidate, error) {
	var best *candidate
	var why []string
	for _, c := range cands {
		if pick != "" {
			if i, err := strconv.Atoi(pick); err == nil {
				if i != c.index {
					continue
				}
			} else if !strings.Contains(strings.ToLower(c.name), strings.ToLower(pick)) {
				continue
			}
		}
		if c.usable == "" && c.kind == physicalDeviceTypeCPU && !software {
			c.usable = "draws on the CPU"
		}
		if c.usable != "" {
			why = append(why, c.name+": "+c.usable)
			continue
		}
		if best == nil ||
			best.kind == physicalDeviceTypeCPU && c.kind != physicalDeviceTypeCPU ||
			pick == "" && c.kind != physicalDeviceTypeCPU && c.matchesToolkit && !best.matchesToolkit {
			best = c
		}
	}
	if best == nil {
		if len(why) == 0 && pick != "" {
			return nil, fmt.Errorf("vulkan: no device %q (MYGO_GPU_DEVICE)", pick)
		}
		return nil, fmt.Errorf("%w (%s)", ErrNoGPU, strings.Join(why, "; "))
	}
	return best, nil
}

// examine finds what a physical device has, and whether it can draw.
func (d *device) examine(index int, phys uintptr, api uint32) *candidate {
	c := &candidate{phys: phys, index: index, exts: map[string]bool{}}
	call(d.inst.getPhysicalDeviceProperties, phys, uintptr(unsafe.Pointer(&c.props)))
	c.api = min(c.props.u32(propsAPIVersion)&^0xFFF, api)
	c.kind = c.props.u32(propsDeviceType)
	c.name = gostr(c.props.bytes(propsDeviceName, 256))
	if c.api < apiVersion11 {
		c.usable = "Vulkan 1.0 alone"
		return c
	}
	c.core13 = c.api >= apiVersion13
	var n uint32
	call(d.inst.enumerateDeviceExtensionProperties, phys, 0, uintptr(unsafe.Pointer(&n)), 0)
	if n > 0 {
		exts := make([]extensionProperties, n)
		call(d.inst.enumerateDeviceExtensionProperties, phys, 0, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&exts[0])))
		for _, e := range exts[:n] {
			c.exts[gostr(e.name[:])] = true
		}
	}
	dyn := dynamicRenderingFeatures{sType: stDynamicRenderingFeatures}
	demote := demoteFeatures{sType: stDemoteFeatures}
	f := physicalDeviceFeatures2{sType: stPhysicalDeviceFeatures2}
	if c.core13 || c.exts["VK_KHR_dynamic_rendering"] {
		f.next = unsafe.Pointer(&dyn)
		if c.core13 || c.exts["VK_EXT_shader_demote_to_helper_invocation"] {
			dyn.next = unsafe.Pointer(&demote)
		}
	}
	call(d.inst.getPhysicalDeviceFeatures2, phys, uintptr(unsafe.Pointer(&f)))
	const dualSrcBlend = 7
	c.dual = f.features[dualSrcBlend] != 0
	c.dynamic = dyn.dynamicRendering != 0
	c.demote = demote.demote != 0
	if !c.dynamic {
		c.usable = "no dynamic rendering"
		return c
	}
	call(d.inst.getPhysicalDeviceQueueFamilyProperties, phys, uintptr(unsafe.Pointer(&n)), 0)
	fams := make([]queueFamilyProperties, n)
	if n > 0 {
		call(d.inst.getPhysicalDeviceQueueFamilyProperties, phys, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&fams[0])))
	}
	c.usable = "no graphics queue"
	for i, fam := range fams[:n] {
		if fam.flags&queueGraphics != 0 && fam.count > 0 {
			c.family, c.usable = uint32(i), ""
			break
		}
	}
	dmabuf := []string{"VK_KHR_external_memory_fd", "VK_EXT_external_memory_dma_buf", "VK_EXT_image_drm_format_modifier"}
	if c.api < 1<<22|2<<12 {
		dmabuf = append(dmabuf, "VK_KHR_image_format_list")
	}
	c.dmabufExts = dmabuf
	for _, e := range dmabuf {
		if !c.exts[e] {
			c.dmabufExts = nil
		}
	}
	return c
}

// create makes the logical device of c.
func (d *device) create(c *candidate) error {
	d.phys, d.family, d.name = c.phys, c.family, c.name
	d.software = c.kind == physicalDeviceTypeCPU
	d.dual = c.dual && os.Getenv("MYGO_VULKAN_DUAL") != "0"
	copy(d.uuid[:], c.props.bytes(propsPipelineCacheUUID, 16))
	d.align = max(c.props.u64(limitMinStorageAlign), c.props.u64(limitMinUniformAlign), 256)
	d.atom = max(c.props.u64(limitNonCoherentAtomSize), 1)
	d.maxImage = int(c.props.u32(limitMaxImageDimension2D))
	call(d.inst.getPhysicalDeviceMemoryProperties, c.phys, uintptr(unsafe.Pointer(&d.mem)))

	var exts []string
	if !c.core13 {
		exts = append(exts, "VK_KHR_dynamic_rendering")
		if c.api < 1<<22|2<<12 {
			exts = append(exts, "VK_KHR_depth_stencil_resolve", "VK_KHR_create_renderpass2", "VK_KHR_maintenance2", "VK_KHR_multiview")
		}
	}
	exts = append(exts, c.dmabufExts...)
	if c.demote && !c.core13 {
		exts = append(exts, "VK_EXT_shader_demote_to_helper_invocation")
	}
	if len(c.dmabufExts) > 0 && c.exts["VK_KHR_external_semaphore_fd"] {
		exts = append(exts, "VK_KHR_external_semaphore_fd")
		d.semaphore = true
	}
	if len(c.dmabufExts) > 0 && c.exts["VK_EXT_queue_family_foreign"] {
		exts = append(exts, "VK_EXT_queue_family_foreign")
		d.foreign = true
	}
	names := make([]unsafe.Pointer, len(exts))
	for i, e := range exts {
		names[i] = unsafe.Pointer(cstr(e))
	}
	prio := float32(1)
	q := deviceQueueCreateInfo{sType: stDeviceQueueCreateInfo, family: c.family, count: 1, priorities: &prio}
	dyn := dynamicRenderingFeatures{sType: stDynamicRenderingFeatures, dynamicRendering: 1}
	demote := demoteFeatures{sType: stDemoteFeatures, demote: 1}
	if c.demote {
		dyn.next = unsafe.Pointer(&demote)
		d.demote = true
	}
	f := physicalDeviceFeatures2{sType: stPhysicalDeviceFeatures2, next: unsafe.Pointer(&dyn)}
	if d.dual {
		f.features[7] = 1
	}
	ci := deviceCreateInfo{sType: stDeviceCreateInfo, next: unsafe.Pointer(&f), queueCount: 1, queues: &q, extCount: uint32(len(exts))}
	if len(names) > 0 {
		ci.exts = unsafe.Pointer(&names[0])
	}
	if err := check("vkCreateDevice", call(d.inst.createDevice, c.phys, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&d.dev)))); err != nil {
		return err
	}
	if err := d.vk.load(d.inst.getDeviceProcAddr, d.dev, c.core13); err != nil {
		return err
	}
	d.dmabuf = len(c.dmabufExts) > 0 && d.vk.getMemoryFd != 0 && d.vk.getImageDrmFormatModifierProperties != 0
	d.syncFile = d.dmabuf && d.semaphore && d.syncFiles(c.phys)
	call(d.vk.getDeviceQueue, d.dev, uintptr(d.family), 0, uintptr(unsafe.Pointer(&d.queue)))
	return nil
}

// setup makes what renderers share: the sampler, the layouts, the shader
// modules and the pipeline cache.
func (d *device) setup() error {
	sci := samplerCreateInfo{sType: stSamplerCreateInfo, magFilter: filterLinear, minFilter: filterLinear,
		addressU: samplerAddressClampToEdge, addressV: samplerAddressClampToEdge, addrW: samplerAddressClampToEdge, maxLod: 0.25}
	if err := check("vkCreateSampler", call(d.vk.createSampler, d.dev, uintptr(unsafe.Pointer(&sci)), 0, uintptr(unsafe.Pointer(&d.sampler)))); err != nil {
		return err
	}
	samp := unsafe.Pointer(&d.sampler)
	const vf = shaderStageVertex | shaderStageFragment
	sets := [3][]descriptorSetLayoutBinding{
		// The scene's: instances, the mask and color atlases, the
		// backdrop of effects, the stops of gradients.
		{
			{binding: 0, descriptorType: descriptorStorageBuffer, count: 1, stages: vf},
			{binding: 1, descriptorType: descriptorCombinedImageSampler, count: 1, stages: shaderStageFragment, immutableSamplers: samp},
			{binding: 2, descriptorType: descriptorCombinedImageSampler, count: 1, stages: shaderStageFragment, immutableSamplers: samp},
			{binding: 3, descriptorType: descriptorCombinedImageSampler, count: 1, stages: shaderStageFragment, immutableSamplers: samp},
			{binding: 4, descriptorType: descriptorStorageBuffer, count: 1, stages: shaderStageFragment},
		},
		// A shader's (package ui/shader): its uniforms and images.
		{
			{binding: 0, descriptorType: descriptorUniformBuffer, count: 1, stages: shaderStageFragment},
			{binding: 1, descriptorType: descriptorCombinedImageSampler, count: 1, stages: shaderStageFragment, immutableSamplers: samp},
			{binding: 2, descriptorType: descriptorCombinedImageSampler, count: 1, stages: shaderStageFragment, immutableSamplers: samp},
			{binding: 3, descriptorType: descriptorCombinedImageSampler, count: 1, stages: shaderStageFragment, immutableSamplers: samp},
			{binding: 4, descriptorType: descriptorCombinedImageSampler, count: 1, stages: shaderStageFragment, immutableSamplers: samp},
		},
		// The batch's: its image, the chroma of a frame of video, the
		// clip mask.
		{
			{binding: 0, descriptorType: descriptorCombinedImageSampler, count: 1, stages: shaderStageFragment, immutableSamplers: samp},
			{binding: 1, descriptorType: descriptorCombinedImageSampler, count: 1, stages: shaderStageFragment, immutableSamplers: samp},
			{binding: 2, descriptorType: descriptorCombinedImageSampler, count: 1, stages: shaderStageFragment, immutableSamplers: samp},
		},
	}
	for i, b := range sets {
		ci := descriptorSetLayoutCreateInfo{sType: stDescriptorSetLayoutCreateInfo, bindingCount: uint32(len(b)), bindings: unsafe.Pointer(&b[0])}
		if err := check("vkCreateDescriptorSetLayout", call(d.vk.createDescriptorSetLayout, d.dev, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&d.setLayouts[i])))); err != nil {
			return err
		}
	}
	pass := []descriptorSetLayoutBinding{{binding: 0, descriptorType: descriptorCombinedImageSampler, count: 1, stages: shaderStageFragment, immutableSamplers: samp}}
	pci := descriptorSetLayoutCreateInfo{sType: stDescriptorSetLayoutCreateInfo, bindingCount: 1, bindings: unsafe.Pointer(&pass[0])}
	if err := check("vkCreateDescriptorSetLayout", call(d.vk.createDescriptorSetLayout, d.dev, uintptr(unsafe.Pointer(&pci)), 0, uintptr(unsafe.Pointer(&d.passSetLayout)))); err != nil {
		return err
	}
	pcr := pushConstantRange{stages: vf, size: 16}
	lci := pipelineLayoutCreateInfo{sType: stPipelineLayoutCreateInfo, setCount: 3, sets: unsafe.Pointer(&d.setLayouts[0]), rangeCount: 1, ranges: unsafe.Pointer(&pcr)}
	if err := check("vkCreatePipelineLayout", call(d.vk.createPipelineLayout, d.dev, uintptr(unsafe.Pointer(&lci)), 0, uintptr(unsafe.Pointer(&d.layout)))); err != nil {
		return err
	}
	ppcr := pushConstantRange{stages: shaderStageFragment, size: 48}
	plci := pipelineLayoutCreateInfo{sType: stPipelineLayoutCreateInfo, setCount: 1, sets: unsafe.Pointer(&d.passSetLayout), rangeCount: 1, ranges: unsafe.Pointer(&ppcr)}
	if err := check("vkCreatePipelineLayout", call(d.vk.createPipelineLayout, d.dev, uintptr(unsafe.Pointer(&plci)), 0, uintptr(unsafe.Pointer(&d.passLayout)))); err != nil {
		return err
	}
	fs := words(fragmentSPIRV)
	if d.dual {
		fs = patch(fs, words(fragmentDualDelta))
	}
	for _, m := range []struct {
		dst  *uintptr
		code []uint32
	}{{&d.vs, words(vertexSPIRV)}, {&d.fs, fs}, {&d.passVS, words(passVertexSPIRV)}, {&d.down, words(downSPIRV)}, {&d.blur, words(blurSPIRV)}} {
		var err error
		if *m.dst, err = d.shaderModule(m.code); err != nil {
			return err
		}
	}
	d.loadCache()
	return nil
}

// shaderModule makes a shader module of SPIR-V's words.
func (d *device) shaderModule(code []uint32) (uintptr, error) {
	if len(code) == 0 {
		return 0, errors.New("vulkan: no SPIR-V")
	}
	ci := shaderModuleCreateInfo{sType: stShaderModuleCreateInfo, codeSize: uintptr(len(code) * 4), code: unsafe.Pointer(&code[0])}
	var m uintptr
	return m, check("vkCreateShaderModule", call(d.vk.createShaderModule, d.dev, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&m))))
}

// cachePath is the file the pipeline cache of the device is kept in,
// between runs: drivers then make the pipelines from it at once, rather
// than compile them again.
func (d *device) cachePath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "mygo", "vulkan", hex.EncodeToString(d.uuid[:])+".bin")
}

// loadCache makes the pipeline cache, with what the file of the device
// holds, which the driver checks is its own.
func (d *device) loadCache() {
	var data []byte
	if p := d.cachePath(); p != "" && os.Getenv("MYGO_VULKAN_CACHE") != "0" {
		data, _ = os.ReadFile(p)
	}
	ci := pipelineCacheCreateInfo{sType: stPipelineCacheCreateInfo}
	if len(data) > 0 {
		ci.dataSize, ci.data = uintptr(len(data)), unsafe.Pointer(&data[0])
	}
	if check("vkCreatePipelineCache", call(d.vk.createPipelineCache, d.dev, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&d.cache)))) != nil && len(data) > 0 {
		// The driver refused it: an empty one.
		ci.dataSize, ci.data = 0, nil
		call(d.vk.createPipelineCache, d.dev, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&d.cache)))
	}
	d.cacheLoaded = len(data) > 0
}

// saveCache writes the pipeline cache into its file, if pipelines were
// made since it was read or written. The worker making pipelines calls
// it as it runs out of work, and the device as it goes. It holds d.mu
// only while it takes the cache's data, not while it writes the file:
// the main thread looks pipelines up under it.
func (d *device) saveCache() {
	data, p := d.cacheData()
	if data == nil {
		return
	}
	if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, data) {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	// Written whole, then renamed over the old one: another process
	// reading it never finds half of it.
	tmp, err := os.CreateTemp(filepath.Dir(p), ".cache-*")
	if err != nil {
		return
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), p)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
}

// cacheData returns the data of the pipeline cache and the file to save
// it into, nil where there is nothing to save.
func (d *device) cacheData() ([]byte, string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cache == 0 || !d.cacheSaveDirty || os.Getenv("MYGO_VULKAN_CACHE") == "0" {
		return nil, ""
	}
	d.cacheSaveDirty = false
	p := d.cachePath()
	if p == "" {
		return nil, ""
	}
	var n uintptr
	if call(d.vk.getPipelineCacheData, d.dev, d.cache, uintptr(unsafe.Pointer(&n)), 0) != vkSuccess || n == 0 {
		return nil, ""
	}
	data := make([]byte, n)
	if int32(call(d.vk.getPipelineCacheData, d.dev, d.cache, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&data[0])))) < 0 {
		return nil, ""
	}
	return data[:n], p
}

// submit submits command buffer cb to the queue, signaling fence once the
// GPU finished it; unless 0, cb waits on the semaphore wait before it
// starts, and the semaphore signal is signaled with fence.
func (d *device) submit(cb, fence, wait, signal uintptr) error {
	si := submitInfo{sType: stSubmitInfo, cbCount: 1, cbs: unsafe.Pointer(&cb)}
	stage := uint32(pipelineStageAllCommands)
	if wait != 0 {
		si.waitCount, si.waitSemaphores, si.waitStages = 1, unsafe.Pointer(&wait), unsafe.Pointer(&stage)
	}
	if signal != 0 {
		si.signalCount, si.signalSemaphores = 1, unsafe.Pointer(&signal)
	}
	d.queueMu.Lock()
	r := call(d.vk.queueSubmit, d.queue, 1, uintptr(unsafe.Pointer(&si)), fence)
	d.queueMu.Unlock()
	return check("vkQueueSubmit", r)
}

// waitIdle waits for the queue to finish all it was given.
func (d *device) waitIdle() {
	d.queueMu.Lock()
	call(d.vk.queueWaitIdle, d.queue)
	d.queueMu.Unlock()
}

// destroy frees the device and what it holds.
func (d *device) destroy() {
	d.stopWarmer()
	if d.dev != 0 {
		call(d.vk.deviceWaitIdle, d.dev)
		d.cacheSaveDirty = d.cacheSaveDirty || !d.cacheLoaded
		d.saveCache()
		for _, p := range d.pipelines {
			if p != 0 {
				call(d.vk.destroyPipeline, d.dev, p, 0)
			}
		}
		for _, p := range d.passPipes {
			call(d.vk.destroyPipeline, d.dev, p, 0)
		}
		for _, m := range []uintptr{d.vs, d.fs, d.passVS, d.down, d.blur} {
			if m != 0 {
				call(d.vk.destroyShaderModule, d.dev, m, 0)
			}
		}
		if d.cache != 0 {
			call(d.vk.destroyPipelineCache, d.dev, d.cache, 0)
		}
		for _, l := range []uintptr{d.layout, d.passLayout} {
			if l != 0 {
				call(d.vk.destroyPipelineLayout, d.dev, l, 0)
			}
		}
		for _, l := range append(d.setLayouts[:], d.passSetLayout) {
			if l != 0 {
				call(d.vk.destroyDescriptorSetLayout, d.dev, l, 0)
			}
		}
		if d.sampler != 0 {
			call(d.vk.destroySampler, d.dev, d.sampler, 0)
		}
		call(d.vk.destroyDevice, d.dev, 0)
		d.dev = 0
	}
	d.instance = 0 // the process's, which stays (makeInstance)
}

// memoryType returns the index of a memory type among bits that has the
// properties want, preferring one with prefer too, or -1.
func (d *device) memoryType(bits, want, prefer uint32) int {
	found := -1
	for i := range d.mem.typeCount {
		f := d.mem.types[i].flags
		if bits&(1<<i) == 0 || f&want != want {
			continue
		}
		if f&prefer == prefer {
			return int(i)
		}
		if found < 0 {
			found = int(i)
		}
	}
	return found
}
