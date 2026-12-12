// The one shader of the Vulkan renderer, in Vulkan GLSL 4.50, as
// shader.metal is the Metal one and shader.hlsl the Direct3D one: every
// scene op is an instanced quad, and the fragment shader computes the
// coverage of rounded rectangles, borders, gradients, stripes and shadows
// from signed distances, as the CPU renderer (internal/raster) does.
// Colors are straight (not premultiplied) and blending happens in sRGB
// space, as in browsers, with a second color for the source's alpha of
// each channel, which subpixel glyphs need (DUAL; without dual-source
// blending they take the mean of their subpixels). Frames' rows go down,
// as Vulkan's framebuffers do: nothing is flipped.
//
// go generate compiles it ahead of time into shaders_gen.go, after a
// version line: with VERTEX defined, the vertex shader; with FRAGMENT
// (and DUAL), the fragment shader; with PASS_VERTEX, DOWN and BLUR, the
// passes computing the backdrops of effects. The fragment shaders of
// effects (scene.Effect) take the start of its fragment part, with EFFECT
// defined, before effect.glsl.
//
// Descriptor set 0 is the scene's: its instances (binding 0), the mask
// and color atlases (1, 2), the backdrop of effects (3) and the stops of
// its gradients (4). Set 1 is a shader's of package ui/shader (its
// uniforms and images, see effect.glsl), and set 2 the batch's: its image
// (0), the chroma of a frame of video (1) and the clip mask (2). The push
// constants hold the frame's width and height, and 1 in z when its target
// keeps colors outside the sRGB gamut (extended sRGB, float16).

// One instance per op, as internal/gpu builds them.
struct Inst {
	vec4 rect;	  // x, y, width, height in pixels
	vec4 radii;	  // top-left, top-right, bottom-right, bottom-left
	vec4 inner;	  // radii of the border's inner edge, of the box casting a shadow, or of an inner shadow's hole
	vec4 color;
	vec4 color2;  // gradient end
	vec4 border;  // border color
	vec4 grad;	  // gradient start and end points, or stripes
	vec4 uv;	  // texture rectangle, normalized, border widths, the box casting a shadow, or an inner shadow's hole
	vec4 clip;	  // the innermost clip rectangle
	vec4 clipRadii;
	vec4 params;				 // kind, dashed or grayscale, sigma or paint, opacity
	vec4 transform0, transform1; // local-to-frame rows, AA and clip-mask flags
	vec4 transform2;			 // the projective row's g and h, and 1 where its constant is -1
};

#if defined(VERTEX) || defined(FRAGMENT) || defined(EFFECT)

layout(std430, set = 0, binding = 0) readonly buffer Insts { Inst insts[]; };

layout(push_constant) uniform Globals { vec4 globals; };

#endif

#ifdef VERTEX

layout(location = 0) out vec2 vP;
// The frame point times its projective divisor, and the divisor: they
// interpolate in perspective to what divides into the frame point.
layout(location = 1) out vec3 vWorld;
layout(location = 2) out vec2 vTex;
layout(location = 3) flat out uint vInst;

// frameH returns the frame point of local p, in homogeneous coordinates.
vec3 frameH(Inst i, vec2 p) {
	return vec3(dot(i.transform0.xyz, vec3(p, 1.0)), dot(i.transform1.xyz, vec3(p, 1.0)),
				dot(vec3(i.transform2.xy, 1.0 - 2.0 * i.transform2.z), vec3(p, 1.0)));
}

void main() {
	// gl_InstanceIndex counts from the batch's first instance.
	uint iid = uint(gl_InstanceIndex);
	Inst i = insts[iid];
	uint vid = uint(gl_VertexIndex);
	vec2 corner = vec2(float(vid & 1u), float(vid >> 1u));
	vec4 r = i.rect;
	float kind = i.params.x;
	if (kind < 0.5 || kind > 5.5) { // fills and effects
		r = vec4(r.xy - 1.0, r.zw + 2.0);
	} else if (kind < 1.5) {
		float e = 3.0 * i.params.z + 1.0;
		r = vec4(r.xy - e, r.zw + 2.0 * e);
	}
	vec3 h = frameH(i, r.xy + corner * r.zw);
	if (i.transform0.w > 0.5 && h.z > 0.0) {
		// A pixel's reach at this corner, by the map's Jacobian there.
		vec2 s = h.xy / h.z;
		float a = (i.transform0.x - s.x * i.transform2.x) / h.z, c = (i.transform0.y - s.x * i.transform2.y) / h.z;
		float b = (i.transform1.x - s.y * i.transform2.x) / h.z, d = (i.transform1.y - s.y * i.transform2.y) / h.z;
		vec2 e = vec2(abs(d) + abs(c), abs(b) + abs(a)) / abs(a * d - b * c);
		r = vec4(r.xy - e, r.zw + 2.0 * e);
	}
	vec2 p = r.xy + corner * r.zw;
	h = frameH(i, p);
	// Vulkan's clip space has y going down, as the frame's.
	gl_Position = vec4(h.xy / globals.xy * 2.0 - h.z, 0.0, h.z);
	vP = p;
	vWorld = h;
	vTex = i.uv.xy + (p - i.rect.xy) / i.rect.zw * (i.uv.zw - i.uv.xy);
	vInst = iid;
}

#endif

#if defined(FRAGMENT) || defined(EFFECT)

