package creator_test

import (
	"context"
	"crypto/md5"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms/wechat_channels"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// The management card has a thumbnail and timestamp, but no caption or ID.
// Only the page's own list response identifies the submitted video.
func TestChannelsManagementReceipt(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := prepareTestMedia(t, root, "sample.mp4")
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	site := wechat_channels.Site()
	var clicks atomic.Int32
	var ready, silent atomic.Bool
	var submitted atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case site.Home:
			fmt.Fprint(w, "<header>视频号ID：owner</header>")
		case site.Upload:
			fmt.Fprint(w, `<iframe src="/editor"></iframe>`)
		case "/editor":
			after := "parent.location.href='/platform/post/list'"
			if silent.Load() {
				after = "void 0"
			}
			fmt.Fprintf(w, `<input type=file accept="video/mp4"><input placeholder="标题"><div contenteditable></div>
   封面预览<div class="position-display">不显示位置</div><label><input type=radio checked>不定时</label>
   <button onclick="fetch('/click',{method:'POST'}).then(()=>%s)">发表</button>`, after)
		case "/click":
			submitted.Store(time.Now().Unix())
			clicks.Add(1)
		case site.List:
			fmt.Fprint(w, `<iframe src="/cards"></iframe>`)
		case "/cards":
			if clicks.Load() == 0 {
				fmt.Fprint(w, "<div class='post-list'>暂无作品</div>")
				return
			}
			at := time.Unix(submitted.Load(), 0).In(time.FixedZone("CST", 8*3600))
			fmt.Fprintf(w, `<script>fetch('/micro/content/cgi-bin/mmfinderassistant-bin/post/post_list',{method:'POST'}).then(r=>r.json()).then(()=>document.body.innerHTML='<div class="post-list"><div class="post-feed-item"><div class="media"><div class="thumb" style="width:30px;height:40px"></div></div><div class="center-info"><div class="desc"></div><span class="time-label">%s</span></div></div></div>')</script><body></body>`, at.Format("2006年1月2日 15:04"))
		case "/micro/content/cgi-bin/mmfinderassistant-bin/post/post_list":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(201)
			status := 1
			if !ready.Load() {
				status = 0
			}
			fmt.Fprintf(w, `{"errCode":0,"data":{"list":[{"objectId":"published/one","createTime":%d,"status":%d,"visibleType":1,"desc":{"mediaType":4,"description":"","shortTitle":[{"shortTitle":"样片"}],"media":[{"mediaType":4,"videoPlayLen":8,"fileSize":"%d","md5sum":"%x"}]}}]}}`, submitted.Load(), status, len(file), md5.Sum(file))
		}
	}))
	defer srv.Close()
	site.Origin = srv.URL
	site.SetTestTiming(3*time.Second, time.Second, 2*time.Second, 200*time.Millisecond, 100*time.Millisecond, 70*time.Millisecond)
	_, s := localService(t, root, site)
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	account := s.InspectAccount(ctx, site.Platform).Account
	args := map[string]any{"title": "样片", "content": "", "video": path, "visibility": "公开可见"}
	cmd := social.RunArgs{Scope: social.Scope{Account: account, Platform: site.Platform, Confirm: true, Action: "post.publish"}, Args: args}
	pending := s.Run(ctx, cmd)
	if pending.Submission != "unknown" || pending.ID == "" || clicks.Load() != 1 {
		t.Fatal(pending)
	}
	ready.Store(true)
	q := social.Task{ID: pending.ID, Verify: args}
	args["title"] = "别的标题"
	if s.CheckTask(ctx, q).Submission != "unknown" {
		t.Fatal("wrong title confirmed")
	}
	args["title"] = "样片"
	args["video"] = prepareTestMedia(t, root, "unrelated.mp4")
	if s.CheckTask(ctx, q).Submission != "unknown" {
		t.Fatal("wrong file confirmed")
	}
	args["video"] = path
	recovered := s.CheckTask(ctx, q)
	if recovered.Submission != "verified" || recovered.Receipt == "" || clicks.Load() != 1 {
		t.Fatal("review", recovered)
	}
	for _, noNotice := range []bool{false, true} {
		clicks.Store(0)
		silent.Store(noNotice)
		immediate := s.Run(ctx, cmd)
		if immediate.Submission != "verified" || immediate.Receipt == "" || clicks.Load() != 1 {
			t.Fatal("direct", noNotice, immediate)
		}
	}
}
