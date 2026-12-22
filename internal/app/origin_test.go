package app

import (
	"context"
	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/cht123456abc/ai-social-mcp/internal/testutil"
	"github.com/go-rod/rod"
	"path/filepath"
	"testing"
)

func TestPublicationOrigin(t *testing.T) {
	const home = "https://www.xiaohongshu.com/"
	const editor = "https://creator.xiaohongshu.com/"
	for _, target := range []string{editor, home, "https://other.xiaohongshu.com/"} {
		t.Run(target, func(t *testing.T) {
			root := t.TempDir()
			tab := testutil.NewRodTarget(t.Context(), home)
			d := browser.NewProfile("demo", root, "unused")
			d.Page = tab.Page
			d.AllowWrites = true
			s, err := social.New(filepath.Join(root, "tasks.sqlite"), map[string]social.Session{"demo": d})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			count := 0
			cap := social.Write("sample.publish", "sample", func(struct{}) error { return nil }, func(ctx context.Context, v social.View, _ struct{}) (social.Intent, social.Result) {
				return social.Intent{Target: "feed", Parameters: "body", Execute: func(_ context.Context, submit social.Submit) social.Result {
					tab.SetURL(target)
					err := submit(func() error { count++; return nil })
					if err != nil {
						return social.Uncertain("")
					}
					return social.Verified(v.Account, "receipt")
				}}, social.Success()
			})
			p := social.Platform{Name: "demo", Home: home, Identify: func(_ context.Context, p *rod.Page) social.Result {
				return social.DataResult("account", nil)
			}, Capabilities: []social.Capability{cap.WithSubmitOrigin(editor)}}
			if err = s.Install([]social.Platform{p}); err != nil {
				t.Fatal(err)
			}
			r := s.Run(t.Context(), social.RunArgs{Scope: social.Scope{Platform: "demo", Action: "sample.publish", Account: "account", Confirm: true, Key: "k"}})
			if target == editor {
				if count != 1 || r.Submission != "verified" {
					t.Fatal(r, count)
				}
			} else if count != 0 || r.Submission == "verified" {
				t.Fatal(r, count)
			}
		})
	}
}