// Specialization constants specialize the fragment shader for the
// instances a batch holds (gpu.Class), so that the code of paths it never
// takes, and the registers they would need, are not in its pipeline: the
// general shader holds them all, and a plain fill, most of what a window
// draws, runs several times faster without them. Left as they are (effect
// pipelines), they are true: the general shader. IDs 0 to 7 belong to the
// renderer.
layout(constant_id = 0) const bool kTransformed = true; // instances under a transform
layout(constant_id = 1) const bool kContinuous = true;	// continuous corners
layout(constant_id = 2) const bool kPlain = true;		// plain fills: solid, no border
layout(constant_id = 3) const bool kFill = true;		// other fills: gradients, borders, stripes
layout(constant_id = 4) const bool kShadow = true;		// shadows
layout(constant_id = 5) const bool kGlyph = true;		// mask glyphs
layout(constant_id = 6) const bool kSubpixel = true;	// subpixel glyphs
layout(constant_id = 7) const bool kImage = true;		// images and color glyphs
// kGeneral: the shader takes more than the plain fill's path.
const bool kGeneral = kTransformed || kFill || kShadow || kGlyph || kSubpixel || kImage;

layout(location = 0) in vec2 vP;
layout(location = 1) in vec3 vWorld;
layout(location = 2) in vec2 vTex;
layout(location = 3) flat in uint vInst;

layout(set = 0, binding = 1) uniform sampler2D uMask;
layout(set = 0, binding = 2) uniform sampler2D uColor;
layout(set = 2, binding = 2) uniform sampler2D uClipMask;

// gDx and gDy are the derivatives of vP, which main takes where every
// fragment of the quad takes them: inside the branches of an instance's
// kind, derivatives are undefined. gP is the fragment's point of its
// instance: where nothing transforms it, the pixel's center exactly, as
// interpolating drifts by a little, which shows where coverage should be
// whole.
vec2 gDx, gDy, gP;

float sdRoundRect(vec2 p, vec4 rect, vec4 radii) {
	vec2 h = rect.zw * 0.5;
	vec2 q = p - rect.xy - h;
	float r = q.x < 0.0 ? (q.y < 0.0 ? radii.x : radii.w) : (q.y < 0.0 ? radii.y : radii.z);
	vec2 a = abs(q) - h + r;
	return length(max(a, vec2(0.0))) + min(max(a.x, a.y), 0.0) - r;
}

float coverage(float d) { return clamp(0.5 - d, 0.0, 1.0); }

// Continuous corners are Core Animation's, as internal/raster/corner.go
// explains: a corner of radius r whose curve leaves the edges e from it,
// blended toward a quarter circle by cx along its horizontal edge and cy
// along its vertical one, its curve's box ending at eff as clamped.
const float contExtent = 1.528665;

struct ContCorner {
	float r, e, eff, cx, cy;
};

// contCorner returns the corner of radius r of a rectangle w×h sharing
// its horizontal edge with a corner of radius rh, its vertical one with
// one of radius rv.
ContCorner contCorner(float r, float rh, float rv, float w, float h) {
	ContCorner c;
	c.r = r;
	c.e = contExtent * r;
	c.cx = clamp((contExtent - w / max(r + rh, 1e-6)) / (contExtent - 1.0), 0.0, 1.0);
	c.cy = clamp((contExtent - h / max(r + rv, 1e-6)) / (contExtent - 1.0), 0.0, 1.0);
	c.eff = c.e + (r - c.e) * max(c.cx, c.cy);
	return c;
}

// contDist returns the corner's value at the point u inside its vertical
// edge and v inside its horizontal one: about the signed distance to its
// edge near it.
float contDist(ContCorner c, float u, float v) {
	vec2 a = max(vec2(0.0), 1.0 - vec2(u, v) / c.e);
	float l = length(a);
	float hi = max(a.x, a.y);
	float rho = hi > 0.0 ? min(min(a.x, a.y) / hi, 1.0) : 0.0;
	float p = (((-0.926054 * rho + 3.15601) * rho - 3.64122) * rho + 1.26803) * rho + 0.268531;
	float f1 = l + 1.0 - 1.0 / (1.0 - rho * rho * min(l, 1.0) * p);
	float f2 = length(max(vec2(0.0), a * contExtent - (contExtent - 1.0))) * 0.654166 + 0.345834;
	float s = a.y > a.x ? 1.0 : -1.0;
	float w = clamp(0.5 - s + s * rho, 0.0, 1.0);
	float fx = f1 + (f2 - f1) * c.cx, fy = f1 + (f2 - f1) * c.cy;
	return min(max(c.eff - u, c.eff - v), 0.0) + c.e * (fx + (fy - fx) * w - 1.0);
}

// contInset returns how far inside its vertical edge the corner's edge is
// v inside its horizontal one, which lies between the quarter circles of
// radius r and e, by regula falsi (Illinois).
float contInset(ContCorner c, float v) {
	if (v >= c.e || c.r <= 0.0) {
		return 0.0;
	}
	float lo = v < c.r ? c.r - sqrt(v * (2.0 * c.r - v)) : 0.0;
	float hi = c.e - sqrt(v * (2.0 * c.e - v));
	float dlo = contDist(c, lo, v), dhi = contDist(c, hi, v);
	if (dlo <= 0.0) {
		return lo;
	}
	if (dhi >= 0.0) {
		return hi;
	}
	int side = 0;
	for (int n = 0; n < 5; n++) {
		float m = (lo * dhi - hi * dlo) / (dhi - dlo);
		float dm = contDist(c, m, v);
		if (dm > 0.0) {
			lo = m;
			dlo = dm;
			if (side == 1) {
				dhi *= 0.5;
			}
			side = 1;
		} else {
			hi = m;
			dhi = dm;
			if (side == -1) {
				dlo *= 0.5;
			}
			side = -1;
		}
	}
	return (lo * dhi - hi * dlo) / (dhi - dlo);
}

