package social

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// PageScope is fixed before opening the first authorized document.
// Flags describe permissions explicitly, independently of page count.
type PageScope struct {
	Document, CheckURL, Record                           string
	Pages                                                []string
	PageRequest                                          PageRequest
	CheckPage                                            PageCheck
	AllowForm, AllowPrepare, RequireRequest, AllowResume bool
	IndependentWitness                                   bool
}

func (p Platform) pageScope(in BrowserArgs) (PageScope, Result) {
	var scope PageScope
	for _, a := range p.BrowserActions {
		if a.Business == in.Business {
			if in.Backend != nil || in.URL != a.URL || len(in.Authorize.Values) != len(a.Values) || a.AllowResume && len(in.Authorize.Files) > 0 {
				return scope, Fail("permission", "grant", "核对受保护业务、入口和授权参数。")
			}
			check := a.PagePolicy(in.Business, *in.Authorize)
			if check == nil {
				return scope, Fail("invalid_input", "grant", "核对账号与目标标识。")
			}
			return PageScope{Document: a.URL, CheckPage: check, PageRequest: a.PageRequest, AllowResume: a.AllowResume, RequireRequest: true}, Success()
		}
	}
	var extra []string
	if in.Backend != nil {
		extra = slices.Concat(in.Backend.Pages, in.Backend.Prepare)
	}
	for _, a := range p.BrowserActions {
		if overlapsWritePage(a.URL, in.URL, extra) {
			return scope, Fail("permission", "grant", "通用授权不能替代受保护页面校验。")
		}
	}
	return scope, Success()
}

// ProtectedPage also covers later navigation under a generic origin grant.
func (w *BrowserWork) ProtectedPage(raw string) bool {
	for _, page := range w.protected {
		if overlapsWritePage(page, raw, nil) {
			return true
		}
	}
	return false
}
func (w *BrowserWork) protect(p Platform) {
	for _, a := range p.BrowserActions {
		w.protected = append(w.protected, a.URL)
	}
}

// BrowserWork is a permission boundary. It contains no step list, editor
// selector, callback into a business driver, or caller-supplied executable code.
type BrowserWork struct {
	Blocked chan string
	PageScope
	protected                             []string
	PrepareActive, FinalSent, FinalActive atomic.Bool
	UploadOrigins                         []string
	UploadActive                          atomic.Bool
	Home, SubmitOrigin, Account           string
	Files, Values                         []string
	Page                                  *rod.Page
	Close                                 func()
	Controls                              *proto.RuntimeRemoteObject
	Before                                map[string]bool
	Submitted                             bool
	CheckAccount                          func(context.Context, *rod.Page) Result
}

type controller interface {
	Session
	Acquire(time.Duration)
	KeepEditor(time.Duration)
	DataRoot() string
	Control(context.Context, *BrowserWork, BrowserArgs, func(string) bool) Result
}

type grant struct {
	mu              sync.Mutex
	work            BrowserWork
	scope           Scope
	key, token, id  string
	repair, started bool
	prior           *Result
	steps           []string
	until           time.Time
	timer           *time.Timer
	cleanup         func()
}

const lifetime = 10 * time.Minute

func (s *Service) revoke(g *grant) {
	if s.grants.CompareAndDelete(g.scope.Platform, g) {
		g.timer.Stop()
		g.work.PrepareActive.Store(false)
		g.work.FinalActive.Store(false)
		if g.work.Close != nil {
			g.work.Close()
		}
		if g.cleanup != nil {
			g.cleanup()
		}
	}
}
func (s *Service) forget(slot string) {
	if value, ok := s.grants.Load(slot); ok {
		g := value.(*grant)
		g.mu.Lock()
		defer g.mu.Unlock()
		s.revoke(g)
	}
}

func (s *Service) installGrant(d controller, g *grant) {
	g.token = rand.Text()
	g.until = time.Now().Add(lifetime)
	g.timer = time.AfterFunc(lifetime, func() { g.mu.Lock(); defer g.mu.Unlock(); s.revoke(g) })
	s.grants.Store(g.scope.Platform, g)
	d.KeepEditor(lifetime)
}

