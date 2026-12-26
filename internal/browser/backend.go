package browser

import (
	"context"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"golang.org/x/net/publicsuffix"
)

// Same-site is only an upper bound. A grant still pins each document, the
// caller origin and the destination of the final mutation separately.
func (d *Session) backendURL(raw string) bool {
	if len(raw) > 2048 || ClassifyRoute(raw) != RouteOK || strings.ContainsAny(raw, "\\#\r\n\t") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" || u.Path == "" || u.RawPath != "" ||
		strings.ContainsAny(u.Path, "\\\r\n\t") || path.Clean(u.Path) != strings.TrimSuffix(u.Path, "/") && u.Path != "/" {
		return false
	}
	if d.AllowLoopbackSmartURL && strings.HasPrefix(d.Host, "127.0.0.1:") {
		return u.Scheme == "http" && u.Hostname() == "127.0.0.1" && u.Port() != ""
	}
	origin := "https://" + u.Host + "/"
	canonical, ok := ConnectHome(origin)
	if !ok || canonical != origin || u.Scheme != "https" || !strings.HasPrefix(raw, origin) {
		return false
	}
	if u.Host == d.Host {
		return true
	}
	a, e := publicsuffix.EffectiveTLDPlusOne(d.Host)
	b, f := publicsuffix.EffectiveTLDPlusOne(u.Host)
	return e == nil && f == nil && a == b
}

func originOf(u *url.URL) string { return u.Scheme + "://" + u.Host + "/" }

func (d *Session) bindBackend(w *social.BrowserWork, c social.BrowserArgs) bool {
	b := c.Backend
	if c.Action != "open" || c.Authorize == nil || w.Page != nil || w.Document != "" || w.SubmitOrigin != "" ||
		len(b.Pages) > 12 || len(b.Prepare) > 8 || !d.backendURL(c.URL) {
		return false
	}
	entry, _ := url.Parse(c.URL)
	origin := originOf(entry)
	pages := []string{c.URL}
	for _, raw := range b.Pages {
		if !strings.HasPrefix(raw, origin) || !d.backendURL(raw) || slices.Contains(pages, raw) {
			return false
		}
		pages = append(pages, raw)
	}
	if b.CheckURL != "" && (!d.backendURL(b.CheckURL) || !independent(c.URL, b.CheckURL, "") || slices.Contains(pages, b.CheckURL)) {
		return false
	}
	submit := b.SubmitOrigin
	if submit == "" {
		submit = origin
	}
	u, err := url.Parse(submit)
	if err != nil || !d.backendURL(submit) || submit != originOf(u) {
		return false
	}
	// Explicit POST-only preparation endpoints (e.g. an app's validation call).
	// No wildcard paths or query parameters. Never infer permissions from HTML.
	prepare := slices.Clone(b.Prepare)
	for _, raw := range prepare {
		if !d.backendURL(raw) || strings.ContainsAny(raw, "?*") || strings.HasSuffix(raw, "/") {
			return false
		}
	}
	scope := social.PageScope{Document: c.URL, Pages: pages, CheckURL: b.CheckURL, AllowForm: true, AllowPrepare: len(prepare) > 0, RequireRequest: true, IndependentWitness: true}
	if b.Record != "" {
		if b.CheckURL == "" || !social.Valid(b.Record, 256) || !social.Valid(b.Before, 512) || len(b.After) > 512 || b.Before == b.After || b.Record == w.Account {
			return false
		}
		scope.Record = b.Record
		scope.CheckPage = recordCheck(*b, w.Account, c.URL)
	} else if b.Before != "" || b.After != "" {
		return false
	}
	w.Blocked = make(chan string, 16)
	w.SubmitOrigin = origin
	scope.PageRequest = func(u *url.URL, method string, final bool) bool {
		if method == "POST" && slices.Contains(prepare, u.String()) {
			return !final && w.PrepareActive.Load()
		}
		return final && originOf(u) == submit && slices.Contains([]string{"POST", "PUT", "PATCH", "DELETE"}, method)
	}
	w.PageScope = scope
	return true
}

// The independent view has a separate GET-only document grant. It never
// becomes a writable navigation target on the original tab.
func readWitness(ctx context.Context, p *rod.Page, raw string, check func(*rod.Page) bool) bool {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	tab, err := p.Browser().Context(ctx).Page(proto.TargetCreateTarget{Background: true})
	if err != nil {
		return false
	}
	defer tab.Close()
	if !guardPage(tab, &social.BrowserWork{PageScope: social.PageScope{Document: raw}}, true) || tab.Navigate(raw) != nil || tab.WaitLoad() != nil {
		return false
	}
	// Allow a short hydration interval, but never accept a different route.
	for i := 0; i < 6; i++ {
		landed, err := MainFrameURL(tab)
		if err != nil || landed != raw || ClassifyRoute(landed) != RouteOK {
			return false
		}
		if check(tab) {
			current, err := MainFrameURL(tab)
			return err == nil && current == raw
		}
		if i < 5 && Sleep(ctx, 200*time.Millisecond) != nil {
			return false
		}
	}
	return false
}

// Report blocked destinations to the Agent only. No body, query, cookies,
// header values, long path segments or automatic permission changes.
var publicPath = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^(/([a-z][a-z_-]{0,19}|v[0-9]{1,2})){1,8}$`)
})

func hintBlocked(ch chan string, r *proto.NetworkRequest) {
	if ch == nil {
		return
	}
	method := r.Method
	if method == "OPTIONS" {
		for k, v := range r.Headers {
			if strings.EqualFold(k, "Access-Control-Request-Method") {
				method = v.Str()
			}
		}
	}
	if !slices.Contains([]string{"POST", "PUT", "PATCH", "DELETE"}, method) {
		return
	}
	u, err := url.Parse(r.URL)
	if err != nil || u.User != nil || u.Host == "" || len(u.Host) > 253 {
		return
	}
	hint := method + " " + originOf(u)
	if publicPath().MatchString(u.EscapedPath()) {
		hint += strings.TrimPrefix(u.Path, "/")
	}
	select {
	case ch <- hint:
	default:
	}
}

func (d *Session) reportBlocked(ch chan string, snap map[string]any) {
	var hints []string
	for n := len(ch); n > 0; n-- {
		hint := <-ch
		_, dest, _ := strings.Cut(hint, " ")
		if len(hints) < 5 && d.backendURL(dest) && !slices.Contains(hints, hint) {
			hints = append(hints, hint)
		}
	}
	if len(hints) > 0 {
		snap["blocked"] = hints
	}
}
