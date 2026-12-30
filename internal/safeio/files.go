// Package safeio handles private inputs and atomic single-file replacements.
package safeio

import (
	"crypto/sha256"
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
	return replace(name, data, nil)
}

// Install accepts either an absent destination (nil) or the exact bytes
// observed before an import. A direct editor may not take the project lock.
func Install(name string, data []byte, previous *[sha256.Size]byte) error {
	if previous != nil {
		return replace(name, data, previous)
	}
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	created, statErr := f.Stat()
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		if current, e := os.Lstat(name); e == nil && statErr == nil && os.SameFile(created, current) {
			return errors.Join(err, os.Remove(name))
		}
		return err
	}
	return nil
}

func replace(name string, data []byte, previous *[sha256.Size]byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".checks-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if previous != nil {
		current, err := Read(name)
		if err != nil {
			return err
		}
		if sha256.Sum256(current) != *previous {
			return errors.New("destination changed during import")
		}
	}
	return os.Rename(f.Name(), name)
}