// areaCoverage returns the area of the pixel at p inside the rectangle,
// near square corners: exact for lines thinner than a pixel too.
float areaCoverage(vec2 p, vec4 rect) {
	vec2 c = clamp(min(rect.xy + rect.zw, p + 0.5) - max(rect.xy, p - 0.5), 0.0, 1.0);
	return c.x * c.y;
}

// contValue returns the value of a rectangle with continuous corners c at
// p, the largest of its corners' and its signed distance, and whether a
// corner's curve reaches p.
float contValue(vec2 p, vec4 rect, ContCorner c[4], out bool curved) {
	vec4 d = vec4(p - rect.xy, rect.xy + rect.zw - p); // left, top, right, bottom
	vec4 u = d.xzzx, v = d.yyww;
	float value = max(max(-d.x, -d.y), max(-d.z, -d.w));
	curved = false;
	for (int i = 0; i < 4; i++) {
		if (c[i].r > 0.0 && u[i] < c[i].e && v[i] < c[i].e) {
			value = max(value, contDist(c[i], u[i], v[i]));
			curved = true;
		}
	}
	return value;
}

// contCoverage is rectCoverage with continuous corners of radii r: away
// from their curves, the area of the pixel inside the rectangle; near
// them, the value over the sum of its derivatives, as Core Animation
// antialiases.
float contCoverage(vec2 p, vec4 rect, vec4 r) {
	ContCorner c[4] = ContCorner[4](contCorner(r.x, r.y, r.w, rect.z, rect.w), contCorner(r.y, r.x, r.z, rect.z, rect.w),
									contCorner(r.z, r.w, r.y, rect.z, rect.w), contCorner(r.w, r.z, r.x, rect.z, rect.w));
	bool curved, ignored;
	float d = contValue(p, rect, c, curved);
	if (!curved) {
		return areaCoverage(p, rect);
	}
	if (abs(d) > 2.0) {
		return d < 0.0 ? 1.0 : 0.0;
	}
	const float h = 1.0 / 16.0;
	float dx = contValue(p + vec2(h, 0.0), rect, c, ignored);
	float dy = contValue(p + vec2(0.0, h), rect, c, ignored);
	return clamp(0.5 - d * h / max(abs(dx - d) + abs(dy - d), 1e-6), 0.0, 1.0);
}

// rectCoverage returns how much of the pixel at p a rounded rectangle
// covers: by the distance to its edge near rounded corners, and exactly,
// the area of the pixel inside it, near square ones. Negative radii are
// continuous corners.
float rectCoverage(vec2 p, vec4 rect, vec4 radii) {
	if (kContinuous && any(lessThan(radii, vec4(0.0)))) {
		return contCoverage(p, rect, -radii);
	}
	vec2 q = p - rect.xy - rect.zw * 0.5;
	float r = q.x < 0.0 ? (q.y < 0.0 ? radii.x : radii.w) : (q.y < 0.0 ? radii.y : radii.z);
	if (r > 0.0) {
		return coverage(sdRoundRect(p, rect, radii));
	}
	return areaCoverage(p, rect);
}

// Coverage is integrated in device space, matching the CPU compositor.
float localValue(vec2 p, vec4 rect, vec4 r) {
	if (!kContinuous || !any(lessThan(r, vec4(0.0))))
		return sdRoundRect(p, rect, r);
	r = abs(r);
	ContCorner c[4] = ContCorner[4](contCorner(r.x, r.y, r.w, rect.z, rect.w), contCorner(r.y, r.x, r.z, rect.z, rect.w),
									contCorner(r.z, r.w, r.y, rect.z, rect.w), contCorner(r.w, r.z, r.x, rect.z, rect.w));
	bool curved;
	return contValue(p, rect, c, curved);
}

