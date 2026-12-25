// Specialized shaders for non-general batch classes (gpu.Class) and opaque
// fill cores (gpu.Batch.Opaque). Each class's instances are untransformed, so
// these drop the general shader's transform math, unused paths, and unused
// varyings, keeping register pressure and varying counts low on mobile tile
// GPUs and WebGL 2. Only shaders including SUBPIXEL write a second color for
// dual-source blending; the rest use single-source blending.
//
// Compiled with either:
//   - OPAQUE_VERTEX / OPAQUE_FRAGMENT (1-line solid fill for opaque cores),
//   - BLIT_VERTEX / BLIT_FRAGMENT (minimal full-scissor RGBA image blit),
//   - BLIT_CLIP_VERTEX / BLIT_CLIP_FRAGMENT (clipped/tinted full-scissor RGBA
//     image blit, appended after shader.glsl),
//   - XF_IMAGE_VERTEX / XF_IMAGE_FRAGMENT (affine transformed RGBA/grayscale
//     image, appended after shader.glsl), or
//   - CLASS_VERTEX / CLASS_FRAGMENT with CLASSES (bitmask) and PLAIN, FILL,
//     SHADOW, GLYPH, SUBPIXEL, IMAGE (each 0 or 1; FILL handles PLAIN too, so
//     Go clears PLAIN whenever FILL is set). CLASS_FRAGMENT is appended after
//     shader.glsl to share its helper functions without duplicating math.

#ifdef OPAQUE_VERTEX

layout(location = 0) in vec4 aRect;
layout(location = 3) in vec4 aColor;

uniform vec2 uSize;

flat out vec4 vColor;

void main() {
	vec2 corner = vec2(float(gl_VertexID & 1), float(gl_VertexID >> 1));
	vec2 p = aRect.xy + corner * aRect.zw;
	gl_Position = vec4(p / uSize * vec2(2.0, -2.0) + vec2(-1.0, 1.0), 0.0, 1.0);
	vColor = aColor;
}

#endif

#ifdef OPAQUE_FRAGMENT

flat in vec4 vColor;

out vec4 fragColor;

void main() {
	fragColor = vColor;
}

#endif

#ifdef BLIT_VERTEX

layout(location = 0) in vec4 aRect;
layout(location = 7) in vec4 aUV;
layout(location = 11) in vec4 aTransform0;
layout(location = 12) in vec4 aTransform1;

uniform vec2 uSize;
uniform sampler2D uImage;

out vec2 vTex;
flat out vec4 vClamp;

void main() {
	vec2 corner = vec2(float(gl_VertexID & 1), float(gl_VertexID >> 1));
	vec4 r = aRect;
	if (aTransform0.w > 0.5) {
		float a = aTransform0.x, c = aTransform0.y;
		float b = aTransform1.x, d = aTransform1.y;
		vec2 e = vec2(abs(d) + abs(c), abs(b) + abs(a)) / abs(a * d - b * c);
		r = vec4(r.xy - e, r.zw + 2.0 * e);
	}
	vec2 p = r.xy + corner * r.zw;
	vec2 s = vec2(dot(aTransform0.xyz, vec3(p, 1.0)), dot(aTransform1.xyz, vec3(p, 1.0)));
	gl_Position = vec4(s / uSize * vec2(2.0, -2.0) + vec2(-1.0, 1.0), 0.0, 1.0);
	vTex = aUV.xy + (p - aRect.xy) / aRect.zw * (aUV.zw - aUV.xy);
	vec2 halfTexel = 0.5 / vec2(textureSize(uImage, 0));
	vec2 lo = min(aUV.xy, aUV.zw), hi = max(aUV.xy, aUV.zw);
	vClamp = vec4(lo + halfTexel, hi - halfTexel);
}

#endif

#ifdef BLIT_FRAGMENT

in vec2 vTex;
flat in vec4 vClamp;

