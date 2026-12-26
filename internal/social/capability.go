package social

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/google/jsonschema-go/jsonschema"
)

// PageRequest permits only explicitly scoped requests from the authorized document.
type PageRequest func(u *url.URL, method string, final bool) bool

// PageCheck only observes identity and evidence. It never chooses controls.
type PageCheck func(ctx context.Context, page *rod.Page, action string) Result

// Platform describes compiled code. It never creates a browser profile.
type Platform struct {
	QR                      func(context.Context, *rod.Page) Result
	Review                  func(context.Context, View, Result, map[string]any) string
	Name, Home, DisplayName string
	Identify                func(context.Context, *rod.Page) Result
	Capabilities            []Capability
	BrowserActions          []BrowserAction
	ReadPages               []string // Exact additional HTTPS pages for read-only exploration.

	// A read-only match can never verify an unbound task.
	AllowUnboundMatch bool
}

type Access string

const (
	Public Access = "public"
	Self   Access = "self"
)

type View struct {
	commit         func(*Intent) Result
	Identity       Result
	Page           *rod.Page
	Account        string
	Platform, Root string
}

type RunArgs struct {
	Scope
	Args map[string]any `json:"args,omitempty"`
}

type Capability struct {
	uploadOrigins        []string
	write                bool
	Description          Description
	action, submitOrigin string
	access               Access
	schema               *jsonschema.Resolved
	bind                 func(map[string]any) (func(context.Context, View) Result, error)
}

var platformID = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
var actionID = regexp.MustCompile(`^[a-z]+(\.[a-z]+){1,3}$`)

func ValidName(name string) bool { return platformID.MatchString(name) }

func definition[T any](action, summary string, access Access) Capability {
	schema, err := jsonschema.For[T](nil)
	if err != nil || schema.Type != "object" {
		return Capability{}
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return Capability{}
	}
	return Capability{action: action, Description: Description{summary: summary}, access: access, schema: resolved}
}

func decodeInput[T any](schema *jsonschema.Resolved, args map[string]any, validate func(T) error) (T, error) {
	var input T
	if args == nil {
		args = map[string]any{}
	}
	if err := schema.Validate(args); err != nil {
		return input, err
	}
	b, err := json.Marshal(args)
	if err != nil {
		return input, err
	}
	if err = json.Unmarshal(b, &input); err != nil {
		return input, err
	}
	return input, validate(input)
}

// Read binds one concrete input type for both discovery and execution.
func Read[T any](action, summary string, access Access, validate func(T) error, run func(context.Context, View, T) Result) Capability {
	c := definition[T](action, summary, access)
	if c.schema == nil || validate == nil || run == nil {
		return Capability{}
	}
	c.bind = func(args map[string]any) (func(context.Context, View) Result, error) {
		input, err := decodeInput(c.schema, args, validate)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, v View) Result { return run(ctx, v, input) }, nil
	}
	return c
}

// WithSubmitOrigin pins the irreversible step to a distinct, declared editor.
func (c Capability) WithSubmitOrigin(home string) Capability { c.submitOrigin = home; return c }

// WithUploadOrigins declares dedicated object stores, never editor or navigation targets.
func (c Capability) WithUploadOrigins(origins ...string) Capability {
	c.uploadOrigins = slices.Clone(origins)
	return c
}
func originURL(home string) bool {
	u, err := url.Parse(home)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && home == "https://"+u.Hostname()+"/"
}
func (c Capability) valid(p Platform) bool {
	for _, origin := range c.uploadOrigins {
		if !c.write || c.submitOrigin == "" || !originURL(origin) {
			return false
		}
	}
	return actionID.MatchString(c.action) && len(c.action) <= 64 && Valid(c.Description.summary, 512) && (c.Description.review == nil || c.write && p.Review != nil) && c.schema != nil && c.bind != nil &&
		(c.access == Public && !c.write || c.access == Self && p.Identify != nil) &&
		(c.submitOrigin == "" || c.write && originURL(c.submitOrigin))
}