// Frame is where a fragment is in the frame, s, and, when its instance's
// map is projective (persp), the columns of the map back, up to a factor.
struct Frame {
	vec2 s;
	vec3 c0, c1, c2;
	bool persp;
};
Frame frameOf(Inst i) {
	Frame f;
	if (!kTransformed || i.transform0.w < 0.5) {
		// Not transformed: the frame point is the pixel's center, and
		// nothing reads the map back.
		f.s = gl_FragCoord.xy;
		f.c0 = f.c1 = f.c2 = vec3(0.0);
		f.persp = false;
		return f;
	}
	f.persp = any(notEqual(i.transform2.xy, vec2(0.0)));
	// In perspective, the pixel's center, as interpolating drifts.
	f.s = f.persp ? gl_FragCoord.xy : vWorld.xy / vWorld.z;
	vec3 r0 = i.transform0.xyz, r1 = i.transform1.xyz, r2 = vec3(i.transform2.xy, 1.0 - 2.0 * i.transform2.z);
	f.c0 = cross(r1, r2);
	f.c1 = cross(r2, r0);
	f.c2 = cross(r0, r1);
	return f;
}
// localOf returns the point of the instance that shows at the frame's s.
vec2 localOf(Frame f, vec2 s) {
	vec3 q = f.c0 * s.x + f.c1 * s.y + f.c2;
	return q.xy / q.z;
}
// localCoverage returns how much of the pixel at p, a point of the
// fragment's quad (vP), the shape covers: under a transform (affine), by
// sixteen samples near its edge.
float localCoverage(vec2 p, vec4 rect, vec4 radii, float affine, Frame fr) {
	if (!kTransformed || affine < 0.5)
		return rectCoverage(p, rect, radii);
	vec2 dx = gDx, dy = gDy;
	if (fr.persp) {
		// In perspective, each sample where the CPU renderer takes it.
		p = localOf(fr, fr.s);
		dx = localOf(fr, fr.s + vec2(0.5, 0.5)) - p;
		dy = localOf(fr, fr.s + vec2(0.5, -0.5)) - p;
		float reach = max(abs(dx.x) + abs(dx.y), abs(dy.x) + abs(dy.y)) * 2.0;
		float d = localValue(p, rect, radii);
		if (d < -reach)
			return 1.0;
		if (d > reach)
			return 0.0;
		float n = 0.0;
		for (int y = 0; y < 4; y++)
			for (int x = 0; x < 4; x++) {
				vec2 q = localOf(fr, fr.s + vec2((float(x) + 0.5) / 4.0 - 0.5, (float(y) + 0.5) / 4.0 - 0.5));
				n += localValue(q, rect, radii) <= 0.0 ? 1.0 : 0.0;
			}
		return n / 16.0;
	}
	vec2 a = (dx + dy) * 0.5, b = (dx - dy) * 0.5;
	float reach = max(abs(a.x) + abs(a.y), abs(b.x) + abs(b.y)) * 2.0;
	float d = localValue(p, rect, radii);
	if (d < -reach)
		return 1.0;
	if (d > reach)
		return 0.0;
	float n = 0.0;
	for (int y = 0; y < 4; y++)
		for (int x = 0; x < 4; x++) {
			vec2 q = p + dx * ((float(x) + 0.5) / 4.0 - 0.5) + dy * ((float(y) + 0.5) / 4.0 - 0.5);
			n += localValue(q, rect, radii) <= 0.0 ? 1.0 : 0.0;
		}
	return n / 16.0;
}
float clipCoverage(Inst i) {
	if (i.transform1.w > 2.5)
		return 1.0; // the builder found the clip's rectangle to hold the whole quad
	Frame fr = frameOf(i);
	vec2 world = fr.s;
	if (i.transform1.w < 0.5)
		return rectCoverage(world, i.clip, i.clipRadii);
	if (i.transform1.w > 1.5)
		return localCoverage(gP, i.clip, vec4(0.0), i.transform0.w, fr) *
			   textureLod(uClipMask, (world - i.clipRadii.xy) / i.clipRadii.zw, 0.0).a;
	return textureLod(uClipMask, (world - i.clip.xy) / i.clip.zw, 0.0).a;
}
// sampleLocal samples an atlas at uv, kept within src under a transform.
// The atlases have one mip level, sampled at it: implicit levels are
// undefined in the branches of an instance's kind.
vec4 sampleLocal(sampler2D t, vec2 uv, vec4 src, float affine) {
	if (kTransformed && affine > 0.5) {
		vec2 halfPixel = 0.5 / vec2(textureSize(t, 0));
		uv = clamp(uv, src.xy + halfPixel, src.zw - halfPixel);
	}
	return textureLod(t, uv, 0.0);
}

// sampleImage samples an image held inside src, which is reversed along
// an axis it flips, so that a part of a sheet shows none of its
// neighbors; where pixelated is set, as pixel art draws, each texel a
// square of its color whose edges blend with the next only across the
// pixel they cross (Ebitengine's FilterPixelated): nearest where it shows
// at whole multiples of its size, and texels of even widths with smooth
// edges at any other. dtex is the fwidth of uv, taken where every
// fragment of the quad takes it.
vec4 sampleImage(sampler2D t, vec2 uv, vec4 src, float pixelated, vec2 dtex) {
	vec2 size = vec2(textureSize(t, 0));
	vec2 lo = min(src.xy, src.zw), hi = max(src.xy, src.zw);
	if (pixelated > 0.5) {
		vec2 tc = uv * size - 0.5;
		vec2 i = floor(tc);
		vec2 f = clamp((tc - i - 0.5) / clamp(dtex * size, 1e-5, 1.0) + 0.5, 0.0, 1.0);
		uv = (i + f + 0.5) / size;
	}
	return textureLod(t, clamp(uv, lo + 0.5 / size, hi - 0.5 / size), 0.0);
}

// tint multiplies premultiplied c by straight color t.
vec4 tint(vec4 c, vec4 t) { return c * vec4(t.rgb * t.a, t.a); }

vec4 premul(vec4 c) { return vec4(c.rgb * c.a, c.a); }

vec3 unpremul(vec4 c) { return c.a > 0.0 ? c.rgb / c.a : vec3(0.0); }

// textCoverage corrects the coverage a of a glyph of straight color c as
// Direct2D blends text (scene.TextCoverage): it enhances the contrast,
// the more the darker c is, and corrects for gamma with the ratios g.
float textCoverage(float a, vec3 c, float contrast, float boost, vec4 g) {
	float k = contrast * clamp(3.0 - 4.0 * dot(c, vec3(0.30, 0.59, 0.11)), 0.0, 1.0) + boost;
	a = a * (k + 1.0) / (a * k + 1.0);
	float f = dot(c, vec3(0.25, 0.5, 0.25));
	return clamp(a + a * (1.0 - a) * ((g.x * f + g.y) * a + (g.z * f + g.w)), 0.0, 1.0);
}

#endif

// What follows is the renderer's own; effects (effect.glsl) take what is
// above.
#ifdef FRAGMENT