uniform sampler2D uImage;

out vec4 fragColor;

void main() {
	fragColor = texture(uImage, clamp(vTex, vClamp.xy, vClamp.zw));
}

#endif

#ifdef BLIT_CLIP_VERTEX

layout(location = 0) in vec4 aRect;
layout(location = 3) in vec4 aColor;
layout(location = 7) in vec4 aUV;
layout(location = 8) in vec4 aClip;
layout(location = 9) in vec4 aClipRadii;
layout(location = 10) in vec4 aParams;
layout(location = 11) in vec4 aTransform0;
layout(location = 12) in vec4 aTransform1;

uniform vec2 uSize;
uniform sampler2D uImage;

out vec4 vPoint; // frame position (xy) and texture coordinates (zw)
flat out vec4 vClamp;
flat out vec4 vColor;
flat out vec4 vClip;
flat out vec4 vClipRadii;
flat out float vOpacity;
flat out highp uint vFlags;

void main() {
	vec2 corner = vec2(float(gl_VertexID & 1), float(gl_VertexID >> 1));
	vec4 r = aRect;
	if (aTransform0.w > 0.5) {
		float a = aTransform0.x, c = aTransform0.y;
		float b = aTransform1.x, d = aTransform1.y;
		vec2 e = vec2(abs(d) + abs(c), abs(b) + abs(a)) / abs(a * d - b * c);
		r = vec4(r.xy - e, r.zw + 2.0 * e);
	}
	vec2 p = r.xy + corner * r.zw;
	vec2 s = vec2(dot(aTransform0.xyz, vec3(p, 1.0)), dot(aTransform1.xyz, vec3(p, 1.0)));
	gl_Position = vec4(s / uSize * vec2(2.0, -2.0) + vec2(-1.0, 1.0), 0.0, 1.0);
	vPoint = vec4(s, aUV.xy + (p - aRect.xy) / aRect.zw * (aUV.zw - aUV.xy));
	vec2 halfTexel = 0.5 / vec2(textureSize(uImage, 0));
	vec2 lo = min(aUV.xy, aUV.zw), hi = max(aUV.xy, aUV.zw);
	vClamp = vec4(lo + halfTexel, hi - halfTexel);
	vColor = aColor;
	vClip = aClip;
	vClipRadii = aClipRadii;
	vOpacity = aParams.w;
	float cmode = aTransform1.w;
	if (cmode < 0.5 && !any(notEqual(aClipRadii, vec4(0.0)))) {
		vec2 s0 = vec2(dot(aTransform0.xyz, vec3(r.xy, 1.0)), dot(aTransform1.xyz, vec3(r.xy, 1.0)));
		vec2 s1 = vec2(dot(aTransform0.xyz, vec3(r.xy + r.zw, 1.0)), dot(aTransform1.xyz, vec3(r.xy + r.zw, 1.0)));
		vec2 bmin = min(s0, s1), bmax = max(s0, s1);
		if (all(lessThanEqual(aClip.xy, bmin - 1.0)) &&
			all(greaterThanEqual(aClip.xy + aClip.zw, bmax + 1.0))) {
			cmode = 3.0;
		}
	}
	vFlags = uint(cmode + 0.5);
}

#endif

#ifdef BLIT_CLIP_FRAGMENT

in vec4 vPoint;
flat in vec4 vClamp;
flat in vec4 vColor;
flat in vec4 vClip;
flat in vec4 vClipRadii;
flat in float vOpacity;
flat in highp uint vFlags;

uniform sampler2D uImage;
uniform sampler2D uClipMask;

out vec4 fragColor;

float blitClip() {
	float cm = float(vFlags & 3u);
	if (cm > 2.5) {
		return 1.0;
	}
	if (cm < 0.5) {
		return rectCoverage(vPoint.xy, vClip, vClipRadii);
	}
	return texture(uClipMask, (vPoint.xy - vClip.xy) / vClip.zw).a;
}

