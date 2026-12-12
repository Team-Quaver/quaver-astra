#version 450

// The vertex shader of the tests that draw with testdata/stub.spv on the
// GPU (package vktest): a triangle over the whole target, whose effect
// fills it, with the parameters of the push constants.

layout(push_constant) uniform Push {
	vec4 viewport; // the target's width and height, then Effect.down
	vec4 rect, p0, p1, p2, p3, p4;
} push;

layout(location = 0) out vec4 vPoint;
layout(location = 1) flat out vec4 vRect;
layout(location = 2) flat out vec4 vRadii;
layout(location = 3) flat out vec4 vInner;
layout(location = 4) flat out vec4 vColor;
layout(location = 5) flat out vec4 vColor2;
layout(location = 6) flat out vec4 vBorder;
layout(location = 7) flat out vec4 vGrad;
layout(location = 8) flat out vec4 vWidths;
layout(location = 9) flat out vec4 vParams;
layout(location = 10) flat out vec4 vTransform0;
layout(location = 11) flat out vec4 vTransform1;
layout(location = 12) flat out vec4 vTransform2;

void main() {
	vec2 q = vec2((gl_VertexIndex << 1) & 2, gl_VertexIndex & 2);
	gl_Position = vec4(q * 2.0 - 1.0, 0.0, 1.0);
	vPoint = vec4(q * push.viewport.xy, 0.0, 0.0);
	vRect = push.rect;
	vRadii = vec4(0.0);
	vInner = push.p0;
	vColor = push.p1;
	vColor2 = push.p2;
	vBorder = push.p3;
	vGrad = push.p4;
	vWidths = vec4(0.0);
	vParams = vec4(0.0, 0.0, push.viewport.z, 1.0);
	vTransform0 = vec4(1.0, 0.0, 0.0, 0.0);
	vTransform1 = vec4(0.0, 1.0, 0.0, 0.0);
	vTransform2 = vec4(0.0);
}
