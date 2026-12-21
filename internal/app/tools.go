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
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/legacyconfig"
	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func register[T any](s *mcp.Server, name, desc string, run func(context.Context, T) social.Result) {
	// All tools share the same envelope. Advertise only the invariant field.
	tool := &mcp.Tool{Name: name, Description: desc}
	full := os.Getenv("AI_SOCIAL_FULL_TEXT") == "1"
	candidate := os.Getenv("AI_SOCIAL_TOOLS") == "5"
	if !full {
		tool.OutputSchema = map[string]any{"type": "object", "required": []string{"state"}, "properties": map[string]any{"state": map[string]string{"type": "string"}}}
	}
	mcp.AddTool(s, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in T) (*mcp.CallToolResult, social.Result, error) {
		r := run(ctx, in)
		// The creator login prompt names the legacy QR tool. Keep other login paths intact.
		if candidate && (r.Code == "login_required" || r.Data["logged_in"] == false) && strings.Contains(r.Advice, "social_account") {
			r.Advice = `沿用当前 platform，调用 social_inspect(session="qr") 在当前会话扫码。`
		}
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
		if suggestion, ok := r.Data["evolution"]; ok {
			raw, _ := json.Marshal(suggestion)
			text += " evolution=" + string(raw) + " 请询问用户是否固化，获准后才开发。"
		}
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
	candidate := os.Getenv("AI_SOCIAL_TOOLS") == "5"
	instructions := "适配、添加或接入新平台，直接调用一次 social_connect。提示用户登录后关闭本次全部登录窗口，放弃请取消调用。常规接入无需读文档、运行终端或写代码，已知官网免搜索。接入成功即停，不验登、不测业务。"
	if candidate {
		instructions += "已知参数直接 social_run。未覆盖的只读查询可用 social_browser。未迁移的删除、互动、清未读等操作须用原专用工具，不可用时停止，禁止用浏览器替代。提交状态未知时用 social_task 核实，禁止重发。"
	} else {
		instructions += "操作内置平台优先用专用工具，其他平台或未覆盖的操作用 social_browser。异常时参考返回的处理建议。"
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "ai-social-mcp", Version: social.Version}, &mcp.ServerOptions{Instructions: instructions})
	if candidate {
		register(srv, "social_run", "执行已注册能力。本人资料用 account.profile，args 按能力提供。", s.Run)
		register(srv, "social_inspect", "静态列平台，传 platform 列能力，加 action 查参数。live=true 核验账号。session 可选 release、qr 或 cdp。", func(ctx context.Context, v struct {
			Platform string `json:"platform,omitempty"`
			Action   string `json:"action,omitempty"`
			Live     bool   `json:"live,omitempty"`
			Session  string `json:"session,omitempty"`
			Headed   bool   `json:"headed,omitempty"`
		}) social.Result {
			if v.Headed && v.Session != "cdp" {
				return social.Fail("invalid_input", "validate", "仅 cdp 支持 headed。")
			}
			if v.Session != "" {
				if v.Platform == "" || v.Action != "" || v.Live || !slices.Contains([]string{"release", "qr", "cdp"}, v.Session) {
					return social.Fail("invalid_input", "validate", "session 单独搭配 platform 使用。")
				}
				return s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: v.Platform}, Op: social.Action("account", v.Session), Headed: v.Headed})
			}
			if v.Live && v.Platform != "" && v.Action == "" {
				return s.InspectAccount(ctx, v.Platform)
			}
			if v.Live || v.Action != "" && v.Platform == "" {
				return social.Fail("invalid_input", "validate", "请核对 platform、action 与 live。")
			}
			return s.Discover(v.Platform, v.Action)
		})
	} else {
		register(srv, "social_inspect", "查渠道、账号、能力。", func(ctx context.Context, v social.Target) social.Result {
			return s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: v.Platform}, Op: social.Inspect})
		})
		register(srv, "social_search", "最多五条。小红书支持全站筛选，YouTube 搜索本频道视频标题，其余内置平台仅搜索本人当前页标题。", func(ctx context.Context, v social.Search) social.Result {
			return s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: v.Platform, Account: v.Account}, Op: "search_feeds", Keyword: v.Keyword, Filters: v.Filters})
		})
		register(srv, "social_publish", "授权发布。抖音 video 公开可见或仅自己可见，视频号 video 仅接受公开可见。小红书 images 或 video。", s.Publish)
	}
	register(srv, "social_task", "查回执。unknown 禁重发，抖音/视频号可传 verify 只读复核。", s.CheckTask)
	registerActions(srv, s, candidate)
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
						copyTool.Description = "已登记（最多列12个）" + strings.Join(names, ",") + "。" + tool.Description
						list.Tools[i] = &copyTool
					}
				}
			}
			return res, err
		}
	})
	return srv
}
func registerActions(srv *mcp.Server, s *social.Service, candidate bool) {
	connect := func(ctx context.Context, platform, url string, relogin bool) social.Result {
		home, ok := browser.ConnectHome(url)
		if legacyconfig.ReservedProfile(platform) {
			return social.Fail("invalid_input", "connect", "该标识与历史浏览器目录冲突，请核对平台标识。")
		}
		if isBuiltinPlatform(platform) {
			return social.Fail("invalid_input", "validate", "内置平台请使用 social_account 的账号流程。")
		}
		if !validExtraPlatform(platform) {
			return social.Fail("invalid_input", "validate", "platform 需以小写英文字母开头，仅含小写字母、数字或下划线，最长 32 位。")
		}
		if !ok {
			return social.Fail("invalid_input", "validate", "url 请填写官方 HTTPS 首页（仅域名），已登记请省略 url。")
		}
		return s.Connect(ctx, platform, home, relogin)
	}
	if candidate {
		register(srv, "social_connect", "接入新平台调一次，提示登录后关闭本次全部窗口。重新登录先 release，再传 relogin=true。成功即停。", func(ctx context.Context, v struct {
			social.ConnectArgs
			Relogin bool `json:"relogin,omitempty"`
		}) social.Result {
			name, _, _ := strings.Cut(v.Platform, ":")
			if isBuiltinPlatform(name) {
				if !v.Relogin || v.URL != "" {
					return social.Fail("invalid_input", "connect", "预置平台重新登录只传 platform 和 relogin=true。")
				}
				return s.Reconnect(ctx, v.Platform)
			}
			return connect(ctx, v.Platform, v.URL, v.Relogin)
		})
	} else {
		register(srv, "social_connect", "适配、添加、接入新平台调一次。已登记只传 platform，已知官网免搜索。提示登录后关闭所有登录窗，放弃则取消。connected=true 即停，不验登、不测业务。", func(ctx context.Context, v social.ConnectArgs) social.Result {
			return connect(ctx, v.Platform, v.URL, false)
		})
	}
	if !candidate {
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
	}
	register(srv, "social_browser", "独立标签页复用登录态：open(url,可选headed)/snapshot/screenshot(会话展示)/act(kind=click/type/press/scroll/select/upload)/wait/close。upload 必传 confirm=true 且限 .local/data/media；任何会修改/发布/删除平台内容的交互前须先取得用户当次明确授权。未内置业务成功后最后一次 close 带 business，仅 evolution.suggest 时询问是否固化，用户拒绝调 decline 带同一 business。", func(ctx context.Context, v social.BrowserArgs) social.Result {
		if v.Action == "decline" {
			return s.DeclineSuggestion(v.Platform, v.Business)
		}
		return s.Invoke(ctx, social.Command{Scope: v.Scope, Op: social.Action("browser", v.Action), Browser: v.Browser})
	})
	if candidate {
		return
	}
	register(srv, "social_posts", "list/detail(可 brief)/delete。YouTube list 默认汇总频道及全部视频、Shorts、直播的播放/点赞/评论。delete 必传 feed_id 与完整 title（未开放确定层写入的平台与编辑操作走 social_browser）。", func(ctx context.Context, v social.PostsArgs) social.Result {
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
	register(srv, "social_notifications", "小红书支持 unread/list（list 清未读，tab=mentions/likes/connections）；YouTube 暂不支持，其他内置平台 unread 仅未读标记。", func(ctx context.Context, v social.NoticeArgs) social.Result {
		return s.Invoke(ctx, social.Command{Scope: v.Scope, Op: social.Action("notifications", v.Action), Tab: v.Tab, Limit: v.Limit})
	})
	register(srv, "social_analytics", "note 用 note_id。creator 支持小红书 7/30 天、YouTube 28 天。", func(ctx context.Context, v social.AnalyticsArgs) social.Result {
		return s.Invoke(ctx, social.Command{Scope: v.Scope, Op: social.Action("analytics", v.Action), Days: v.Days, Feed: v.Note})
	})
}