// Called under the original profile lease after the unused submit grant
// was revoked and the unsubmitted ledger reservation was discarded.
func (s *Service) handoff(session Session, scope Scope, c Capability, plan *Intent, r Result) Result {
	d, ok := session.(controller)
	if !ok || !scope.Confirm || !writesEnabled(d) {
		return r
	}
	p := s.platform(scope.Platform)
	g := &grant{scope: scope, id: rand.Text(), repair: true, cleanup: plan.Cleanup}
	g.work = BrowserWork{Home: p.Home, SubmitOrigin: c.submitOrigin, UploadOrigins: c.uploadOrigins, Account: scope.Account, Files: plan.Files, Values: plan.Values, CheckAccount: p.Identify}
	g.work.protect(p)
	s.installGrant(d, g)
	plan.Cleanup = nil
	if r.Data == nil {
		r.Data = map[string]any{}
	}
	r.Data["grant"] = g.token
	r.Next = "act"
	r.Advice += " 携原配置和 grant 调 social_browser(snapshot)，根据现场自主接管。用 act 准备，最终操作仅用一次 submit。"
	return r
}

func expired() Result {
	return Fail("invalid_input", "grant", "授权已失效或不属于此配置。可能已提交时先只读核实。")
}

func freeze(ctx context.Context, root string, files []string) ([]string, func(), error) {
	if len(files) == 0 {
		return nil, nil, nil
	}
	// Keep the existing browser grant budget independent of native editors.
	if len(files) > 18 {
		return nil, nil, os.ErrInvalid
	}
	snap, cleanup, err := media.Freeze(ctx, root, files, false)
	return snap.Files, cleanup, err
}

func (s *Service) begin(ctx context.Context, d controller, in BrowserArgs) (*grant, Result) {
	a := in.Authorize
	if !Valid(in.URL, 2048) || a == nil || !a.Confirm || !Valid(a.Account, 128) || !validBusiness(in.Business) || !Valid(in.Key, 128) || in.Grant != "" || len(a.Values) > 64 {
		return nil, Fail("confirmation_required", "grant", "明确授权后传 business、稳定 key 和 authorize 的 account、confirm、values、files。")
	}
	for _, v := range a.Values {
		if len(v) > 16000 {
			return nil, expired()
		}
	}
	p := s.platform(in.Platform)
	if _, covered := p.find(in.Business); covered {
		return nil, Fail("invalid_input", "grant", "已注册能力先调 social_run，仅用原授权接管。")
	}
	id := Digest([]string{"browser", in.Platform, in.Business, in.Key})
	scope, status := p.pageScope(in)
	if status.Code != "" {
		return nil, status
	}
	if a.ResumeTask != "" && !scope.AllowResume {
		return nil, Fail("permission", "grant", "未授权恢复此业务的准备阶段。")
	}
	var prior *Result
	old := s.TaskStatus(id)
	if a.ResumeTask != "" {
		// Only a platform proof of the unchanged target can resolve interrupted
		// preparation. Never reopen a submit attempt, even with fresh consent.
		if a.ResumeTask != id || old.ID != id || old.Source != "smart-browser" ||
			old.Submission != "unknown" || (old.Stage != "interacting" && old.Stage != "resumed") ||
			old.Data["target_digest"] != Digest(a.Values) ||
			old.Platform != in.Platform || old.Action != in.Business || old.Account != a.Account {
			return nil, old
		}
		prior = &old
	} else if old.Code != "not_found" {
		return nil, old
	}
	if _, busy := s.grants.Load(in.Platform); busy {
		return nil, Fail("busy", "grant", "先结束该配置中的智能层任务。")
	}
	files, clean, err := freeze(ctx, d.DataRoot(), a.Files)
	if err != nil {
		return nil, Fail("invalid_asset", "grant", "核对授权素材的绝对路径。")
	}
	g := &grant{scope: Scope{Platform: in.Platform, Account: a.Account, Action: in.Business, Confirm: true}, key: in.Key, id: id, cleanup: clean}
	g.work = BrowserWork{Home: p.Home, Account: a.Account, Values: slices.Clone(a.Values), Files: files}
	g.work.PageScope = scope
	if scope.Document != "" {
		u, _ := url.Parse(scope.Document)
		g.work.SubmitOrigin = "https://" + u.Host + "/"
		g.prior = prior
	} else {
		g.work.protect(p)
		if in.Backend == nil {
			// A registered home can verify its own account even on pages without
			// a visible ID. Never transfer that proof to a sibling console.
			g.work.CheckAccount = p.Identify
		}
	}
	s.installGrant(d, g)
	return g, Success()
}

