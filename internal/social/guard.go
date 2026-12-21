package social

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"
)

// RiskPolicy controls per-platform pacing and automatic cooldown after a verification challenge.
type RiskPolicy struct {
	WriteMin     time.Duration
	WriteJitter  time.Duration
	InteractMin  time.Duration
	InteractJit  time.Duration
	SearchMin    time.Duration
	SearchJitter time.Duration
	Cooldown     time.Duration
}

// DefaultRiskPolicy returns conservative defaults for daily single-account operations.
func DefaultRiskPolicy() RiskPolicy {
	return RiskPolicy{
		WriteMin:     12 * time.Second,
		WriteJitter:  5 * time.Second,
		InteractMin:  4 * time.Second,
		InteractJit:  3 * time.Second,
		SearchMin:    2 * time.Second,
		SearchJitter: 2 * time.Second,
		Cooldown:     10 * time.Minute,
	}
}

type platformState struct {
	cooldownUntil time.Time
	lastWrite     time.Time
	lastInteract  time.Time
	lastSearch    time.Time
}

type riskStateStore interface {
	loadRiskStates() map[string]platformState
	saveRiskState(platform string, st platformState)
}

// RiskGuard enforces per-platform pacing and pauses risky actions during verification cooldowns.
type RiskGuard struct {
	policy RiskPolicy
	now    func() time.Time
	mu     sync.Mutex
	states map[string]*platformState
	store  riskStateStore
}

func NewRiskGuard(policy RiskPolicy) *RiskGuard {
	return &RiskGuard{
		policy: policy,
		now:    time.Now,
		states: map[string]*platformState{},
	}
}

func (g *RiskGuard) attachStore(store riskStateStore) {
	if g == nil || store == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.store = store
	for p, loaded := range store.loadRiskStates() {
		if _, exists := g.states[p]; !exists {
			st := loaded
			g.states[p] = &st
		}
	}
}

func (g *RiskGuard) persistLocked(platform string, st *platformState) {
	if g.store == nil || st == nil {
		return
	}
	g.store.saveRiskState(platform, *st)
}

func (g *RiskGuard) state(platform string) *platformState {
	st := g.states[platform]
	if st == nil {
		st = &platformState{}
		g.states[platform] = st
	}
	return st
}

// recoveryOp reports operations allowed while a platform is in verification cooldown
// so the user can check status, complete verification, or reset the session.
func recoveryOp(op string) bool {
	switch op {
	case "release_session", "browser_cdp", "browser_open", "browser_snapshot", "browser_screenshot", "browser_wait", "browser_close",
		Inspect, "check_login_status", "get_login_qrcode",
		"list_feeds", "get_feed_detail", "get_my_profile", "get_unread_count":
		return true
	}
	return false
}

type paceClass int

const (
	paceNone paceClass = iota
	paceSearch
	paceInteract
	paceWrite
)

func opPaceClass(op string) paceClass {
	// Public capability reads share the existing search pacing budget.
	if actionID.MatchString(op) {
		return paceSearch
	}
	switch op {
	case "capability_write", "publish_content", "publish_with_video", "delete_post":
		return paceWrite
	case "like_feed", "favorite_feed", "post_comment_to_feed", "reply_comment_in_feed":
		return paceInteract
	case "search_feeds", "get_feed_detail":
		return paceSearch
	}
	return paceNone
}

func (g *RiskGuard) interval(class paceClass) time.Duration {
	jitter := func(d time.Duration) time.Duration {
		if d <= 0 {
			return 0
		}
		return time.Duration(rand.Int63n(int64(d)))
	}
	switch class {
	case paceWrite:
		return g.policy.WriteMin + jitter(g.policy.WriteJitter)
	case paceInteract:
		return g.policy.InteractMin + jitter(g.policy.InteractJit)
	case paceSearch:
		return g.policy.SearchMin + jitter(g.policy.SearchJitter)
	default:
		return 0
	}
}

// Before checks verification cooldown and sleeps if needed to maintain per-platform pacing.
func (g *RiskGuard) Before(ctx context.Context, platform, op string) Result {
	if g == nil {
		return Success()
	}
	g.mu.Lock()
	st := g.state(platform)
	now := g.now()
	if !st.cooldownUntil.IsZero() {
		if now.Before(st.cooldownUntil) && !recoveryOp(op) {
			rem := st.cooldownUntil.Sub(now).Round(time.Second)
			g.mu.Unlock()
			return Fail("verification", "cooldown",
				fmt.Sprintf("该平台刚触发安全验证，自动冷却中（剩余 %s）。完成验证后请先执行 inspect/status 确认恢复，或 release 释放会话。", rem))
		}
		if !now.Before(st.cooldownUntil) {
			st.cooldownUntil = time.Time{}
			g.persistLocked(platform, st)
		}
	}
	class := opPaceClass(op)
	var wait time.Duration
	if class != paceNone {
		var last time.Time
		switch class {
		case paceWrite:
			last = st.lastWrite
		case paceInteract:
			last = st.lastInteract
		case paceSearch:
			last = st.lastSearch
		}
		if !last.IsZero() {
			if target := last.Add(g.interval(class)); now.Before(target) {
				wait = target.Sub(now)
			}
		}
	}
	g.mu.Unlock()

	if wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return Fail("cancelled", "preflight", "等待操作节流期间已取消。")
		}
	}
	return Success()
}

// TriggerCooldown immediately puts platform into verification cooldown.
func (g *RiskGuard) TriggerCooldown(platform string) {
	if g == nil || g.policy.Cooldown <= 0 {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.state(platform)
	st.cooldownUntil = g.now().Add(g.policy.Cooldown)
	g.persistLocked(platform, st)
}

// After updates pacing timestamps, enters cooldown on verification challenges,
// and clears cooldown once a recovery check succeeds or the session is released.
func (g *RiskGuard) After(platform, op string, r Result) {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.state(platform)
	now := g.now()
	dirty := false

	if r.Code == "verification" && r.Stage != "cooldown" {
		if g.policy.Cooldown > 0 {
			st.cooldownUntil = now.Add(g.policy.Cooldown)
			g.persistLocked(platform, st)
		}
		return
	}

	if op == "release_session" && r.Code == "" {
		if !st.cooldownUntil.IsZero() {
			st.cooldownUntil = time.Time{}
			g.persistLocked(platform, st)
		}
		return
	}
	if (op == Inspect || op == "check_login_status") && r.Code == "" && r.Account != "" {
		if !st.cooldownUntil.IsZero() {
			st.cooldownUntil = time.Time{}
			dirty = true
		}
	}

	if !r.Reused {
		switch opPaceClass(op) {
		case paceWrite:
			st.lastWrite = now
			dirty = true
		case paceInteract:
			st.lastInteract = now
			dirty = true
		case paceSearch:
			st.lastSearch = now
			dirty = true
		}
	}
	if dirty {
		g.persistLocked(platform, st)
	}
}
