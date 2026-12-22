package creator_test

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/wechat_channels"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func prepareTestMedia(t *testing.T, root, name string) string {
	t.Helper()
	path := filepath.Join(root, "media", name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("sample-mp4-bytes-"+name), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDouyinMultilineEmojiHashtagPublish(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	site := douyin.Site()
	site.EditPath = site.Upload

	var mu sync.Mutex
	var publishedTitle, publishedBody string
	var pubTime string
	var sent bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		mu.Lock()
		curTitle, curBody, curTime, curSent := publishedTitle, publishedBody, pubTime, sent
		mu.Unlock()
		switch r.URL.Path {
		case site.Home:
			fmt.Fprint(w, `<div class="name-test">测试抖音</div><div class="unique_id-test">抖音号：dy_multi</div>`)
		case site.List:
			if !curSent {
				fmt.Fprint(w, `<div>暂无作品</div>`)
				return
			}
			fmt.Fprintf(w, `<article class="creator-work-card-test" data-aweme-id="dy-101">
				<button class="creator-work-card__title-test">%s %s</button>
				<span>%s</span><span>公开</span>
			</article>`, html.EscapeString(curTitle), html.EscapeString(curBody), curTime)
		case site.Upload:
			// Simulate ByteDance editor-kit: raw insertText newlines are dropped,
			// Enter creates ace-line blocks, #tag opens .mention-suggest-mount-dom,
			// pressing Enter while popup is open corrupts the tag without a newline,
			// and typing space commits #tag into an NBSP-padded mention chip.
			fmt.Fprint(w, `
			<div style="padding:16px">
				<input type="file" accept="video/*">
				<input placeholder="填写作品标题">
				<div id="ed" class="zone-container editor-kit-container" contenteditable="true" style="min-height:120px;white-space:pre-wrap;border:1px solid #ccc"></div>
				<div id="suggest" class="mention-suggest-mount-dom" style="display:none;position:fixed;top:140px;left:20px;width:180px;height:40px;background:#fff"><span>#默认热门</span></div>
				<div>如作品还在上传中，请稍候</div>
				<label data-checked="true"><input type="checkbox" checked>公开</label>
				<label data-checked="false"><input type="checkbox">好友可见</label>
				<label data-checked="false"><input type="checkbox">仅自己可见</label>
				<label data-checked="true"><input type="checkbox" checked>立即发布</label>
				<label data-checked="false"><input type="checkbox">定时发布</label>
				<button id="pub" onclick="doPub()">发布</button>
			</div>
			<script>
			const ed = document.getElementById('ed')
			const suggest = document.getElementById('suggest')
			const makeLine = text => {
				const d = document.createElement('div')
				d.className = 'ace-line'
				const s = document.createElement('span')
				s.textContent = text + '\u200b'
				d.appendChild(s)
				return d
			}
			const lineText = line => line.innerText.replace(/\u200b/g, '')
			const moveCaretToEnd = el => {
				const range = document.createRange()
				range.selectNodeContents(el)
				range.collapse(false)
				const sel = window.getSelection()
				sel.removeAllRanges()
				sel.addRange(range)
			}
			const currentLine = () => {
				if (!ed.lastElementChild || !ed.lastElementChild.classList.contains('ace-line')) {
					ed.innerHTML = ''
					ed.appendChild(makeLine(''))
				}
				return ed.lastElementChild
			}
			ed.addEventListener('beforeinput', e => {
				if (e.inputType === 'insertText' && typeof e.data === 'string' && e.data.includes('\n')) {
					// Simulate editor-kit ignoring/dropping raw insertText newlines.
					e.preventDefault()
					const stripped = e.data.replace(/\n+/g, '')
					if (stripped) {
						const line = currentLine()
						line.firstChild.textContent = lineText(line) + stripped + '\u200b'
						moveCaretToEnd(line.firstChild)
					}
				}
			})
			ed.addEventListener('input', () => {
				// Normalize bare text nodes into ace-line divs and inspect trailing #tag.
				if (!ed.querySelector('.ace-line')) {
					const raw = ed.innerText.replace(/\u200b/g, '')
					ed.innerHTML = ''
					ed.appendChild(makeLine(raw))
					moveCaretToEnd(ed.lastElementChild.firstChild)
				}
				const line = currentLine()
				const text = lineText(line)
				const m = text.match(/#([^\s#]+)$/)
				if (m) {
					suggest.style.display = 'block'
					suggest.dataset.tag = m[1]
				} else {
					const doneTag = text.match(/^(.*?)#([^\s#\u00a0]+)\s$/)
					if (doneTag && suggest.style.display === 'block') {
						suggest.style.display = 'none'
						const prefix = doneTag[1]
						const tag = doneTag[2]
						line.innerHTML = ''
						if (prefix) {
							const p = document.createElement('span')
							p.textContent = prefix
							line.appendChild(p)
						}
						const chip = document.createElement('div')
						chip.setAttribute('data-mention', '#')
						chip.style.display = 'inline'
						chip.innerHTML = '&nbsp;<span>#' + tag + '</span>&nbsp;'
						line.appendChild(chip)
						const tail = document.createElement('span')
						tail.textContent = ' \u200b'
						line.appendChild(tail)
						moveCaretToEnd(tail)
					} else {
						suggest.style.display = 'none'
					}
				}
			})
			ed.addEventListener('keydown', e => {
				if (e.key === 'Enter') {
					e.preventDefault()
					if (suggest.style.display === 'block') {
						// Real editor-kit consumes Enter to pick top suggestion without adding a newline!
						suggest.style.display = 'none'
						const line = currentLine()
						line.firstChild.textContent = lineText(line).replace(/#[^\s#]+$/, '#默认热门 ') + '\u200b'
						moveCaretToEnd(line.firstChild)
						return
					}
					const next = makeLine('')
					ed.appendChild(next)
					moveCaretToEnd(next.firstChild)
				}
			})
			function doPub() {
				if (!document.querySelector('input[type=file]').files.length) return
				const t = document.querySelector('input[placeholder*="标题"]').value
				const b = ed.innerText.replace(/\u200b/g, '').trim()
				fetch('/submit?t=' + encodeURIComponent(t) + '&b=' + encodeURIComponent(b), {method: 'POST'}).then(() => {
					document.body.innerText = '发布成功'
				})
			}
			</script>`)
		case "/submit":
			mu.Lock()
			publishedTitle = r.URL.Query().Get("t")
			publishedBody = r.URL.Query().Get("b")
			pubTime = time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006年1月2日 15:04")
			sent = true
			mu.Unlock()
			w.WriteHeader(200)
		}
	}))
	defer srv.Close()
	site.Origin = srv.URL

	_, s := localService(t, root, site)
	defer s.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	ins := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "douyin"}, Op: social.Inspect})
	if ins.Account == "" {
		t.Fatal(ins)
	}

	videoPath := prepareTestMedia(t, root, "sign4.mp4")
	body := "第一段正文内容在这里，稍微写长一点超过四十个字符以验证分块与空行。\n\n第二段带你体验 ✨🎉\n\n#手写签名\n#签名小程序 #签个字"
	pub := s.Invoke(ctx, social.Command{
		Scope:   social.Scope{Platform: "douyin", Account: ins.Account, Confirm: true, Key: "dy-multiline-1"},
		Op:      "publish_with_video",
		Options: social.Options{Visibility: "公开可见"},
		Media: social.Video{
			Platform: "douyin",
			Account:  ins.Account,
			Video:    videoPath,
			Title:    "Sign4 手写签名演示 ✨",
			Content:  body,
		},
	})
	if pub.Submission != "verified" || pub.Receipt != "dy-101" {
		t.Fatalf("expected verified publish with multiline+emoji+hashtags, got %+v", pub)
	}
	mu.Lock()
	gotBody := publishedBody
	mu.Unlock()
	if !strings.Contains(gotBody, "\n\n") || !strings.Contains(gotBody, "#手写签名") || !strings.Contains(gotBody, "#签名小程序") || strings.Contains(gotBody, "#默认热门") {
		t.Fatalf("unexpected submitted body: %q", gotBody)
	}
}

