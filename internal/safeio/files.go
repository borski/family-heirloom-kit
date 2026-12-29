// Package safeio handles private inputs and atomic single-file replacements.
package safeio

import (
	"errors"
	"os"
	"path/filepath"
)

func Read(name string) ([]byte, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular file, not a link or device")
	}
	return os.ReadFile(name)
}

func Replace(name string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".checks-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}
