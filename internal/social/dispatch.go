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

func (s *Service) getDriver(p string) Driver {
	s.mu.RLock()
	d := s.drivers[p]
	s.mu.RUnlock()
	return d
}

func (s *Service) maybeReloadDriver(p string, forceCheck bool) Driver {
	s.mu.RLock()
	cur := s.drivers[p]
	loader := s.dynamicLoader
	s.mu.RUnlock()
	if loader == nil || (cur != nil && !forceCheck) {
		return cur
	}
	next, changed := loader(p, cur)
	if !changed || next == nil {
		return cur
	}
	s.mu.Lock()
	prev := s.drivers[p]
	s.drivers[p] = next
	s.mu.Unlock()
	if prev != nil && prev != next {
		prev.Close()
	}
	return next
}

func (s *Service) driverNamesWithPrefix(prefix string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []string
	for name := range s.drivers {
		if strings.HasPrefix(name, prefix) {
			out = append(out, name)
		}
	}
	return out
}

func (s *Service) platformKnown(p string) bool {
	if platformOK(p) || s.getDriver(p) != nil {
		return true
	}
	return s.maybeReloadDriver(p, false) != nil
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
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	d := s.maybeReloadDriver(c.Platform, c.Op == Inspect)
	if d == nil {
		return Fail("offline", "connect", "该平台未启用。")
	}
	if !d.Supports(c.Op) {
		return Unsupported()
	}
	start := time.Now()
	r := s.guard.Before(ctx, c.Platform, c.Op)
	if r.Code == "" {
		r = s.attempt(ctx, d, c)
		s.guard.After(c.Platform, c.Op, r)
	}
	s.store.record(c.Platform, c.Op, d.Source(), r, time.Since(start).Milliseconds())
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
			profiles := s.driverNamesWithPrefix(c.Platform + ":")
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
	if old, won := s.store.reserveOperation(id, key, guard, pending); !won {
		return old
	}
	r = d.Perform(ctx, c)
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
