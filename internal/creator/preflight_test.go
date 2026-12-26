package creator

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/cht123456abc/ai-social-mcp/internal/testutil"
	"github.com/go-rod/rod"
)

// Exercise the actual editor's preparation and service handoff decision.
// Replace only the page interaction at the point an editor can fail.
func TestPreflightFailureNeverGrantsHandoff(t *testing.T) {
	const home = "https://demo.example/"
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(root, "demo.mp4")
	if err = os.WriteFile(video, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"page_changed", "timeout"} {
		t.Run(code, func(t *testing.T) {
			d := browser.NewProfile("demo", root, "unused")
			d.AllowWrites = true
			d.Page = testutil.NewRodTarget(t.Context(), home).Page
			path := filepath.Join(t.TempDir(), "tasks.sqlite")
			s, err := social.New(path, map[string]social.Session{"demo": d})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			s.SetRiskGuard(social.NewRiskGuard(social.RiskPolicy{}))
			site := Site{PublicVisibility: "public", SupportsPreflight: true}
			executed := false
			prepare := func(ctx context.Context, v social.View, in VideoPost) (social.Intent, social.Result) {
				plan, r := site.prepare(ctx, v, in)
				if r.Code != "" {
					return plan, r
				}
				if !slices.Equal(plan.Values, []string{"title", "a\nb", "public"}) {
					t.Fatalf("unexpected values %v", plan.Values)
				}
				plan.Execute = func(_ context.Context, submit social.Submit) social.Result {
					executed = true
					if submit != nil {
						t.Fatal("submit grant issued")
					}
					return social.Fail(code, "publish_preflight", "fixture")
				}
				return plan, r
			}
			p := social.Platform{Name: "demo", Home: home, Identify: func(context.Context, *rod.Page) social.Result { return social.DataResult("owner", nil) },
				Capabilities: []social.Capability{social.Write("post.publish", "fixture", site.ValidatePost, prepare)}}
			if err = s.Install([]social.Platform{p}); err != nil {
				t.Fatal(err)
			}
			in := social.RunArgs{Scope: social.Scope{Platform: "demo", Action: "post.publish", Account: "owner", Confirm: true}, Args: map[string]any{
				"video": video, "title": "title", "content": "a\r\nb", "visibility": "public", "preflight_only": true}}
			r := s.Run(t.Context(), in)
			if !executed || r.Code != code || r.ID != "" || r.Submission != "not_sent" || r.Next == "act" || r.Data["grant"] != nil {
				t.Fatalf("unexpected handoff: %+v", r)
			}
			if files, _ := filepath.Glob(filepath.Join(root, "upload-*")); len(files) != 0 {
				t.Fatal("preflight snapshot leaked")
			}
		})
	}
}