func TestPublishConfigureTimeoutReturnsNotSent(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	site := douyin.Site()
	site.EditPath = site.Upload

	var mu sync.Mutex
	stillUploading := true
	var submitClicks atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		mu.Lock()
		uploading := stillUploading
		mu.Unlock()
		switch r.URL.Path {
		case site.Home:
			fmt.Fprint(w, `<div class="name-test">测试抖音</div><div class="unique_id-test">抖音号：dy_timeout</div>`)
		case site.List:
			if submitClicks.Load() == 0 {
				fmt.Fprint(w, `<div>暂无作品</div>`)
				return
			}
			pubTime := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006年1月2日 15:04")
			fmt.Fprintf(w, `<article class="creator-work-card-test" data-aweme-id="dy-retry-ok">
				<button class="creator-work-card__title-test">超时恢复测试 恢复正文</button>
				<span>%s</span><span>公开</span>
			</article>`, pubTime)
		case site.Upload:
			banner := ""
			if uploading {
				banner = `<div id="up">正在上传 65%</div>`
			}
			fmt.Fprintf(w, `<input type="file" accept="video/*"><input placeholder="填写标题"><div contenteditable="true"></div>
			%s
			<label data-checked="true"><input type="checkbox" checked>公开</label>
			<label data-checked="false"><input type="checkbox">好友可见</label>
			<label data-checked="false"><input type="checkbox">仅自己可见</label>
			<label data-checked="true"><input type="checkbox" checked>立即发布</label>
			<label data-checked="false"><input type="checkbox">定时发布</label>
			<button onclick="fetch('/clicked',{method:'POST'}).then(()=>{document.body.innerText='发布成功'})">发布</button>`, banner)
		case "/clicked":
			submitClicks.Add(1)
			w.WriteHeader(200)
		}
	}))
	defer srv.Close()
	site.Origin = srv.URL

	d, s := localService(t, root, site)
	defer s.Close()
	d.SetTestTiming(5*time.Second, 800*time.Millisecond, 5*time.Second, 4*time.Second, 200*time.Millisecond, 100*time.Millisecond)

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	ins := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "douyin"}, Op: social.Inspect})
	if ins.Account == "" {
		t.Fatal(ins)
	}

	videoPath := prepareTestMedia(t, root, "timeout.mp4")
	cmd := social.Command{
		Scope:   social.Scope{Platform: "douyin", Account: ins.Account, Confirm: true, Key: "dy-timeout-1"},
		Op:      "publish_with_video",
		Options: social.Options{Visibility: "公开可见"},
		Media: social.Video{
			Platform: "douyin",
			Account:  ins.Account,
			Video:    videoPath,
			Title:    "超时恢复测试",
			Content:  "恢复正文",
		},
	}

	res := s.Invoke(ctx, cmd)
	if res.State != "failed" || res.Submission != "not_sent" || res.Code != "timeout" || res.Stage != "publish_preflight" || res.Next != "stop" || res.ID != "" {
		t.Fatalf("expected clean not_sent preflight timeout, got %+v", res)
	}
	if res.Data["phase"] != "configure" || res.Data["reason"] != "uploading" {
		t.Fatalf("expected diagnostic phase=configure reason=uploading, got %+v", res.Data)
	}
	if submitClicks.Load() != 0 {
		t.Fatalf("publish button must never be clicked on preflight timeout, clicks=%d", submitClicks.Load())
	}

	// Clearing the blocking state allows a clean retry of the exact same video.
	mu.Lock()
	stillUploading = false
	mu.Unlock()
	cmd.Key = "dy-timeout-retry"
	res2 := s.Invoke(ctx, cmd)
	if res2.Submission != "verified" || res2.Receipt != "dy-retry-ok" || res2.Reused {
		t.Fatalf("expected retry after not_sent to succeed cleanly, got %+v", res2)
	}
}

