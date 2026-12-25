package video

import (
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/videobridge"
	"github.com/egoist/mygo/ui"
)

// FullRange, added to a picture's matrix, marks samples that take all of
// 0 to 255 rather than video's range, 16 to 235 for luma and 16 to 240
// for chroma, as some encoders make them.
//
//	pic := video.PictureNV12(y, uv, yStride, uvStride, w, h, ui.BT709+video.FullRange)
const FullRange = ui.YUVMatrix(scene.FullRange)

// PictureNV12 returns a picture of a frame in Y′CbCr with its chroma at
// half the size both ways (4:2:0), as hardware and GStreamer's decoders
// leave them: y is the plane of luma, a byte a pixel, then uv the plane
// of chroma, Cb and Cr interleaved, half as wide and high, each in rows
// of its stride, which may be longer than the samples. m converts them to
// RGB, and FullRange says that they take video's range or all of 0 to
// 255.
//
// The slices are the engine's: it keeps them alive and unchanged from the
// Frame call that returns the picture until Frame returns another, or
// the engine closes, as converting them to RGBA may run at any point
// then, on the main thread.
func PictureNV12(y, uv []byte, yStride, uvStride, w, h int, m ui.YUVMatrix) ui.VideoPicture {
	s := &scene.Surface{
		Format: scene.SurfaceNV12,
		Matrix: scene.YUVMatrix(m),
		Planes: [2]scene.Plane{
			{Pix: y, Stride: yStride},
			{Pix: uv, Stride: uvStride},
		},
	}
	return picture(s, w, h, nil)
}

// PictureBGRA returns a picture of a frame in BGRA, 8 bits a sample, in
// rows of stride bytes, as a decoder on the CPU gives them.
//
// The slice is the engine's, as PictureNV12's are.
func PictureBGRA(pix []byte, stride, w, h int) ui.VideoPicture {
	s := &scene.Surface{Format: scene.SurfaceBGRA, Planes: [2]scene.Plane{{Pix: pix, Stride: stride}}}
	return picture(s, w, h, nil)
}

// picture boxes a frame of a surface for ui to show, which converts it to
// premultiplied RGBA with the surface, unless rgba reads it another way.
func picture(s *scene.Surface, w, h int, rgba func(dst []byte) []byte) ui.VideoPicture {
	if rgba == nil {
		rgba = func(dst []byte) []byte { return s.RGBA(dst, w, h) }
	}
	return videobridge.New(&videobridge.Picture{Surface: s, W: w, H: h, RGBA: rgba}).(ui.VideoPicture)
}
