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
			const original = document.querySelector('input[type=file]')
			original.onchange = () => {
				original.outerHTML = '<div class="preview-button-test"><div class="upload-btn-test"><input type="file" class="upload-btn-input-test" accept="video/*"></div></div>'
			}
			function doPub() {
				if (!original.files.length) return
				const t = document.querySelector('input[placeholder*="标题"]').value
				const b = ed.innerText.replace(/\u200b/g, '').trim()
				fetch('/submit?t=' + encodeURIComponent(t) + '&b=' + encodeURIComponent(b), {method: 'POST'}).then(() => {
					document.body.dataset.awemeId='dy-101';document.body.innerText = '发布成功'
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
	ins := s.InspectAccount(ctx, "douyin")
	if ins.Account == "" {
		t.Fatal(ins)
	}

	videoPath := prepareTestMedia(t, root, "sign4.mp4")
	body := "第一段正文内容在这里，稍微写长一点超过四十个字符以验证分块与空行。\n\n第二段带你体验 ✨🎉\n\n#手写签名\n#签名小程序 #签个字"
	pub := s.Run(ctx, social.RunArgs{
		Scope: social.Scope{Action: "post.publish", Platform: "douyin", Account: ins.Account, Confirm: true},
		Args:  map[string]any{"video": videoPath, "title": "Sign4 手写签名演示 ✨", "content": body, "visibility": "公开可见"},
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
			<button onclick="fetch('/clicked',{method:'POST'}).then(()=>{document.body.dataset.awemeId='dy-retry-ok';document.body.innerText='发布成功'})">发布</button>`, banner)
		case "/clicked":
			submitClicks.Add(1)
			w.WriteHeader(200)
		}
	}))
	defer srv.Close()
	site.Origin = srv.URL

	site.SetTestTiming(5*time.Second, 800*time.Millisecond, 5*time.Second, 4*time.Second, 200*time.Millisecond, 100*time.Millisecond)
	_, s := localService(t, root, site)
	defer s.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	ins := s.InspectAccount(ctx, "douyin")
	if ins.Account == "" {
		t.Fatal(ins)
	}

	videoPath := prepareTestMedia(t, root, "timeout.mp4")
	cmd := social.RunArgs{
		Scope: social.Scope{Action: "post.publish", Platform: "douyin", Account: ins.Account, Confirm: true},
		Args:  map[string]any{"video": videoPath, "title": "超时恢复测试", "content": "恢复正文", "visibility": "公开可见"},
	}

	res := s.Run(ctx, cmd)
	if res.State != "failed" || res.Submission != "not_sent" || res.Code != "timeout" || res.Stage != "publish_preflight" || res.Next != "act" || res.Data["grant"] == nil || res.ID != "" {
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
	res2 := s.Run(ctx, cmd)
	if res2.Submission != "verified" || res2.Receipt != "dy-retry-ok" {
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
	var conflict string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		mu.Lock()
		curBody, curTime := submittedBody, pubTime
		mismatch := conflict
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
			if mismatch == "broken" {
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
					id, scope := "wx-new", "公开"
					if mismatch == "other-video" {
						id = "unrelated"
					}
					if mismatch == "prior" {
						id = "wx-old"
					}
					if mismatch == "missing-id" {
						id = ""
					}
					if mismatch == "missing-scope" {
						scope = ""
					}
					if mismatch == "body-only" {
						_, collapsed, _ = strings.Cut(collapsed, "复核测试 ")
					}
					items = append(items, fmt.Sprintf(`<div data-feed-id="%s" class="post-feed-item" style="padding:16px"><div class="post-title">%s</div><div class="post-visibility">%s</div><div class="post-time"><span class="time-label">%s</span></div></div>`, id, html.EscapeString(collapsed), scope, curTime))
				}
			}
			if mismatch != "prior" {
				items = append(items, `<div data-feed-id="wx-old" class="post-feed-item"><div class="post-title">旧作品</div><div class="post-time"><span class="time-label">2026年12月17日 10:00</span></div></div>`)
			}
			fmt.Fprint(w, strings.Join(items, ""))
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
				const b=document.querySelector('input[placeholder="短标题"]').value+" "+document.querySelector('[contenteditable]').innerText.replace(/\u200b/g,'').trim()
				fetch('/wx-submit?b='+encodeURIComponent(b),{method:'POST'}).then(()=>{
					document.body.dataset.feedId='wx-new';document.body.innerText='发表成功'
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

	site.SetTestTiming(5*time.Second, 5*time.Second, 5*time.Second, 4*time.Second, 200*time.Millisecond, 100*time.Millisecond)
	_, s := localService(t, root, site)
	defer s.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	ins := s.InspectAccount(ctx, "wechat_channels")
	if ins.Account == "" {
		t.Fatal(ins)
	}

	// 1. Publish transitions through 2 transcoding ("处理中") polls before .time-label appears,
	// and .post-title collapses \n\n to single spaces. Receipt polling waits and verifies!
	videoPath := prepareTestMedia(t, root, "wx.mp4")
	body := "第一段视频号正文\n\n第二段 ✨🎉\n\n#手写签名 #签名小程序"
	pub := s.Run(ctx, social.RunArgs{
		Scope: social.Scope{Action: "post.publish", Platform: "wechat_channels", Account: ins.Account, Confirm: true},
		Args:  map[string]any{"video": videoPath, "title": "Sign4 短标题", "content": body, "visibility": "公开可见"},
	})
	if pub.Submission != "verified" || pub.Receipt != "wx-new" {
		t.Fatalf("expected verified after transcoding polls, got %+v", pub)
	}

	// A transcode that outlasts receipt polling stays unknown until read-only review.
	mu.Lock()
	transcodeReadsRemaining = 0
	submittedBody = ""
	mu.Unlock()

	reviewBody := "复核第一段\n\n复核第二段 ✨\n\n#手写签名 #签名小程序"
	reviewVideo := prepareTestMedia(t, t.TempDir(), "外部 成片.mp4")
	reviewTitle := "Sign4 复核测试"
	pub2 := s.Run(ctx, social.RunArgs{
		Scope: social.Scope{Action: "post.publish", Platform: "wechat_channels", Account: ins.Account, Confirm: true},
		Args:  map[string]any{"video": reviewVideo, "title": reviewTitle, "content": reviewBody, "visibility": "公开可见"},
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
		Verify: map[string]any{
			"title":      reviewTitle,
			"content":    reviewBody,
			"video":      reviewVideo,
			"visibility": "公开可见",
			"published":  curPubTime,
		},
	}
	for _, wrong := range []string{"outer", "frame", "ambiguous", "broken", "other-video", "prior", "missing-id", "missing-scope", "body-only"} {
		mu.Lock()
		conflict = wrong
		mu.Unlock()
		if r := s.CheckTask(ctx, q); r.Submission != "unknown" || r.Receipt != "" {
			t.Fatal("false receipt", wrong, r)
		}
	}
	mu.Lock()
	conflict = ""
	mu.Unlock()
	q.Verify["video"] = videoPath
	if r := s.CheckTask(ctx, q); r.Submission != "unknown" || r.Receipt != "" {
		t.Fatal("verified against a different video", r)
	}
	q.Verify["video"] = reviewVideo
	checked := s.CheckTask(ctx, q)
	if checked.Submission != "verified" || checked.Receipt != "wx-new" {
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
		{"disabled_class", "", `<div class="position-display">不显示位置</div><label><input type="radio" checked>不定时</label><script>addEventListener("load",()=>document.getElementById("pub").className="weui-desktop-btn_disabled")</script>`, ""},
		{"hidden_position", "", `<div hidden class="position-display">不显示位置</div><div class="position-display">测试地点</div><label><input type="radio" checked>不定时</label>`, ""},
		{"hidden_schedule", "", `<div class="position-display">不显示位置</div><label hidden><input type="radio" checked>不定时</label><label><input type="radio" checked>定时发表</label>`, ""},
		{"hidden_schedule_conflicting_aria", "", `<div class="position-display">不显示位置</div><label><input type="radio" checked>不定时</label><label hidden aria-checked="true"><input type="radio">定时发表</label>`, ""},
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
		{"no_caption", "", `<div class="post-list"><div class="post-feed-item"><div class="media"><div class="thumb" style="width:80px;height:90px"></div></div><div class="center-info"><div class="desc"></div><span class="time-label">2025年1月2日 11:30</span></div></div></div>`, true},
		{"incomplete_row", "", `<div class="post-list"><div class="post-feed-item"><span class="time-label">2025年1月2日 11:30</span></div></div>`, false},
		{"unloaded", "", `<div class="post-list"><div hidden>暂无作品</div>正在加载</div>`, false},
		{"loading_placeholder", "", `<div class="post-list" aria-busy="true"><div>暂无作品</div></div>`, false},
		{"wrong_owner", "", `<header>视频号ID：other</header><div class="post-list">暂无作品</div>`, false},
		{"ambiguous_shadow", `<wujie-app data-wujie-id="other" style="display:block"></wujie-app><script>document.querySelector("wujie-app").attachShadow({mode:"open"}).innerHTML='<div class="post-list">暂无作品</div>'</script>`, `<div class="post-list">暂无作品</div>`, false},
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
			fmt.Fprintf(w, `<div class="post-list"><div class="post-feed-item" data-feed-id="new"><div class="post-title">标题 正文</div><span class="post-visibility">公开</span><span class="time-label">%s</span></div></div>`, now)
		case site.Upload:
			editorVisits.Add(1)
			fmt.Fprintf(w, `%s<iframe src="/editor" width="900" height="600"></iframe>`, outerEditor)
		case "/editor":
			fmt.Fprintf(w, `<header>视频号ID：owner</header><input type="file" accept=".mp4"><input placeholder="标题"><div contenteditable></div>
			封面预览%s<button id="pub">发表</button>
			<script>
			document.addEventListener('click',e=>{if(e.target===pub){fetch('/captured');%s}},true)
			pub.onclick=()=>fetch('/clicked',{method:'POST'}).then(()=>{document.body.dataset.feedId='new';document.body.innerText='发表成功'})
			</script>`, controls, capture)
		case "/captured":
			captures.Add(1)
		case "/clicked":
			clicks.Add(1)
		}
	}))
	defer srv.Close()
	site.Origin = srv.URL
	site.SetTestTiming(3*time.Second, 800*time.Millisecond, 2*time.Second, 2*time.Second, 100*time.Millisecond, 70*time.Millisecond)
	_, s := localService(t, root, site)
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	ins := s.InspectAccount(ctx, site.Platform)
	if ins.Account == "" {
		t.Fatal(ins)
	}
	if checkBaseline && !submit {
		// Make a slow list time out before any upload navigation.
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(ctx, 3*time.Second)
		defer stop()
	}
	cmd := social.RunArgs{
		Scope: social.Scope{Action: "post.publish", Platform: site.Platform, Account: ins.Account, Confirm: true},
		Args:  map[string]any{"title": "标题", "content": "正文", "video": prepareTestMedia(t, root, "local.mp4"), "visibility": "公开可见"},
	}
	r := s.Run(ctx, cmd)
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

// The micro app renders in a visible shadow tree. Its hidden frame owns
// the JS realm and overrides ownerDocument/getRootNode on adopted nodes.
func TestWeChatShadowPublication(t *testing.T) {
	t.Parallel()
	for _, replacement := range []string{"none", "empty", "occupied", "unexpected", "location", "preflight", "conflicts"} {
		t.Run(replacement, func(t *testing.T) {
			t.Parallel()
			testWeChatShadowPublication(t, replacement)
		})
	}
}

func testWeChatShadowPublication(t *testing.T, replacement string) {
	t.Helper()
	root := t.TempDir()
	site := wechat_channels.Site()
	var clicks atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var markup string
		switch r.URL.Path {
		case site.Home:
			fmt.Fprint(w, "<header>视频号ID：owner</header>")
			return
		case site.List:
			markup = `<div class="post-list"><div class="post-feed-item"><div class="post-title">旧作</div><span class="time-label">2025年1月1日 12:00</span></div>`
			if clicks.Load() > 0 {
				now := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006年1月2日 15:04")
				markup += `<div class="post-feed-item" data-feed-id="new"><div class="post-title">新作</div><span class="post-visibility">公开</span><span class="time-label">` + now + `</span></div>`
			}
			markup += "</div>"
		case site.Upload:
			markup = `<input type=file accept="video/mp4" hidden><input placeholder="短标题"><div contenteditable></div>
			封面预览<div class="position-display">不显示位置</div><label><input type=radio checked>不定时</label>
			<label><input type=radio>定时</label><button>发表</button>`
		case "/click":
			clicks.Add(1)
			return
		default:
			return
		}
		fmt.Fprintf(w, `<iframe hidden data-wujie-flag name="app"></iframe>
		<wujie-app style="display:block" data-wujie-id="app"></wujie-app>
		<script>
		const shadow=document.querySelector("wujie-app").attachShadow({mode:"open"})
		const view=document.querySelector("iframe").contentDocument
		view.body.innerHTML=%q
		const body=view.body
		shadow.append(body)
		Object.defineProperty(shadow,"ownerDocument",{get:()=>view})
		for(const e of body.querySelectorAll("*")){
			Object.defineProperty(e,"ownerDocument",{get:()=>view})
			e.getRootNode=()=>view
		}
		const button=shadow.querySelector("button")
		if(button){
			const replacement=%q, original=shadow.querySelector('input[type=file]')
			const position=shadow.querySelector('.position-display')
			if(replacement==='conflicts'){
				position.remove()
				shadow.querySelector('input[type=radio]').checked=false
				button.disabled=true
			}
			if(replacement==='location'||replacement==='preflight'){
				position.innerHTML='<div class="position-display-wrap">示例位置</div>'
				const menu=document.createElement('div')
				menu.className='location-filter-wrap'
				menu.hidden=true
				menu.innerHTML='<div class="location-item"><div class="location-item-info">'+
					'<div class="name">不显示位置</div></div></div>'
				position.after(menu)
				position.firstElementChild.onclick=()=>{menu.hidden=false}
				menu.firstElementChild.onclick=()=>{
					position.firstElementChild.textContent='不显示位置'
					menu.hidden=true
				}
			}
			let selected=false
			original.addEventListener('change',()=>{
				selected=original.files.length===1
				if(replacement==='none'||replacement==='location')return
				const controls=document.createElement('div')
				controls.innerHTML='<div class="ant-upload ant-upload-drag"><span class="ant-upload ant-upload-btn">'+
					'<input type="file" accept="video/mp4,video/x-m4v,video/*" multiple hidden></span></div>'+
					'<div class="single-cover-uploader-wrap"><input type="file" accept="image/jpeg,image/png" hidden></div>'
				const input=controls.querySelector('input')
				if(replacement==='unexpected'||replacement==='conflicts') input.parentElement.className='other-upload'
				if(replacement==='occupied'){
					const files=new DataTransfer()
					files.items.add(new File(['unrelated'],'different.mp4',{type:'video/mp4'}))
					input.files=files.files
				}
				original.replaceWith(controls)
			})
			button.onclick=async()=>{
				if(!selected||position.innerText!=='不显示位置')return
				await fetch("/click",{method:"POST"})
				body.innerHTML='<div data-feed-id="new">发表成功</div>'
			}
		}
		</script>`, markup, replacement)
	}))
	defer srv.Close()
	site.Origin = srv.URL
	site.SetTestTiming(3*time.Second, 1500*time.Millisecond, 3*time.Second, 3*time.Second, 100*time.Millisecond, 70*time.Millisecond)
	_, s := localService(t, root, site)
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	account := s.InspectAccount(ctx, site.Platform).Account
	args := map[string]any{"title": "新作", "content": "", "video": prepareTestMedia(t, root, "sample.mp4"), "visibility": "公开可见"}
	if replacement == "preflight" {
		args["preflight_only"] = true
	}
	r := s.Run(ctx, social.RunArgs{
		Scope: social.Scope{Action: "post.publish", Platform: site.Platform, Account: account, Confirm: true},
		Args:  args,
	})
	if replacement == "preflight" {
		if clicks.Load() != 0 || r.State != "ok" || r.Submission != "not_sent" || r.Data["ready"] != true || r.ID != "" || r.Receipt != "" {
			t.Fatalf("expected ready without submission: clicks=%d result=%+v", clicks.Load(), r)
		}
		return
	}
	if replacement == "conflicts" {
		issues := fmt.Sprint(r.Data["issues"])
		for _, reason := range []string{"upload_unverified", "schedule_not_ready", "location_missing", "submit_button_disabled"} {
			if clicks.Load() != 0 || r.Submission != "not_sent" || !strings.Contains(issues, reason) || strings.Contains(issues, "新作") {
				t.Fatalf("missing redacted issue %s: %+v", reason, r)
			}
		}
		return
	}
	if replacement == "occupied" || replacement == "unexpected" {
		if clicks.Load() != 0 || r.Submission != "not_sent" || r.Data["reason"] != "upload_unverified" {
			t.Fatalf("replacement must block submission: clicks=%d result=%+v", clicks.Load(), r)
		}
		return
	}
	if clicks.Load() != 1 || r.Submission != "verified" || r.Receipt != "new" {
		t.Fatalf("clicks=%d result=%+v", clicks.Load(), r)
	}
}
