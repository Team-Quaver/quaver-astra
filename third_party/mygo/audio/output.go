package audio

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// A device is the system's audio output, opened by openDevice to hold
// about ahead of what is heard.
type device interface {
	// write plays interleaved stereo frames after those written before,
	// waiting while the device holds enough already. An error closes the
	// device, and the output opens it again.
	write(samples []float32) error
	close()
}

// idleClose is how long the output stays open with nothing playing.
const idleClose = 5 * time.Second

// openDeviceFunc opens the system's output to play at the rate asked for,
// and reports the rate it plays at, which is the one asked for unless the
// device has a rate of its own.
type openDeviceFunc func(ahead time.Duration, rate int) (dev device, frames int, at int, err error)

var (
	openOutput openDeviceFunc = openDevice // tests replace it

	wake     = make(chan struct{}, 1)
	runOnce  sync.Once
	testMode bool // tests mix by hand

	// parked is true while the output waits for a voice to play, its
	// device closed: tests that open the output wait for it before
	// replacing openOutput.
	parked atomic.Bool
)

// outputRate is the rate the output plays at, 0 while it is closed.
var outputRate atomic.Int64

// OutputRate returns the rate the output plays at, or 0 while no output
// is open.
func OutputRate() int { return int(outputRate.Load()) }

// wakeOutput starts the output, or tells it a voice started. The caller
// holds mu.
func wakeOutput() {
	if testMode {
		return
	}
	runOnce.Do(func() { go run() })
	select {
	case wake <- struct{}{}:
	default:
	}
}

func active() bool {
	mu.Lock()
	defer mu.Unlock()
	return len(voices) > 0 && !testMode
}

// wantedRate returns the rate the output should play at, or 0 when nothing
// plays.
func wantedRate() int {
	mu.Lock()
	defer mu.Unlock()
	return wantedRateLocked()
}

// primaryRate returns the rate of the voice the app marked primary last, or
// 0 when none plays.
func primaryRate() int {
	mu.Lock()
	defer mu.Unlock()
	return primaryRateLocked()
}

// mixFor mixes into buf for an output open at latency lat and playing at
// the rate at, and reports whether anything plays; ok is false, and it
// mixes nothing, once tests mix by hand or the latency changed.
func mixFor(buf []float32, lat Latency, at int) (busy, ok bool) {
	mu.Lock()
	defer mu.Unlock()
	if testMode || latency != lat {
		return false, false
	}
	return mixLocked(buf, at), true
}

// run opens the device while anything plays, and mixes into it.
func run() {
	for {
		for !active() {
			parked.Store(true)
			<-wake
			parked.Store(false)
		}
		lat := outputLatency()
		want := wantedRate()
		if want == 0 {
			want = sampleRate
		}
		dev, n, at, err := openOutput(lat.ahead(), want)
		if err != nil && want != sampleRate {
			// The device does not take that rate: the default one will.
			dev, n, at, err = openOutput(lat.ahead(), sampleRate)
		}
		if err != nil {
			setErr(err)
			dev, n, at = newNullDevice(err != errUnsupported, want), max(2, want/100), want
			// It holds nothing: what it takes is heard as it takes it.
			setHeld(0)
		} else {
			setErr(nil)
			setHeld(int64(float64(lat.ahead()) * float64(at) / float64(time.Second)))
		}
		outputRate.Store(int64(at))
		buf := make([]float32, n*channels)
		idle := time.Duration(0)
		per := frames(int64(n), at)
		for {
			if r := primaryRate(); r != 0 && r != want {
				// The app marked a voice of another rate primary: the output
				// opens again at its rate. Without one, it keeps the rate it
				// opened at while anything plays, rather than open again,
				// dropping what it held, as the voice that started it ends.
				break
			}
			busy, ok := mixFor(buf, lat, at)
			if !ok {
				break
			}
			// write blocks in C, keeping the P, which the runtime would
			// take back every 10 ms, waking more often after.
			runtime.Gosched()
			if err := dev.write(buf); err != nil {
				// Lost, or a null device trying the real one again.
				break
			}
			if busy {
				idle = 0
			} else if idle += per; idle >= idleClose {
				break
			}
		}
		outputRate.Store(0)
		dev.close()
	}
}

var errUnsupported = errors.New("audio: no audio output on this platform")

// nullFrames is how many frames a null device takes at a time: 10 ms.
const nullFrames = sampleRate / 100

// A nullDevice plays nothing, on time: players still end when they would
// have. One standing in for a device that failed to open fails after a
// while, so that the output tries the device again.
type nullDevice struct {
	rate  int
	next  time.Time
	retry time.Time
	// now and sleep are its clock, which tests replace.
	now   func() time.Time
	sleep func(time.Duration)
}

func newNullDevice(retry bool, rate int) *nullDevice {
	d := &nullDevice{rate: rate, next: time.Now(), now: time.Now, sleep: time.Sleep}
	if retry {
		d.retry = d.next.Add(2 * time.Second)
	}
	return d
}

var errRetry = errors.New("audio: try the device again")

func (d *nullDevice) write(samples []float32) error {
	now := d.now()
	if !d.retry.IsZero() && now.After(d.retry) {
		return errRetry
	}
	if now.Sub(d.next) > 100*time.Millisecond {
		// Behind, as after a sleep: don't hurry to catch up.
		d.next = now
	}
	d.next = d.next.Add(frames(int64(len(samples)/channels), d.rate))
	d.sleep(d.next.Sub(d.now()))
	return nil
}

func (d *nullDevice) close() {}
