package browser

import (
	"net/url"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const (
	RouteOK           = ""
	RouteVerification = "verification"
	RouteLogin        = "login_required"
)

// MainFrameURL reads the top-level frame URL via CDP Page.getFrameTree without injecting JS.
func MainFrameURL(page *rod.Page) (string, error) {
	tree, err := (proto.PageGetFrameTree{}).Call(page.Timeout(3 * time.Second))
	if err != nil || tree == nil || tree.FrameTree == nil || tree.FrameTree.Frame == nil {
		return "", err
	}
	return tree.FrameTree.Frame.URL, nil
}

// ClassifyPath classifies a URL path by path segments only (ignoring query params).
func ClassifyPath(escapedPath string) string {
	path := strings.ToLower(escapedPath)
	for _, seg := range strings.Split(path, "/") {
		switch seg {
		case "captcha", "verify", "security-verify", "risk-verify", "challenge":
			return RouteVerification
		}
	}
	for _, seg := range strings.Split(path, "/") {
		switch seg {
		case "login", "login.html", "website-login":
			return RouteLogin
		}
	}
	return RouteOK
}

// ClassifyRoute classifies a URL by host and escaped path only (never query params,
// so redirect=/verify on a login page is not misclassified as a verification challenge).
func ClassifyRoute(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return RouteOK
	}
	host := strings.ToLower(u.Hostname())
	if strings.HasPrefix(host, "verify.") || strings.HasPrefix(host, "captcha.") {
		return RouteVerification
	}
	return ClassifyPath(u.EscapedPath())
}

// CheckRoute inspects the page's main frame URL via pure CDP and returns
// RouteVerification, RouteLogin, or RouteOK.
func CheckRoute(page *rod.Page) string {
	rawURL, err := MainFrameURL(page)
	if err != nil || rawURL == "" {
		return RouteOK
	}
	return ClassifyRoute(rawURL)
}
