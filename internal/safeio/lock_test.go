//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package safeio

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
)

func TestProjectLock(t *testing.T) {
	const name = ".heirloom.lock"
	if os.Getenv("HEIRLOOM_TEST_LOCK") == "child" {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if !errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB), syscall.EWOULDBLOCK) {
			t.Fatal("second process obtained the project lock")
		}
		return
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile(name, nil, 0644); err != nil {
		t.Fatal(err)
	}
	lock, err := Lock(".")
	if err != nil {
		t.Fatal(err)
	}
	if info, err := lock.Stat(); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("insecure lock", err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestProjectLock$")
	cmd.Env = append(os.Environ(), "HEIRLOOM_TEST_LOCK=child")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(name, "original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("original", name); err != nil {
		t.Fatal(err)
	}
	if f, err := Lock("."); err == nil {
		f.Close()
		t.Fatal("followed a lock symlink")
	}
}
