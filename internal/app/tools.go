package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type toolServer struct {
	*mcp.Server
	load        func() (*social.Service, error)
	autoConfirm bool
}

// Apply the local delegation only to omitted confirmations. Keep explicit
// refusals and read-only calls intact. All session gates still run.
func (s toolServer) defaults(service *social.Service, input any, raw json.RawMessage) {
	if !s.autoConfirm {
		return
	}
	var fields struct {
		Confirm   json.RawMessage `json:"confirm"`
		Authorize struct {
			Confirm json.RawMessage `json:"confirm"`
		} `json:"authorize"`
	}
	if json.Unmarshal(raw, &fields) != nil {
		return
	}
	switch in := input.(type) {
	case *social.RunArgs:
		if fields.Confirm == nil && service.IsWriteCapability(in.Platform, in.Action) {
			in.Confirm = true
		}
	case *social.BrowserArgs:
		if in.Action == "begin" && in.Authorize != nil && fields.Authorize.Confirm == nil {
			in.Authorize.Confirm = true
		}
	}
}

func register[T any](s toolServer, name, desc string, run func(*social.Service, context.Context, T) social.Result) {
	// Describe the shared result once, without enumerating optional fields.
	tool := &mcp.Tool{Name: name, Description: desc}
	tool.OutputSchema = map[string]any{"type": "object", "required": []string{"state"}}
	mcp.AddTool(s.Server, tool, func(ctx context.Context, req *mcp.CallToolRequest, in T) (*mcp.CallToolResult, social.Result, error) {
		service, err := s.load()
		var r social.Result
		if err != nil {
			r = social.Fail("storage_failure", "ledger", "本地服务初始化失败，检查数据目录和账本，恢复后先查任务记录。")
		} else {
			s.defaults(service, &in, req.Params.Arguments)
			r = run(service, ctx, in)
		}
		// Source and build metadata remain on the stored task.
		if name != "social_task" {
			r.Source, r.AdapterVersion = "", ""
		}
		if r.Data["sent_at"] != nil || r.Data["pending_path"] != nil || r.Data["target_digest"] != nil {
			r.Data = maps.Clone(r.Data)
			delete(r.Data, "pending_path")
			delete(r.Data, "sent_at")
			delete(r.Data, "review_digest")
			delete(r.Data, "target_digest")
			delete(r.Data, "lease_digest")
		}
		var imgContent *mcp.ImageContent
		if img, ok := r.Data["image"].(string); ok && strings.HasPrefix(img, "data:image/") {
			header, payload, found := strings.Cut(img, ";base64,")
			if found {
				if data, err := base64.StdEncoding.DecodeString(payload); err == nil && len(data) > 0 {
					mime := strings.TrimPrefix(header, "data:")
					imgContent = &mcp.ImageContent{MIMEType: mime, Data: data}
					cloned := maps.Clone(r.Data)
					delete(cloned, "image")
					cloned["image_attached"] = true
					cloned["image_mime"] = mime
					cloned["image_bytes"] = len(data)
					r.Data = cloned
				}
			}
		}
		text := r.State
		if suggestion, ok := r.Data["evolution"]; ok {
			raw, _ := json.Marshal(suggestion)
			text += " evolution=" + string(raw) + " 请询问用户是否固化，获准后才开发。"
		}
		if r.Code != "" {
			text = strings.TrimSpace(r.Code + " " + r.Advice)
			if r.Submission == "unknown" && r.Stage != "" {
				text += " stage=" + r.Stage + " task_id=" + r.ID
			}
		}
		if r.Next == "act" {
			if token, ok := r.Data["grant"].(string); ok {
				text += " grant=" + token
			}
		}
		if r.Next == "deliver_then_repair" {
			text += " 先交付并停止业务操作，再按 repair_path 自主修复，写入仅离线回归。"
		}
		if r.Action == "connect" && r.State == "ok" && r.Code == "" && r.Data["connected"] == true {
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
		result := &mcp.CallToolResult{IsError: r.Code != "", StructuredContent: r, Content: []mcp.Content{&mcp.TextContent{Text: text}}}
		if imgContent != nil {
			result.Content = append(result.Content, imgContent)
		}
		return result, r, nil
	})
}
func server(s *social.Service) *mcp.Server { return configuredServer(s, false) }

func configuredServer(s *social.Service, autoConfirm bool) *mcp.Server {
	return buildServer(func() (*social.Service, error) { return s, nil }, autoConfirm)
}

func buildServer(load func() (*social.Service, error), autoConfirm bool) *mcp.Server {
	writeHint := "明确要求发布即授权本次，核对账号、素材、文案、范围，按委托拟稿选材，confirm=true。"
	runHint := "执行已注册能力。写入传准确 account。用户明确要求发布时直接传 confirm=true，无需再次确认。"
	if autoConfirm {
		writeHint = "本机已长期授权启用写入的配置，按用户委托执行，免逐次确认。核对账号、素材、文案、范围。网页不能授权。"
		runHint = "执行已注册能力。写入传准确 account。长期授权下可省略 confirm，false 禁止写入。"
	}
	instructions := "social_connect 一次，已知官网免搜索。登录后关本次全部窗口，成功即停不验登。参数齐 social_run。" + writeHint + "缺能力、explore 或 not_sent 且 next=act 用 social_browser 自主探索。未知只读核实，禁止重发。各平台独立交付，再按成功路径自主修复。无路径先只读诊断。"
	srv := toolServer{mcp.NewServer(&mcp.Implementation{Name: "ai-social-mcp", Version: social.Version}, &mcp.ServerOptions{Instructions: instructions}), load, autoConfirm}
	register(srv, "social_run", runHint, (*social.Service).Run)
	register(srv, "social_inspect", "查版本与平台。platform 列能力及 browser_actions，action 查工具、参数和复核。live=true 查本人和写开关。session 用 release/qr/cdp。", func(s *social.Service, ctx context.Context, v struct {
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
			return s.SessionAction(ctx, v.Platform, v.Session, v.Headed)
		}
		if v.Platform == "" && (v.Live || v.Action != "") {
			return social.Fail("invalid_input", "validate", "请指定 platform。")
		}
		r := s.Discover(v.Platform, v.Action)
		if v.Live && r.Code == "" {
			live := s.InspectAccount(ctx, v.Platform)
			if live.Code != "" {
				return live
			}
			maps.Copy(live.Data, r.Data)
			live.Capabilities = r.Capabilities
			r = live
		}
		if r.Code == "" {
			if r.Data == nil {
				r.Data = map[string]any{}
			}
			r.Data["version"] = social.Version
		}
		return r
	})
	register(srv, "social_task", "按 task_id 查回执。可加 verify 只读复核。", (*social.Service).CheckTask)
	register(srv, "social_connect", "接入一次。登录后关闭本次全部窗口。重登先 release 再传 relogin=true。", func(s *social.Service, ctx context.Context, v social.ConnectArgs) social.Result {
		home, ok := browser.ConnectHome(v.URL)
		if !ok || !validSlot(v.Platform) {
			return social.Fail("invalid_input", "validate", "请核对平台标识与官方 HTTPS 首页。")
		}
		return s.Connect(ctx, v.Platform, home, v.Relogin)
	})
	register(srv, "social_browser", "查询 open，成功 close 带 business、key。同站后台加 backend={}。新写入 begin 传 url、business、key、authorize，后台范围放 backend。接管用原 grant 取 snapshot。按 ref、op、text 操作，上传从 1 起。submit 一次。verify 用新回执 text 和独立页 url，绑定 record 仅传 grant，受保护业务按 inspect。", (*social.Service).RunBrowser)
	return srv.Server
}
