//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"log"
	"os"
	"path/filepath"
)

// GTK 4 draws windows with its GSK renderer: with Vulkan or OpenGL, which
// load the GPU's driver, where there is one. With a GPU, rendererEnv picks
// GSK's Vulkan renderer, which composites native UI's frames, DMA-BUFs the
// Vulkan renderer of package vulkan draws, without a copy, and turns GDK's
// OpenGL off: GDK would otherwise make an EGL display to list the
// DMA-BUFs it can show, loading Mesa's OpenGL driver (libgallium) beside
// Vulkan's. GTK falls back to Cairo where Vulkan cannot draw. It keeps the
// Vulkan loader from loading lavapipe, Mesa's Vulkan on the CPU, which
// loads LLVM, unless MYGO_GPU=1 asks for the CPU's device: a window would
// never draw with it beside the GPU's. Without a GPU, Mesa draws Vulkan
// and OpenGL on the CPU (lavapipe and llvmpipe), loading LLVM and
// redrawing whole windows with it, where GSK's Cairo renderer draws in
// memory what changed: rendererEnv picks Cairo then, and turns GDK's GL
// and Vulkan off, which X11 would otherwise still set up (and load the
// drivers for). Native UI draws on the CPU there, and hands GTK the
// pixels.

// rendererEnv returns the variables to set, before GTK starts. GTK draws
// with Vulkan where there is a GPU (gpu true), and without the GPU where
// there is none or MYGO_GPU=0 asks, unless the user chose GTK's renderer
// with GSK_RENDERER, GDK_DISABLE or GDK_DEBUG; the Vulkan loader leaves
// lavapipe out where there is a GPU, unless the user chose its drivers.
// GDK_DISABLE came with GTK 4.16; GDK_DEBUG says the same before.
func rendererEnv(getenv func(string) string, gpu bool, minor uint32) map[string]string {
	env := map[string]string{}
	onGPU := gpu && getenv("MYGO_GPU") != "0"
	if getenv("GSK_RENDERER") == "" && getenv("GDK_DISABLE") == "" && getenv("GDK_DEBUG") == "" {
		disable, debug := "gl,vulkan", "gl-disable,vulkan-disable"
		env["GSK_RENDERER"] = "cairo"
		if onGPU {
			env["GSK_RENDERER"] = "vulkan"
			disable, debug = "gl", "gl-disable"
		}
		if minor >= 16 {
			env["GDK_DISABLE"] = disable
		} else {
			env["GDK_DEBUG"] = debug
		}
	}
	if onGPU && getenv("MYGO_GPU") != "1" && getenv("VK_ICD_FILENAMES") == "" && getenv("VK_DRIVER_FILES") == "" &&
		getenv("VK_ADD_DRIVER_FILES") == "" && getenv("VK_LOADER_DRIVERS_SELECT") == "" && getenv("VK_LOADER_DRIVERS_DISABLE") == "" {
		env["VK_LOADER_DRIVERS_DISABLE"] = "*lvp*"
	}
	if len(env) == 0 {
		return nil
	}
	return env
}

// chooseRenderer sets rendererEnv's variables, saying when there is no GPU.
func chooseRenderer() {
	gpu := gpuDevice()
	env := rendererEnv(os.Getenv, gpu, gtkMinor)
	if env["GSK_RENDERER"] == "cairo" && !gpu {
		if _, err := os.Stat("/dev/dxg"); err == nil {
			log.Print("mygo: drawing without the GPU: Mesa draws on the CPU in WSL, unless GALLIUM_DRIVER=d3d12")
		}
	}
	for k, v := range env {
		os.Setenv(k, v)
	}
}

// gpuDevice reports whether the system has a device Vulkan or OpenGL could
// draw on: NVIDIA's, or a render node of a DRM driver with 3D. Mesa draws
// on the CPU, loading as much as a GPU's driver for nothing, on
// display-only drivers, as virtual machines and servers have, and on WSL's
// device unless GALLIUM_DRIVER=d3d12 gives it the GPU.
func gpuDevice() bool { return gpuDeviceIn("/", os.Getenv("GALLIUM_DRIVER")) }

// displayOnly are DRM drivers that only show what the CPU drew.
var displayOnly = map[string]bool{
	"simpledrm": true, "simple-framebuffer": true, "bochs": true, "bochs-drm": true, "cirrus": true,
	"cirrus-qemu": true, "vboxvideo": true, "hyperv_drm": true, "ast": true, "mgag200": true, "udl": true,
	"vkms": true,
}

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
