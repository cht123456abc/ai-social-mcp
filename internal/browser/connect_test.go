package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

func TestConnectHome(t *testing.T) {
	for _, bad := range []string{"https://localhost", "https://169.254.169.254", "https://127.1", "https://0x7f.0x1", "https://[::1]", "https://demo.local", "http://demo.example", "file:///tmp", "https://u:p@demo.example", "https://demo.example:8443/", "https://demo.example/?token=secret", "https://demo.example/#data", "https://demo.example/profile", "https://a..b"} {
		if _, ok := ConnectHome(bad); ok {
			t.Error(bad)
		}
	}
	if h, ok := ConnectHome("https://DEMO.example:443"); !ok || h != "https://demo.example/" {
		t.Fatal(h)
	}
}

func TestConnectBrowser(t *testing.T) {
	var visits atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			visits.Add(1)
		}
		fmt.Fprint(w, "<body>Site</body>")
	}))
	defer site.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	d := NewCDPDriver("example", t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"))
	home := site.URL + "/"
	confirm := func(site *rod.Page, events <-chan *rod.Message) bool {
		if err := site.WaitLoad(); err != nil {
			t.Fatal(err)
		}
		b := site.Browser().Context(ctx)
		pages, err := b.Pages()
		if err != nil || len(pages) != 1 {
			t.Fatalf("expected only the login page, got %d: %v", len(pages), err)
		}
		popup, err := b.Page(proto.TargetCreateTarget{NewWindow: true})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan bool, 1)
		go func() { done <- waitForClose(site, events) }()
		if err := popup.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-done:
			t.Fatal("popup closed setup")
		case <-time.After(100 * time.Millisecond):
		}
		if err := site.Close(); err != nil {
			t.Fatal(err)
		}
		return <-done
	}
	r := d.connect(ctx, home, false, false, confirm)
	if r.Data["connected"] != true || r.Data["login"] != nil || d.Browser != nil || visits.Load() != 1 {
		t.Fatal(r, visits.Load())
	}
	// Re-login must open the site even when a saved profile exists.
	r = d.connect(ctx, home, false, false, func(site *rod.Page, events <-chan *rod.Message) bool {
		if err := site.WaitLoad(); err != nil {
			t.Fatal(err)
		}
		if err := site.Browser().Close(); err != nil {
			t.Fatal(err)
		}
		return waitForClose(site, events)
	})
	if r.Data["connected"] != true || r.Data["reused"] != nil || visits.Load() != 2 || d.Browser != nil {
		t.Fatal(r, visits.Load())
	}
	d.Chrome = "missing-chrome"
	r = d.connect(ctx, home, false, true, nil)
	if r.Data["reused"] != true || r.Data["connected"] != true || r.Data["wait_ms"] != int64(0) || visits.Load() != 2 {
		t.Fatal(r)
	}
	d = NewCDPDriver("example", t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"))
	child, stop := context.WithCancel(ctx)
	defer stop()
	r = d.connect(child, home, false, true, func(site *rod.Page, events <-chan *rod.Message) bool {
		stop()
		return waitForClose(site, events)
	})
	if r.Code == "" || r.Data["connected"] != nil || d.Browser != nil {
		t.Fatal(r)
	}
}

func TestConnectDisconnect(t *testing.T) {
	events := make(chan *rod.Message)
	close(events)
	if waitForClose(&rod.Page{}, events) {
		t.Fatal("lost connection reported success")
	}
}
