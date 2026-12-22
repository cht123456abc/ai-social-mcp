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
	if !full {
		tool.OutputSchema = map[string]any{"type": "object", "required": []string{"state"}, "properties": map[string]any{"state": map[string]string{"type": "string"}}}
	}
	mcp.AddTool(s, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in T) (*mcp.CallToolResult, social.Result, error) {
		r := run(ctx, in)
		// The creator login prompt names the legacy QR tool. Keep other login paths intact.
		if (r.Code == "login_required" || r.Data["logged_in"] == false) && strings.Contains(r.Advice, "social_account") {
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
	instructions := "接入新平台调一次 social_connect，已知官网免搜索。提示用户登录后关闭本次全部窗口，成功即停，不验登。已知参数直接 social_run。未覆盖的只读查询用 social_browser，禁止用浏览器替代写入。写入须当次授权，未知用 social_task 核实，禁止重发。"
	srv := mcp.NewServer(&mcp.Implementation{Name: "ai-social-mcp", Version: social.Version}, &mcp.ServerOptions{Instructions: instructions})
	register(srv, "social_run", "执行已注册能力。写入须提供准确账号、稳定 key 和当次授权 confirm。", s.Run)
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
	register(srv, "social_task", "按任务号查询，未知禁重发。支持复核时可传 verify。", s.CheckTask)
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
func registerActions(srv *mcp.Server, s *social.Service) {
	connect := func(ctx context.Context, platform, url string, relogin bool) social.Result {
		home, ok := browser.ConnectHome(url)
		if legacyconfig.ReservedProfile(platform) {
			return social.Fail("invalid_input", "connect", "该标识与历史浏览器目录冲突，请核对平台标识。")
		}
		if isBuiltinPlatform(platform) {
			return social.Fail("invalid_input", "validate", "重新登录请传 relogin=true。")
		}
		if !validExtraPlatform(platform) {
			return social.Fail("invalid_input", "validate", "platform 需以小写英文字母开头，仅含小写字母、数字或下划线，最长 32 位。")
		}
		if !ok {
			return social.Fail("invalid_input", "validate", "url 请填写官方 HTTPS 首页（仅域名），已登记请省略 url。")
		}
		return s.Connect(ctx, platform, home, relogin)
	}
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
	register(srv, "social_browser", "只读探索 open/snapshot/screenshot/wait/close。成功后最后一次 close 带 business、key。收到 suggest 才询问固化，拒绝用 decline。", func(ctx context.Context, v social.BrowserArgs) social.Result {
		if v.Action == "act" {
			return social.Fail("permission", "validate", "只读浏览器不支持提交或编辑。")
		}
		if v.Action == "decline" {
			return s.DeclineSuggestion(v.Platform, v.Business)
		}
		return s.Invoke(ctx, social.Command{Scope: v.Scope, Op: social.Action("browser", v.Action), Browser: v.Browser})
	})
}
