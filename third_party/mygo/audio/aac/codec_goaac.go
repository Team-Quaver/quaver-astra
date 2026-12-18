//go:build (!darwin && !windows && !(linux && !android && (amd64 || arm64 || loong64))) || ios

package aac

import (
	"encoding/binary"

	"github.com/egoist/mygo/audio/mp4"
	aacpcm "github.com/tphakala/go-aac/pcm"
)

type codec struct {
	fd  *aacpcm.FrameDecoder
	pcm []byte
}

// NewCodec returns a decoder of raw AAC packets configured by an
// AudioSpecificConfig. Desktop systems use their native codec files instead.
func NewCodec(asc []byte) (mp4.Codec, error) {
	fd, err := aacpcm.NewRawDecoder(asc)
	if err != nil {
		return nil, err
	}
	return &codec{fd: fd}, nil
}

func (c *codec) SampleRate() int   { return c.fd.SampleRate() }
func (c *codec) Reset()            { c.fd.Reset() }
func (c *codec) Preroll() int      { return 1 }
func (c *codec) PacketFrames() int { return FrameLength }

func (c *codec) Decode(dst []float32, packet []byte) ([]float32, error) {
	pcm, n, err := c.fd.DecodeFrame(c.pcm[:0], packet)
	if err != nil {
		return dst, err
	}
	c.pcm = pcm
	ch := c.fd.Channels()
	right := 0
	if ch > 1 {
		right = 2
	}
	for i := range n {
		f := pcm[i*ch*2:]
		dst = append(dst,
			float32(int16(binary.LittleEndian.Uint16(f)))/(1<<15),
			float32(int16(binary.LittleEndian.Uint16(f[right:])))/(1<<15))
	}
	return dst, nil
}
