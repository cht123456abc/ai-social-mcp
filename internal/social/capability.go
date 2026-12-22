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

// Platform describes compiled code. It never creates a browser profile.
type Platform struct {
	Open         func(root, chrome string, writes bool) Session
	Name, Home   string
	Identify     func(context.Context, *rod.Page) Result
	Capabilities []Capability
}

type Access string

const (
	Public Access = "public"
	Self   Access = "self"
)

type View struct {
	commit   func(Intent) Result
	Identity Result
	Page     *rod.Page
	Account  string
	// Only the compatibility adapter requests the old response and session references.
	Legacy    bool
	Remember  func(kind, id, token string)
	Reference func(kind, id string) string
}

type RunArgs struct {
	Scope
	Args map[string]any `json:"args,omitempty"`
}

type Capability struct {
	write           bool
	equivalents     func(Command) []Command
	publication     func(map[string]any) (Video, Options, error)
	action, summary string
	legacyOp        string
	access          Access
	schema          *jsonschema.Resolved
	bind            func(map[string]any) (func(context.Context, View) Result, error)
}

var platformID = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
var actionID = regexp.MustCompile(`^[a-z]+(\.[a-z]+){1,3}$`)

func definition[T any](action, summary string, access Access) Capability {
	schema, err := jsonschema.For[T](nil)
	if err != nil || schema.Type != "object" {
		return Capability{}
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return Capability{}
	}
	return Capability{action: action, summary: summary, access: access, schema: resolved}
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

// LegacyRead keeps the v2 alias and pacing on both surfaces.
func (c Capability) LegacyRead(op string) Capability {
	if c.write || c.bind == nil || c.access != Self || !legacyReadOp(op) {
		return Capability{}
	}
	c.legacyOp = op
	return c
}

// Derive v2 media coverage from the same type used by discovery.
func (c Capability) handles(op string) bool {
	if c.publication != nil {
		props := c.schema.Schema().Properties
		return op == "publish_with_video" && props["video"] != nil || op == "publish_content" && props["images"] != nil
	}
	return op != "" && c.legacyOp == op
}

func (c Capability) valid(p Platform) bool {
	if !actionID.MatchString(c.action) || len(c.action) > 64 || !Valid(c.summary, 512) || c.schema == nil {
		return false
	}
	if c.publication != nil {
		return c.access == Self && c.bind == nil && p.Identify != nil && p.Open != nil
	}
	return c.bind != nil && (c.access == Public && !c.write || c.access == Self && p.Identify != nil)
}

// Install is called once, before the service starts serving requests.
func (s *Service) Install(platforms []Platform) error {
	registry := map[string]Platform{}
	for _, p := range platforms {
		u, err := url.Parse(p.Home)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || p.Home != "https://"+u.Hostname()+"/" || !platformID.MatchString(p.Name) || registry[p.Name].Name != "" {
			return fmt.Errorf("invalid or duplicate platform %q", p.Name)
		}
		seen := map[string]bool{}
		for _, c := range p.Capabilities {
			if seen[c.action] || seen[c.legacyOp] || !c.valid(p) {
				return fmt.Errorf("invalid or duplicate capability %s/%s", p.Name, c.action)
			}
			for slot, session := range s.sessions {
				name, _, _ := strings.Cut(slot, ":")
				if name != p.Name {
					continue
				}
				if c.publication != nil {
					if _, ok := session.(Publisher); !ok {
						return fmt.Errorf("missing publication protection for %s", slot)
					}
					if _, ok := session.(Preparer); !ok {
						return fmt.Errorf("missing publication preflight for %s", slot)
					}
				}
				for op := range LegacyOperations(session) {
					if c.handles(op) {
						return fmt.Errorf("duplicate v2 handler for %s/%s", slot, op)
					}
				}
			}
			seen[c.action] = true
			if c.legacyOp != "" {
				seen[c.legacyOp] = true
			}
		}
		p.Capabilities = slices.Clone(p.Capabilities)
		registry[p.Name] = p
	}
	s.platforms = registry
	return nil
}
func (s *Service) preconfigured(name string) bool {
	return s.platform(name).Open != nil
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
		for name := range s.sessions {
			names = append(names, name)
		}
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
		}
		if p.Name == "" && !s.platformKnown(slot) {
			return Unsupported()
		}
		for _, c := range p.Capabilities {
			r.Capabilities = append(r.Capabilities, c.action)
		}
		return r
	}
	c, ok := p.find(action)
	if !ok {
		return Unsupported()
	}
	effect := "read"
	if c.write || c.publication != nil {
		effect = "write"
	}
	return DataResult("", map[string]any{"summary": c.summary, "access": c.access, "effect": effect, "args": c.schema.Schema()})
}