layout(set = 0, binding = 4) readonly buffer Stops { vec4 stops[]; };
layout(set = 2, binding = 0) uniform sampler2D uImage;
// The chroma of an image that is a frame of video in NV12, whose luma
// uImage holds (gpu.ImageYUV).
layout(set = 2, binding = 1) uniform sampler2D uChroma;

// The color and, for dual-source blending, the source's alpha of each
// channel.
#ifdef DUAL
layout(location = 0, index = 0) out vec4 fragColor;
layout(location = 0, index = 1) out vec4 fragAlpha;
#else
layout(location = 0) out vec4 fragColor;
#endif

// yuvToRGB converts the samples of a frame of video in YCbCr to RGB, as
// scene.YUVMatrix.YUVToRGB does: m is the matrix, 0 to 2 for BT.601, 709
// and 2020 in the limited range, plus 3 for the full range.
vec3 yuvToRGB(float y, vec2 c, float m) {
	float full = m > 2.5 ? 1.0 : 0.0;
	float std = m - 3.0 * full;
	vec2 k = std < 0.5 ? vec2(0.299, 0.114) : std < 1.5 ? vec2(0.2126, 0.0722) : vec2(0.2627, 0.0593);
	c -= 128.0 / 255.0;
	if (full < 0.5) {
		y = (y - 16.0 / 255.0) * (255.0 / 219.0);
		c *= 255.0 / 224.0;
	}
	float r = y + 2.0 * (1.0 - k.x) * c.y;
	float b = y + 2.0 * (1.0 - k.y) * c.x;
	float g = (y - k.x * r - k.y * b) / (1.0 - k.x - k.y);
	return clamp(vec3(r, g, b), 0.0, 1.0);
}

// subpixelCoverage does the same for each subpixel of a subpixel glyph.
vec3 subpixelCoverage(vec3 a, vec3 c, float contrast, float boost, vec4 g) {
	float k = contrast * clamp(3.0 - 4.0 * dot(c, vec3(0.30, 0.59, 0.11)), 0.0, 1.0) + boost;
	a = a * (k + 1.0) / (a * k + 1.0);
	return clamp(a + a * (1.0 - a) * ((g.x * c + g.y) * a + (g.z * c + g.w)), vec3(0.0), vec3(1.0));
}

// erf2 approximates the error function (Abramowitz and Stegun 7.1.27).
vec2 erf2(vec2 x) {
	vec2 s = sign(x);
	vec2 a = abs(x);
	x = 1.0 + (0.278393 + (0.230389 + 0.078108 * (a * a)) * a) * a;
	x *= x;
	return s - s / (x * x);
}

float gaussian(float x, float sigma) { return exp(-(x * x) / (2.0 * sigma * sigma)) / (2.50662827463 * sigma); }

// The blurred rounded box of Evan Wallace: exact along x, four samples
// along y; cc is its continuous corner, if any.
float shadowX(float x, float y, float sigma, float corner, vec2 h, bool continuous, ContCorner cc) {
	float curved;
	if (continuous) {
		float v = h.y - abs(y);
		curved = v < cc.e ? h.x - contInset(cc, v) : h.x;
	} else {
		float delta = min(h.y - corner - abs(y), 0.0);
		curved = h.x - corner + sqrt(max(0.0, corner * corner - delta * delta));
	}
	vec2 integral = 0.5 + 0.5 * erf2((x + vec2(-curved, curved)) * (sqrt(0.5) / sigma));
	return integral.y - integral.x;
}

float boxShadow(vec2 p, vec4 rect, float sigma, vec4 radii) {
	vec4 r = abs(radii);
	float corner = max(max(r.x, r.y), max(r.z, r.w));
	bool continuous = kContinuous && any(lessThan(radii, vec4(0.0))) && corner > 0.0;
	ContCorner cc = contCorner(corner, corner, corner, rect.z, rect.w);
	vec2 h = rect.zw * 0.5;
	p -= rect.xy + h;
	float low = p.y - h.y;
	float high = p.y + h.y;
	float from = clamp(-3.0 * sigma, low, high);
	float to = clamp(3.0 * sigma, low, high);
	float dy = (to - from) / 4.0;
	float y = from + dy * 0.5;
	float v = 0.0;
	for (int n = 0; n < 4; n++) {
		v += shadowX(p.x, p.y - y, sigma, corner, h, continuous, cc) * gaussian(y, sigma) * dy;
		y += dy;
	}
	return v;
}

// toLinear and toSRGB mirror the curve around zero, as extended sRGB does,
// for the components of wide colors.
vec3 toLinear(vec3 c) {
	vec3 a = abs(c);
	return sign(c) * mix(pow((a + 0.055) / 1.055, vec3(2.4)), a / 12.92, lessThanEqual(a, vec3(0.04045)));
}

vec3 toSRGB(vec3 c) {
	vec3 a = abs(c);
	return sign(c) * mix(1.055 * pow(a, vec3(1.0 / 2.4)) - 0.055, a * 12.92, lessThanEqual(a, vec3(0.0031308)));
}

vec3 cbrt3(vec3 v) { return sign(v) * pow(abs(v), vec3(1.0 / 3.0)); }

vec3 oklab(vec3 srgb) {
	vec3 c = toLinear(srgb);
	vec3 lms = cbrt3(vec3(0.4122214708 * c.r + 0.5363325363 * c.g + 0.0514459929 * c.b,
						  0.2119034982 * c.r + 0.6806995451 * c.g + 0.1073969566 * c.b,
						  0.0883024619 * c.r + 0.2817188376 * c.g + 0.6299787005 * c.b));
	return vec3(0.2104542553 * lms.x + 0.7936177850 * lms.y - 0.0040720468 * lms.z,
				1.9779984951 * lms.x - 2.4285922050 * lms.y + 0.4505937099 * lms.z,
				0.0259040371 * lms.x + 0.7827717662 * lms.y - 0.8086757660 * lms.z);
}