void main() {
	vec4 res = texture(uImage, clamp(vPoint.zw, vClamp.xy, vClamp.zw));
	fragColor = tint(res, vColor) * blitClip() * vOpacity;
}

#endif

#ifdef XF_IMAGE_VERTEX

layout(location = 0) in vec4 aRect;
layout(location = 1) in vec4 aRadii;
layout(location = 3) in vec4 aColor;
layout(location = 7) in vec4 aUV;
layout(location = 8) in vec4 aClip;
layout(location = 9) in vec4 aClipRadii;
layout(location = 10) in vec4 aParams;
layout(location = 11) in vec4 aTransform0;
layout(location = 12) in vec4 aTransform1;

uniform vec2 uSize;
uniform sampler2D uImage;

out vec4 vPoint; // local position (xy) and texture coordinates (zw)
out vec2 vFrame; // frame position
flat out vec4 vRect;
flat out vec4 vRadii;
flat out vec4 vColor;
flat out vec4 vClamp;
flat out vec4 vClip;
flat out vec4 vClipRadii;
flat out float vOpacity;
flat out highp uint vFlags;

void main() {
	vec2 corner = vec2(float(gl_VertexID & 1), float(gl_VertexID >> 1));
	float a = aTransform0.x, c = aTransform0.y;
	float b = aTransform1.x, d = aTransform1.y;
	vec2 e = vec2(abs(d) + abs(c), abs(b) + abs(a)) / abs(a * d - b * c);
	vec4 r = vec4(aRect.xy - e, aRect.zw + 2.0 * e);
	vec2 p = r.xy + corner * r.zw;
	vec2 s = vec2(dot(aTransform0.xyz, vec3(p, 1.0)), dot(aTransform1.xyz, vec3(p, 1.0)));
	gl_Position = vec4(s / uSize * vec2(2.0, -2.0) + vec2(-1.0, 1.0), 0.0, 1.0);
	vPoint = vec4(p, aUV.xy + (p - aRect.xy) / aRect.zw * (aUV.zw - aUV.xy));
	vFrame = s;
	vRect = aRect;
	vRadii = aRadii;
	vColor = aColor;
	vec2 halfTexel = 0.5 / vec2(textureSize(uImage, 0));
	vec2 lo = min(aUV.xy, aUV.zw), hi = max(aUV.xy, aUV.zw);
	vClamp = vec4(lo + halfTexel, hi - halfTexel);
	vClip = aClip;
	vClipRadii = aClipRadii;
	vOpacity = aParams.w;
	float cmode = aTransform1.w;
	if (cmode < 0.5 && !any(notEqual(aClipRadii, vec4(0.0)))) {
		vec2 s00 = vec2(dot(aTransform0.xyz, vec3(r.xy, 1.0)), dot(aTransform1.xyz, vec3(r.xy, 1.0)));
		vec2 s10 = vec2(dot(aTransform0.xyz, vec3(r.x + r.z, r.y, 1.0)), dot(aTransform1.xyz, vec3(r.x + r.z, r.y, 1.0)));
		vec2 s01 = vec2(dot(aTransform0.xyz, vec3(r.x, r.y + r.w, 1.0)), dot(aTransform1.xyz, vec3(r.x, r.y + r.w, 1.0)));
		vec2 s11 = vec2(dot(aTransform0.xyz, vec3(r.xy + r.zw, 1.0)), dot(aTransform1.xyz, vec3(r.xy + r.zw, 1.0)));
		vec2 bmin = min(min(s00, s10), min(s01, s11));
		vec2 bmax = max(max(s00, s10), max(s01, s11));
		if (all(lessThanEqual(aClip.xy, bmin - 1.0)) &&
			all(greaterThanEqual(aClip.xy + aClip.zw, bmax + 1.0))) {
			cmode = 3.0;
		}
	}
	vFlags = uint(cmode + 0.5) | uint(aParams.y > 0.5) << 2;
}

