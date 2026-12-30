//go:build !darwin && !dragonfly && !freebsd && !illumos && !linux && !netbsd && !openbsd

package safeio

import "testing"

func TestUnsupportedLockFailsClosed(t *testing.T) {
	if lock, err := Lock(t.TempDir()); err == nil || lock != nil {
		t.Fatal("project writer ran without a lock")
	}
}
