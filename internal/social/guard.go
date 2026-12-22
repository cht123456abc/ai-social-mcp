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
	WriteMin    time.Duration
	WriteJitter time.Duration
	ReadMin     time.Duration
	ReadJitter  time.Duration
	Cooldown    time.Duration
}

// DefaultRiskPolicy returns conservative defaults for daily single-account operations.
func DefaultRiskPolicy() RiskPolicy {
	return RiskPolicy{
		WriteMin:    12 * time.Second,
		WriteJitter: 5 * time.Second,
		ReadMin:     2 * time.Second,
		ReadJitter:  2 * time.Second,
		Cooldown:    10 * time.Minute,
	}
}

type platformState struct {
	cooldownUntil time.Time
	lastWrite     time.Time
	lastRead      time.Time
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

func recoveryOp(op string) bool {
	return op == Inspect || op == "qr" || op == "review" || op == "connect"
}

type paceClass int

const (
	paceNone paceClass = iota
	paceRead
	paceWrite
)

func opPaceClass(op string) paceClass {
	if op == "write" {
		return paceWrite
	}
	if actionID.MatchString(op) || op == "review" {
		return paceRead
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
	case paceRead:
		return g.policy.ReadMin + jitter(g.policy.ReadJitter)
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
				fmt.Sprintf("该平台刚触发安全验证，自动冷却中（剩余 %s）。完成验证后请先执行 social_inspect(live=true) 确认恢复，或 release 释放会话。", rem))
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
		case paceRead:
			last = st.lastRead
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

	if op == "release" && r.Code == "" {
		if !st.cooldownUntil.IsZero() {
			st.cooldownUntil = time.Time{}
			g.persistLocked(platform, st)
		}
		return
	}
	if (op == Inspect) && r.Code == "" && r.Account != "" {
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
		case paceRead:
			st.lastRead = now
			dirty = true
		}
	}
	if dirty {
		g.persistLocked(platform, st)
	}
}
