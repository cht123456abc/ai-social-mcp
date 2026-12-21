package social

import (
	"context"
	"maps"
	"slices"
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

// Operation and Legacy adapt the remaining v2 commands. New capabilities
// register on Platform and do not need entries in this map.
type Operation func(context.Context, Command) Result
type Legacy map[string]Operation

type Preparer interface {
	Prepare(context.Context, Command) Result
}

func LegacyOperations(d Session) Legacy {
	if provider, ok := d.(interface{ Legacy() Legacy }); ok {
		return provider.Legacy()
	}
	return nil
}

func (s *Service) covers(d Session, slot, op string) bool {
	if LegacyOperations(d)[op] != nil {
		return true
	}
	for _, def := range s.platform(slot).Capabilities {
		if def.handles(op) {
			return true
		}
	}
	return false
}

type cdpOpener interface {
	OpenCDP(context.Context, bool) Result
}

type smartBrowser interface {
	RunBrowser(context.Context, Command) Result
}

func (s *Service) platformKnown(p string) bool {
	return s.preconfigured(p) || s.session(p) != nil
}

func guidance(r Result) Result {
	switch {
	case r.Submission == "unknown":
		r.Next = "verify_first"
	case r.Code == "login_required" || r.Code == "permission" || r.Code == "verification" || r.Code == "account_mismatch" || r.Code == "identity_unknown":
		r.Next = "user"
	case r.Code != "":
		r.Next = "stop"
	}
	return r
}
func (s *Service) Invoke(ctx context.Context, c Command) (out Result) {
	defer func() {
		out = guidance(out)
		out.Action = c.Op
		out.AdapterVersion = Version
		if s.platformKnown(c.Platform) {
			out.Platform = c.Platform
		}
	}()
	if v := c.validate(s.platformKnown); v.Code != "" {
		return v
	}
	p := s.platform(c.Platform)
	if p.Name != "" && c.Op != "release_session" && c.Op != "browser_close" {
		if r := s.checkHome(ctx, p); r.Code != "" {
			return r
		}
	}
	for _, capability := range p.Capabilities {
		if capability.legacyOp == "" || capability.legacyOp != c.Op {
			continue
		}
		args := legacyArgs(c, capability.action)
		return s.run(ctx, RunArgs{Scope: Scope{Platform: c.Platform, Account: c.Account, Action: capability.action}, Args: args}, true)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	d := s.session(c.Platform)
	if d == nil {
		return Fail("offline", "connect", "该平台未启用。")
	}

	start := time.Now()
	if c.Mutation() {
		unlock := s.lockWrite(ctx, c.Platform)
		if unlock == nil {
			return Fail("cancelled", "preflight", "已取消等待独占写入。")
		}
		defer unlock()
	}
	r := s.guard.Before(ctx, c.Platform, c.Op)
	if r.Code == "" {
		r = s.attempt(ctx, d, c)
		s.guard.After(c.Platform, c.Op, r)
	}
	s.store.record(c.Platform, c.Op, d.Source(), r, time.Since(start).Milliseconds())
	if c.Op == "browser_close" && c.Browser.Business != "" && r.State == "ok" && r.Data["closed"] == true {
		s.recordBusiness(d, c, &r)
	}
	return r
}
func (s *Service) attempt(ctx context.Context, d Session, c Command) (out Result) {
	source := d.Source()
	var pending Result
	defer func() {
		if recover() != nil {
			out = Fail("page_changed", "adapter", "页面解析失败，请检查适配器。")
			if pending.ID != "" {
				out = pending
			}
		}
		if out.Source == "" {
			out.Source = source
		}
	}()
	// Close synchronizes with in-flight actions. Preparing here would start a
	// browser just to close it and could refresh a pending login challenge.
	if c.Op == "release_session" {
		if ctx.Err() != nil {
			return Fail("cancelled", "preflight", "已取消释放。")
		}
		d.Close()
		return DataResult("", map[string]any{"released": true})
	}
	if c.Op == "browser_cdp" {
		if !s.cdpEnabled {
			return Fail("permission", "preflight", "对外 CDP 借出默认关闭；日常操作请直接使用 social_browser，如需外接调试或探路请设置 AI_SOCIAL_CDP=1。")
		}
		if opener, ok := d.(cdpOpener); ok {
			return opener.OpenCDP(ctx, c.Headed)
		}
	}
	if IsBrowserOp(c.Op) {
		if sb, ok := d.(smartBrowser); ok {
			return sb.RunBrowser(ctx, c)
		}
	}
	perform := LegacyOperations(d)[c.Op]
	registered := false
	if c.Op == "publish_content" || c.Op == "publish_with_video" {
		if def, ok := s.platform(c.Platform).find("post.publish"); ok && def.publication != nil {
			if !def.handles(c.Op) {
				return Unsupported()
			}
			publisher, ok := d.(Publisher)
			if !ok {
				return Fail("permission", "preflight", "发布缺少必要的素材和提交保护。")
			}
			if !publisher.WritesEnabled() {
				return Fail("permission", "preflight", "该账号未开启写入。")
			}
			perform = publisher.Publish
			registered = true
		}
	}
	if perform == nil && c.Op != Inspect {
		return Unsupported()
	}
	prep, ok := d.(Preparer)
	if !ok {
		return Unsupported()
	}
	defer d.Release()
	r := prep.Prepare(ctx, c)
	if r.Code != "" {
		return r
	}
	if c.Op == Inspect {
		if s.preconfigured(c.Platform) {
			r.Capabilities = s.legacyCapabilities(d, c.Platform, r)
		}
		if !s.cdpEnabled && len(r.Capabilities) > 0 {
			r.Capabilities = slices.DeleteFunc(slices.Clone(r.Capabilities), func(op string) bool {
				return op == "browser_cdp"
			})
		}
		if !strings.Contains(c.Platform, ":") {
			prefix := c.Platform + ":"
			var profiles []string
			for name := range s.sessions {
				if strings.HasPrefix(name, prefix) {
					profiles = append(profiles, name)
				}
			}
			if len(profiles) > 0 {
				slices.Sort(profiles)
				data := maps.Clone(r.Data)
				if data == nil {
					data = map[string]any{}
				}
				data["profiles"] = profiles
				r.Data = data
			}
		}
		return r
	}
	if !c.Anonymous() {
		if r.Account == "" {
			return Fail("login_required", "account", "请由用户完成登录。")
		}
		if r.Account != c.Account {
			return Fail("account_mismatch", "account", "停止操作并重新核对账号。")
		}
	}
	if ctx.Err() != nil {
		return Fail("cancelled", "preflight", "本次操作已取消。")
	}
	if !c.Mutation() {
		result := perform(ctx, c)
		if c.Op == "check_login_status" && s.preconfigured(c.Platform) && result.Code == "" && result.Data["writes_enabled"] != nil {
			result.Capabilities = s.legacyCapabilities(d, c.Platform, result)
		}
		return result
	}
	// Keep existing task keys stable across upgrades.
	const scope = "platform"
	key := Digest([]string{scope, c.Platform, c.Account, c.Op, c.Key})
	// A new intent is allowed to toggle a previous like or refresh a notification tab.
	// Content-addressed sends remain deduplicated even if the caller changes key.
	fingerprint := c
	fingerprint.Media.Key = ""
	if assets, ok := d.(interface {
		Fingerprint(context.Context, *Command) error
	}); ok {
		if err := assets.Fingerprint(ctx, &fingerprint); err != nil {
			return Fail("invalid_asset", "preflight", "无法核对素材指纹。")
		}
	}
	guardIntent := fingerprint
	guardIntent.Key = ""
	guard := Digest([]string{scope, Digest(guardIntent)})
	if c.Op == "delete_post" {
		// Freeze this operation on the entire post even if the title changes.
		guard = Digest([]string{scope, c.Platform, c.Account, c.Op, c.Feed})
	}
	if !slices.Contains([]string{"delete_post", "like_feed", "favorite_feed", "list_notifications"}, c.Op) {
		fingerprint.Key = ""
	}
	id := OperationID(scope, fingerprint)
	pending = guidance(Uncertain(id))
	pending.Platform = c.Platform
	pending.Source = source
	pending.Action = c.Op
	pending.AdapterVersion = Version
	if _, ok := d.(publicationReader); ok && c.Op == "publish_with_video" {
		pending.Data = map[string]any{"started_at": time.Now().UTC().Format(time.RFC3339)}
	}
	var equivalent []string
	if registered {
		def, _ := s.platform(c.Platform).find("post.publish")
		if def.equivalents != nil {
			for _, other := range def.equivalents(fingerprint) {
				alt := OperationID(scope, other)
				if alt != id && !slices.Contains(equivalent, alt) {
					equivalent = append(equivalent, alt)
				}
			}
		}
	}
	return s.commit(ctx, c, pending, key, guard, equivalent, registered, perform)
}

// OperationID hashes a normalized command after asset and key normalization.
func OperationID(scope string, c Command) string { return Digest([]string{scope, Digest(c)}) }
