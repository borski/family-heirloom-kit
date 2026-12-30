package auth

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/chromedp/cdproto/network"
)

func TestLoginUsesPrivateDebuggingPipe(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	bin := filepath.Join(dir, "fake-browser")
	// Record only the local launch flags. Never start a browser or sign in.
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > flags\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHROME_BIN", bin)
	if err := Login("https://one.example", &bytes.Buffer{}); err == nil {
		t.Fatal("unexpected successful login")
	}
	flags, err := os.ReadFile("flags")
	if err != nil || !bytes.Contains(flags, []byte("--remote-debugging-pipe\n")) ||
		bytes.Contains(flags, []byte("--remote-debugging-port")) || bytes.Contains(flags, []byte("--remote-debugging-address")) {
		t.Fatal("expected a private debugging pipe, not a listening socket", err)
	}
}

func TestConcurrentSavesKeepEverySession(t *testing.T) {
	t.Chdir(t.TempDir())
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			if err := save([]cookie{{Name: fmt.Sprintf("sample%d", i), Domain: "one.example"}}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var out bytes.Buffer
	if err := Status(&out); err != nil || !strings.Contains(out.String(), "16 cookies") {
		t.Fatal("a concurrent save lost a session", err)
	}
}

func TestCacheIgnoresSessionsByDefault(t *testing.T) {
	t.Chdir(t.TempDir())
	const ignore = ".cache/.gitignore"
	incoming := []cookie{{Name: "sample", Domain: "one.example"}}
	if err := save(incoming); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(ignore); err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		t.Fatal("expected an owner-only ignore file", err)
	}
	if data, err := os.ReadFile(ignore); err != nil || string(data) != "*\n" {
		t.Fatal("cache contents could enter Git", err)
	}
	const custom = "# Private cache\n*\n"
	if err := os.WriteFile(ignore, []byte(custom), 0600); err != nil {
		t.Fatal(err)
	}
	if err := save(incoming); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(ignore); err != nil || string(data) != custom {
		t.Fatal("overwrote project ignore rules", err)
	}
}

func TestImportAndStatus(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir(".cache", 0755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Status(&out); err != nil || out.String() != "No saved sessions.\n" {
		t.Fatal("bad empty status")
	}
	const editor = `[
		{"domain":".one.example","name":"first","value":"fixture-A","path":"/","expirationDate":4102444800,"sameSite":"no_restriction","secure":true,"httpOnly":true},
		{"domain":"two.example","name":"second","value":"fixture-B","hostOnly":true,"session":true,"sameSite":"unspecified"}
	]`
	const netscape = "# Netscape HTTP Cookie File\n#HttpOnly_.one.example\tTRUE\t/\tTRUE\t1\tfirst\tfixture-C\n" +
		"three.example\tFALSE\t/records\tFALSE\t0\tthird\tfixture-D\n" +
		"one.example\tTRUE\t/other\tTRUE\t4102444800\tfirst\tfixture-E\n"
	for name, data := range []string{editor, netscape} {
		path := []string{"editor.json", "cookies.txt"}[name]
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if err := Import(path); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(store)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("session cache must be owner-only")
		}
		if info, err := os.Stat(".cache"); err != nil || info.Mode().Perm() != 0700 {
			t.Fatal("session directory must be owner-only")
		}
		if name == 0 {
			s, err := load()
			if err != nil || len(s.Cookies) != 2 || s.Cookies[0].SameSite != "None" || s.Cookies[0].Expires != 4102444800 || s.Cookies[1].Expires != -1 {
				t.Fatal("bad Cookie-Editor conversion")
			}
		}
	}
	s, err := load()
	if err != nil || s.Origins == nil || len(s.Cookies) != 4 || !s.Cookies[0].HTTPOnly || s.Cookies[0].Value != "fixture-C" || s.Cookies[1].Value != "fixture-B" {
		t.Fatal("failed to merge cookies by domain, name and path")
	}
	out.Reset()
	if err := Status(&out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "fixture-") || strings.Contains(out.String(), "first") ||
		out.String() != "one.example: 2 cookies (1 unexpired, 0 session, 1 expired)\n"+
			"three.example: 1 cookie (0 unexpired, 1 session, 0 expired)\n"+
			"two.example: 1 cookie (0 unexpired, 1 session, 0 expired)\n" {
		t.Fatal("status must contain only domain names and expiry counts")
	}
	if err := os.WriteFile("broken", []byte("bad fixture-A data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Import("broken"); err == nil || strings.Contains(err.Error(), "fixture-") {
		t.Fatal("invalid data leaked or accepted")
	}
	after, err := load()
	if err != nil || len(after.Cookies) != 4 {
		t.Fatal("bad input damaged saved sessions")
	}
}

func TestRestrictedDomainsOnLoginAndImport(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, host := range []string{"www.FamilySearch.org", "ancestry.co.uk", "search.gedmatch.ca", "myheritage.es", "23andme.org", "familytreedna.com.au",
		"www.AncestryLibrary.com", "search.ancestryinstitution.co.uk", "geni.com", "www.GENI.com"} {
		if _, err := siteURL("https://" + host); err == nil {
			t.Fatal("allowed a restricted host", host)
		}
		for _, payload := range []string{
			`[{"domain":"allowed.example","name":"one"},{"domain":".` + host + `","name":"two","value":"private-fixture"}]`,
			"#HttpOnly_." + host + "\tTRUE\t/\tTRUE\t0\tname\tprivate-fixture\n",
		} {
			if err := os.WriteFile("export", []byte(payload), 0600); err != nil {
				t.Fatal(err)
			}
			err := Import("export")
			if err == nil || !strings.Contains(err.Error(), "manual lookup") || strings.Contains(err.Error(), "private-fixture") {
				t.Fatal("expected a clean policy rejection", host)
			}
			if _, err := os.Stat(store); !os.IsNotExist(err) {
				t.Fatal("partially imported a restricted batch")
			}
		}
	}
	if _, err := siteURL("https://notancestry.example"); err != nil {
		t.Fatal("matched part of an unrelated domain label", err)
	}
}

func TestIsolatedScope(t *testing.T) {
	for _, site := range []string{"jewishgen", "jri-poland", "https://www.example.org/records"} {
		if _, err := siteURL(site); err != nil {
			t.Fatal(err)
		}
	}
	for _, site := range []string{"file:///private", "http://example.org", "https://name@example.org", "https://example.org/?private", "https://www.familysearch.org", "https://gedmatch.com"} {
		if _, err := siteURL(site); err == nil {
			t.Fatal("allowed an unsafe site")
		}
	}
	input := []*network.Cookie{
		{Domain: ".example.org"}, {Domain: "www.example.org"}, {Domain: "other.example.org"},
		{Domain: ".example.org.invalid"}, {Domain: ".ample.org"}, {Domain: "example.org"},
		{Domain: ".example.org", PartitionKeyOpaque: true},
	}
	if got := forSite("www.example.org", input); len(got) != 2 {
		t.Fatal("included an unrelated site")
	}
	t.Chdir(t.TempDir())
	if err := os.Symlink(t.TempDir(), ".cache"); err != nil {
		t.Fatal(err)
	}
	if err := save([]cookie{{Name: "test", Domain: "one.example"}}); err == nil {
		t.Fatal("followed a cache link")
	}
}
