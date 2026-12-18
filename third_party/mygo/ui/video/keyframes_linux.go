//go:build linux && !android && (amd64 || arm64 || loong64)

package video

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	gstSeekFlagKeyUnit           = 1 << 2 // GST_SEEK_FLAG_KEY_UNIT
	gstSeekFlagTrickmode         = 1 << 4 // GST_SEEK_FLAG_TRICKMODE
	gstSeekFlagTrickmodeKeyUnits = 1 << 7 // GST_SEEK_FLAG_TRICKMODE_KEY_UNITS
)

// Keyframes on Linux: a dedicated playbin seeks to 0 with GStreamer's
// GST_SEEK_FLAG_TRICKMODE_KEY_UNITS so the demuxer skips non-keyframes
// and only keyframes decode, downsampled directly in sampleImage to
// dw×dh. If a demuxer refuses trickmode seeks, it falls back to seeking
// MP4/MOV moov/stss keyframe timestamps with GST_SEEK_FLAG_KEY_UNIT, or
// to KeyframeSpacing otherwise. Because the pipeline is separate from
// r.pipe, r.Frame continues from where it was afterwards.
func (r *gstReader) keyframes(dw, dh int, fn func(*ui.YUVImage, time.Duration) bool) error {
	kf := &gstReader{path: r.path, inf: r.inf, software: r.software}
	defer kf.close()
	if err := kf.build(); err != nil {
		return err
	}

	trickFlags := int32(gstSeekFlagFlush | gstSeekFlagTrickmode | gstSeekFlagTrickmodeKeyUnits)
	if gstElementSeek(kf.pipe, 1, gstFormatTime, trickFlags, gstSeekTypeSet, 0, gstSeekTypeNone, -1) {
		gstElementSetState(kf.pipe, gstStatePlaying)
		var haveLast bool
		var lastAt time.Duration
		for {
			s := gstAppSinkTryPullSample(kf.sink, uint64(readerWait))
			if s == 0 {
				if !gstAppSinkIsEOS(kf.sink) {
					return kf.failure()
				}
				return nil
			}
			at := samplePTS(s)
			if haveLast && at <= lastAt {
				gstMiniObjectUnref(s)
				continue
			}
			img, err := sampleImage(s, dw, dh)
			gstMiniObjectUnref(s)
			if err != nil {
				return err
			}
			haveLast = true
			lastAt = at
			if !fn(img, at) {
				return nil
			}
		}
	}

	// Fallback when a demuxer refuses GST_SEEK_FLAG_TRICKMODE_KEY_UNITS.
	gstElementSetState(kf.pipe, gstStatePlaying)
	if keys, ok := mp4Keyframes(r.path); ok && len(keys) > 0 {
		var haveLast bool
		var lastAt time.Duration
		for _, k := range keys {
			if !gstElementSeek(kf.pipe, 1, gstFormatTime, gstSeekFlagFlush|gstSeekFlagKeyUnit, gstSeekTypeSet, int64(k), gstSeekTypeNone, -1) {
				continue
			}
			s := gstAppSinkTryPullSample(kf.sink, uint64(readerWait))
			if s == 0 {
				if gstAppSinkIsEOS(kf.sink) {
					break
				}
				return kf.failure()
			}
			at := samplePTS(s)
			if haveLast && at <= lastAt {
				gstMiniObjectUnref(s)
				continue
			}
			img, err := sampleImage(s, dw, dh)
			gstMiniObjectUnref(s)
			if err != nil {
				return err
			}
			haveLast = true
			lastAt = at
			if !fn(img, at) {
				return nil
			}
		}
		return nil
	}

	for at := time.Duration(0); at < r.inf.duration; at += KeyframeSpacing {
		if !gstElementSeek(kf.pipe, 1, gstFormatTime, gstSeekFlagFlush|gstSeekFlagAccurate, gstSeekTypeSet, int64(at), gstSeekTypeNone, -1) {
			break
		}
		s := gstAppSinkTryPullSample(kf.sink, uint64(readerWait))
		if s == 0 {
			if gstAppSinkIsEOS(kf.sink) {
				break
			}
			return kf.failure()
		}
		gotAt := samplePTS(s)
		img, err := sampleImage(s, dw, dh)
		gstMiniObjectUnref(s)
		if err != nil {
			return err
		}
		if !fn(img, gotAt) {
			return nil
		}
	}
	return nil
}
