// Package safeio handles private inputs and atomic single-file replacements.
package safeio

import (
	"crypto/sha256"
	"errors"
	"fmt"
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

// Install accepts either an absent destination (nil) or an untouched input.
// Link a complete draft into an empty slot, never over a direct editor's save.
func Install(name string, data []byte, previous *[sha256.Size]byte) error {
	dir, err := os.MkdirTemp(filepath.Dir(name), ".checks-import-*")
	if err != nil {
		return err
	}
	defer os.Remove(dir) // Never recursively remove a backup left for recovery.
	draft := filepath.Join(dir, "draft")
	defer os.Remove(draft)
	if err := os.WriteFile(draft, data, 0600); err != nil {
		return err
	}
	if previous == nil {
		return os.Link(draft, name)
	}
	backup := filepath.Join(dir, "backup")
	if err := os.Rename(name, backup); err != nil {
		return err
	}
	return installMoved(name, draft, backup, *previous)
}

// Verify the actual bytes moved aside, not an earlier read of the pathname.
// If another save fills the slot, keep both versions and report the backup.
func installMoved(name, draft, backup string, expected [sha256.Size]byte) error {
	restore := func(cause error) error {
		if err := os.Link(backup, name); err != nil {
			return errors.Join(cause, fmt.Errorf("original preserved at %s: %w", backup, err))
		}
		return errors.Join(cause, os.Remove(backup))
	}
	original, err := Read(backup)
	if err != nil {
		return restore(err)
	}
	if err := os.Chmod(backup, 0600); err != nil {
		return restore(err)
	}
	if sha256.Sum256(original) != expected {
		return restore(errors.New("destination changed during replacement"))
	}
	if err := os.Link(draft, name); err != nil {
		return restore(err)
	}
	// An editor may still hold the original file open after the move.
	if latest, err := Read(backup); err != nil || sha256.Sum256(latest) != expected {
		return errors.Join(err, fmt.Errorf("original changed during replacement, preserved at %s", backup))
	}
	return os.Remove(backup)
}
