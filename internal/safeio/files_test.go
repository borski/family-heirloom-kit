package safeio

import (
	"crypto/sha256"
	"os"
	"strings"
	"testing"
)

func TestInstallVerifiesMovedBytesAndRecoversWithoutClobbering(t *testing.T) {
	const name = "archive.json"
	const backup = "backup"
	const draft = "draft"
	digest := sha256.Sum256([]byte("demo"))
	for _, tc := range []struct{ original, concurrent string }{
		{"edit", ""}, {"demo", ""}, {"edit", "later"}, {"demo", "later"},
	} {
		t.Chdir(t.TempDir())
		if err := os.WriteFile(backup, []byte(tc.original), 0644); err != nil {
			t.Fatal(err)
		}
		if tc.concurrent != "" {
			if err := os.WriteFile(draft, []byte("draft"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte(tc.concurrent), 0600); err != nil {
				t.Fatal(err)
			}
		}
		// A missing draft also exercises recovery after a successful hash check.
		err := installMoved(name, draft, backup, digest)
		if err == nil || tc.original == "edit" && !strings.Contains(err.Error(), "changed during replacement") {
			t.Fatal("unexpected import result", tc, err)
		}
		path := name
		if tc.concurrent != "" {
			path = backup
			if data, e := Read(name); e != nil || string(data) != tc.concurrent || !strings.Contains(err.Error(), backup) {
				t.Fatal("lost the second save or recovery path", tc, err)
			}
		} else if _, e := os.Lstat(backup); !os.IsNotExist(e) {
			t.Fatal("backup still present after recovery", e)
		}
		if data, e := Read(path); e != nil || string(data) != tc.original {
			t.Fatal("lost original bytes", tc, e)
		}
		if info, e := os.Stat(path); e != nil || info.Mode().Perm() != 0600 {
			t.Fatal("original is not private", tc, e)
		}
	}
}

func TestInstallPublishesOnlyCompleteDraftAndRemovesDemoBackup(t *testing.T) {
	t.Chdir(t.TempDir())
	const name = "archive.json"
	demo := []byte("demo")
	if err := Install(name, demo, nil); err != nil {
		t.Fatal(err)
	}
	if err := Install(name, []byte("unexpected"), nil); err == nil {
		t.Fatal("replaced a new file")
	}
	digest := sha256.Sum256(demo)
	if err := Install(name, []byte("draft"), &digest); err != nil {
		t.Fatal(err)
	}
	if data, err := Read(name); err != nil || string(data) != "draft" {
		t.Fatal("wrong draft", err)
	}
	if files, err := os.ReadDir("."); err != nil || len(files) != 1 {
		t.Fatal("left an import backup", files, err)
	}
}
