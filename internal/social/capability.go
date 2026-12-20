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
	Page    *rod.Page
	Account string
	// Only the compatibility adapter requests the old response and session references.
	Legacy   bool
	Remember func(kind, id, token string)
}

type RunArgs struct {
	Scope
	Args map[string]any `json:"args,omitempty"`
}

type Capability struct {
	action, summary string
	access          Access
	schema          *jsonschema.Resolved
	bind            func(map[string]any) (func(context.Context, View) Result, error)
}

var actionID = regexp.MustCompile(`^[a-z]+(\.[a-z]+){1,3}$`)

// Read binds one concrete input type for both discovery and execution.
func Read[T any](action, summary string, access Access, validate func(T) error, run func(context.Context, View, T) Result) Capability {
	c := Capability{action: action, summary: summary, access: access}
	schema, err := jsonschema.For[T](nil)
	if err != nil || schema.Type != "object" || validate == nil || run == nil {
		return c
	}
	c.schema, err = schema.Resolve(nil)
	if err != nil {
		return c
	}
	c.bind = func(args map[string]any) (func(context.Context, View) Result, error) {
		if args == nil {
			args = map[string]any{}
		}
		if err := c.schema.Validate(args); err != nil {
			return nil, err
		}
		b, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		var input T
		if err = json.Unmarshal(b, &input); err != nil {
			return nil, err
		}
		if err = validate(input); err != nil {
			return nil, err
		}
		return func(ctx context.Context, v View) Result { return run(ctx, v, input) }, nil
	}
	return c
}

// Install is called once, before the service starts serving requests.
func (s *Service) Install(platforms []Platform) error {
	registry := map[string]Platform{}
	for _, p := range platforms {
		u, err := url.Parse(p.Home)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || p.Home != "https://"+u.Hostname()+"/" || p.Name == "" || registry[p.Name].Name != "" {
			return fmt.Errorf("invalid or duplicate platform %q", p.Name)
		}
		seen := map[string]bool{}
		for _, c := range p.Capabilities {
			if !actionID.MatchString(c.action) || len(c.action) > 64 || seen[c.action] || !Valid(c.summary, 512) || c.bind == nil || c.schema == nil || (c.access != Public && c.access != Self) || (c.access == Self && p.Identify == nil) {
				return fmt.Errorf("invalid or duplicate capability %s/%s", p.Name, c.action)
			}
			seen[c.action] = true
		}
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
		for name := range s.drivers {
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
	return DataResult("", map[string]any{"summary": c.summary, "access": c.access, "effect": "read", "args": c.schema.Schema()})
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
		out.Action = in.Action
		out.AdapterVersion = Version
	}()
	p := s.platform(in.Platform)
	c, ok := p.find(in.Action)
	if !ok {
		return Unsupported()
	}
	if in.Key != "" || in.Confirm || in.Account != "" && (c.access == Public || !Valid(in.Account, 128)) {
		return Fail("invalid_input", "validate", "检查只读参数与账号要求。")
	}
	run, err := c.bind(in.Args)
	if err != nil {
		return Fail("invalid_input", "validate", "检查参数名称、类型和范围，可通过 social_inspect 查询。")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if r := s.checkHome(ctx, p); r.Code != "" {
		return r
	}
	d := s.driver(in.Platform)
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
	session.Acquire(30 * time.Second)
	defer d.Release()
	if r := s.guard.Before(ctx, in.Platform, in.Action); r.Code != "" {
		return r
	}
	defer func() {
		if recover() != nil {
			out = PageError()
		}
		out.Source = d.Source()
		s.guard.After(in.Platform, in.Action, out)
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
		if refs, ok := d.(interface {
			BindReferences(string) func(string, string, string)
		}); ok {
			v.Remember = refs.BindReferences(v.Account)
		}
	}
	r := run(ctx, v)
	if r.Code != "" {
		return r
	}
	if r.State != "ok" || r.Submission != "not_sent" || r.Account != v.Account || ctx.Err() != nil {
		return PageError()
	}
	tree, err := page.Context(ctx).Info()
	if err != nil {
		return PageError()
	}
	u, err := url.Parse(tree.URL)
	if err != nil || u.User != nil || u.Scheme+"://"+u.Host+"/" != p.Home {
		return Fail("origin_mismatch", "read", "页面已离开登记来源，停止读取。")
	}
	return r
}
