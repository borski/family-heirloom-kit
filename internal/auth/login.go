package auth

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/borski/family-heirloom-kit/internal/browser"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

func siteURL(site string) (*url.URL, error) {
	switch strings.ToLower(site) {
	case "jewishgen":
		site = "https://www.jewishgen.org/"
	case "jri-poland":
		site = "https://jri-poland.org/"
	}
	u, err := url.Parse(site)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		!domain.MatchString(strings.ToLower(u.Host)) || strings.HasPrefix(u.Host, ".") {
		return nil, errors.New("use jewishgen, jri-poland or an HTTPS site without credentials, a query or a fragment")
	}
	u.Host = strings.ToLower(u.Host)
	for _, host := range []string{"familysearch.org", "ancestry.com", "gedmatch.com", "myheritage.com", "23andme.com", "23andme.org", "familytreedna.com"} {
		if u.Host == host || strings.HasSuffix(u.Host, "."+host) {
			return nil, errors.New("this service is for manual lookup or personal exports only")
		}
	}
	return u, nil
}

func forSite(host string, input []*network.Cookie) []cookie {
	var result []cookie
	for _, c := range input {
		if c.PartitionKey != nil || c.PartitionKeyOpaque {
			continue
		}
		d := strings.ToLower(c.Domain)
		if host != strings.TrimPrefix(d, ".") && !(strings.HasPrefix(d, ".") && strings.HasSuffix(host, d)) {
			continue
		}
		result = append(result, cookie{Name: c.Name, Value: c.Value, Domain: d, Path: c.Path, Expires: c.Expires,
			HTTPOnly: c.HTTPOnly, Secure: c.Secure, SameSite: string(c.SameSite)})
	}
	return result
}

// Login is the only path that opens an interactive browser. The exec allocator
// owns a fresh temporary profile and a private CDP pipe. It never attaches to
// an existing browser, opens a debugging port or reads the user's profile.
func Login(site string, out io.Writer) error {
	u, err := siteURL(site)
	if err != nil {
		return err
	}
	bin, err := browser.Path()
	if err != nil {
		return err
	}
	parent, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	allocator, release := chromedp.NewExecAllocator(parent,
		chromedp.ExecPath(bin), chromedp.NoFirstRun, chromedp.NoDefaultBrowserCheck,
		chromedp.Flag("no-sandbox", false), chromedp.Flag("disable-extensions", true),
		chromedp.Flag("disable-sync", true), chromedp.Flag("disable-background-networking", true),
		chromedp.Flag("use-mock-keychain", true), chromedp.Flag("password-store", "basic"))
	defer release()
	quiet := func(string, ...any) {}
	ctx, closeWindow := chromedp.NewContext(allocator, chromedp.WithLogf(quiet), chromedp.WithErrorf(quiet))
	defer closeWindow()
	fmt.Fprintf(out, "Sign in manually at %s. Press Enter to save this site's cookies or close the window. Ctrl-C cancels.\n", u.Host)
	if err := chromedp.Do(ctx, chromedp.Navigate(u.String())); err != nil {
		return errors.New("could not open the sign-in window")
	}
	enter := make(chan struct{})
	go func() {
		if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err == nil {
			close(enter)
		}
	}()
	// A closed window no longer answers CDP calls. Keep only the last
	// site-scoped snapshot in memory until close or explicit confirmation.
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	var last []cookie
	for {
		finish := false
		select {
		case <-parent.Done():
			return errors.New("login cancelled")
		case <-ctx.Done():
			if parent.Err() != nil {
				return errors.New("login cancelled")
			}
			return save(last)
		case <-enter:
			finish = true
		case <-ticker.C:
		}
		snapshot, cancel := context.WithTimeout(ctx, 5*time.Second)
		r, err := chromedp.Call(snapshot, network.GetCookies, network.GetCookiesParams{URLs: []string{u.String()}})
		cancel()
		if parent.Err() != nil {
			return errors.New("login cancelled")
		}
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, chromedp.ErrTargetDetached) || errors.Is(err, context.Canceled) {
				return save(last)
			}
			return errors.New("could not check this site's session, try pressing Enter before closing the window")
		}
		last = forSite(u.Host, r.Cookies)
		if finish {
			return save(last)
		}
	}
}
