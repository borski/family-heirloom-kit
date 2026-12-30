//go:build !darwin && !dragonfly && !freebsd && !illumos && !linux && !netbsd && !openbsd

package safeio

import (
	"errors"
	"os"
)

// Lock fails closed on platforms without the project's advisory file lock.
func Lock(dir string) (*os.File, error) {
	return nil, errors.New("project locking is not supported on this platform")
}
