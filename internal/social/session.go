package social

import (
	"context"
	"strings"
	"time"
)

// Session owns account-scoped resources. New read capabilities only require
// the browser lease. No business dispatch is part of the session contract.
type Session interface {
	Source() string
	Release()
	Close()
}

func guidance(r Result) Result {
	switch {
	case r.Submission == "unknown":
		r.Next = "verify_first"
	case r.Code == "login_required" || r.Code == "permission" || r.Code == "verification" || r.Code == "account_mismatch" || r.Code == "identity_unknown":
		r.Next = "user"
	case (r.Next == "explore" || r.Next == "act") && r.Submission == "not_sent":
		return r
	case r.Code == "page_changed" && r.Submission == "not_sent":
		r.Next = "diagnose"
		r.Advice += " 只读诊断现场，优先用安全替代路径交付。无可用路径再修复。"
	case r.Code != "":
		r.Next = "stop"
	}
	return r
}

func (s *Service) SessionAction(ctx context.Context, slot, action string, headed bool) Result {
	d := s.session(slot)
	if d == nil {
		return Unsupported()
	}
	if action == "release" {
		d.Close()
		s.forget(slot)
		s.readFailures.Delete(slot)
		r := DataResult("", map[string]any{"released": true})
		s.guard.After(slot, "release", r)
		return r
	}
	p := s.platform(slot)
	switch action {
	case "qr":
		if p.QR != nil {
			return guidance(s.withPage(ctx, p, Capability{}, Scope{Platform: slot, Action: action}, func(ctx context.Context, v View) Result { return p.QR(ctx, v.Page) }))
		}
	case "cdp":
		if r := s.checkHome(ctx, p, slot); r.Code != "" {
			return r
		}
		if !s.cdpEnabled {
			return Fail("permission", "preflight", "本机 CDP 默认关闭。")
		}
		if op, ok := d.(interface {
			OpenCDP(context.Context, bool) Result
		}); ok {
			return op.OpenCDP(ctx, headed)
		}
	}
	return Unsupported()
}
func (s *Service) RunBrowser(ctx context.Context, in BrowserArgs) (out Result) {
	if in.Grant != "" || in.Authorize != nil || in.Action == "begin" || in.Action == "submit" || in.Action == "verify" {
		return s.interact(ctx, in)
	}
	bad := Fail("invalid_input", "validate", "检查浏览动作、网址或任务标识。")
	if in.Backend != nil && (in.Action != "open" || !in.Backend.Empty()) {
		return bad
	}
	if in.Action != "act" && (in.Op != "" || in.Ref != "") {
		return bad
	}
	if in.Action == "decline" {
		return s.DeclineSuggestion(in.Platform, in.Business)
	}
	if in.Business != "" && (in.Action != "close" || !validBusiness(in.Business) || !Valid(in.Key, 128)) {
		return bad
	}
	switch in.Action {
	case "act":
		if !Valid(in.Ref, 96) || !ValidName(in.Op) || in.Key != "" || in.URL != "" || in.FullPage || in.WaitMS != 0 {
			return bad
		}
	case "open":
		if !Valid(in.URL, 2048) || strings.ContainsAny(in.URL, "\r\n\t") {
			return bad
		}
	case "snapshot", "screenshot", "wait", "close":
	default:
		return Unsupported()
	}
	if in.Limit < 0 || in.Limit > 120 || in.WaitMS < 0 || in.WaitMS > 10000 || len(in.Text) > 200 {
		return bad
	}
	d := s.session(in.Platform)
	b, ok := d.(interface {
		RunBrowser(context.Context, BrowserArgs) Result
	})
	if !ok {
		return Unsupported()
	}
	if in.Action != "close" {
		if r := s.checkHome(ctx, s.platform(in.Platform), in.Platform); r.Code != "" {
			return r
		}
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	defer func() {
		if recover() != nil {
			out = PageError()
		}
	}()
	if in.Action == "open" || in.Action == "act" {
		if r := s.guard.Before(ctx, in.Platform, "browser.open"); r.Code != "" {
			return r
		}
	}
	r := b.RunBrowser(ctx, in)
	if in.Action == "open" || in.Action == "act" {
		s.guard.After(in.Platform, "browser.open", r)
	}
	if in.Action == "close" && in.Business != "" && r.State == "ok" && r.Code == "" && r.Data["closed"] == true {
		s.recordBusiness(in, &r)
	}
	if in.Action == "close" {
		s.readFailures.Delete(in.Platform)
		delete(r.Data, "steps")
	}
	return guidance(r)
}
