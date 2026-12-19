//go:build (amd64 || arm64 || loong64) && !android

package shader

import (
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/gpu/vulkan"
	"github.com/egoist/mygo/internal/scene"
)

// vulkanRender draws sc with Vulkan, skipping the test where there is no
// device.
func vulkanRender(t *testing.T, sc *scene.Scene) []byte {
	t.Helper()
	o, err := vulkan.NewOffscreen()
	if err != nil {
		t.Skip(err)
	}
	defer o.Release()
	t.Log(o.Info())
	pix, err := o.Render(sc)
	if err != nil {
		t.Fatal(err)
	}
	return pix
}

// TestVulkan checks that Vulkan draws a shader, its uniforms and its
// images, a bitmap and a canvas, as the CPU does.
func TestVulkan(t *testing.T) {
	sc := testScene(MustCompile(testSource))
	gputest.Compare(t, "ui-shader-vulkan", vulkanRender(t, sc), sc.Width*4, sc)
}

// TestVulkanBools checks that Vulkan reads bool uniforms as the CPU does.
func TestVulkanBools(t *testing.T) {
	sc := boolScene()
	gputest.Compare(t, "ui-shader-vulkan-bools", vulkanRender(t, sc), sc.Width*4, sc)
}

// TestVulkanDfdy checks that dfdy grows downward on Vulkan, in a canvas
// and in the frame.
func TestVulkanDfdy(t *testing.T) {
	sc := dfdyScene()
	checkDfdy(t, vulkanRender(t, sc), sc.Width*4)
}

// TestVulkanMasked checks that Vulkan fills mask glyphs with a shader, as
// text and paths, as the CPU does.
func TestVulkanMasked(t *testing.T) {
	sc := maskedScene(MustCompile(maskedSource))
	gputest.Compare(t, "ui-shader-vulkan-masked", vulkanRender(t, sc), sc.Width*4, sc)
}

// TestVulkanEffect checks that Vulkan draws an effect's shader from its
// content, as the CPU does.
func TestVulkanEffect(t *testing.T) {
	for name, sc := range effectScenes(MustCompile(effectSource)) {
		gputest.Compare(t, "ui-shader-vulkan-effect-"+name, vulkanRender(t, sc), sc.Width*4, sc)
	}
}

// TestVulkanBackdrop checks that Vulkan gives a shader its backdrop, as
// the CPU does.
func TestVulkanBackdrop(t *testing.T) {
	for name, sc := range backdropCases() {
		gputest.Compare(t, "ui-shader-vulkan-backdrop-"+name, vulkanRender(t, sc), sc.Width*4, sc)
	}
}

// TestVulkanInstances checks that Vulkan draws the quads of one draw
// (DrawInstances), each with its data and index, as the CPU does.
func TestVulkanInstances(t *testing.T) {
	sc := instancesScene(MustCompile(instancesSource))
	gputest.Compare(t, "ui-shader-vulkan-instances", vulkanRender(t, sc), sc.Width*4, sc)
}
