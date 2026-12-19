package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func register[T any](s *mcp.Server, name, desc string, run func(context.Context, T) social.Result) {
	// All tools share the same envelope. Advertise only the invariant field.
	tool := &mcp.Tool{Name: name, Description: desc}
	full := os.Getenv("AI_SOCIAL_FULL_TEXT") == "1"
	if !full {
		tool.OutputSchema = map[string]any{"type": "object", "required": []string{"state"}, "properties": map[string]any{"state": map[string]string{"type": "string"}}}
	}
	mcp.AddTool(s, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in T) (*mcp.CallToolResult, social.Result, error) {
		r := run(ctx, in)
		var imgContent *mcp.ImageContent
		if img, ok := r.Data["image"].(string); ok && strings.HasPrefix(img, "data:image/") {
			header, payload, found := strings.Cut(img, ";base64,")
			if found {
				if data, err := base64.StdEncoding.DecodeString(payload); err == nil && len(data) > 0 {
					mime := strings.TrimPrefix(header, "data:")
					imgContent = &mcp.ImageContent{MIMEType: mime, Data: data}
					if !full {
						cloned := maps.Clone(r.Data)
						delete(cloned, "image")
						cloned["image_attached"] = true
						cloned["image_mime"] = mime
						cloned["image_bytes"] = len(data)
						r.Data = cloned
					}
				}
			}
		}
		text := r.State
		if r.Reused {
			text += " reused"
		}
		if r.Code != "" {
			text = strings.TrimSpace(r.Code + " " + r.Advice)
		}
		if !full && r.Action == "connect" && r.State == "ok" && r.Code == "" && r.Data["connected"] == true {
			// Connect has already recorded timings locally. Keep the normal
			// envelope and expose only the flags needed by the caller.
			text = "ok connected=true"
			reused := r.Data["reused"] == true
			r = social.Success()
			r.Data = map[string]any{"connected": true}
			if reused {
				r.Data["reused"] = true
				text += " reused=true"
			}
		}
		if full {
			raw, _ := json.Marshal(r)
			text = string(raw)
		}
		result := &mcp.CallToolResult{IsError: r.Code != "", StructuredContent: r, Content: []mcp.Content{&mcp.TextContent{Text: text}}}
		if imgContent != nil {
			result.Content = append(result.Content, imgContent)
		}
		return result, r, nil
	})
}
func server(s *social.Service) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "ai-social-mcp", Version: social.Version}, nil)
	register(srv, "social_inspect", "查渠道、账号、能力。", func(ctx context.Context, v social.Target) social.Result {
		return s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: v.Platform}, Op: social.Inspect})
	})
	register(srv, "social_search", "最多五条。小红书支持全站筛选，其余内置平台仅搜索本人当前页标题。", func(ctx context.Context, v social.Search) social.Result {
		return s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: v.Platform, Account: v.Account}, Op: "search_feeds", Keyword: v.Keyword, Filters: v.Filters})
	})
	register(srv, "social_publish", "授权发布。抖音 video 公开可见或仅自己可见，视频号 video 仅接受公开可见。小红书 images 或 video。", func(ctx context.Context, v social.PublishRequest) social.Result {
		if !v.Confirm {
			return social.Fail("confirmation_required", "validate", "请先取得发布授权。")
		}
		op := "publish_with_video"
		if len(v.Images) > 0 {
			op = "publish_content"
		}
		return s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: v.Platform, Account: v.Account, Key: v.Key, Confirm: v.Confirm}, Op: op, Media: v.VideoInput, Options: v.Options})
	})
	register(srv, "social_task", "查回执。unknown 禁重发，抖音/视频号可传 verify 只读复核。", s.CheckTask)
	registerActions(srv, s)
	// Enrich the client's normal discovery response, without an extra agent
	// call or a mutable copy of the registry. SDK tool pointers are shared.
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			res, err := next(ctx, method, req)
			if list, ok := res.(*mcp.ListToolsResult); ok && err == nil {
				for i, tool := range list.Tools {
					if tool.Name != "social_connect" {
						continue
					}
					names := slices.DeleteFunc(s.ConnectedPlatforms(ctx), func(name string) bool { return !validExtraPlatform(name) })
					if len(names) > 0 {
						copyTool := *tool
						copyTool.Description = "已登记 " + strings.Join(names, ",") + "。" + tool.Description
						list.Tools[i] = &copyTool
					}
				}
			}
			return res, err
		}
	})
	return srv
}
func registerActions(srv *mcp.Server, s *social.Service) {
	connect := func(ctx context.Context, platform, url string, relogin bool) social.Result {
		home, ok := browser.ConnectHome(url)
		if !ok || !validExtraPlatform(platform) || isBuiltinPlatform(platform) {
			return social.Fail("invalid_input", "validate", "仅限新平台标识和官方 HTTPS 首页，内置平台请使用原账号流程。")
		}
		return s.Connect(ctx, platform, home, relogin)
	}
	register(srv, "social_connect", "适配新平台。已登记只传 platform，首次加 url=官方 HTTPS 首页。提示登录后关窗，放弃请取消调用。connected=true 即停。", func(ctx context.Context, v social.ConnectArgs) social.Result {
		return connect(ctx, v.Platform, v.URL, false)
	})
	register(srv, "social_account", "status/qr(会话展示)/me、release 关浏览器、cdp(headed) 默认关闭。掉线先 release 再 connect(relogin=true)。", func(ctx context.Context, v social.AccountArgs) social.Result {
		// Existing clients and re-login share the same checks and registry.
		if v.Action == "connect" {
			if v.Tab != "" || v.Headed || v.Account != "" {
				return social.Fail("invalid_input", "validate", "接入不接受 tab、headed 或 account。")
			}
			return connect(ctx, v.Platform, v.URL, v.Relogin)
		}
		if v.URL != "" || v.Relogin {
			return social.Fail("invalid_input", "validate", "仅 connect 接受 url 或 relogin。")
		}
		return s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: v.Platform, Account: v.Account}, Op: social.Action("account", v.Action), Tab: v.Tab, Headed: v.Headed})
	})
	register(srv, "social_browser", "内置极简智能层（独立标签页，复用平台登录态，零外部依赖）：open(url,可选headed)/snapshot/screenshot(会话内展示截图)/act(kind=click/type/press/scroll/select/upload)/wait/close。upload 必传 confirm=true 且限 .local/data/media；任何会修改/发布/删除平台内容的交互前须先取得用户当次明确授权。", func(ctx context.Context, v social.BrowserArgs) social.Result {
		return s.Invoke(ctx, social.Command{Scope: v.Scope, Op: social.Action("browser", v.Action), Browser: v.Browser})
	})
	register(srv, "social_posts", "list/detail(可 brief)/delete。delete 必传 feed_id 与完整 title（未开放确定层写入的平台与编辑操作走 social_browser）。", func(ctx context.Context, v social.PostsArgs) social.Result {
		c := social.Command{Scope: v.Scope, Op: social.Action("posts", v.Action), Feed: v.Feed, Limit: v.Limit, Brief: v.Brief}
		if v.Action == "delete" {
			c.Patch = &v.Edit
		} else if v.Title != "" {
			return social.Fail("invalid_input", "validate", "仅 delete 接受 title 字段。")
		}
		return s.Invoke(ctx, c)
	})
	register(srv, "social_interact", "like/favorite/comment/reply。", func(ctx context.Context, v social.InteractArgs) social.Result {
		return s.Invoke(ctx, social.Command{Scope: v.Scope, Op: social.Action("interact", v.Action), Feed: v.Feed, User: v.User, Interaction: v.Interaction})
	})
	register(srv, "social_notifications", "小红书支持 unread/list（list 清未读，tab=mentions/likes/connections）；其余内置平台 unread 仅未读标记。", func(ctx context.Context, v social.NoticeArgs) social.Result {
		return s.Invoke(ctx, social.Command{Scope: v.Scope, Op: social.Action("notifications", v.Action), Tab: v.Tab, Limit: v.Limit})
	})
	register(srv, "social_analytics", "note 用 note_id。小红书另支持 creator 7/30 天。", func(ctx context.Context, v social.AnalyticsArgs) social.Result {
		return s.Invoke(ctx, social.Command{Scope: v.Scope, Op: social.Action("analytics", v.Action), Days: v.Days, Feed: v.Note})
	})
}
