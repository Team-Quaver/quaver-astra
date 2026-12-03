package audio

import (
	"errors"
	"io"
)

// Peak holds the minimum and maximum amplitudes over a group of audio
// frames, across the channels a player plays (the first two). Both values
// are in [-1, 1].
type Peak struct {
	Min, Max float32
}

// ReadPeaks summarizes a finite decoder from its current position to EOF.
// It returns one peak per framesPerPeak frames and the actual frame count.
// The last peak may cover fewer frames. Use the peaks to draw a waveform
// with a vertical line per group, as audio editors do.
//
// framesPerPeak must be positive. ReadPeaks keeps a read buffer and the
// peaks, even when d.Len is unknown. It leaves closing d to the caller.
// Use a separate decoder from one already playing. NaN samples count as
// silence, and samples outside [-1, 1] are clipped.
func ReadPeaks(d Decoder, framesPerPeak int) ([]Peak, int64, error) {
	if framesPerPeak <= 0 {
		return nil, 0, errors.New("audio: ReadPeaks needs a positive number of frames per peak")
	}
	channels := d.Channels()
	if channels <= 0 {
		return nil, 0, errors.New("audio: decoder of no channels")
	}
	// Players play the first two channels: so does the waveform.
	keep := min(channels, 2)
	// Read into whole frames. The decoder may give fewer than requested.
	buf := make([]float32, max(4096/channels, 1)*channels)
	var peaks []Peak
	var total int64
	pending := 0
	peak := Peak{Min: 1, Max: -1}
	for {
		n, err := d.Read(buf)
		if err != nil && err != io.EOF {
			return nil, 0, err
		}
		if n < 0 || n > len(buf) || n%channels != 0 {
			return nil, 0, errors.New("audio: decoder returned an invalid sample count")
		}
		total += int64(n / channels)
		for samples := buf[:n]; len(samples) > 0; {
			count := min(len(samples)/channels, framesPerPeak-pending)
			end := count * channels
			for i := 0; i < end; i += channels {
				for _, sample := range samples[i : i+keep] {
					if sample != sample {
						sample = 0
					}
					peak.Min = min(peak.Min, sample)
					peak.Max = max(peak.Max, sample)
				}
			}
			samples = samples[end:]
			pending += count
			if pending == framesPerPeak {
				peaks = append(peaks, Peak{Min: max(peak.Min, -1), Max: min(peak.Max, 1)})
				peak, pending = Peak{Min: 1, Max: -1}, 0
			}
		}
		if err == io.EOF {
			break
		}
		if n == 0 {
			return nil, 0, io.ErrNoProgress
		}
	}
	if pending > 0 {
		peaks = append(peaks, Peak{Min: max(peak.Min, -1), Max: min(peak.Max, 1)})
	}
	return peaks, total, nil
}
