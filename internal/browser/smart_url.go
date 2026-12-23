package browser

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"
)

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

func isPrivateOrLocalHost(host string) bool {
	if host == "" || host == "localhost" ||
		strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") {
		return true
	}
	// Strip IPv6 zone if present.
	if idx := strings.IndexByte(host, '%'); idx >= 0 {
		host = host[:idx]
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() ||
		addr.IsInterfaceLocalMulticast() || cgnatPrefix.Contains(addr) {
		return true
	}
	return false
}

func validateSmartURL(domain string, raw string, allowLoopbackForTest bool, pages ...string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("empty URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("unsupported URL scheme %q: only http and https are allowed", u.Scheme)
	}
	if u.User != nil {
		return errors.New("URL must not contain credentials")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return errors.New("URL missing host")
	}
	if allowLoopbackForTest {
		return nil
	}
	if isPrivateOrLocalHost(host) {
		return fmt.Errorf("host %q is blocked (loopback/private/local addresses are not allowed)", host)
	}
	if scheme != "https" || u.Port() != "" || (domain != host && !slices.Contains(pages, raw)) || !strings.EqualFold(host, u.Host) {
		return errors.New("outside registered HTTPS origins")
	}
	return nil
}
