package main

import (
	"os"
	"testing"
)

func TestShowcaseExcludesBuildDigests(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("stage/demo", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("stage/demo/.heirloom-build.json", []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if install("stage") == nil {
		t.Fatal("installed private build data")
	}
}

func TestInstallRequiresShowcaseMarker(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir(".checks-showcase", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".checks-showcase/keep", []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("stage", 0700); err != nil {
		t.Fatal(err)
	}
	if install("stage") == nil {
		t.Fatal("replaced an unmarked directory")
	}
	if err := os.Symlink("keep", ".checks-showcase/.heirloom-showcase"); err != nil {
		t.Fatal(err)
	}
	if install("stage") == nil {
		t.Fatal("trusted a marker link")
	}
	if b, err := os.ReadFile(".checks-showcase/keep"); err != nil || string(b) != "unrelated" {
		t.Fatal("lost an unrelated file")
	}
	if err := os.Rename(".checks-showcase", "preserved"); err != nil {
		t.Fatal(err)
	}
	if err := install("stage"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("replacement", 0700); err != nil {
		t.Fatal(err)
	}
	if err := install("replacement"); err != nil {
		t.Fatal("could not rebuild marked showcase", err)
	}
}
