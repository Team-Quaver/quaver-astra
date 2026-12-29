//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestPickDeviceFollowsVulkanOrder checks that the renderer draws on the
// first GPU Vulkan lists, the one GTK's Vulkan renderer composites with,
// whatever its kind: on a laptop whose loader lists its NVIDIA GPU first,
// a frame drawn on the Intel one crosses GPUs, which crashed GTK (#2981).
func TestPickDeviceFollowsVulkanOrder(t *testing.T) {
	devices := func() []*candidate {
		return []*candidate{
			{index: 0, name: "llvmpipe (LLVM 19.1.7, 256 bits)", kind: physicalDeviceTypeCPU},
			{index: 1, name: "NVIDIA GeForce RTX 3060 Laptop GPU", kind: physicalDeviceTypeDiscrete},
			{index: 2, name: "Intel(R) Graphics (ADL GT2)", kind: physicalDeviceTypeIntegrated},
		}
	}
	for _, tc := range []struct {
		name     string
		cands    []*candidate
		pick     string
		software bool
		want     int // the index picked, or -1 for ErrNoGPU
	}{
		{name: "discrete listed first", cands: devices()[1:], want: 1},
		{name: "integrated listed first", cands: []*candidate{devices()[2], devices()[1]}, want: 2},
		{name: "a CPU listed first", cands: devices(), want: 1},
		{name: "a CPU listed first, with software", cands: devices(), software: true, want: 1},
		{name: "a CPU alone", cands: devices()[:1], want: -1},
		{name: "a CPU alone, with software", cands: devices()[:1], software: true, want: 0},
		{name: "the first unusable", cands: func() []*candidate {
			c := devices()[1:]
			c[0].usable = "no dynamic rendering"
			return c
		}(), want: 2},
		{name: "by name", cands: devices(), pick: "intel", want: 2},
		{name: "by index", cands: devices(), pick: "2", want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := pickDevice(tc.cands, tc.pick, tc.software)
			if tc.want < 0 {
				if !errors.Is(err, ErrNoGPU) {
					t.Fatalf("pickDevice = %v, %v; want ErrNoGPU", c, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.index != tc.want {
				t.Errorf("picked device %d (%s), want %d", c.index, c.name, tc.want)
			}
		})
	}
	if _, err := pickDevice(devices(), "radeon", false); err == nil || errors.Is(err, ErrNoGPU) {
		t.Errorf("pickDevice of a device none is named = %v, want an error naming MYGO_GPU_DEVICE", err)
	}
}

// TestPickDeviceMatchesToolkitModifier checks that when multiple GPUs are
// present and MYGO_GPU_DEVICE is unset, pickDevice prefers a GPU that
// shares a non-linear DMA-BUF modifier with the toolkit (breaking ties by
// Vulkan's order), while never letting a CPU device beat a real GPU.
func TestPickDeviceMatchesToolkitModifier(t *testing.T) {
	for _, tc := range []struct {
		name     string
		cands    []*candidate
		pick     string
		software bool
		want     int
	}{
		{
			name: "second GPU matches toolkit modifiers",
			cands: []*candidate{
				{index: 0, name: "AMD Radeon 680M", kind: physicalDeviceTypeIntegrated},
				{index: 1, name: "NVIDIA GeForce RTX 4060", kind: physicalDeviceTypeDiscrete, matchesToolkit: true},
			},
			want: 1,
		},
		{
			name: "first GPU matches toolkit modifiers",
			cands: []*candidate{
				{index: 0, name: "NVIDIA GeForce RTX 4060", kind: physicalDeviceTypeDiscrete, matchesToolkit: true},
				{index: 1, name: "AMD Radeon 680M", kind: physicalDeviceTypeIntegrated},
			},
			want: 0,
		},
		{
			name: "both GPUs match keeps Vulkan order",
			cands: []*candidate{
				{index: 0, name: "AMD Radeon 680M", kind: physicalDeviceTypeIntegrated, matchesToolkit: true},
				{index: 1, name: "AMD Radeon RX 7700S", kind: physicalDeviceTypeDiscrete, matchesToolkit: true},
			},
			want: 0,
		},
		{
			name: "neither GPU matches keeps Vulkan order",
			cands: []*candidate{
				{index: 0, name: "AMD Radeon 680M", kind: physicalDeviceTypeIntegrated},
				{index: 1, name: "NVIDIA GeForce RTX 4060", kind: physicalDeviceTypeDiscrete},
			},
			want: 0,
		},
		{
			name: "MYGO_GPU_DEVICE overrides modifier match",
			cands: []*candidate{
				{index: 0, name: "AMD Radeon 680M", kind: physicalDeviceTypeIntegrated},
				{index: 1, name: "NVIDIA GeForce RTX 4060", kind: physicalDeviceTypeDiscrete, matchesToolkit: true},
			},
			pick: "amd",
			want: 0,
		},
		{
			name: "CPU matching modifier never beats a real GPU",
			cands: []*candidate{
				{index: 0, name: "AMD Radeon 680M", kind: physicalDeviceTypeIntegrated},
				{index: 1, name: "llvmpipe", kind: physicalDeviceTypeCPU, matchesToolkit: true},
			},
			software: true,
			want:     0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := pickDevice(tc.cands, tc.pick, tc.software)
			if err != nil {
				t.Fatal(err)
			}
			if c.index != tc.want {
				t.Errorf("picked device %d (%s), want %d", c.index, c.name, tc.want)
			}
		})
	}
}

type backendPresenter struct{ backend string }

func (b backendPresenter) DMABUFFormats() []platform.DMABUFFormat { return nil }
func (b backendPresenter) PresentDMABUF(platform.DMABUF, []image.Rectangle, func()) bool {
	return false
}
func (b backendPresenter) DisplayBackend() string { return b.backend }

func TestSurfaceBackend(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	for _, tc := range []struct {
		name string
		p    platform.DMABUFPresenter
		env  map[string]string
		want string
	}{
		{
			name: "presenter reports wayland over GDK_BACKEND=x11",
			p:    backendPresenter{backend: "wayland"},
			env:  map[string]string{"GDK_BACKEND": "x11", "DISPLAY": ":0"},
			want: "wayland",
		},
		{
			name: "presenter reports x11 over WAYLAND_DISPLAY",
			p:    backendPresenter{backend: "x11"},
			env:  map[string]string{"WAYLAND_DISPLAY": "wayland-1", "DISPLAY": ":0"},
			want: "x11",
		},
		{
			name: "default prefers wayland when both set",
			env:  map[string]string{"WAYLAND_DISPLAY": "wayland-1", "DISPLAY": ":0"},
			want: "wayland",
		},
		{
			name: "WAYLAND_SOCKET counts as wayland",
			env:  map[string]string{"WAYLAND_SOCKET": "3"},
			want: "wayland",
		},
		{
			name: "GDK_BACKEND=x11 picks x11 on wayland",
			env:  map[string]string{"GDK_BACKEND": "x11", "WAYLAND_DISPLAY": "wayland-1", "DISPLAY": ":0"},
			want: "x11",
		},
		{
			name: "GDK_BACKEND=x11,wayland falls back to wayland without DISPLAY",
			env:  map[string]string{"GDK_BACKEND": "x11,wayland", "WAYLAND_DISPLAY": "wayland-1"},
			want: "wayland",
		},
		{
			name: "GDK_BACKEND=* prefers wayland then x11",
			env:  map[string]string{"GDK_BACKEND": "*", "DISPLAY": ":0"},
			want: "x11",
		},
		{
			name: "pure x11",
			env:  map[string]string{"DISPLAY": ":0"},
			want: "x11",
		},
		{
			name: "headless",
			env:  map[string]string{},
			want: "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := surfaceBackend(tc.p, env(tc.env)); got != tc.want {
				t.Errorf("surfaceBackend = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestInstanceExtensions(t *testing.T) {
	all := map[string]bool{
		"VK_KHR_surface":         true,
		"VK_KHR_wayland_surface": true,
		"VK_KHR_xlib_surface":    true,
	}
	for _, tc := range []struct {
		name    string
		avail   map[string]bool
		backend string
		want    []string
	}{
		{
			name:    "wayland",
			avail:   all,
			backend: "wayland",
			want:    []string{"VK_KHR_surface", "VK_KHR_wayland_surface"},
		},
		{
			name:    "x11",
			avail:   all,
			backend: "x11",
			want:    []string{"VK_KHR_surface", "VK_KHR_xlib_surface"},
		},
		{
			name:    "missing VK_KHR_surface",
			avail:   map[string]bool{"VK_KHR_wayland_surface": true},
			backend: "wayland",
			want:    nil,
		},
		{
			name:    "missing platform surface extension",
			avail:   map[string]bool{"VK_KHR_surface": true, "VK_KHR_xlib_surface": true},
			backend: "wayland",
			want:    nil,
		},
		{
			name:    "headless",
			avail:   all,
			backend: "",
			want:    nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := instanceExtensions(tc.avail, tc.backend); !slices.Equal(got, tc.want) {
				t.Errorf("instanceExtensions = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNonLinearModifiers(t *testing.T) {
	const (
		nvidiaMod = uint64(0x0300000000000010)
		amdMod    = uint64(0x020000001046bb04)
	)
	got := nonLinearModifiers([]platform.DMABUFFormat{
		{Fourcc: fourccARGB8888, Modifier: 0},
		{Fourcc: fourccARGB8888, Modifier: modifierInvalid},
		{Fourcc: fourccARGB8888, Modifier: nvidiaMod},
		{Fourcc: fourccXRGB8888, Modifier: amdMod},
		{Fourcc: fourccABGR16161616F, Modifier: 0x0300000000000011},
	})
	if len(got) != 2 || !got[nvidiaMod] || !got[amdMod] {
		t.Errorf("nonLinearModifiers = %v, want only nvidiaMod and amdMod", got)
	}
	if empty := nonLinearModifiers([]platform.DMABUFFormat{{Fourcc: fourccARGB8888, Modifier: 0}}); len(empty) != 0 {
		t.Errorf("nonLinearModifiers(linear only) = %v, want empty", empty)
	}
}
