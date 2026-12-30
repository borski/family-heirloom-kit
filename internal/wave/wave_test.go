package wave

import (
	"os"
	"path/filepath"
	"testing"
)

func TestManifestCaseCollision(t *testing.T) {
	for _, name := range []string{"Manifest.json", "MANIFEST.JSON", "wave/MaNiFeSt.JsOn"} {
		root := t.TempDir()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("evidence"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, write := range []bool{false, true} {
			if Verify(root, write) == nil {
				t.Fatal("accepted reserved evidence filename", name)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != "evidence" {
				t.Fatal("overwrote evidence", name, err)
			}
		}
	}
}

func TestManifest(t *testing.T) {
	root := t.TempDir()
	put := func(name, text string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("one/log.md", "[frame](../two/frame%201.txt#p)")
	put("two/frame 1.txt", "abc")
	if Verify(root, false) == nil {
		t.Fatal("missing manifest accepted")
	}
	for _, write := range []bool{true, false} {
		if err := Verify(root, write); err != nil {
			t.Fatal(err)
		}
	}
	put("two/frame 1.txt", "changed")
	if Verify(root, false) == nil {
		t.Fatal("manifest drift")
	}
	for _, bad := range []string{"changed", `<img src="../absent">`, "[scan](%2foutside)", "[scan](../../outside)"} {
		put("one/log.md", bad)
		if Verify(root, true) == nil {
			t.Fatal("accepted duplicate or invalid link")
		}
	}
}