func TestWeChatChannelsTranscodingAndVerify(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	site := wechat_channels.Site()
	site.EditPath = site.Upload

	var mu sync.Mutex
	var submittedBody string
	var submitCount atomic.Int32
	var pubTime string
	var transcodeReadsRemaining int
	var brokenRow bool
	var conflict string
	var oldDeleted bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		mu.Lock()
		curBody, curTime := submittedBody, pubTime
		broken := brokenRow
		mismatch := conflict
		deletedOld := oldDeleted
		rem := transcodeReadsRemaining
		if r.URL.Path == "/list-frame" && curBody != "" && rem > 0 {
			transcodeReadsRemaining--
		}
		mu.Unlock()

		switch r.URL.Path {
		case site.Home:
			fmt.Fprint(w, `<div class="finder-card finder-info"><h2 class="finder-nickname">测试视频号</h2>视频号ID: wx_transcode</div>`)
		case site.List:
			if mismatch == "outer" {
				fmt.Fprint(w, `<header>视频号ID：other</header>`)
			}
			if mismatch == "ambiguous" {
				fmt.Fprint(w, `<div class="post-list">暂无作品</div>`)
			}
			fmt.Fprint(w, `<iframe src="/list-frame" style="width:900px;height:600px;border:0"></iframe>`)
		case "/list-frame":
			if mismatch == "ambiguous" {
				time.Sleep(150 * time.Millisecond) // render the outer empty state first
			}
			if mismatch == "frame" {
				fmt.Fprint(w, `<div class="account-info">视频号ID：other</div>`)
			}
			if broken {
				fmt.Fprint(w, `<div class="post-feed-item"><div class="post-title">坏结构行</div></div>`)
				return
			}
			var items []string
			if curBody != "" {
				collapsed := strings.Join(strings.Fields(curBody), " ")
				if rem > 0 {
					// Real WeChat Channels transcoding state: .post-time has 处理中 and no .time-label yet.
					items = append(items, fmt.Sprintf(`<div class="post-feed-item" style="padding:16px"><div class="post-title">%s</div><div class="post-time">处理中</div></div>`, html.EscapeString(collapsed)))
				} else {
					items = append(items, fmt.Sprintf(`<div class="post-feed-item" style="padding:16px"><div class="post-title">%s</div><div class="post-time"><span class="time-label">%s</span></div></div>`, html.EscapeString(collapsed), curTime))
				}
			}
			if !deletedOld {
				items = append(items, `<div class="post-feed-item" style="padding:16px"><div class="post-title">旧作品</div><div class="post-time"><span class="time-label">2026年12月17日 10:00</span></div><div class="opr"><div class="opr-item-wrap"><div class="opr-item" onclick="openDel()">删除</div></div></div></div>`)
			}
			if len(items) == 0 {
				fmt.Fprint(w, `<div>暂无作品</div>`)
				return
			}
			fmt.Fprintf(w, `<style>.post-feed-item .opr{opacity:0}.post-feed-item:hover .opr{opacity:1}</style>%s
			<script>
			function openDel(){
				const d=document.createElement('dialog')
				d.innerHTML='确认删除作品？<button onclick="doDel()">确认删除</button>'
				document.body.appendChild(d)
				d.showModal()
			}
			function doDel(){
				fetch('/wx-del-old',{method:'POST'}).then(()=>{
					document.querySelector('dialog')?.close()
					document.body.innerHTML='<div>暂无作品</div>'
				})
			}
			</script>`, strings.Join(items, ""))
		case "/wx-del-old":
			mu.Lock()
			oldDeleted = true
			mu.Unlock()
			w.WriteHeader(200)
		case site.Upload:
			fmt.Fprint(w, `<iframe src="/edit-frame" style="width:900px;height:600px;border:0"></iframe>`)
		case "/edit-frame":
			fmt.Fprint(w, `<input type="file" accept="video/*"><input placeholder="短标题"><div contenteditable="true" style="min-height:100px;border:1px solid #ccc"></div>
			封面预览<label><input type="radio" checked>不定时</label>
			<div class="position-display">不显示位置</div>
			<button onclick="pubWx()">发表</button>
			<script>
			function pubWx(){
				if(!document.querySelector('input[type=file]').files.length)return
				const b=document.querySelector('[contenteditable]').innerText.replace(/\u200b/g,'').trim()
				fetch('/wx-submit?b='+encodeURIComponent(b),{method:'POST'}).then(()=>{
					document.body.innerText='发表成功'
				})
			}
			</script>`)
		case "/wx-submit":
			submitCount.Add(1)
			mu.Lock()
			submittedBody = r.URL.Query().Get("b")
			pubTime = time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006年1月2日 15:04")
			transcodeReadsRemaining = 2
			if strings.Contains(submittedBody, "复核") {
				transcodeReadsRemaining = 99
			}
			mu.Unlock()
			w.WriteHeader(200)
		}
	}))
	defer srv.Close()
	site.Origin = srv.URL

	d, s := localService(t, root, site)
	defer s.Close()
	d.SetTestTiming(5*time.Second, 5*time.Second, 5*time.Second, 8*time.Second, 200*time.Millisecond, 100*time.Millisecond)

	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	ins := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "wechat_channels"}, Op: social.Inspect})
	if ins.Account == "" {
		t.Fatal(ins)
	}

	// 1. Publish transitions through 2 transcoding ("处理中") polls before .time-label appears,
	// and .post-title collapses \n\n to single spaces. Receipt polling waits and verifies!
	videoPath := prepareTestMedia(t, root, "wx.mp4")
	body := "第一段视频号正文\n\n第二段 ✨🎉\n\n#手写签名 #签名小程序"
	pub := s.Invoke(ctx, social.Command{
		Scope:   social.Scope{Platform: "wechat_channels", Account: ins.Account, Confirm: true, Key: "wx-pub-1"},
		Op:      "publish_with_video",
		Options: social.Options{Visibility: "公开可见"},
		Media: social.Video{
			Platform: "wechat_channels",
			Account:  ins.Account,
			Video:    videoPath,
			Title:    "Sign4 短标题",
			Content:  body,
		},
	})
	if pub.Submission != "verified" || !strings.HasPrefix(pub.Receipt, "local_") {
		t.Fatalf("expected verified after transcoding polls, got %+v", pub)
	}

	// 2. While another post is actively in "处理中" transcoding state:
	// list_feeds, get_feed_detail, and deleting sibling post all succeed without page_changed!
	mu.Lock()
	transcodeReadsRemaining = 99
	mu.Unlock()

	lst := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "wechat_channels", Account: ins.Account}, Op: "list_feeds"})
	if lst.Code != "" || len(lst.Items) != 2 || !strings.HasPrefix(lst.Items[0].ID, "pending_") {
		t.Fatalf("expected transcoding row with pending_ ID, got %+v", lst)
	}
	det := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "wechat_channels", Account: ins.Account}, Op: "get_feed_detail", Feed: lst.Items[0].ID})
	if det.Code != "" || det.Data["status"] != "处理中" {
		t.Fatalf("expected status=处理中 on pending detail, got %+v", det)
	}
	// Deleting the already-published sibling post succeeds even while the new post is transcoding.
	delOld := s.Invoke(ctx, social.Command{
		Scope: social.Scope{Platform: "wechat_channels", Account: ins.Account, Confirm: true, Key: "wx-del-old"},
		Op:    "delete_post",
		Feed:  lst.Items[1].ID,
		Patch: &social.Edit{Title: "旧作品"},
	})
	if delOld.Submission != "verified" {
		t.Fatalf("expected sibling delete to succeed during transcoding, got %+v", delOld)
	}

	// 3. Genuine broken page (missing both .time-label and processing status) still reports page_changed.
	mu.Lock()
	brokenRow = true
	mu.Unlock()
	brokenRes := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "wechat_channels", Account: ins.Account}, Op: "list_feeds"})
	if brokenRes.Code != "page_changed" {
		t.Fatalf("expected genuine broken row to return page_changed, got %+v", brokenRes)
	}

	// 4. If transcoding exceeds the receipt window, publish returns unknown/verify_first,
	// and once transcoding finishes, social_task(verify=...) verifies the collapsed multiline post.
	mu.Lock()
	brokenRow = false
	transcodeReadsRemaining = 0
	submittedBody = ""
	mu.Unlock()

	reviewBody := "复核第一段\n\n复核第二段 ✨\n\n#手写签名 #签名小程序"
	reviewVideo := prepareTestMedia(t, root, "wx-review.mp4")
	reviewTitle := "Sign4 复核测试"
	d.SetTestTiming(5*time.Second, 5*time.Second, 5*time.Second, 400*time.Millisecond, 100*time.Millisecond, 100*time.Millisecond)
	pub2 := s.Invoke(ctx, social.Command{
		Scope:   social.Scope{Platform: "wechat_channels", Account: ins.Account, Confirm: true, Key: "wx-unknown-1"},
		Op:      "publish_with_video",
		Options: social.Options{Visibility: "公开可见"},
		Media: social.Video{
			Platform: "wechat_channels",
			Account:  ins.Account,
			Video:    reviewVideo,
			Title:    reviewTitle,
			Content:  reviewBody,
		},
	})
	if pub2.Submission != "unknown" || pub2.Code != "verify_first" || pub2.ID == "" {
		t.Fatalf("expected unknown/verify_first when transcoding outlasts receipt window, got %+v", pub2)
	}

	mu.Lock()
	transcodeReadsRemaining = 0
	curPubTime := pubTime
	mu.Unlock()

	q := social.Task{
		ID: pub2.ID,
		Verify: &social.PublicationReview{
			Title:      reviewTitle,
			Content:    reviewBody,
			Video:      reviewVideo,
			Visibility: "公开可见",
			Published:  curPubTime,
		},
	}
	for _, wrong := range []string{"outer", "frame", "ambiguous"} {
		mu.Lock()
		conflict = wrong
		mu.Unlock()
		if r := s.CheckTask(ctx, q); r.Submission != "unknown" || r.Receipt != "" {
			t.Fatal("false receipt", wrong, r)
		}
		if r := s.Run(ctx, social.RunArgs{Scope: social.Scope{Platform: "wechat_channels", Action: "post.own.list", Account: ins.Account}}); r.Code == "" || len(r.Items) > 0 {
			t.Fatal("wrong list", wrong, r)
		}
	}
	mu.Lock()
	conflict = ""
	mu.Unlock()
	checked := s.CheckTask(ctx, q)
	if checked.Submission != "verified" || !strings.HasPrefix(checked.Receipt, "local_") {
		t.Fatalf("expected CheckTask(verify) to verify collapsed multiline post, got %+v", checked)
	}
	if status := s.TaskStatus(pub2.ID); status.Submission != "verified" || status.Receipt != checked.Receipt {
		t.Fatalf("expected persisted verified review, got %+v", status)
	}
	if submitCount.Load() != 2 {
		t.Fatalf("review must not submit, count %d", submitCount.Load())
	}
}