#endif

#ifdef XF_IMAGE_FRAGMENT

in vec4 vPoint;
in vec2 vFrame;
flat in vec4 vRect;
flat in vec4 vRadii;
flat in vec4 vColor;
flat in vec4 vClamp;
flat in vec4 vClip;
flat in vec4 vClipRadii;
flat in float vOpacity;
flat in highp uint vFlags;

uniform sampler2D uImage;
uniform sampler2D uClipMask;

out vec4 fragColor;

float affineCoverage(vec2 p, vec4 rect, vec4 radii) {
	vec2 dx = dFdx(p), dy = dFdy(p), a = (dx + dy) * 0.5, b = (dx - dy) * 0.5;
	float reach = max(abs(a.x) + abs(a.y), abs(b.x) + abs(b.y)) * 2.0;
	float d = sdRoundRect(p, rect, radii);
	if (d < -reach) {
		return 1.0;
	}
	if (d > reach) {
		return 0.0;
	}
	float n = 0.0;
	for (int y = 0; y < 4; y++) {
		for (int x = 0; x < 4; x++) {
			vec2 q = p + dx * ((float(x) + 0.5) / 4.0 - 0.5) + dy * ((float(y) + 0.5) / 4.0 - 0.5);
			n += sdRoundRect(q, rect, radii) <= 0.0 ? 1.0 : 0.0;
		}
	}
	return n / 16.0;
}

float xfImageClip() {
	float cm = float(vFlags & 3u);
	if (cm > 2.5) {
		return 1.0;
	}
	if (cm < 0.5) {
		return rectCoverage(vFrame, vClip, vClipRadii);
	}
	if (cm > 1.5) {
		return affineCoverage(vPoint.xy, vClip, vec4(0.0)) *
			   texture(uClipMask, (vFrame - vClipRadii.xy) / vClipRadii.zw).a;
	}
	return texture(uClipMask, (vFrame - vClip.xy) / vClip.zw).a;
}

void main() {
	vec4 res = texture(uImage, clamp(vPoint.zw, vClamp.xy, vClamp.zw));
	if ((vFlags & 4u) != 0u) {
		res.rgb = vec3(dot(res.rgb, vec3(0.2126, 0.7152, 0.0722)));
	}
	res = tint(res, vColor) * affineCoverage(vPoint.xy, vRect, vRadii);
	fragColor = res * xfImageClip() * vOpacity;
}

#endif

#ifdef CLASS_VERTEX

layout(location = 0) in vec4 aRect;
layout(location = 1) in vec4 aRadii;
#if FILL || SHADOW || GLYPH || SUBPIXEL
layout(location = 2) in vec4 aInner;
#endif
layout(location = 3) in vec4 aColor;
#if FILL
layout(location = 4) in vec4 aColor2;
layout(location = 5) in vec4 aBorder;
layout(location = 6) in vec4 aGrad;
#endif
#if CLASSES != 2
layout(location = 7) in vec4 aUV;
#endif
layout(location = 8) in vec4 aClip;
layout(location = 9) in vec4 aClipRadii;
#if CLASSES != 2
layout(location = 10) in vec4 aParams;
#endif
layout(location = 12) in vec4 aTransform1;

uniform vec2 uSize;

#if GLYPH || SUBPIXEL || IMAGE
out vec4 vPoint;
#else
out vec2 vPoint;
#endif
#if PLAIN || FILL || SHADOW || IMAGE
flat out vec4 vRect;
#endif
flat out vec4 vRadii;
#if FILL || SHADOW || GLYPH || SUBPIXEL
flat out vec4 vInner;
#endif
flat out vec4 vColor;
#if FILL
flat out vec4 vColor2;
flat out vec4 vBorder;
flat out vec4 vGrad;
#endif
#if FILL || SHADOW || IMAGE
flat out vec4 vWidths;
#endif
flat out vec4 vClip;
flat out vec4 vClipRadii;
#if FILL || SHADOW || IMAGE
flat out float vParam;
#endif
#if CLASSES != 2
flat out float vOpacity;
#endif
flat out highp uint vFlags;