func (s *Service) checkHome(ctx context.Context, p Platform) Result {
	var home string
	err := s.store.QueryRowContext(ctx, "SELECT home FROM connected_platforms WHERE platform=? AND ready=1", p.Name).Scan(&home)
	if errors.Is(err, sql.ErrNoRows) {
		return Success()
	}
	if err != nil {
		return dbFailure()
	}
	if p.Home != home {
		return Fail("platform_conflict", "connect", "登记官网与编译来源冲突，请核对平台。")
	}
	return Success()
}

func (s *Service) Run(ctx context.Context, in RunArgs) Result { return s.run(ctx, in, false) }

func (s *Service) run(ctx context.Context, in RunArgs, legacy bool) (out Result) {
	defer func() {
		out = guidance(out)
		out.Platform = in.Platform
		if !legacy || out.Action == "" {
			out.Action = in.Action
		}
		out.AdapterVersion = Version
	}()
	p := s.platform(in.Platform)
	c, ok := p.find(in.Action)
	if !ok {
		return Unsupported()
	}
	if c.write || c.publication != nil {
		if !in.Confirm || !Valid(in.Key, 128) {
			return Fail("confirmation_required", "validate", "变更操作需要明确授权及唯一 key。")
		}
		if !Valid(in.Account, 128) {
			return Fail("invalid_account", "validate", "请核对账号。")
		}
	}
	if c.publication != nil {
		v, options, err := c.publication(in.Args)
		if err != nil {
			return Fail("invalid_input", "validate", "请核对平台发布选项、素材和可见范围。")
		}
		return s.Invoke(ctx, publishCommand(in.Scope, v, options))
	}
	if !c.write && (in.Key != "" || in.Confirm || in.Account != "" && (c.access == Public || !Valid(in.Account, 128))) {
		return Fail("invalid_input", "validate", "检查只读参数与账号要求。")
	}
	run, err := c.bind(in.Args)
	if err != nil {
		return Fail("invalid_input", "validate", "检查参数名称、类型和范围，可通过 social_inspect 查询。")
	}
	return s.withPage(ctx, p, c, in, legacy, run)
}

// InspectAccount uses the same identity check as private reads. A connected
// browser without an identity function cannot assert a logged-in account.
func (s *Service) InspectAccount(ctx context.Context, slot string) Result {
	p := s.platform(slot)
	if r := s.checkHome(ctx, p); r.Code != "" {
		return r
	}
	if s.preconfigured(p.Name) {
		r := s.Invoke(ctx, Command{Scope: Scope{Platform: slot}, Op: Inspect})
		r.Capabilities = nil
		if r.State == "ok" {
			for _, def := range p.Capabilities {
				if def.access == Self && r.Account == "" {
					continue
				}
				if (def.write || def.publication != nil) && r.Data["writes_enabled"] != true {
					continue
				}
				r.Capabilities = append(r.Capabilities, def.action)
			}
		}
		return r
	}
	if p.Identify == nil {
		return Unsupported()
	}
	in := RunArgs{Scope: Scope{Platform: slot, Action: Inspect}}
	r := s.withPage(ctx, p, Capability{access: Self}, in, false, func(_ context.Context, v View) Result {
		return DataResult(v.Account, map[string]any{"logged_in": true})
	})
	r.Platform, r.Action, r.AdapterVersion = slot, Inspect, Version
	return guidance(r)
}

