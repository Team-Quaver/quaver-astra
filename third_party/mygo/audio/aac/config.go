package aac

import (
	"encoding/binary"
	"errors"
	"math"
)

var adtsRates = [...]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

type aacConfig struct {
	rate     int
	channels int
}

// heaacWaveInfo is the fixed portion of MF_MT_USER_DATA for raw AAC input.
type heaacWaveInfo struct {
	payloadType                 uint16
	audioProfileLevelIndication uint16
	structType                  uint16
	reserved1                   uint16
	reserved2                   uint32
}

func parseASC(asc []byte) (aacConfig, error) {
	reader := ascBits{data: asc}
	objectType, ok := reader.read(5)
	if !ok {
		return aacConfig{}, errors.New("aac: AudioSpecificConfig is truncated")
	}
	if objectType == 31 {
		extension, ok := reader.read(6)
		if !ok {
			return aacConfig{}, errors.New("aac: AudioSpecificConfig is truncated")
		}
		objectType = 32 + extension
	}
	if objectType == 5 || objectType == 29 {
		return aacConfig{}, errors.New("aac: HE-AAC is not supported")
	}
	index, ok := reader.read(4)
	if !ok {
		return aacConfig{}, errors.New("aac: AudioSpecificConfig is truncated")
	}
	rate := 0
	if index == 15 {
		explicit, ok := reader.read(24)
		if !ok {
			return aacConfig{}, errors.New("aac: explicit sample rate is truncated")
		}
		rate = int(explicit)
	} else if index < uint32(len(adtsRates)) {
		rate = adtsRates[index]
	}
	channelConfig, ok := reader.read(4)
	if !ok {
		return aacConfig{}, errors.New("aac: AudioSpecificConfig is truncated")
	}
	channelCounts := [...]int{0, 1, 2, 3, 4, 5, 6, 8}
	channels := 0
	if channelConfig < uint32(len(channelCounts)) {
		channels = channelCounts[channelConfig]
	}
	if objectType != 2 {
		return aacConfig{}, errors.New("aac: only AAC-LC is supported")
	}
	if rate <= 0 || channels <= 0 || channels > 8 {
		return aacConfig{}, errors.New("aac: invalid AudioSpecificConfig")
	}
	// The GASpecificConfig is optional in the short ASC used by common AAC
	// files. When present, consume its fixed flags before looking for a sync
	// extension appended to the ASC.
	if reader.remaining() >= 3 {
		if _, ok := reader.read(1); !ok { // frameLengthFlag
			return aacConfig{}, errors.New("aac: AudioSpecificConfig is truncated")
		}
		dependsOnCoreCoder, ok := reader.read(1)
		if !ok {
			return aacConfig{}, errors.New("aac: AudioSpecificConfig is truncated")
		}
		if dependsOnCoreCoder != 0 {
			if _, ok := reader.read(14); !ok {
				return aacConfig{}, errors.New("aac: AudioSpecificConfig is truncated")
			}
		}
		if _, ok := reader.read(1); !ok { // extensionFlag
			return aacConfig{}, errors.New("aac: AudioSpecificConfig is truncated")
		}
	}
	if reader.hasHESyncExtension(0x2b7) || reader.hasHESyncExtension(0x548) {
		return aacConfig{}, errors.New("aac: HE-AAC is not supported")
	}
	return aacConfig{rate: rate, channels: channels}, nil
}

func appendStereoFloat32(dst []float32, pcm []byte, channels int) []float32 {
	if channels <= 0 {
		return dst
	}
	frameBytes := channels * 4
	for len(pcm) >= frameBytes {
		left := math.Float32frombits(binary.LittleEndian.Uint32(pcm))
		right := left
		if channels > 1 {
			right = math.Float32frombits(binary.LittleEndian.Uint32(pcm[4:]))
		}
		dst = append(dst, left, right)
		pcm = pcm[frameBytes:]
	}
	return dst
}

func appendStereoInt16(dst []float32, pcm []byte, channels int) []float32 {
	if channels <= 0 {
		return dst
	}
	frameBytes := channels * 2
	for len(pcm) >= frameBytes {
		left := float32(int16(binary.LittleEndian.Uint16(pcm))) / 32768.0
		right := left
		if channels > 1 {
			right = float32(int16(binary.LittleEndian.Uint16(pcm[2:]))) / 32768.0
		}
		dst = append(dst, left, right)
		pcm = pcm[frameBytes:]
	}
	return dst
}

type ascBits struct {
	data []byte
	pos  int
}

func (r *ascBits) remaining() int { return len(r.data)*8 - r.pos }

func (r *ascBits) read(n int) (uint32, bool) {
	if n < 0 || r.remaining() < n {
		return 0, false
	}
	var value uint32
	for range n {
		value = value<<1 | uint32((r.data[r.pos/8]>>uint(7-r.pos%8))&1)
		r.pos++
	}
	return value, true
}

func (r *ascBits) hasHESyncExtension(sync uint32) bool {
	for pos := r.pos; pos+11 <= len(r.data)*8; pos++ {
		value, ok := r.at(pos, 11)
		if !ok || value != sync {
			continue
		}
		if sync == 0x548 {
			flag, ok := r.at(pos+11, 1)
			if ok && flag != 0 {
				return true
			}
			continue
		}
		objectType, ok := r.at(pos+11, 5)
		if !ok {
			continue
		}
		if objectType == 31 {
			objectType, ok = r.at(pos+16, 6)
			if !ok {
				continue
			}
			if flag, ok := r.at(pos+22, 1); ok && flag != 0 {
				return true
			}
			continue
		}
		if flag, ok := r.at(pos+16, 1); ok && flag != 0 {
			return true
		}
	}
	return false
}

func (r *ascBits) at(pos, n int) (uint32, bool) {
	if n < 0 || pos < 0 || pos+n > len(r.data)*8 {
		return 0, false
	}
	var value uint32
	for i := range n {
		value = value<<1 | uint32((r.data[(pos+i)/8]>>uint(7-(pos+i)%8))&1)
	}
	return value, true
}