void main() {
	vec2 corner = vec2(float(gl_VertexID & 1), float(gl_VertexID >> 1));
#if CLASSES == 2 || CLASSES == 4
	vec4 r = vec4(aRect.xy - 1.0, aRect.zw + 2.0);
#elif CLASSES == 8
	float e = 3.0 * aParams.z + 1.0;
	vec4 r = vec4(aRect.xy - e, aRect.zw + 2.0 * e);
#elif !(PLAIN || FILL || SHADOW)
	vec4 r = aRect;
#else
	float kind = aParams.x;
	float e = 0.0;
#if PLAIN || FILL
	if (kind < 0.5) {
		e = 1.0;
	}
#endif
#if SHADOW
	if (kind > 0.5 && kind < 1.5) {
		e = 3.0 * aParams.z + 1.0;
	}
#endif
	vec4 r = vec4(aRect.xy - e, aRect.zw + 2.0 * e);
#endif
	vec2 p = r.xy + corner * r.zw;
	gl_Position = vec4(p / uSize * vec2(2.0, -2.0) + vec2(-1.0, 1.0), 0.0, 1.0);
#if GLYPH || SUBPIXEL || IMAGE
	vPoint = vec4(p, aUV.xy + (p - aRect.xy) / aRect.zw * (aUV.zw - aUV.xy));
#else
	vPoint = p;
#endif
#if PLAIN || FILL || SHADOW || IMAGE
	vRect = aRect;
#endif
	vRadii = aRadii;
#if FILL || SHADOW || GLYPH || SUBPIXEL
	vInner = aInner;
#endif
	vColor = aColor;
#if FILL
	vColor2 = aColor2;
	vBorder = aBorder;
	vGrad = aGrad;
#endif
#if FILL || SHADOW || IMAGE
	vWidths = aUV;
#endif
	vClip = aClip;
	vClipRadii = aClipRadii;
#if FILL || SHADOW || IMAGE
	vParam = aParams.z;
#endif
#if CLASSES != 2
	vOpacity = aParams.w;
#endif
	// A square clip holding the whole quad, and what a fragment's pixel reaches
	// beyond it, covers every fragment by 1: skip clip coverage (mode 3).
	float cmode = aTransform1.w;
	if (cmode < 0.5 && !any(notEqual(aClipRadii, vec4(0.0))) &&
		all(lessThanEqual(aClip.xy, r.xy - 1.0)) &&
		all(greaterThanEqual(aClip.xy + aClip.zw, r.xy + r.zw + 1.0))) {
		cmode = 3.0;
	}
#if CLASSES == 2
	vFlags = uint(cmode + 0.5);
#else
	vFlags = uint(cmode + 0.5) | uint(aParams.x + 0.5) << 2 | uint(aParams.y + 0.5) << 5;
#endif
}

#endif

#ifdef CLASS_FRAGMENT

#if GLYPH || SUBPIXEL || IMAGE
in vec4 vPoint;
#else
in vec2 vPoint;
#endif
#if PLAIN || FILL || SHADOW || IMAGE
flat in vec4 vRect;
#endif
flat in vec4 vRadii;
#if FILL || SHADOW || GLYPH || SUBPIXEL
flat in vec4 vInner;
#endif
flat in vec4 vColor;
#if FILL
flat in vec4 vColor2;
flat in vec4 vBorder;
flat in vec4 vGrad;
#endif
#if FILL || SHADOW || IMAGE
flat in vec4 vWidths;
#endif
flat in vec4 vClip;
flat in vec4 vClipRadii;
#if FILL || SHADOW || IMAGE
flat in float vParam;
#endif
#if CLASSES != 2
flat in float vOpacity;
#endif
flat in highp uint vFlags;