func TestWeChatEditorConflict(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, outer, controls, capture string
	}{
		{"hidden_position", "", `<div hidden class="position-display">不显示位置</div><div class="position-display">测试地点</div><label><input type="radio" checked>不定时</label>`, ""},
		{"hidden_schedule", "", `<div class="position-display">不显示位置</div><label hidden><input type="radio" checked>不定时</label><label><input type="radio" checked>定时发表</label>`, ""},
		{"duplicate_position", "", `<div class="position-display">不显示位置</div><div class="position-display">测试地点</div><label><input type="radio" checked>不定时</label>`, ""},
		{"selected_schedule", "", `<div class="position-display">不显示位置</div><label><input type="radio" checked>不定时</label><label><input type="radio" checked>定时发表</label>`, ""},
		{"position_replaced", "", "", "document.querySelector('.position-display').replaceWith(document.querySelector('.position-display').cloneNode(true))"},
		{"schedule_replaced", "", "", "document.querySelector('label').replaceWith(document.querySelector('label').cloneNode(true))"},
		{"iframe_route_changed", "", "", "history.replaceState({},'', '?draft=other')"},
		{"iframe_owner_conflict", `<header>视频号ID：other</header>`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			testWeChatPublication(t, tc.outer, "", "", tc.controls, tc.capture, false)
		})
	}
}

