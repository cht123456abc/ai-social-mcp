package social

import (
	"context"
	"crypto/rand"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// Only compiled adapters can offer a continuation. No caller-provided JS,
// selectors, files, arguments or submit callback enter the editor.
type alternative struct {
	op, route string
	run       func(context.Context, Submit) Result
}

func Offer(failure Result, op, route string, run func(context.Context, Submit) Result) Result {
	if failure.State == "failed" && failure.ID == "" && failure.Receipt == "" && failure.Submission == "not_sent" && (failure.Code == "page_changed" || failure.Code == "timeout") &&
		ValidName(op) && validBusiness(route) && run != nil {
		failure.option = &alternative{op, route, run}
	}
	return failure
}

type handoff struct {
	*alternative
	scope    Scope
	ref      string
	document *proto.RuntimeRemoteObject
	cleanup  func()
	until    time.Time
	timer    *time.Timer
}

func (h *handoff) dispose() {
	if h.cleanup != nil {
		h.cleanup()
	}
}

func (s *Service) forget(slot string) {
	if old, ok := s.offers.LoadAndDelete(slot); ok {
		h := old.(*handoff)
		h.timer.Stop()
		h.dispose()
	}
}

const offerTTL = 2 * time.Minute

// Called with the platform lease held, only after the ledger discarded
// an unsubmitted attempt. A new use of the editor revokes the old option.
func (s *Service) offer(ctx context.Context, d Session, page *rod.Page, scope Scope, plan *Intent, r Result) Result {
	if r.option == nil || plan.PreflightOnly || ctx.Err() != nil || r.ID != "" || r.Submission != "not_sent" || !scope.Confirm {
		return r
	}
	doc, err := page.Evaluate(rod.Eval(`()=>document`).ByObject())
	if err != nil || doc.ObjectID == "" {
		return r
	}
	h := &handoff{alternative: r.option, scope: scope, document: doc, ref: "w_" + rand.Text(), cleanup: plan.Cleanup, until: time.Now().Add(offerTTL)}
	plan.Cleanup = nil
	h.timer = time.AfterFunc(offerTTL, func() {
		if s.offers.CompareAndDelete(scope.Platform, h) {
			h.dispose()
		}
	})
	s.offers.Store(scope.Platform, h)
	if keep, ok := d.(interface{ KeepEditor(time.Duration) }); ok {
		keep.KeepEditor(offerTTL)
	}
	if r.Data == nil {
		r.Data = map[string]any{}
	}
	r.Data["op"], r.Data["ref"], r.Data["route"] = h.op, h.ref, h.route
	r.option = nil
	r.Next = "act"
	r.Advice += " 优先用原 platform 和返回的 op、ref 调 social_browser(action=act)，沿用原授权。"
	return r
}

func expired() Result {
	return Fail("invalid_input", "handoff", "接管编号不匹配、已用或失效。若有提交可能，先只读核实原任务。")
}

func (s *Service) resume(ctx context.Context, in BrowserArgs) Result {
	v, ok := s.offers.Load(in.Platform)
	if !ok {
		return expired()
	}
	h := v.(*handoff)
	if in.Ref != h.ref || in.Op != h.op || in.Text != "" || in.Limit != 0 {
		return expired()
	}
	p := s.platform(in.Platform)
	c, ok := p.find(h.scope.Action)
	if !ok || !c.write || !h.scope.Confirm {
		return expired()
	}
	r := s.usePage(ctx, p, c, h.scope, h, nil)
	r.Platform, r.Action, r.AdapterVersion = in.Platform, h.scope.Action, Version
	return guidance(r)
}

// Keep only adapter-defined step names in the task, never DOM or arguments.
func repairPath(r *Result, path string) {
	if path == "" || r.Submission != "verified" {
		return
	}
	steps := strings.Split(path, ".")
	if len(steps) > 16 {
		return
	}
	for _, step := range steps {
		if !ValidName(step) {
			return
		}
	}
	r.Data = map[string]any{"repair_path": append(steps, "verified")}
	r.Next = "deliver_then_repair"
}

// Step records a completed adapter step only while continuing a protected
// operation. Pass a constant operation name, never data from the page.
type stepKey struct{}

func Step(ctx context.Context, name string) {
	if report, ok := ctx.Value(stepKey{}).(func(string)); ok && ValidName(name) {
		report(name)
	}
}
