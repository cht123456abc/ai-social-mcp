package browser

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
)

// builtinDomainAllowlist restricts social_browser(action=open) on built-in
// platforms to each platform's official domains so logged-in sessions cannot be
// steered to unrelated sites.
var builtinDomainAllowlist = map[string][]string{
	"xiaohongshu":     {"xiaohongshu.com", "xhscdn.com"},
	"douyin":          {"douyin.com", "iesdouyin.com", "bytedance.com", "oceanengine.com"},
	"wechat_channels": {"channels.weixin.qq.com", "weixin.qq.com", "qq.com"},
	"bilibili":        {"bilibili.com", "biligame.com", "hdslb.com"},
	"x":               {"x.com", "twitter.com", "twimg.com", "t.co"},
}

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

func hostMatchesDomain(host, domain string) bool {
	return host == domain || strings.HasSuffix(host, "."+domain)
}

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

func basePlatform(platform string) string {
	base, _, _ := strings.Cut(platform, ":")
	return base
}

// ValidateSmartURL validates a target URL for social_browser(action=open).
// Built-in platforms (including multi-account platform:profile slots) enforce
// official domain allowlists; extra platforms permit public http(s) URLs while
// blocking file://, credentials, and private/loopback SSRF.
func ValidateSmartURL(platform, raw string, allowLoopbackForTest bool) error {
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
	if allowed, ok := builtinDomainAllowlist[basePlatform(platform)]; ok {
		for _, domain := range allowed {
			if hostMatchesDomain(host, domain) {
				return nil
			}
		}
		return fmt.Errorf("host %q is outside %s official domain allowlist (%s)", host, platform, strings.Join(allowed, ", "))
	}
	return nil
}