func TestPublishEmptyBaseline(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, outer, list string
		submit            bool
	}{
		{"confirmed", "", `<div class="post-list"><div>暂无作品</div></div>`, true},
		{"unloaded", "", `<div class="post-list"><div hidden>暂无作品</div>正在加载</div>`, false},
		{"loading_placeholder", "", `<div class="post-list" aria-busy="true"><div>暂无作品</div></div>`, false},
		{"wrong_owner", "", `<header>视频号ID：other</header><div class="post-list">暂无作品</div>`, false},
		{"multiple_lists", "", `<div class="post-list">暂无作品</div><div class="post-list">暂无作品</div>`, false},
		{"missing_frame_evidence", `<div class="post-list">暂无作品</div>`, `<div>正在加载</div>`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			testWeChatPublication(t, "", tc.outer, tc.list, "", "", tc.submit)
		})
	}
}

func testWeChatPublication(t *testing.T, outerEditor, outerList, list, controls, capture string, submit bool) {
	t.Helper()
	root := t.TempDir()
	site := wechat_channels.Site()
	var editorVisits, clicks, captures atomic.Int32
	checkBaseline := list != ""
	if list == "" {
		list = `<div class="post-list">暂无作品</div>`
	}
	if controls == "" {
		controls = `<div class="position-display">不显示位置</div><label><input type="radio" checked>不定时</label>`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case site.Home:
			fmt.Fprint(w, `<header>视频号ID：owner</header>`)
		case site.List:
			fmt.Fprintf(w, `%s<iframe src="/items"></iframe>`, outerList)
		case "/items":
			if clicks.Load() == 0 {
				fmt.Fprint(w, list)
				return
			}
			now := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006年1月2日 15:04")
			fmt.Fprintf(w, `<div class="post-list"><div class="post-feed-item" data-feed-id="new"><div class="post-title">标题</div><span class="time-label">%s</span></div></div>`, now)
		case site.Upload:
			editorVisits.Add(1)
			fmt.Fprintf(w, `%s<iframe src="/editor" width="900" height="600"></iframe>`, outerEditor)
		case "/editor":
			fmt.Fprintf(w, `<header>视频号ID：owner</header><input type="file" accept=".mp4"><input placeholder="标题"><div contenteditable></div>
			封面预览%s<button id="pub">发表</button>
			<script>
			document.addEventListener('click',e=>{if(e.target===pub){fetch('/captured');%s}},true)
			pub.onclick=()=>fetch('/clicked',{method:'POST'}).then(()=>{document.body.innerText='发表成功'})
			</script>`, controls, capture)
		case "/captured":
			captures.Add(1)
		case "/clicked":
			clicks.Add(1)
		}
	}))
	defer srv.Close()
	site.Origin = srv.URL
	d, s := localService(t, root, site)
	defer s.Close()
	d.SetTestTiming(3*time.Second, 800*time.Millisecond, 2*time.Second, 2*time.Second, 100*time.Millisecond, 70*time.Millisecond)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	ins := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: site.Platform}, Op: social.Inspect})
	if ins.Account == "" {
		t.Fatal(ins)
	}
	if checkBaseline && !submit {
		// Make a slow list time out before any upload navigation.
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(ctx, 3*time.Second)
		defer stop()
	}
	cmd := social.Command{
		Scope: social.Scope{Platform: site.Platform, Account: ins.Account, Key: "attempt", Confirm: true},
		Op:    "publish_with_video", Options: social.Options{Visibility: "公开可见"},
		Media: social.Video{Platform: site.Platform, Account: ins.Account, Title: "标题", Content: "正文", Video: prepareTestMedia(t, root, "local.mp4")},
	}
	r := s.Invoke(ctx, cmd)
	switch {
	case submit:
		if clicks.Load() != 1 || r.Submission != "verified" || r.Receipt != "new" {
			t.Fatalf("expected one verified submit, count %d, result %+v", clicks.Load(), r)
		}
	case clicks.Load() != 0:
		t.Fatalf("unexpected submit count %d, result %+v", clicks.Load(), r)
	case checkBaseline:
		if editorVisits.Load() != 0 || r.Submission != "not_sent" {
			t.Fatalf("unverified baseline reached upload, count %d, result %+v", editorVisits.Load(), r)
		}
	case capture != "":
		if captures.Load() != 1 || r.Submission != "unknown" {
			t.Fatalf("expected capture to block the replaced control, count %d, result %+v", captures.Load(), r)
		}
	default:
		if captures.Load() != 0 || r.Submission != "not_sent" {
			t.Fatalf("expected preflight to block conflict, count %d, result %+v", captures.Load(), r)
		}
	}
}
