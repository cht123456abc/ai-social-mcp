package app

import (
	"encoding/json"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// Exercise all supported actions via the MCP protocol, with no HTTP service.
func checkIndependent(t *testing.T, fx *fixtureDriver, call func(string, any) social.Result) {
	t.Helper()
	const p = "xiaohongshu"
	info := call("social_inspect", social.Target{Platform: p})
	if info.Source != "xhs-fixture" || len(info.Capabilities) != 25 || info.Account != "test-xhs" {
		t.Fatalf("discovery: %+v", info)
	}
	seen := map[string]bool{}
	invoke := func(group, action string, in map[string]any, op string) social.Result {
		t.Helper()
		if in == nil {
			in = map[string]any{}
		}
		in["platform"] = p
		if group != "browser" && action != "release" && action != "cdp" {
			in["account"] = info.Account
		}
		if action != "" {
			in["action"] = action
		}
		r := call("social_"+group, in)
		if r.Code != "" || r.Source != info.Source || r.Action != op {
			t.Fatalf("%s: %+v", op, r)
		}
		if r.Submission == "verified" {
			if r.ID == "" || r.Receipt == "" {
				t.Fatal("missing receipt", r)
			}
			if got := call("social_task", social.Task{ID: r.ID}); got.Receipt != r.Receipt {
				t.Fatal(got)
			}
		}
		seen[op] = true
		return r
	}
	data := func(r social.Result) map[string]any {
		t.Helper()
		b, _ := json.Marshal(r)
		var v map[string]any
		json.Unmarshal(b, &v)
		d, ok := v["data"].(map[string]any)
		if !ok {
			t.Fatalf("no data: %+v", r)
		}
		return d
	}
	auth := func(k string) map[string]any { return map[string]any{"key": k, "confirm": true} }
	note := func(k string) map[string]any { m := auth(k); m["feed_id"] = "n1"; return m }
	if data(invoke("account", "status", nil, "check_login_status"))["logged_in"] != true {
		t.Fatal("status")
	}
	invoke("account", "me", map[string]any{"tab": "note"}, "get_my_profile")
	if len(invoke("posts", "list", nil, "list_feeds").Items) < 2 {
		t.Fatal("feeds")
	}
	if len(invoke("search", "", map[string]any{"keyword": "样例", "filters": map[string]any{"note_type": "视频"}}, "search_feeds").Items) != 1 {
		t.Fatal("filter")
	}
	invoke("analytics", "creator", map[string]any{"days": 7}, "get_creator_stats")
	invoke("analytics", "note", map[string]any{"note_id": "n1"}, "get_note_stats")
	brief := data(invoke("posts", "detail", map[string]any{"feed_id": "n1", "brief": true}, "get_feed_detail"))
	if brief["content"] != "视频正文" || brief["comments"] != nil || brief["video"] != nil {
		t.Fatal("brief detail")
	}
	like := invoke("interact", "like", note("l"), "like_feed")
	if !invoke("interact", "like", note("l"), "like_feed").Reused || like.ID == "" {
		t.Fatal("like replay")
	}
	invoke("interact", "favorite", note("f"), "favorite_feed")
	c := note("c")
	c["content"] = "离线评论"
	invoke("interact", "comment", c, "post_comment_to_feed")
	reply := note("r")
	reply["comment_id"] = "c1"
	reply["content"] = "离线回复"
	invoke("interact", "reply", reply, "reply_comment_in_feed")
	detail := func() map[string]any {
		return data(invoke("posts", "detail", map[string]any{"feed_id": "n1"}, "get_feed_detail"))
	}
	d := detail()
	if d["liked"] != true || d["collected"] != true || len(d["comments"].([]any)) < 2 || d["video"] == nil {
		t.Fatal(d)
	}
	undo := note("undo")
	undo["undo"] = true
	invoke("interact", "like", undo, "like_feed")
	if detail()["liked"] != false {
		t.Fatal("unlike")
	}
	unread := func() any { return data(invoke("notifications", "unread", nil, "get_unread_count"))["mentions"] }
	if unread() != float64(1) || unread() != float64(1) {
		t.Fatal("unread must not mark read")
	}
	invoke("notifications", "list", auth("read"), "list_notifications")
	if unread() != float64(0) {
		t.Fatal("list must mark its own section read")
	}
	for _, kind := range []string{"publish_content", "publish_with_video"} {
		req := auth(kind)
		req["title"] = "新笔记"
		req["content"] = "样例正文"
		if kind == "publish_content" {
			req["images"] = []string{"fixture://cover.png"}
		} else {
			req["video"] = sampleVideo
		}
		r := invoke("publish", "", req, kind)
		if r.Submission != "verified" {
			t.Fatal(r)
		}
		if got := invoke("posts", "detail", map[string]any{"feed_id": r.Receipt}, "get_feed_detail"); data(got)["title"] != "新笔记" {
			t.Fatal(got)
		}
		if kind == "publish_content" {
			del := auth("remove")
			del["feed_id"] = r.Receipt
			del["title"] = "新笔记"
			invoke("posts", "delete", del, "delete_post")
		}
	}
	if r := call("social_account", map[string]any{"platform": p, "account": "wrong", "action": "me"}); r.Code != "account_mismatch" {
		t.Fatal(r)
	}
	if r := call("social_notifications", map[string]any{"platform": p, "account": info.Account, "action": "list"}); r.Code != "confirmation_required" {
		t.Fatal(r)
	}
	if data(invoke("account", "release", nil, "release_session"))["released"] != true {
		t.Fatal("release")
	}
	cdp := data(invoke("account", "cdp", nil, "browser_cdp"))
	if cdp["cdp_url"] != "http://127.0.0.1:9222" || cdp["headed"] != false {
		t.Fatalf("cdp headless: %+v", cdp)
	}
	cdpHeaded := data(invoke("account", "cdp", map[string]any{"headed": true}, "browser_cdp"))
	if cdpHeaded["headed"] != true {
		t.Fatalf("cdp headed: %+v", cdpHeaded)
	}
	if r := call("social_account", map[string]any{"platform": p, "account": info.Account, "action": "cdp"}); r.Code != "invalid_input" {
		t.Fatalf("cdp with account must fail: %+v", r)
	}
	if r := call("social_account", map[string]any{"platform": p, "action": "status", "headed": true}); r.Code != "invalid_input" {
		t.Fatalf("headed on non-cdp must fail: %+v", r)
	}
	// Exercise built-in social_browser actions and upload confirmation guard.
	if bOpen := data(invoke("browser", "open", map[string]any{"url": "https://www.xiaohongshu.com/explore"}, "browser_open")); bOpen["url"] != "https://www.xiaohongshu.com/explore" {
		t.Fatalf("browser open: %+v", bOpen)
	}
	invoke("browser", "snapshot", map[string]any{"limit": 20}, "browser_snapshot")
	shot := data(invoke("browser", "screenshot", nil, "browser_screenshot"))
	if shot["image"] != nil || shot["image_attached"] != true || shot["image_mime"] != "image/jpeg" || shot["image_bytes"] != float64(1) {
		t.Fatalf("screenshot structuredContent must strip base64 image: %+v", shot)
	}
	invoke("browser", "act", map[string]any{"kind": "click", "ref": "e1"}, "browser_act")
	invoke("browser", "wait", map[string]any{"text": "ok", "wait_ms": 500}, "browser_wait")
	invoke("browser", "close", nil, "browser_close")
	if r := call("social_browser", map[string]any{"platform": p, "action": "act", "kind": "upload", "files": []string{"/tmp/a.png"}}); r.Code != "confirmation_required" {
		t.Fatalf("upload without confirm must fail: %+v", r)
	}
	if r := call("social_browser", map[string]any{"platform": p, "action": "act", "kind": "click", "ref": "badref"}); r.Code != "invalid_input" {
		t.Fatalf("invalid ref must fail: %+v", r)
	}
	fx.Lock()
	fx.logged = false
	fx.Unlock()
	if data(invoke("account", "status", nil, "check_login_status"))["logged_in"] != false {
		t.Fatal("signed out")
	}
	if r := call("social_posts", map[string]any{"platform": p, "account": info.Account, "action": "list"}); r.Code != "login_required" {
		t.Fatal(r)
	}
	qr := data(invoke("account", "qr", nil, "get_login_qrcode"))
	if qr["expires_in"] == nil || qr["image"] != nil || qr["image_attached"] != true || qr["image_mime"] != "image/png" || qr["image_bytes"] != float64(1) {
		t.Fatalf("qr structuredContent must strip base64 image: %+v", qr)
	}
	if len(seen) != 25 {
		t.Fatal(seen)
	}
	for _, name := range info.Capabilities {
		if !seen[name] {
			t.Fatalf("advertised but untested: %s", name)
		}
	}
}