// Install is called once, before the service starts serving requests.
func (s *Service) Install(platforms []Platform) error {
	registry := map[string]Platform{}
	for _, p := range platforms {
		if !originURL(p.Home) || !platformID.MatchString(p.Name) || registry[p.Name].Name != "" {
			return fmt.Errorf("invalid or duplicate platform %q", p.Name)
		}
		seen := map[string]bool{}
		for _, c := range p.Capabilities {
			if seen[c.action] || !c.valid(p) {
				return fmt.Errorf("invalid or duplicate capability %s/%s", p.Name, c.action)
			}
			seen[c.action] = true
		}
		for _, raw := range p.ReadPages {
			u, err := url.Parse(raw)
			if err != nil || !originURL("https://"+u.Host+"/") || u.Path == "" || raw != "https://"+u.Host+u.Path || strings.ContainsAny(raw, "?#") {
				return fmt.Errorf("invalid read page for %s", p.Name)
			}
		}
		p.BrowserActions = slices.Clone(p.BrowserActions)
		for i, a := range p.BrowserActions {
			if seen[a.Business] || !a.valid(p) {
				return fmt.Errorf("invalid or duplicate browser action %s/%s", p.Name, a.Business)
			}
			seen[a.Business] = true
			p.BrowserActions[i].Values = slices.Clone(a.Values)
		}
		p.ReadPages = slices.Clone(p.ReadPages)
		p.Capabilities = slices.Clone(p.Capabilities)
		registry[p.Name] = p
	}
	s.platforms = registry
	return nil
}
func (s *Service) platform(slot string) Platform {
	name, _, _ := strings.Cut(slot, ":")
	return s.platforms[name]
}
func (p Platform) find(action string) (Capability, bool) {
	for _, c := range p.Capabilities {
		if c.action == action {
			return c, true
		}
	}
	return Capability{}, false
}

func (s *Service) Discover(slot, action string) Result {
	if slot == "" {
		var names []string
		s.sessions.Range(func(k, _ any) bool { names = append(names, k.(string)); return true })
		names = append(names, s.ConnectedPlatforms(context.Background())...)
		for name := range s.platforms {
			names = append(names, name)
		}
		slices.Sort(names)
		return DataResult("", map[string]any{"platforms": slices.Compact(names)})
	}
	p := s.platform(slot)
	if action == "" {
		r := Success()
		r.Platform = slot
		home := p.Home
		if home == "" {
			err := s.store.QueryRow("SELECT home FROM connected_platforms WHERE platform=? AND ready=1", slot).Scan(&home)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return dbFailure()
			}
		}
		if home != "" {
			r.Data = map[string]any{"home": home}
			if len(p.BrowserActions) > 0 {
				names := make([]string, len(p.BrowserActions))
				for i, a := range p.BrowserActions {
					names[i] = a.Business
				}
				r.Data["browser_actions"] = names
			}
			if len(p.ReadPages) > 0 {
				r.Data["read_pages"] = slices.Clone(p.ReadPages)
				if page := p.singleEntry(); page != "" {
					r.Data["write_page"] = page
				}
			}
		}
		if _, ok := s.sessions.Load(slot); p.Name == "" && home == "" && !ok {
			return Unsupported()
		}
		for _, c := range p.Capabilities {
			r.Capabilities = append(r.Capabilities, c.action)
		}
		return r
	}
	if c, ok := p.find(action); ok {
		return c.describe()
	}
	for _, a := range p.BrowserActions {
		if a.Business == action {
			return a.describe()
		}
	}
	return Unsupported()
}

func (s *Service) checkHome(ctx context.Context, p Platform, slot string) Result {
	if p.Home == "" {
		return Success()
	}
	var conflict bool
	if err := s.store.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM connected_platforms WHERE platform IN (?,?) AND home<>?)", p.Name, slot, p.Home).Scan(&conflict); err != nil {
		return dbFailure()
	}
	if conflict {
		return Fail("platform_conflict", "connect", "登记官网与编译来源冲突，请核对平台。")
	}
	return Success()
}

func (s *Service) Run(ctx context.Context, in RunArgs) (out Result) {
	defer func() {
		out = guidance(out)
		if out.Platform == "" {
			out.Platform = in.Platform
		}
		if out.Action == "" {
			out.Action = in.Action
		}
		if out.AdapterVersion == "" {
			out.AdapterVersion = Version
		}
	}()
	p := s.platform(in.Platform)
	c, ok := p.find(in.Action)
	if !ok {
		return Unsupported()
	}
	if c.write {
		if !in.Confirm {
			return Fail("confirmation_required", "validate", "写入须传 confirm=true。用户明确要求发布即为本次授权，无需重复询问。")
		}
		if !Valid(in.Account, 128) {
			return Fail("invalid_account", "validate", "请核对账号。")
		}
	}
	if !c.write && (in.Confirm || in.Account != "" && (c.access == Public || !Valid(in.Account, 128))) {
		return Fail("invalid_input", "validate", "检查只读参数与账号要求。")
	}
	run, err := c.bind(in.Args)
	if err != nil {
		return Fail("invalid_input", "validate", "检查参数名称、类型和范围，可通过 social_inspect 查询。")
	}
	r := s.withPage(ctx, p, c, in.Scope, run)
	if !c.write {
		s.readFailures.Delete(in.Platform)
		if (r.Code == "page_changed" || r.Code == "timeout") && r.Submission == "not_sent" && ctx.Err() == nil {
			s.readFailures.Store(in.Platform, readFailure{in.Action, time.Now().Add(15 * time.Minute)})
			r.Next = "explore"
			r.Advice = "优先用 social_browser 在原配置完成查询。成功 close 带原 business 和 key，交付后修复。"
		}
	}
	return r
}

