#version 450

// A stand-in for the Vulkan renderer's effect fragment shader, compiled to
// testdata/stub.spv by glslangValidator -V (go test -run TestStub
// -update rewrites it where glslangValidator is): spirv.Effect replaces the body
// of effect with a program's. Its inputs are as the GL renderer's; what
// matters is effect's signature and Effect, which are the renderer's.

layout(location = 0) in vec4 vPoint;
layout(location = 1) flat in vec4 vRect;
layout(location = 2) flat in vec4 vRadii;
layout(location = 3) flat in vec4 vInner;
layout(location = 4) flat in vec4 vColor;
layout(location = 5) flat in vec4 vColor2;
layout(location = 6) flat in vec4 vBorder;
layout(location = 7) flat in vec4 vGrad;
layout(location = 8) flat in vec4 vWidths;
layout(location = 9) flat in vec4 vParams;
layout(location = 10) flat in vec4 vTransform0;
layout(location = 11) flat in vec4 vTransform1;
layout(location = 12) flat in vec4 vTransform2;

layout(location = 0) out vec4 fragColor;

layout(set = 0, binding = 1) uniform sampler2D uBackdrop;

layout(push_constant) uniform Push {
	vec2 viewport;
	float wide;
} push;

// What an effect reads of its instance.
struct Effect {
	vec4 rect;
	vec4 radii;
	vec4 p0, p1, p2, p3, p4;
	vec4 area;
	float down;
	vec4 transform0, transform1, transform2;
};

vec3 backdropAt(ivec2 p, ivec2 size) { return texelFetch(uBackdrop, clamp(p, ivec2(0), size - 1), 0).rgb; }

float coverage(vec2 p, vec4 r) {
	vec2 d = max(r.xy - p, p - (r.xy + r.zw));
	return clamp(0.5 - max(d.x, d.y), 0.0, 1.0);
}

vec4 effect(vec2 p, Effect e) { return vec4(0.0); }

void main() {
	vec2 p = vPoint.xy;
	Effect e = Effect(vRect, abs(vRadii), vInner, vColor, vColor2, vBorder, vGrad, vWidths, vParams.z,
					  vTransform0, vTransform1, vTransform2);
	vec4 c = effect(p, e);
	if (vParams.x > 1.5) {
		c.rgb += backdropAt(ivec2(p), ivec2(e.area.zw)) * 0.0;
	}
	fragColor = c * coverage(p, vRect) * vParams.w;
}
