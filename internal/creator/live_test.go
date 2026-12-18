package creator_test

import (
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"context"
	"os"
	"testing"
	"time"
)

func TestSignedOut(t *testing.T) {
	if os.Getenv("AI_SOCIAL_TEST_LIVE") != "1" {
		t.Skip()
	}
	for name := range sites {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := creator.New(sites[name], t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"), false)
			defer d.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
			defer cancel()
			r := d.Prepare(ctx, social.Command{Op: "get_login_qrcode"})
			defer d.Release()
			if r.Code != "" || r.Data["logged_in"] != false || r.Account != "" {
				t.Fatalf("%s %s", r.Stage, r.Code)
			}
			qr := d.Perform(ctx, social.Command{Op: "get_login_qrcode"})
			if qr.Data["image"] == nil {
				t.Fatal(qr.Code)
			}
		})
	}
}
