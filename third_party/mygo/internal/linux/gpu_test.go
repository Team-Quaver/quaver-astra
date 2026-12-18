//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGPUDevice(t *testing.T) {
	system := func(t *testing.T, devices []string, drivers map[string]string) string {
		root := t.TempDir()
		for _, d := range devices {
			p := filepath.Join(root, "dev", d)
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, nil, 0o644)
		}
		for node, driver := range drivers {
			dev := filepath.Join(root, "sys", "class", "drm", node, "device")
			os.MkdirAll(dev, 0o755)
			if err := os.Symlink(filepath.Join("..", "..", "bus", "pci", "drivers", driver), filepath.Join(dev, "driver")); err != nil {
				t.Fatal(err)
			}
		}
		return root
	}
	for _, c := range []struct {
		name    string
		devices []string
		drivers map[string]string
		gallium string
		want    bool
	}{
		{"nothing", nil, nil, "", false},
		{"Intel", []string{"dri/renderD128"}, map[string]string{"renderD128": "i915"}, "", true},
		{"AMD and simpledrm", nil, map[string]string{"renderD128": "simpledrm", "renderD129": "amdgpu"}, "", true},
		{"a virtual machine", []string{"dri/card0"}, map[string]string{"renderD128": "bochs-drm"}, "", false},
		{"NVIDIA", []string{"nvidia0"}, nil, "", true},
		{"WSL", []string{"dxg"}, nil, "", false},
		{"WSL with d3d12", []string{"dxg"}, nil, "d3d12", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := gpuDeviceIn(system(t, c.devices, c.drivers), c.gallium); got != c.want {
				t.Errorf("gpuDevice = %v, want %v", got, c.want)
			}
		})
	}
}

func TestRendererEnv(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	for _, c := range []struct {
		name  string
		vars  map[string]string
		gpu   bool
		minor uint32
		want  map[string]string
	}{
		{"a GPU", nil, true, 16, map[string]string{"GSK_RENDERER": "vulkan", "GDK_DISABLE": "gl", "VK_LOADER_DRIVERS_DISABLE": "*lvp*"}},
		{"a GPU, GTK 4.14", nil, true, 14, map[string]string{"GSK_RENDERER": "vulkan", "GDK_DEBUG": "gl-disable", "VK_LOADER_DRIVERS_DISABLE": "*lvp*"}},
		{"a GPU, MYGO_GPU=1", map[string]string{"MYGO_GPU": "1"}, true, 16, map[string]string{"GSK_RENDERER": "vulkan", "GDK_DISABLE": "gl"}},
		{"a GPU, the user's drivers", map[string]string{"VK_DRIVER_FILES": "/x.json"}, true, 16, map[string]string{"GSK_RENDERER": "vulkan", "GDK_DISABLE": "gl"}},
		{"a GPU, the user's renderer", map[string]string{"GSK_RENDERER": "ngl"}, true, 16, map[string]string{"VK_LOADER_DRIVERS_DISABLE": "*lvp*"}},
		{"no GPU", nil, false, 16, map[string]string{"GSK_RENDERER": "cairo", "GDK_DISABLE": "gl,vulkan"}},
		{"no GPU, GTK 4.14", nil, false, 14, map[string]string{"GSK_RENDERER": "cairo", "GDK_DEBUG": "gl-disable,vulkan-disable"}},
		{"MYGO_GPU=0", map[string]string{"MYGO_GPU": "0"}, true, 18, map[string]string{"GSK_RENDERER": "cairo", "GDK_DISABLE": "gl,vulkan"}},
		{"no GPU, MYGO_GPU=1", map[string]string{"MYGO_GPU": "1"}, false, 18, map[string]string{"GSK_RENDERER": "cairo", "GDK_DISABLE": "gl,vulkan"}},
		{"the user's renderer", map[string]string{"GSK_RENDERER": "ngl"}, false, 18, nil},
		{"the user's GDK_DISABLE", map[string]string{"GDK_DISABLE": "vulkan"}, false, 18, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := rendererEnv(env(c.vars), c.gpu, c.minor)
			if len(got) != len(c.want) {
				t.Fatalf("rendererEnv = %v, want %v", got, c.want)
			}
			for k, v := range c.want {
				if got[k] != v {
					t.Errorf("rendererEnv = %v, want %v", got, c.want)
				}
			}
		})
	}
}
