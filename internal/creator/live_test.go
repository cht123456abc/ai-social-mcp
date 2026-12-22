package creator_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestSignedOut(t *testing.T) {
	if os.Getenv("AI_SOCIAL_TEST_LIVE") != "1" {
		t.Skip()
	}
	for name := range sites {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			d := browser.NewProfile(name, root, os.Getenv("AI_SOCIAL_CHROME"))
			s, err := social.New(filepath.Join(root, "db"), map[string]social.Session{name: d})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err := s.Install([]social.Platform{platforms[name]}); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
			defer cancel()
			qr := s.SessionAction(ctx, name, "qr", false)
			if qr.Data["image"] == nil {
				t.Fatal(qr.Code)
			}
		})
	}
}
