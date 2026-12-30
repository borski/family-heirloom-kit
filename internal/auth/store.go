// Package auth manages user-provided sessions separately from the archive.
// Neither the publisher nor the research board reads this private cache.
package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/borski/family-heirloom-kit/internal/safeio"
)

const store = ".cache/sessions.json"

type cookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires"`
	HTTPOnly bool    `json:"httpOnly"`
	Secure   bool    `json:"secure"`
	SameSite string  `json:"sameSite"`
}

type state struct {
	Cookies []cookie          `json:"cookies"`
	Origins []json.RawMessage `json:"origins"`
}

var invalid = errors.New("invalid or unsupported cookie data")
var domain = regexp.MustCompile(`^\.?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
var restricted = regexp.MustCompile(`(?i)(^|\.)(familysearch|ancestry|ancestrylibrary|ancestryinstitution|geni|gedmatch|myheritage|23andme|familytreedna)\.`)

func checkDomain(host string) error {
	if restricted.MatchString(host) {
		return errors.New("this service is for manual lookup or personal exports only")
	}
	return nil
}

func (c *cookie) normalize() error {
	c.Domain = strings.ToLower(c.Domain)
	if c.Path == "" {
		c.Path = "/"
	}
	if c.Name == "" || !domain.MatchString(c.Domain) || !strings.HasPrefix(c.Path, "/") ||
		strings.ContainsAny(c.Name+c.Value+c.Path, "\x00\r\n\t") || c.Expires < -1 {
		return invalid
	}
	if c.Expires == 0 {
		c.Expires = -1
	}
	switch strings.ToLower(c.SameSite) {
	case "", "unspecified", "lax":
		c.SameSite = "Lax"
	case "strict":
		c.SameSite = "Strict"
	case "none", "no_restriction":
		c.SameSite = "None"
	default:
		return invalid
	}
	return nil
}

func parse(data []byte) ([]cookie, error) {
	var result []cookie
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		var rows []struct {
			cookie
			ExpirationDate float64 `json:"expirationDate"`
			Session        bool    `json:"session"`
			HostOnly       *bool   `json:"hostOnly"`
			PartitionKey   any     `json:"partitionKey"`
		}
		if json.Unmarshal(data, &rows) != nil {
			return nil, invalid
		}
		for _, row := range rows {
			if row.PartitionKey != nil {
				return nil, errors.New("export only unpartitioned cookies for the selected site")
			}
			c := row.cookie
			if row.HostOnly != nil {
				c.Domain = strings.TrimPrefix(c.Domain, ".")
				if !*row.HostOnly {
					c.Domain = "." + c.Domain
				}
			}
			if row.Session {
				c.Expires = -1
			} else if row.ExpirationDate != 0 {
				c.Expires = row.ExpirationDate
			}
			result = append(result, c)
		}
	} else {
		for line := range strings.SplitSeq(string(data), "\n") {
			line = strings.TrimSuffix(line, "\r")
			line, httpOnly := strings.CutPrefix(line, "#HttpOnly_")
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.Split(line, "\t")
			if len(parts) != 7 {
				return nil, invalid
			}
			subdomains, err1 := strconv.ParseBool(parts[1])
			secure, err2 := strconv.ParseBool(parts[3])
			expires, err3 := strconv.ParseInt(parts[4], 10, 64)
			if err1 != nil || err2 != nil || err3 != nil {
				return nil, invalid
			}
			host := strings.TrimPrefix(parts[0], ".")
			if subdomains {
				host = "." + host
			}
			result = append(result, cookie{Name: parts[5], Value: parts[6], Domain: host, Path: parts[2],
				Expires: float64(expires), HTTPOnly: httpOnly, Secure: secure})
		}
	}
	return result, nil
}

func load() (state, error) {
	empty := state{Cookies: []cookie{}, Origins: []json.RawMessage{}}
	info, err := os.Lstat(".cache")
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err != nil || !info.IsDir() {
		return empty, errors.New("use a private .cache directory, not a link")
	}
	data, err := safeio.Read(store)
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	var current state
	if err != nil || json.Unmarshal(data, &current) != nil || current.Cookies == nil || current.Origins == nil {
		return empty, errors.New("cannot read private session cache")
	}
	for i := range current.Cookies {
		if err := current.Cookies[i].normalize(); err != nil {
			return empty, invalid
		}
	}
	return current, nil
}

func save(incoming []cookie) error {
	if len(incoming) == 0 {
		return errors.New("no cookies to save")
	}
	for _, c := range incoming {
		if err := checkDomain(c.Domain); err != nil {
			return err
		}
	}
	lock, err := safeio.Lock(".")
	if err != nil {
		return err
	}
	defer lock.Close()
	current, err := load()
	if err != nil {
		return err
	}
	lookup := map[[3]string]int{}
	merged := []cookie{}
	for _, c := range append(current.Cookies, incoming...) {
		if err := c.normalize(); err != nil {
			return err
		}
		id := [3]string{c.Domain, c.Path, c.Name}
		if i, ok := lookup[id]; ok {
			merged[i] = c
		} else {
			lookup[id] = len(merged)
			merged = append(merged, c)
		}
	}
	current.Cookies = merged
	b, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return invalid
	}
	if err := os.Mkdir(".cache", 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return errors.New("cannot create private session directory")
	}
	if err := os.Chmod(".cache", 0700); err != nil {
		return errors.New("cannot secure private session directory")
	}
	// Protect standalone caches too. Never replace a project's own ignore file.
	const ignore = ".cache/.gitignore"
	if info, err := os.Lstat(ignore); errors.Is(err, fs.ErrNotExist) {
		if err := safeio.Install(ignore, []byte("*\n"), nil); err != nil {
			return errors.New("cannot protect private session cache from Git")
		}
	} else if err != nil || !info.Mode().IsRegular() {
		return errors.New("expected a regular .cache/.gitignore file")
	}
	if err := safeio.Replace(store, append(b, '\n')); err != nil {
		return errors.New("cannot write private session cache")
	}
	return nil
}

func Import(path string) error {
	data, err := safeio.Read(path)
	if err != nil {
		return errors.New("cannot read cookie export")
	}
	cookies, err := parse(data)
	if err != nil {
		return err
	}
	return save(cookies)
}

func Status(out io.Writer) error {
	current, err := load()
	if err != nil {
		return err
	}
	if len(current.Cookies) == 0 {
		_, err = fmt.Fprintln(out, "No saved sessions.")
		return err
	}
	type counts struct{ active, session, expired int }
	byDomain := map[string]counts{}
	now := float64(time.Now().Unix())
	for _, c := range current.Cookies {
		host := strings.TrimPrefix(c.Domain, ".")
		n := byDomain[host]
		switch {
		case c.Expires < 0:
			n.session++
		case c.Expires <= now:
			n.expired++
		default:
			n.active++
		}
		byDomain[host] = n
	}
	for _, host := range slices.Sorted(maps.Keys(byDomain)) {
		n := byDomain[host]
		total := n.active + n.session + n.expired
		unit := "cookies"
		if total == 1 {
			unit = "cookie"
		}
		if _, err := fmt.Fprintf(out, "%s: %d %s (%d unexpired, %d session, %d expired)\n",
			host, total, unit, n.active, n.session, n.expired); err != nil {
			return err
		}
	}
	return nil
}