vec3 fromOklab(vec3 lab) {
	vec3 lms = vec3(lab.x + 0.3963377774 * lab.y + 0.2158037573 * lab.z, lab.x - 0.1055613458 * lab.y - 0.0638541728 * lab.z,
					lab.x - 0.0894841775 * lab.y - 1.2914855480 * lab.z);
	lms = lms * lms * lms;
	return toSRGB(vec3(4.0767416621 * lms.x - 3.3077115913 * lms.y + 0.2309699292 * lms.z,
					   -1.2684380046 * lms.x + 2.6097574011 * lms.y - 0.3413193965 * lms.z,
					   -0.0041960863 * lms.x - 0.7034186147 * lms.y + 1.7076147010 * lms.z));
}

// stopsAt returns the color at t of the gradient whose stops the scene's
// stops hold from first, n of them (gpu.Builder.Stops, two vec4s a stop):
// the first stop's before it, the last's after it, and between two the
// colors of both mixed, premultiplied, in sRGB, or in Oklab, as
// internal/raster's stopsAt.
vec4 stopsAt(vec4 c2, float t, bool lab, bool wide) {
	int first = int(c2.x), n = int(c2.y);
	if (n <= 0) {
		return vec4(0.0);
	}
	int k = 2 * first;
	vec4 a = stops[k], ap = stops[k + 1];
	if (t <= ap.x) {
		return premul(a);
	}
	k = 2 * (first + n - 1);
	vec4 last = stops[k], lastp = stops[k + 1];
	if (t >= lastp.x) {
		return premul(last);
	}
	vec4 b = last, bp = lastp;
	for (int i = 1; i < n - 1; i++) {
		k = 2 * (first + i);
		vec4 c = stops[k], cp = stops[k + 1];
		if (t < cp.x) {
			b = c;
			bp = cp;
			break;
		}
		a = c;
		ap = cp;
	}
	float f = clamp((t - ap.x) / max(bp.x - ap.x, 1e-6), 0.0, 1.0);
	float alpha = mix(a.a, b.a, f);
	if (!lab) {
		return vec4(mix(a.rgb * a.a, b.rgb * b.a, f), alpha);
	}
	if (alpha <= 0.0) {
		return vec4(0.0);
	}
	vec3 rgb = fromOklab(mix(ap.yzw * a.a, bp.yzw * b.a, f) / alpha);
	return vec4((wide ? rgb : clamp(rgb, 0.0, 1.0)) * alpha, alpha);
}

// paint returns the premultiplied color at p of plain color, a gradient
// mixed in sRGB (1) or Oklab (2), stripes (3), or a gradient of stops,
// linear (4, 5), conic (6, 7) or radial (8, 9), mixed in sRGB or in
// Oklab, as scene.Paint says. In a target that keeps colors outside the
// sRGB gamut (wide, extended sRGB), an Oklab gradient keeps those its mix
// has, which others clamp.
vec4 paint(vec2 p, float mode, vec4 rect, vec4 c1, vec4 c2, vec4 g, bool wide) {
	if (mode < 0.5) {
		return premul(c1);
	}
	if (mode > 3.5) {
		float t;
		if (mode < 5.5) {
			vec2 d = g.zw - g.xy;
			t = dot(p - g.xy, d) / max(dot(d, d), 0.0001);
		} else if (mode < 7.5) {
			vec2 d = p - g.xy;
			t = (atan(d.x, -d.y) - g.z) * 0.15915494309189535;
			t -= floor(t);
		} else {
			t = length(p - g.xy) / max(g.z, 0.0001);
		}
		return stopsAt(c2, t, mode > 4.5 && mode < 5.5 || mode > 6.5 && mode < 7.5 || mode > 8.5, wide);
	}
	if (mode < 2.5) {
		vec2 d = g.zw - g.xy;
		float t = clamp(dot(p - g.xy, d) / max(dot(d, d), 0.0001), 0.0, 1.0);
		float a = mix(c1.a, c2.a, t);
		if (mode < 1.5) {
			return vec4(mix(c1.rgb * c1.a, c2.rgb * c2.a, t), a);
		}
		vec3 lab = mix(oklab(c1.rgb) * c1.a, oklab(c2.rgb) * c2.a, t);
		if (a <= 0.0) {
			return vec4(0.0);
		}
		vec3 rgb = fromOklab(lab / a);
		return vec4((wide ? rgb : clamp(rgb, 0.0, 1.0)) * a, a);
	}
	float s = dot(p - rect.xy, g.xy);
	float phase = s - g.w * floor(s / g.w);
	float cov = coverage(min(max(-phase, phase - g.z), g.w - phase));
	return premul(c1) * cov + premul(c2) * (1.0 - cov);
}