func onOrigin(page *rod.Page, home string) bool {
	tree, err := page.Info()
	if err != nil {
		return false
	}
	u, err := url.Parse(tree.URL)
	return err == nil && u.User == nil && u.Scheme+"://"+u.Host+"/" == home
}
func (s *Service) InspectAccount(ctx context.Context, slot string) Result {
	p := s.platform(slot)
	if p.Identify == nil {
		return Unsupported()
	}
	scope := Scope{Platform: slot, Action: Inspect}
	r := s.withPage(ctx, p, Capability{access: Self}, scope, func(_ context.Context, v View) Result {
		return DataResult(v.Account, map[string]any{"logged_in": true, "writes_enabled": writesEnabled(s.session(slot))})
	})
	r.Platform, r.Action = slot, Inspect
	return guidance(r)
}
func writesEnabled(d Session) bool {
	gate, ok := d.(interface{ WritesEnabled() bool })
	return ok && gate.WritesEnabled()
}
func (s *Service) withPage(ctx context.Context, p Platform, c Capability, in Scope, run func(context.Context, View) Result) (out Result) {
	timeout := time.Minute
	if c.write {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if r := s.checkHome(ctx, p, in.Platform); r.Code != "" {
		return r
	}
	d := s.session(in.Platform)
	if d == nil {
		return Fail("offline", "connect", "请先接入或启用该平台。")
	}
	session, ok := d.(interface {
		Acquire(time.Duration)
		CapabilityPage() (*rod.Page, error)
	})
	if !ok {
		return Unsupported()
	}
	if c.write && !writesEnabled(d) {
		return Fail("permission", "preflight", "该配置未启用写入，请检查 AI_SOCIAL_CONNECTED_WRITES 和服务进程。")
	}
	start := time.Now()
	session.Acquire(30 * time.Second)
	defer d.Release()
	s.forget(in.Platform)
	pace := in.Action
	if c.write {
		pace = "write"
	}
	if r := s.guard.Before(ctx, in.Platform, pace); r.Code != "" {
		return r
	}
	defer func() {
		if recover() != nil {
			out = PageError()
		}
		if out.Source == "" {
			out.Source = d.Source()
		}
		if out.Code == "verification" || in.Action == "qr" && out.Data["image"] != nil {
			if keep, ok := d.(interface{ PreservePage() }); ok {
				keep.PreservePage()
			}
		}
		s.guard.After(in.Platform, pace, out)
		s.store.record(in.Platform, in.Action, d.Source(), out, time.Since(start).Milliseconds())
	}()
	if ctx.Err() != nil {
		return Fail("cancelled", "preflight", "会话等待已取消。")
	}
	page, err := session.CapabilityPage()
	if err != nil || page == nil {
		return BrowserUnavailable("browser", err)
	}
	v := View{Page: page.Context(ctx), Platform: in.Platform}
	if root, ok := d.(interface{ DataRoot() string }); ok {
		v.Root = root.DataRoot()
	}
	if c.access == Self {
		id := p.Identify(ctx, v.Page)
		if id.Code != "" {
			return id
		}
		if id.State != "ok" || !Valid(id.Account, 128) {
			return Fail("identity_unknown", "account", "无法核实本人账号。")
		}
		if in.Account != "" && in.Account != id.Account {
			return Fail("account_mismatch", "account", "账号不符，请核对登录状态。")
		}
		if !onOrigin(v.Page, p.Home) {
			return Fail("origin_mismatch", "preflight", "账号页来源不符。")
		}
		v.Account, v.Identity = id.Account, id
	}
	if c.write {
		v.commit = func(plan *Intent) Result {
			if !onOrigin(v.Page, p.Home) {
				return Fail("origin_mismatch", "preflight", "目标页来源不符。")
			}
			pageOK := func(submitting bool) bool {
				if !writesEnabled(d) {
					return false
				}
				if c.submitOrigin != "" {
					if submitting {
						return onOrigin(v.Page, c.submitOrigin)
					}
					if onOrigin(v.Page, c.submitOrigin) {
						return true
					}
				}
				return onOrigin(v.Page, p.Home)
			}
			r := s.executeIntent(ctx, d.Source(), in, *plan, pageOK)
			if !plan.PreflightOnly && r.Submission == "not_sent" && r.State == "failed" && r.ID == "" && (r.Code == "page_changed" || r.Code == "timeout") && ctx.Err() == nil && pageOK(false) {
				return s.handoff(d, in, c, plan, r)
			}
			return r
		}
		return run(ctx, v)
	}
	r := run(ctx, v)
	if r.Code != "" {
		return r
	}
	if r.State != "ok" || r.Submission != "not_sent" || r.Account != v.Account && in.Action != "qr" || ctx.Err() != nil {
		return PageError()
	}
	if !onOrigin(v.Page, p.Home) {
		return Fail("origin_mismatch", "read", "页面已离开登记来源，停止读取。")
	}
	return r
}