func (g *grant) pending() Result {
	r := guidance(Uncertain(g.id))
	r.Platform, r.Action, r.Account, r.Source, r.AdapterVersion = g.scope.Platform, g.scope.Action, g.scope.Account, "smart-browser", Version
	if g.work.AllowResume {
		r.Data = map[string]any{"target_digest": Digest(g.work.Values), "lease_digest": Digest(g.token)}
	}
	r.Stage = "interacting"
	if g.prior != nil {
		r.Stage = "resumed"
	}
	if g.work.Submitted {
		r.Stage = "submit_attempted"
	}
	return r
}

// Journal before dispatch, including preparatory events. A web application
// may save on change. Never assume an interrupted browser task was not sent.
func (s *Service) interact(ctx context.Context, in BrowserArgs) (out Result) {
	bad := Fail("invalid_input", "grant", "检查授权、操作、控件编号与参数。")
	if in.Backend != nil && in.Action != "begin" || in.Limit < 0 || in.Limit > 120 || in.WaitMS < 0 || in.WaitMS > 10000 || len(in.Text) > 16000 || len(in.URL) > 2048 ||
		(in.Action != "begin" && (in.Authorize != nil || in.Business != "" || in.Key != "")) ||
		(in.Action != "open" && in.Action != "begin" && in.Action != "verify" && in.URL != "") {
		return bad
	}
	event := in.Action == "act" || in.Action == "submit"
	if event && (!Valid(in.Ref, 96) || !ValidName(in.Op)) || !event && (in.Op != "" || in.Ref != "") {
		return bad
	}
	d, ok := s.session(in.Platform).(controller)
	if !ok || !writesEnabled(d) {
		return Fail("permission", "grant", "原配置未开启写入。")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if check := s.checkHome(ctx, s.platform(in.Platform), in.Platform); check.Code != "" {
		return check
	}
	d.Acquire(lifetime)
	defer func() {
		if _, live := s.grants.Load(in.Platform); !live {
			d.KeepEditor(30 * time.Second)
		}
		d.Release()
	}()
	if ctx.Err() != nil || !writesEnabled(d) {
		return expired()
	}
	var g *grant
	if in.Action == "begin" {
		var r Result
		g, r = s.begin(ctx, d, in)
		if g == nil {
			return r
		}
		in.Action = "open"
	} else {
		v, ok := s.grants.Load(in.Platform)
		if !ok {
			return expired()
		}
		g = v.(*grant)
		if g.token != in.Grant {
			return expired()
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if current, _ := s.grants.Load(in.Platform); current != g || time.Now().After(g.until) {
		s.revoke(g)
		return expired()
	}
	defer func() {
		if recover() != nil {
			out = PageError()
			if g.started {
				out = g.pending()
			}
			s.revoke(g)
		}
	}()
	defer func() {
		if g.started && out.Submission == "not_sent" {
			if g.work.Submitted {
				out = g.pending()
			} else {
				out.ID = g.id
				out.Submission = "in_progress"
			}
		}
	}()
	if in.Action == "close" {
		s.revoke(g)
		if g.started {
			return g.pending()
		}
		return DataResult("", map[string]any{"closed": true})
	}
	if g.work.Submitted && (event || in.Action == "open") {
		return g.pending()
	}
	if in.Action == "verify" && !g.work.Submitted {
		return bad
	}
	if (in.Op == "type" || in.Op == "select") && !slices.Contains(g.work.Values, in.Text) {
		return bad
	}
	if in.Action == "submit" && (in.Op == "scroll" || in.Op == "hover") {
		return bad
	}
	if len(g.steps) >= 128 && event {
		return bad
	}
	pace := "browser.interact"
	if in.Action == "submit" {
		pace = "write"
	}
	if r := s.guard.Before(ctx, in.Platform, pace); r.Code != "" {
		if in.Authorize != nil {
			s.revoke(g)
		}
		return r
	}
	defer func() { s.guard.After(in.Platform, pace, out) }()
	acted, lost := false, false
	before := func(step string) bool {
		if lost || acted || !event || ctx.Err() != nil || !writesEnabled(d) || time.Now().After(g.until) {
			return false
		}
		if in.Action == "submit" {
			g.work.PrepareActive.Store(false)
			g.work.Submitted = true
		}
		if !g.started {
			if g.prior != nil {
				if !s.store.advanceReview(*g.prior, g.pending(), g.prior.Stage == "interacting") {
					lost = true
					return false
				}
			} else if !s.store.createTask(g.pending()) {
				lost = true
				return false
			}
			g.started = true
		} else if g.work.Submitted {
			if !s.saveBrowser(g, g.pending()) {
				lost = true
				return false
			}
		} else if g.work.AllowResume {
			// A different process may have resumed preparation since the last input.
			current := s.store.status(g.id)
			if current.Submission != "unknown" || current.Stage != g.pending().Stage || current.Data["lease_digest"] != Digest(g.token) {
				lost = true
				return false
			}
		}
		acted = true
		g.steps = append(g.steps, step)
		return true
	}
	r := d.Control(ctx, &g.work, in, before)
	if lost {
		s.revoke(g)
		return g.pending()
	}
	if r.Code != "" {
		if in.Authorize != nil {
			s.revoke(g)
		}
		if acted || g.work.Submitted {
			g.work.Submitted = true
			pending := g.pending()
			pending.Advice += " " + r.Advice
			return pending
		}
		return guidance(r)
	}
	if in.Action == "verify" {
		if !g.started || r.State != "verified" || r.Submission != "verified" || r.Account != g.scope.Account || !Valid(r.Receipt, 128) {
			return g.pending()
		}
		done := Verified(g.scope.Account, r.Receipt)
		done.ID, done.Platform, done.Action, done.Source, done.AdapterVersion = g.id, in.Platform, g.scope.Action, "smart-browser", Version
		done.Data = map[string]any{"repair_path": append(g.steps, "verified")}
		if g.repair {
			done.Next = "deliver_then_repair"
		}
		if !s.saveBrowser(g, done) {
			return g.pending()
		}
		if !g.repair {
			s.recordBusiness(BrowserArgs{Platform: in.Platform, Business: g.scope.Action, Key: g.key}, &done)
		}
		s.revoke(g)
		return done
	}
	if !event && len(g.steps) < 128 {
		g.steps = append(g.steps, in.Action)
	}
	if g.work.Submitted {
		pending := g.pending()
		pending.Data = r.Data
		if g.work.CheckPage != nil {
			pending.Advice = "仅携原 grant 调 verify 复核，禁止重发。"
			return pending
		}
		pending.Advice = "只读查看新回执，用同一 grant、verify、text 和独立核实页 url 核对，禁止重发。"
		return pending
	}
	if r.Data == nil {
		r.Data = map[string]any{}
	}
	r.Data["grant"] = g.token
	return r
}

// Older task records may have been created by the v3.8 continuation model.
func repairPath(r *Result, path string) {
	if path != "" && r.Submission == "verified" {
		r.Data = map[string]any{"repair_path": append(strings.Split(path, "."), "verified")}
		r.Next = "deliver_then_repair"
	}
}

// A resumed grant retains the original result. Only its review advances.
func (s *Service) saveBrowser(g *grant, next Result) bool {
	if g.prior == nil {
		return s.store.complete(next)
	}
	prev := g.pending()
	if next.Stage == "submit_attempted" {
		prev.Stage = "resumed"
	}
	return s.store.advanceReview(prev, next, false)
}

// Query parameters and trailing slashes must not downgrade a platform check.
func overlapsWritePage(protected, entry string, pages []string) bool {
	if protected == "" {
		return false
	}
	target, _ := url.Parse(protected)
	for _, raw := range append([]string{entry}, pages...) {
		if u, err := url.Parse(raw); err == nil && strings.EqualFold(strings.TrimSuffix(u.Hostname(), "."), strings.TrimSuffix(target.Hostname(), ".")) && path.Clean(strings.ReplaceAll(u.Path, "\\", "/")) == path.Clean(target.Path) {
			return true
		}
	}
	return false
}
