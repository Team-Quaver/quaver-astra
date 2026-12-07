// The head and the tail of an effect's fragment shader (scene.Effect):
// after shader.glsl with EFFECT defined, the head declares what an effect
// reads, the effect's source follows, then the tail, after the line
// "// effect", draws its instances with it. Effects blend premultiplied
// colors over the target, never with a second color: an effect's fragment
// shader is the same whether the device blends two sources or not.
//
// The Effect struct and the helpers are gl's (internal/gpu/gl/effect.glsl),
// so that an effect's GLSL compiles for both renderers, and the shaders of
// package ui/shader, which splice their code into ShaderEffectStub, find
// what they read where they read it with OpenGL.

layout(set = 0, binding = 3) uniform sampler2D uBackdrop;

layout(location = 0) out vec4 fragColor;

// What an effect reads of its instance.
struct Effect {
	vec4 rect;	// x, y, width, height in pixels
	vec4 radii; // top-left, top-right, bottom-right, bottom-left, circular
	vec4 p0, p1, p2, p3, p4;
	vec4 area;	// where the backdrop's area starts in the frame, and its size in texels
	float down; // the size of the squares the backdrop averages
	vec4 transform0, transform1, transform2;
};

vec2 framePoint(Effect e, vec2 q) {
	vec3 h = vec3(dot(e.transform0.xyz, vec3(q, 1.0)), dot(e.transform1.xyz, vec3(q, 1.0)),
				  dot(vec3(e.transform2.xy, 1.0 - 2.0 * e.transform2.z), vec3(q, 1.0)));
	return h.xy / h.z;
}

vec3 backdropAt(ivec2 p, ivec2 size) { return texelFetch(uBackdrop, clamp(p, ivec2(0), size - 1), 0).rgb; }

// sampleBackdrop returns the backdrop at q, in the frame's pixels,
// premultiplied, filtered bilinearly from its texels as
// scene.BackdropImage.Sample does.
vec3 sampleBackdrop(Effect e, vec2 q) {
	q = framePoint(e, q);
	vec2 u = (q - e.area.xy) / e.down - 0.5;
	vec2 f = floor(u);
	vec2 w = u - f;
	ivec2 p = ivec2(f);
	ivec2 size = ivec2(e.area.zw);
	vec3 top = backdropAt(p, size) * (1.0 - w.x) + backdropAt(p + ivec2(1, 0), size) * w.x;
	vec3 bot = backdropAt(p + ivec2(0, 1), size) * (1.0 - w.x) + backdropAt(p + ivec2(1, 1), size) * w.x;
	return top * (1.0 - w.y) + bot * w.y;
}

// effect

void main() {
	Inst i = insts[vInst];
	gDx = dFdx(vP);
	gDy = dFdy(vP);
	gP = i.transform0.w < 0.5 ? gl_FragCoord.xy : vP;
	Frame fr = frameOf(i);
	vec2 p = gP;
	// The shape's corners are continuous where its radii are negative,
	// which the effect takes as circular.
	Effect e = Effect(i.rect, abs(i.radii), i.inner, i.color, i.color2, i.border, i.grad, i.uv, i.params.z, i.transform0,
					  i.transform1, i.transform2);
	// The effect is called once, out of the branches, so that the
	// compiler inlines it once.
	vec4 c = effect(p, e);
	if (kGlyph && i.params.y > 0.5) {
		// A mask glyph a shader fills (scene.EffectOp.Glyphs), as the
		// renderer's own shader draws one, its paint the shader's color.
		float glyphCov = i.transform0.w > 0.5 ? localCoverage(p, i.rect, vec4(0.0), 1.0, fr) : 1.0;
		fragColor = c * (textCoverage(sampleLocal(uMask, vTex, i.uv, i.transform0.w).r, unpremul(c), i.inner.x, i.inner.y, i.radii) *
						 glyphCov * clipCoverage(i) * i.params.w);
	} else {
		fragColor = c * (localCoverage(p, i.rect, i.radii, i.transform0.w, fr) * clipCoverage(i) * i.params.w);
	}
}