func (s *Service) withPage(ctx context.Context, p Platform, c Capability, in RunArgs, legacy bool, run func(context.Context, View) Result) (out Result) {
	timeout := time.Minute
	if c.write || c.legacyOp != "" {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if r := s.checkHome(ctx, p); r.Code != "" {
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
	start := time.Now()
	if c.write {
		gate, ok := d.(interface{ WritesEnabled() bool })
		if !ok || !gate.WritesEnabled() {
			return Fail("permission", "preflight", "该账号配置未开启写入。")
		}
		unlock := s.lockWrite(ctx, in.Platform)
		if unlock == nil {
			return Fail("cancelled", "preflight", "已取消等待独占写入。")
		}
		defer unlock()
	}
	session.Acquire(30 * time.Second)
	defer d.Release()
	pace := in.Action
	if c.write {
		pace = "capability_write"
	}
	if c.legacyOp != "" {
		pace = c.legacyOp
	}
	if r := s.guard.Before(ctx, in.Platform, pace); r.Code != "" {
		return r
	}
	defer func() {
		if recover() != nil {
			out = PageError()
		}
		out.Source = d.Source()
		s.guard.After(in.Platform, pace, out)
		s.store.record(in.Platform, in.Action, out.Source, out, time.Since(start).Milliseconds())
	}()
	if ctx.Err() != nil {
		return Fail("cancelled", "preflight", "会话等待已取消。")
	}
	page, err := session.CapabilityPage()
	if err != nil || page == nil {
		return Fail("browser_unavailable", "browser", "检查 Chrome 与会话占用。")
	}
	v := View{Page: page.Context(ctx), Legacy: legacy}
	if c.access == Self {
		id := p.Identify(ctx, v.Page)
		if refs, ok := d.(interface {
			BindReferences(string) (func(string, string, string), func(string, string) string)
		}); ok {
			v.Remember, v.Reference = refs.BindReferences(id.Account)
		}
		if id.Code != "" {
			return id
		}
		if id.State != "ok" || !Valid(id.Account, 128) {
			return Fail("identity_unknown", "account", "无法核实本人账号。")
		}
		if in.Account != "" && in.Account != id.Account {
			return Fail("account_mismatch", "account", "账号不符，请核对登录状态。")
		}
		v.Account = id.Account
		if info, ok := d.(interface{ ProfileInfo(Result) Result }); ok {
			id = info.ProfileInfo(id)
			if id.Account != v.Account || id.Code != "" || id.State != "ok" {
				return PageError()
			}
		}
		if legacy && c.legacyOp == "get_my_profile" {
			id.Capabilities = s.legacyCapabilities(d, in.Platform, id)
		}
		v.Identity = id

	}
	if c.write {
		if !onOrigin(v.Page, p.Home) {
			return Fail("origin_mismatch", "preflight", "账号页来源不符。")
		}
		v.commit = func(plan Intent) Result {
			if !onOrigin(v.Page, p.Home) {
				return Fail("origin_mismatch", "preflight", "目标页来源不符。")
			}
			return s.executeIntent(ctx, d.Source(), in.Scope, plan, func() bool { return onOrigin(v.Page, p.Home) })
		}
		return run(ctx, v)
	}
	r := run(ctx, v)
	if r.Code != "" {
		return r
	}
	if r.State != "ok" || r.Submission != "not_sent" || r.Account != v.Account || ctx.Err() != nil {
		return PageError()
	}
	if !onOrigin(v.Page, p.Home) {
		return Fail("origin_mismatch", "read", "页面已离开登记来源，停止读取。")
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
