# glass

Liquid Glass for [MyGo](https://github.com/egoist/mygo) apps of native UI,
as macOS 26 and later draw it, on every platform: a material that what is
under an element shows through, frosted and bent along its edges.

```go
import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

ui.Row().Style(s.Padding(8, 16), s.Radius(22)).Material(glass.Glass{}).Children(func() {
	ui.Text("On glass")
})
```

A glass whose looks follow signals takes `MaterialFunc`, which paints the
element again, and lays out nothing, as they change:

```go
ui.Box().Style(pane).MaterialFunc(func() ui.Material { return glass.Glass{Tint: tint.Get()} })
```

On macOS 26 and later, `glass.Glass{Native: true}` draws a toolbar over a
`ui.WebView` with the system's `NSGlassEffectView`, which samples the page;
elsewhere it falls back to the shader. With Reduce Transparency, the
materials draw opaque surfaces.

`glass.ScrollEdge` is macOS's scroll edge effect, which content scrolling
under a bar fades (soft) or frosts (hard) under, and `glass.Blur` blurs
what is under an element without the glass, evenly or, with a mask,
progressively:

```go
top := s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0))
ui.Box().Style(top, s.Height(74)).Material(glass.ScrollEdge{})
ui.Box().Style(top, s.Height(88)).
	Material(glass.Blur{Radius: 6, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 180}})
```

An element that takes no input lets the pointer through to what is under
it. See [the documentation](../../docs/plugins/glass.md), and
`examples/liquid-glass`.

The glass and the blur, which a hard scroll edge draws with, are effects
of MyGo's renderers (`scene.Effect`): their shaders in Metal Shading
Language, HLSL and GLSL (`glass.metal`, `glass.hlsl`, `glass.glsl`, and
`blur.*`), and their twins for the CPU renderer (`pixels.go`, `blur.go`),
which must draw the same pixels; the tests compare each GPU's drawing
with the CPU's.
`go generate` compiles the shaders ahead of time where it can: the Metal
library on macOS, with Xcode (`shaders_darwin.go`), the Direct3D
bytecode on Windows (`shaders_windows.go`), and the SPIR-V of the Vulkan
renderer on Linux, from the GLSL, with glslangValidator
(`shaders_linux.go`). Metal's and Direct3D's renderers compile the source
when the code compiled ahead of time is older than it or than their own
part of the shader; Vulkan's compiles none, and draws the glass on the CPU
then.

Set `Interactive: true` to animate the press scale and the hover rim.
Finger and pen presses also add a soft light at the press point, and lift
a small glass as a whole, fading over half a second after release as the
light spreads; mouse presses grow the glass without them. With Reduce Transparency, the light is omitted.
