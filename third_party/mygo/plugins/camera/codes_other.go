//go:build !darwin && !android

package camera

import "errors"

// supported says there is a system reader: Windows, Linux and browsers have
// none.
const supported = false

// prepare has no system reader here: Windows, Linux and browsers have none of
// their own.
func prepare([]byte) (job, error) {
	return nil, errors.ErrUnsupported
}