// dash returns how much of a dashed border shows at p: each side, which
// the pixel belongs to when it is nearest that side's edge in widths of
// its border, has an odd number of dashes and gaps of equal length, about
// three widths, starting and ending with a dash.
float dash(vec2 p, vec4 rect, vec4 w) {
	vec2 q = p - rect.xy;
	float dt = w.x > 0.0 ? q.y / w.x : 1e9;
	float dr = w.y > 0.0 ? (rect.z - q.x) / w.y : 1e9;
	float db = w.z > 0.0 ? (rect.w - q.y) / w.z : 1e9;
	float dl = w.w > 0.0 ? q.x / w.w : 1e9;
	float s, len, bw;
	if (dt <= dr && dt <= db && dt <= dl) {
		s = q.x;
		len = rect.z;
		bw = w.x;
	} else if (dr <= db && dr <= dl) {
		s = q.y;
		len = rect.w;
		bw = w.y;
	} else if (db <= dl) {
		s = rect.z - q.x;
		len = rect.z;
		bw = w.z;
	} else {
		s = rect.w - q.y;
		len = rect.w;
		bw = w.w;
	}
	// n - 1 is how many periods of a dash and a gap, six widths, fit in
	// len: GPUs divide less exactly than CPUs, and may count one too few
	// or too many where len is a whole number of periods, as sides often
	// are, so the count is checked by multiplying back.
	float n = max(1.0, floor((len / (3.0 * bw) + 1.0) * 0.5 + 0.5));
	float period = 6.0 * bw;
	n += n * period <= len ? 1.0 : 0.0;
	n -= (n - 1.0) * period > len ? 1.0 : 0.0;
	float seg = len / (2.0 * n - 1.0);
	float k = floor(s / seg);
	float f = s - k * seg;
	float edge = min(f, seg - f);
	return coverage(k - 2.0 * floor(k * 0.5) < 0.5 ? -edge : edge);
}

void main() {
	Inst i = insts[vInst];
	gDx = dFdx(vP);
	gDy = dFdy(vP);
	gP = i.transform0.w < 0.5 ? gl_FragCoord.xy : vP;
	vec2 dtex = fwidth(vTex);
	vec2 p = gP;
	float kind = i.params.x;
	// A plain fill (solid, not transformed, no border) is the first case of
	// the chain below, without what the other kinds need before it.
	vec4 res = vec4(0.0);
	if (kPlain && (!kGeneral || (kind < 0.5 && i.transform0.w < 0.5 && i.params.z < 0.5 && !any(greaterThan(i.uv, vec4(0.0)))))) {
		res = premul(i.color) * rectCoverage(p, i.rect, i.radii);
	} else if (kGeneral) {
		Frame fr = frameOf(i);
		bool wide = globals.z > 0.5;
		float glyphCov = kTransformed && i.transform0.w > 0.5 ? localCoverage(p, i.rect, vec4(0.0), 1.0, fr) : 1.0;
		if (kFill && kind < 0.5) {
			float outer = localCoverage(p, i.rect, i.radii, i.transform0.w, fr);
			// params.y: 1 dashes the border, 2 paints it with the gradient
			// (the inside with plain color), 3 both.
			bool borderPaint = i.params.y > 1.5;
			vec4 pc = paint(p, i.params.z, i.rect, i.color, i.color2, i.grad, wide);
			res = (borderPaint ? premul(i.color) : pc) * outer;
			vec4 bw = i.uv; // top, right, bottom, left
			if (any(greaterThan(bw, vec4(0.0)))) {
				vec4 ir = vec4(i.rect.xy + bw.wx, i.rect.zw - bw.yz - bw.wx);
				float innerCov = (ir.z > 0.0 && ir.w > 0.0) ? localCoverage(p, ir, i.inner, i.transform0.w, fr) : 0.0;
				float bc = clamp(outer - innerCov, 0.0, 1.0);
				float dashed = i.params.y - (borderPaint ? 2.0 : 0.0);
				if (dashed > 0.5) {
					bc *= dash(p, i.rect, bw);
				}
				vec4 b = (borderPaint ? pc * vec4(i.border.rgb * i.border.a, i.border.a) : premul(i.border)) * bc;
				res = b + res * (1.0 - b.a);
			}
		} else if (kShadow && kind < 1.5 && i.params.y > 0.5) {
			// An inner shadow: inside the box, what the hole, blurred, leaves.
			float sigma = i.params.z;
			float hole = 0.0;
			if (i.uv.z > 0.0 && i.uv.w > 0.0) {
				hole = sigma > 0.0 ? boxShadow(p, i.uv, sigma, i.inner) : localCoverage(p, i.uv, i.inner, i.transform0.w, fr);
			}
			res = premul(i.color) * (localCoverage(p, i.rect, i.radii, i.transform0.w, fr) * (1.0 - hole));
		} else if (kShadow && kind < 1.5) {
			float sigma = i.params.z;
			float s = sigma > 0.0 ? boxShadow(p, i.rect, sigma, i.radii) : localCoverage(p, i.rect, i.radii, i.transform0.w, fr);
			if (i.uv.z > 0.0 && i.uv.w > 0.0) {
				s *= 1.0 - localCoverage(p, i.uv, i.inner, i.transform0.w, fr); // outside the box casting it
			}
			res = premul(i.color) * s;
		} else if (kGlyph && kind < 2.5) {
			vec4 c = paint(p, i.params.z, i.rect, i.color, i.color2, i.grad, wide);
			res = c * textCoverage(sampleLocal(uMask, vTex, i.uv, i.transform0.w).r, unpremul(c), i.inner.x, i.inner.y, i.radii) *
				  glyphCov;
		} else if (kImage && kind < 3.5) {
			res = sampleLocal(uColor, vTex, i.uv, i.transform0.w) * i.color.a * glyphCov;
		} else if (kImage && kind < 4.5) {
			if (i.params.y > 1.5) {
				// A frame of video: its luma and its chroma, converted.
				float code = i.params.y - 2.0;
				float gray = code > 7.5 ? 1.0 : 0.0;
				// The chroma covers twice its size in luma, a column or
				// row more than an odd size has.
				vec2 cs = vec2(textureSize(uImage, 0)) / (2.0 * vec2(textureSize(uChroma, 0)));
				res = vec4(yuvToRGB(sampleImage(uImage, vTex, i.uv, i.params.z, dtex).r,
									sampleImage(uChroma, vTex * cs, i.uv * cs.xyxy, i.params.z, dtex * cs).rg, code - 8.0 * gray),
						   1.0);
				if (gray > 0.5) {
					res.rgb = vec3(dot(res.rgb, vec3(0.2126, 0.7152, 0.0722)));
				}
			} else {
				res = sampleImage(uImage, vTex, i.uv, i.params.z, dtex);
				if (i.params.y > 0.5) {
					res.rgb = vec3(dot(res.rgb, vec3(0.2126, 0.7152, 0.0722)));
				}
			}
			res = tint(res, i.color) * localCoverage(p, i.rect, i.radii, i.transform0.w, fr);
		} else if (kSubpixel) {
			vec4 c = paint(p, i.params.z, i.rect, i.color, i.color2, i.grad, wide);
			vec3 straight = unpremul(c);
			if (kTransformed && i.transform0.w > 0.5) {
				vec3 rgb = sampleLocal(uColor, vTex, i.uv, 1.0).rgb;
				res = c * textCoverage((rgb.r + rgb.g + rgb.b) / 3.0, straight, i.inner.x, i.inner.y, i.radii) * glyphCov;
				res *= clipCoverage(i) * i.params.w;
				fragColor = res;
#ifdef DUAL
				fragAlpha = res.aaaa;
#endif
				return;
			}
			vec3 a = subpixelCoverage(sampleLocal(uColor, vTex, i.uv, i.transform0.w).rgb, straight, i.inner.x, i.inner.y, i.radii);
			vec3 w = a * c.a * clipCoverage(i) * i.params.w;
			float wa = (w.r + w.g + w.b) / 3.0;
#ifdef DUAL
			fragColor = vec4(straight * w, wa);
			fragAlpha = vec4(w, wa);
#else
			fragColor = vec4(straight * wa, wa);
#endif
			return;
		}
	}
	res *= clipCoverage(i) * i.params.w;
	fragColor = res;
#ifdef DUAL
	fragAlpha = res.aaaa;
#endif
}

