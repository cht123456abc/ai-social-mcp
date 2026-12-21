package creator_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms/youtube"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestYouTubeWorkflow(t *testing.T) {
	t.Parallel()
	const channel = "UCabcdefghijklmnopqrstuv"
	const home = "/channel/" + channel
	const prompt = `<ytcp-dialog>验证是你本人在操作</ytcp-dialog>`
	const row = `<ytcp-video-row><a id="video-title" href="/video/%s/edit">%s</a><div class="tablecell-visibility">公开</div><div class="tablecell-date">2026年6月1日<br>已发布</div><div class="tablecell-views">%s</div><div class="tablecell-comments">0</div><div class="tablecell-likes">%s</div></ytcp-video-row>`
	var state atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		cur := state.Load()
		if r.URL.Path == "/" {
			switch cur {
			case 0:
				fmt.Fprint(w, `<a href="https://accounts.google.com/ServiceLogin">Sign in</a>`)
			case 1:
				fmt.Fprint(w, prompt)
			default:
				http.Redirect(w, r, home, http.StatusFound)
			}
			return
		}
		id := channel
		if cur == 5 && r.URL.Path != home {
			id = "UCabcdefghijklmnopqrstuX"
		}
		fmt.Fprintf(w, `<ytcp-navigation-drawer><div id="entity-name">Sample</div><a href="/channel/%s/videos/upload">Content</a></ytcp-navigation-drawer>`, id)
		if r.URL.Path == home {
			fmt.Fprint(w, `<ytcd-channel-facts-item><div class="section-subtitle-text">过去 28 天</div><div class="metric-value-big">65</div><div id="metric-0-value">42</div><div id="metric-1-value">3.2</div></ytcd-channel-facts-item>`)
			return
		}
		tab := strings.TrimPrefix(r.URL.Path, home+"/videos/")
		selected := map[string]string{"upload": "uploads", "short": "shorts", "live": "live"}[tab]
		fmt.Fprintf(w, `<div id="video-list-%s-tab" aria-selected="true"></div><div id="video-list">`, selected)
		if cur == 4 && tab == "live" {
			fmt.Fprintf(w, `<script>setTimeout(()=>document.body.insertAdjacentHTML("beforeend","%s"),80)</script>`, prompt)
		}
		if cur == 6 && tab == "live" {
			fmt.Fprintf(w, row, "stream12345", "Live", "—", "—")
		} else if cur == 2 || tab == "live" {
			fmt.Fprint(w, `<div class="no-content-header">没有可显示的内容</div>`)
		} else if tab == "upload" {
			fmt.Fprintf(w, row, "video123456", "Test video", "1,234", "95.2%<br>20 likes")
			fmt.Fprint(w, `<button id="navigate-after" onclick="document.getElementById('video-list').innerHTML=document.getElementById('second').innerHTML">Next</button><template id="second">`)
			fmt.Fprintf(w, row, "video123457", "Other", "5", "100%")
			fmt.Fprint(w, `<button id="navigate-after" disabled>Next</button></template>`)
		} else {
			fmt.Fprintf(w, row, "short123456", "Short clip", "12", "66%<br>2 次点赞")
		}
		fmt.Fprint(w, "</div>")
	}))
	defer srv.Close()
	runReadOnlySiteContract(t, readOnlyContract{
		Site: youtube.Site(), State: &state, ServerURL: srv.URL, WantHandle: channel, WantNickname: "Sample", WantCapsCount: 14,
		WantItems:     []social.Item{{ID: "video123456", Title: "Test video"}, {ID: "video123457"}, {ID: "short123456"}},
		SearchKeyword: "CLIP", WantSearchID: "short123456", DetailID: "video123457", WantDetailTitle: "Other", WantDetailPub: "2026年6月1日", WantDetailVis: "公开",
		StatsID: "video123456", WantStats: map[string]string{"views": "1234", "comments": "0", "likes": "20"},
		CheckChannel: func(t *testing.T, ctx context.Context, s *social.Service, lst social.Result) {
			scope := social.Scope{Platform: "youtube", Account: lst.Account}
			if lst.Items[2].Kind != "short" || lst.Items[2].Metrics["likes"] != "2" || lst.Items[1].Metrics["likes"] != "" {
				t.Fatalf("bad row metrics %+v", lst)
			}
			stats := s.Invoke(ctx, social.Command{Scope: scope, Op: "get_creator_stats"})
			if stats.Code != "" || stats.Data["days"] != 28 || stats.Data["subscribers"] != "65" || stats.Data["views_28d"] != "42" || stats.Data["watch_hours_28d"] != "3.2" || stats.Data["video_count"] != 3 || stats.Data["total_views"] != "1251" || stats.Data["observed_at"] == nil {
				t.Fatalf("bad totals %+v", stats)
			}
			if got := s.Invoke(ctx, social.Command{Scope: scope, Op: "get_creator_stats", Days: 7}); got.Code != "invalid_input" {
				t.Fatal(got)
			}
			limited := s.Invoke(ctx, social.Command{Scope: scope, Op: "list_feeds", Limit: 1})
			if len(limited.Items) != 1 || limited.Data["truncated"] != true || limited.Data["channel"].(map[string]any)["video_count"] != 3 {
				t.Fatal(limited)
			}
			run := func(action string, args map[string]any) social.Result {
				t.Helper()
				in := social.RunArgs{Scope: scope, Args: args}
				in.Action = action
				got := s.Run(ctx, in)
				if got.Code != "" || got.Account != scope.Account || got.Action != action {
					t.Fatalf("%s: %+v", action, got)
				}
				return got
			}
			if got := run("post.own.list", map[string]any{"limit": 0}); len(got.Items) != len(lst.Items) || got.Data["truncated"] != nil {
				t.Fatalf("unlimited list: %+v", got)
			}
			if got := run("post.own.search", map[string]any{"keyword": "CLIP"}); len(got.Items) != 1 || got.Items[0].ID != "short123456" {
				t.Fatalf("short search: %+v", got)
			}
			if got := run("post.detail", map[string]any{"feed_id": "video123457", "brief": true}); got.Data["title"] != "Other" {
				t.Fatalf("second page detail: %+v", got)
			}
			video := run("post.stats", map[string]any{"note_id": "video123456"})
			if metrics, _ := video.Data["metrics"].(map[string]string); metrics["views"] != "1234" {
				t.Fatalf("video metrics: %+v", video)
			}
			if got := run("account.stats", map[string]any{"days": 28}); got.Data["days"] != 28 || got.Data["total_views"] != stats.Data["total_views"] {
				t.Fatalf("channel metrics: %+v", got)
			}
			week := social.RunArgs{Scope: scope, Args: map[string]any{"days": 7}}
			week.Action = "account.stats"
			if got := s.Run(ctx, week); got.Code != "invalid_input" || got.Stage != "validate" {
				t.Fatalf("unsupported dashboard window: %+v", got)
			}
			state.Store(6)
			live := s.Invoke(ctx, social.Command{Scope: scope, Op: "list_feeds"})
			if len(live.Items) != 4 || live.Items[3].Kind != "live" || live.Data["channel"].(map[string]any)["total_views"] != nil {
				t.Fatalf("missing views must not be counted as zero: %+v", live)
			}
			for n, code := range map[int32]string{4: "verification", 5: "account_mismatch"} {
				state.Store(n)
				got := s.Invoke(ctx, social.Command{Scope: scope, Op: "list_feeds"})
				if got.Code != code || len(got.Items) > 0 || got.Data["count"] != nil {
					t.Fatalf("unexpected failure result %+v", got)
				}
				if code == "verification" && (got.Data["complete"] != false || got.Data["dashboard"] == nil) {
					t.Fatalf("missing incomplete dashboard marker: %+v", got)
				}
				if code == "account_mismatch" && len(got.Data) != 0 {
					t.Fatalf("leaked dashboard after channel change: %+v", got)
				}
			}
			state.Store(3)
		},
	})
}
