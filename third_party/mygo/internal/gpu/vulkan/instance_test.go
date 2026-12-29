//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// toolkit is a surface of a toolkit with a Vulkan of its own, as GTK's,
// which sets it up as it lists the formats it shows.
type toolkit struct {
	// madeBefore tells that the process's instance was made before the
	// toolkit set up its own.
	asked, madeBefore bool
}

func (k *toolkit) DMABUFFormats() []platform.DMABUFFormat {
	k.asked = true
	k.madeBefore = instance.handle != 0
	return nil
}

func (k *toolkit) PresentDMABUF(platform.DMABUF, []image.Rectangle, func()) bool { return false }

// The process's Vulkan instance is made on the thread that prepares the
// device (a window's main thread, where GTK makes and uses its own), after
// the toolkit set up its own Vulkan, and stays when the device goes:
// NVIDIA's driver called NULL in GTK's realize while the instance was made
// on another goroutine (#2965). Prepare is once a process, so the test
// runs in one of its own.
func TestPrepareMakesTheInstanceFirst(t *testing.T) {
	if os.Getenv("MYGO_TEST_PREPARE") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestPrepareMakesTheInstanceFirst$", "-test.v")
		cmd.Env = append(os.Environ(), "MYGO_TEST_PREPARE=1")
		out, err := cmd.CombinedOutput()
		t.Logf("%s", out)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	if os.Getenv("MYGO_GPU") != "1" && !hasGPU() {
		t.Skip("no GPU")
	}
	k := &toolkit{}
	ready := make(chan struct{})
	if Prepare(k, func() { close(ready) }) {
		t.Fatal("the device was made before Prepare")
	}
	made := instance.handle
	if err := instance.err; err != nil {
		t.Skip(err)
	}
	if !k.asked || k.madeBefore {
		t.Fatalf("the toolkit set up its Vulkan: %v, after the instance was made: %v", k.asked, k.madeBefore)
	}
	if made == 0 {
		t.Fatal("Prepare returned before the instance was made")
	}
	<-ready
	d, err := acquireDevice(false)
	if err != nil {
		t.Skip(err)
	}
	if d.instance != made {
		t.Fatalf("the device's instance is %#x, not the one made first, %#x", d.instance, made)
	}
	d.release() // the last reference: it took over the one Prepare kept
	devices.Lock()
	gone := devices.current == nil
	devices.Unlock()
	if !gone {
		t.Fatal("the device stayed after its last release")
	}
	d, err = acquireDevice(false)
	if err != nil {
		t.Fatal(err)
	}
	defer d.release()
	if d.instance != made {
		t.Fatalf("the next device's instance is %#x, not %#x: the first was destroyed", d.instance, made)
	}
}

// TestWaylandInstanceActivatesMesaDeviceSelect checks that on a live
// Wayland session, enabling VK_KHR_surface + VK_KHR_wayland_surface lets
// Mesa's device-select layer query the Wayland compositor's default GPU
// (device_select_find_wayland_pci_default) instead of falling back to
// boot_vga (#4773).
func TestWaylandInstanceActivatesMesaDeviceSelect(t *testing.T) {
	if os.Getenv("MYGO_TEST_WAYLAND_SELECT") == "1" {
		if os.Getenv("MYGO_GPU") != "1" && !hasGPU() {
			t.Skip("no GPU")
		}
		if err := makeInstance("wayland"); err != nil {
			t.Skip(err)
		}
		d, err := acquireDevice(false)
		if err != nil {
			t.Skip(err)
		}
		d.release()
		return
	}
	sock := os.Getenv("WAYLAND_DISPLAY")
	if sock == "" {
		t.Skip("no WAYLAND_DISPLAY")
	}
	if !filepath.IsAbs(sock) {
		dir := os.Getenv("XDG_RUNTIME_DIR")
		if dir == "" {
			t.Skip("no XDG_RUNTIME_DIR")
		}
		sock = filepath.Join(dir, sock)
	}
	if fi, err := os.Stat(sock); err != nil || fi.Mode()&os.ModeSocket == 0 {
		t.Skip("WAYLAND_DISPLAY socket is not live")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestWaylandInstanceActivatesMesaDeviceSelect$", "-test.v")
	cmd.Env = append(os.Environ(), "MYGO_TEST_WAYLAND_SELECT=1", "MESA_VK_DEVICE_SELECT_DEBUG=1")
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "device-select:") {
		t.Skip("Mesa device-select layer not active")
	}
	if strings.Contains(s, "device_select_find_boot_vga") {
		t.Fatalf("Mesa device-select fell back to boot_vga instead of querying Wayland:\n%s", s)
	}
	if !strings.Contains(s, "device_select_find_wayland_pci_default") {
		t.Fatalf("Mesa device-select did not use Wayland default device selection:\n%s", s)
	}
}
