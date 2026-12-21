package social

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"
)

// Each backend holds a session lock from preflight through verification.
type Driver interface {
	Source() string
	Supports(string) bool
	Prepare(context.Context, Command) Result
	Perform(context.Context, Command) Result
	Release()
	Close()
}

type cdpOpener interface {
	OpenCDP(context.Context, bool) Result
}

type smartBrowser interface {
	RunBrowser(context.Context, Command) Result
}

func (s *Service) platformKnown(p string) bool {
	return platformOK(p) || s.driver(p) != nil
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
	for _, capability := range s.platform(c.Platform).Capabilities {
		if capability.legacyOp == "" || capability.legacyOp != c.Op {
			continue
		}
		args := map[string]any{"tab": c.Tab}
		if c.Op == "list_feeds" {
			args = map[string]any{"limit": min(c.Limit, 5)}
		}
		return s.run(ctx, RunArgs{Scope: Scope{Platform: c.Platform, Account: c.Account, Action: capability.action}, Args: args}, true)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	d := s.driver(c.Platform)
	if d == nil {
		return Fail("offline", "connect", "该平台未启用。")
	}
	if !d.Supports(c.Op) {
		return Unsupported()
	}
	start := time.Now()
	if c.Mutation() {
		slot, _ := s.writes.LoadOrStore(c.Platform, make(chan struct{}, 1))
		lock := slot.(chan struct{})
		select {
		case lock <- struct{}{}:
			defer func() { <-lock }()
		case <-ctx.Done():
			return Fail("cancelled", "preflight", "已取消等待独占写入。")
		}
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
func (s *Service) attempt(ctx context.Context, d Driver, c Command) (out Result) {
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
	perform := d.Perform
	registered := false
	if c.Op == "publish_content" || c.Op == "publish_with_video" {
		if def, ok := s.platform(c.Platform).find("post.publish"); ok && def.publication != nil {
			publisher, ok := d.(Publisher)
			if !ok {
				return Fail("permission", "preflight", "发布缺少必要的素材和提交保护。")
			}
			perform = publisher.Publish
			registered = true
		}
	}
	defer d.Release()
	r := d.Prepare(ctx, c)
	if r.Code != "" {
		return r
	}
	if c.Op == Inspect {
		if !s.cdpEnabled && len(r.Capabilities) > 0 {
			r.Capabilities = slices.DeleteFunc(slices.Clone(r.Capabilities), func(op string) bool {
				return op == "browser_cdp"
			})
		}
		if !strings.Contains(c.Platform, ":") {
			prefix := c.Platform + ":"
			var profiles []string
			for name := range s.drivers {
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
		return d.Perform(ctx, c)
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
	if old, won := s.store.reserveIntent(id, key, guard, pending, equivalent); !won {
		return old
	}
	c.grant = &submission{}
	defer c.grant.close()
	r = perform(ctx, c)
	attempted, delivered := c.grant.close()
	if attempted && (!delivered || r.Submission == "not_sent" || ctx.Err() != nil) || registered && r.Submission == "verified" && !delivered {
		return pending
	}
	if c.Op == "publish_with_video" && r.Code == "verification" && r.Submission == "unknown" {
		// Only return the ephemeral challenge to the caller, never persist its image.
		s.guard.TriggerCooldown(c.Platform)
		pending.Advice = r.Advice
		pending.Data = r.Data
		return pending
	}
	if r.Submission == "not_sent" && r.Code != "" {
		if c.Op == "delete_post" && r.Stage == "delete_preflight" {
			r.ID, r.Action, r.Account, r.Platform, r.Source, r.AdapterVersion = id, c.Op, c.Account, c.Platform, source, Version
			if !s.store.complete(r) {
				return pending
			}
			return r
		}
		if (c.Op == "publish_with_video" || c.Op == "publish_content") && r.Stage == "publish_preflight" {
			if !s.store.releaseReservation(id) {
				return pending
			}
			r.ID = ""
			r.Action, r.Account, r.Platform, r.Source, r.AdapterVersion = c.Op, c.Account, c.Platform, source, Version
			return r
		}
	}
	if r.Code != "" || !Valid(r.Receipt, 128) || r.Account != c.Account || r.Action != c.Op || r.Submission != "verified" {
		return pending
	}
	r.ID = id
	r.Platform = c.Platform
	r.Source = source
	r.AdapterVersion = Version
	saved := r
	saved.Data = nil
	saved.Items = nil
	if !s.store.complete(saved) {
		return pending
	}
	return r
}

// OperationID hashes a normalized command after asset and key normalization.
func OperationID(scope string, c Command) string { return Digest([]string{scope, Digest(c)}) }