float clipMode() { return float(vFlags & 3u); }
#if CLASSES != 2
float kindOf() { return float((vFlags >> 2) & 7u); }
float modeOf() { return float(vFlags >> 5); }
#endif

uniform sampler2D uClipMask;
#if GLYPH
uniform sampler2D uMask;
#endif
#if IMAGE || SUBPIXEL
uniform sampler2D uColor;
#endif
#if IMAGE
uniform sampler2D uImage;
#endif

#if SUBPIXEL && defined(DUAL)
layout(location = 0, index = 0) out vec4 fragColor;
layout(location = 0, index = 1) out vec4 fragAlpha;
#else
out vec4 fragColor;
#endif

float classClip() {
	float cm = clipMode();
	if (cm > 2.5) {
		return 1.0;
	}
	vec2 p = vPoint.xy;
	if (cm < 0.5) {
		return rectCoverage(p, vClip, vClipRadii);
	}
	if (cm > 1.5) {
		return rectCoverage(p, vClip, vec4(0.0)) * texture(uClipMask, (p - vClipRadii.xy) / vClipRadii.zw).a;
	}
	return texture(uClipMask, (p - vClip.xy) / vClip.zw).a;
}

void main() {
	vec2 p = vPoint.xy;
#if CLASSES == 2
	vec4 res = premul(vColor) * rectCoverage(p, vRect, vRadii);
	fragColor = res * classClip();
#else
#if GLYPH || SUBPIXEL || IMAGE
	vec2 tex = vPoint.zw;
#endif
#if IMAGE
	vec2 dtex = fwidth(tex);
#endif
	float kind = kindOf();
	float clip = classClip();
	// Chain of ifs with early returns (not else-if) for ANGLE's D3D11 backend
	// and Firefox WebGL 2, as in shader.glsl.
#if PLAIN
	if (kind < 0.5) {
		vec4 res = premul(vColor) * rectCoverage(p, vRect, vRadii);
		fragColor = res * clip * vOpacity;
#if SUBPIXEL && defined(DUAL)
		fragAlpha = fragColor.aaaa;
#endif
		return;
	}
#endif
#if FILL
#if CLASSES != 4
	if (kind < 0.5)
#endif
	{
		float outer = rectCoverage(p, vRect, vRadii);
		bool borderPaint = modeOf() > 1.5;
		vec4 pc = paint(p, vParam, vRect, vColor, vColor2, vGrad);
		vec4 res = (borderPaint ? premul(vColor) : pc) * outer;
		vec4 bw = vWidths;
		if (any(greaterThan(bw, vec4(0.0)))) {
			vec4 ir = vec4(vRect.xy + bw.wx, vRect.zw - bw.yz - bw.wx);
			float innerCov = (ir.z > 0.0 && ir.w > 0.0) ? rectCoverage(p, ir, vInner) : 0.0;
			float bc = clamp(outer - innerCov, 0.0, 1.0);
			float dashed = modeOf() - (borderPaint ? 2.0 : 0.0);
			if (dashed > 0.5) {
				bc *= dash(p, vRect, bw);
			}
			vec4 b = (borderPaint ? pc * vec4(vBorder.rgb * vBorder.a, vBorder.a) : premul(vBorder)) * bc;
			res = b + res * (1.0 - b.a);
		}
		fragColor = res * clip * vOpacity;
#if SUBPIXEL && defined(DUAL)
		fragAlpha = fragColor.aaaa;
#endif
		return;
	}
#endif
#if SHADOW
#if CLASSES != 8
	if (kind > 0.5 && kind < 1.5)
#endif
	{
		float sigma = vParam;
		vec4 res;
		if (modeOf() > 0.5) {
			float hole = 0.0;
			if (vWidths.z > 0.0 && vWidths.w > 0.0) {
				float corner = max(max(vInner.x, vInner.y), max(vInner.z, vInner.w));
				hole = sigma > 0.0 ? boxShadow(p, vWidths, sigma, corner) : rectCoverage(p, vWidths, vInner);
			}
			res = premul(vColor) * (rectCoverage(p, vRect, vRadii) * (1.0 - hole));
		} else {
			float outside = 1.0;
			if (vWidths.z > 0.0 && vWidths.w > 0.0) {
				outside = 1.0 - rectCoverage(p, vWidths, vInner);
			}
			float s = 0.0;
			if (outside > 0.0) {
				float corner = max(max(vRadii.x, vRadii.y), max(vRadii.z, vRadii.w));
				s = sigma > 0.0 ? boxShadow(p, vRect, sigma, corner) : rectCoverage(p, vRect, vRadii);
			}
			res = premul(vColor) * (s * outside);
		}
		fragColor = res * clip * vOpacity;
#if SUBPIXEL && defined(DUAL)
		fragAlpha = fragColor.aaaa;
#endif
		return;
	}
#endif
#if GLYPH
#if CLASSES != 16
	if (kind > 1.5 && kind < 2.5)
#endif
	{
		vec4 c = premul(vColor);
		vec4 res = c * textCoverage(texture(uMask, tex).r, unpremul(c), vInner.x, vInner.y, vRadii);
		fragColor = res * clip * vOpacity;
#if SUBPIXEL && defined(DUAL)
		fragAlpha = fragColor.aaaa;
#endif
		return;
	}
#endif
#if IMAGE
	if (kind > 2.5 && kind < 3.5) {
		vec4 res = texture(uColor, tex) * vColor.a;
		fragColor = res * clip * vOpacity;
#if SUBPIXEL && defined(DUAL)
		fragAlpha = fragColor.aaaa;
#endif
		return;
	}
#if CLASSES != 64
	if (kind > 3.5 && kind < 4.5)
#endif
	{
		vec4 res;
		if (modeOf() > 1.5) {
			float code = modeOf() - 2.0;
			float gray = code > 7.5 ? 1.0 : 0.0;
			ivec2 luma = textureSize(uImage, 0), chroma = textureSize(uChroma, 0);
			vec2 cs = vec2(luma) / (2.0 * vec2(chroma));
			res = vec4(yuvToRGB(sampleImage(uImage, luma, tex, vWidths, vParam, dtex).r,
								sampleImage(uChroma, chroma, tex * cs, vWidths * cs.xyxy, vParam, dtex * cs).rg,
								code - 8.0 * gray),
					   1.0);
			if (gray > 0.5) {
				res.rgb = vec3(dot(res.rgb, vec3(0.2126, 0.7152, 0.0722)));
			}
		} else {
			res = sampleImage(uImage, textureSize(uImage, 0), tex, vWidths, vParam, dtex);
			if (modeOf() > 0.5) {
				res.rgb = vec3(dot(res.rgb, vec3(0.2126, 0.7152, 0.0722)));
			}
		}
		res = tint(res, vColor) * rectCoverage(p, vRect, vRadii);
		fragColor = res * clip * vOpacity;
#if SUBPIXEL && defined(DUAL)
		fragAlpha = fragColor.aaaa;
#endif
		return;
	}
#endif
#if SUBPIXEL
	{
		vec4 c = premul(vColor);
		vec3 straight = unpremul(c);
		vec3 a = subpixelCoverage(texture(uColor, tex).rgb, straight, vInner.x, vInner.y, vRadii);
		vec3 w = a * c.a * clip * vOpacity;
		float wa = (w.r + w.g + w.b) / 3.0;
#ifdef DUAL
		fragColor = vec4(straight * w, wa);
		fragAlpha = vec4(w, wa);
#else
		fragColor = vec4(straight * wa, wa);
#endif
		return;
	}
#endif
#endif
}

#endif
