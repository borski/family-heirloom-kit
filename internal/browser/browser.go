// Package browser finds a local browser without installing one.
package browser

import (
	"errors"
	"os"
	"os/exec"
)

func Path() (string, error) {
	if bin := os.Getenv("CHROME_BIN"); bin != "" {
		return exec.LookPath(bin)
	}
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"} {
		if bin, err := exec.LookPath(name); err == nil {
			return bin, nil
		}
	}
	return "", errors.New("set CHROME_BIN to a local Chrome or Chromium executable")
}
