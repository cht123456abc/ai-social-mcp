package creator_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestSignedOut(t *testing.T) {
	if os.Getenv("AI_SOCIAL_TEST_LIVE") != "1" {
		t.Skip()
	}
	for name := range sites {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := testSession(platforms[name].Open(t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"), false))
			defer d.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
			defer cancel()
			r := d.Prepare(ctx, social.Command{Op: "get_login_qrcode"})
			defer d.Release()
			if r.Code != "" || r.Data["logged_in"] != false || r.Account != "" {
				t.Fatalf("%s %s", r.Stage, r.Code)
			}
			qr := d.Legacy()["get_login_qrcode"](ctx, social.Command{Op: "get_login_qrcode"})
			if qr.Data["image"] == nil {
				t.Fatal(qr.Code)
			}
		})
	}
}
