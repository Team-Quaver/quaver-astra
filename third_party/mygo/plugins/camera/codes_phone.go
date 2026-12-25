//go:build ios || android

package camera

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/egoist/mygo"
)

// supported says there is a system reader.
const supported = true

// prepare writes the image to a file of the app's temporary directory, which
// the host reads off its main thread: the bytes don't cross the bridge as
// JSON, which the host parses on its main thread.
func prepare(data []byte) (job, error) {
	f, err := os.CreateTemp("", "mygo-codes-*")
	if err != nil {
		return nil, err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return nil, err
	}
	return hostJob(f.Name()), nil
}

// hostJob is an image's file, which the host reads: Vision in the Swift host,
// ZXing in the Kotlin one.
type hostJob string

func (p hostJob) run() ([]string, error) {
	defer p.drop()
	var r struct {
		Codes []string `json:"codes"`
	}
	// The host is waited for even once ReadCodes no longer waits, so that it
	// reads one image at a time.
	err := mygo.Native(pluginID).Call(context.Background(), "readCodes", map[string]any{"path": string(p)}, &r)
	var ne *mygo.NativeError
	if errors.As(err, &ne) && ne.Code == "BadImage" {
		return nil, fmt.Errorf("%w: %w", ErrBadImage, err)
	}
	return r.Codes, err
}

func (p hostJob) drop() { os.Remove(string(p)) }