#endif

// The passes computing the backdrop of an effect draw a quad over their
// target, scissored to the texels they compute, and read texels by their
// index (texelFetch), rows going down as the frame's do.
#if defined(PASS_VERTEX) || defined(DOWN) || defined(BLUR)

// A pass computing the backdrop of an effect (gpu.Pass).
layout(push_constant) uniform Pass {
	ivec2 origin; // down: the first pixel of the area read, in the frame
	ivec2 limit;  // the last texel that may be read: in the frame for down
	ivec2 shift;  // down: subtracted from frame pixels to read the source
	ivec2 dir;	  // blur: along rows (1, 0) or columns (0, 1)
	int down;	  // down: the size of the squares averaged
	int radius;	  // blur: how far it reaches each way
	float sigma;  // blur: its standard deviation, 0 for none
	int mode;	  // 1: transparent beyond the area or the texels (gpu.PassClear)
}
pass;

#endif

#ifdef PASS_VERTEX

void main() {
	uint vid = uint(gl_VertexIndex);
	vec2 corner = vec2(float(vid & 1u), float(vid >> 1u));
	gl_Position = vec4(corner * 2.0 - 1.0, 0.0, 1.0);
}

#endif

#ifdef DOWN

layout(set = 0, binding = 0) uniform sampler2D src;
layout(location = 0) out vec4 passColor;

// down averages the square of the area that texel stands for, repeating
// the area's last pixels past its far edges, or, for an image blurred
// (mode 1), reading them as transparent.
void main() {
	ivec2 o = pass.origin + ivec2(gl_FragCoord.xy) * pass.down;
	vec4 c = vec4(0.0);
	for (int y = 0; y < pass.down; y++) {
		for (int x = 0; x < pass.down; x++) {
			ivec2 at = o + ivec2(x, y);
			if ((pass.mode & 1) != 0 && (at.x > pass.limit.x || at.y > pass.limit.y)) {
				continue;
			}
			c += texelFetch(src, min(at, pass.limit) - pass.shift, 0);
		}
	}
	passColor = c * (1.0 / float(pass.down * pass.down));
}

#endif

#ifdef BLUR

layout(set = 0, binding = 0) uniform sampler2D src;
layout(location = 0) out vec4 passColor;

// blur blurs along a row or a column, clamping at its ends, or, for an
// image blurred (mode 1), transparent beyond them.
void main() {
	ivec2 at = ivec2(gl_FragCoord.xy);
	vec4 c = vec4(0.0);
	float sum = 0.0;
	for (int o = -pass.radius; o <= pass.radius; o++) {
		float x = float(o);
		float w = pass.sigma > 0.0 ? exp(-(x * x) / (2.0 * pass.sigma * pass.sigma)) : 1.0;
		ivec2 q = at + pass.dir * o;
		sum += w;
		if ((pass.mode & 1) != 0 && (any(lessThan(q, ivec2(0))) || any(greaterThan(q, pass.limit)))) {
			continue;
		}
		c += texelFetch(src, clamp(q, ivec2(0), pass.limit), 0) * w;
	}
	passColor = c / sum;
}

#endif
