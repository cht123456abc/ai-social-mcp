package social

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestRiskGuardCooldownAndRecovery(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	g := NewRiskGuard(RiskPolicy{Cooldown: 5 * time.Minute})
	g.now = func() time.Time { return now }

	// Verification triggers cooldown for that platform only.
	g.After("douyin", "publish_with_video", Fail("verification", "account", "需要验证"))

	if r := g.Before(t.Context(), "douyin", "publish_with_video"); r.Code != "verification" || r.Stage != "cooldown" {
		t.Fatalf("expected cooldown block, got %+v", r)
	}
	if r := g.Before(t.Context(), "douyin", "search_feeds"); r.Code != "verification" || r.Stage != "cooldown" {
		t.Fatalf("expected search blocked during cooldown, got %+v", r)
	}
	// Other platforms remain unaffected.
	if r := g.Before(t.Context(), "xiaohongshu", "publish_content"); r.Code != "" {
		t.Fatalf("other platform should not be blocked: %+v", r)
	}
	// Recovery ops are allowed during cooldown.
	for _, op := range []string{Inspect, "check_login_status", "release_session", "browser_cdp", "list_feeds"} {
		if r := g.Before(t.Context(), "douyin", op); r.Code != "" {
			t.Fatalf("recovery op %s should be allowed, got %+v", op, r)
		}
	}

	// Successful inspect with account clears cooldown.
	g.After("douyin", Inspect, DataResult("douyin_abc", map[string]any{"logged_in": true}))
	if r := g.Before(t.Context(), "douyin", "publish_with_video"); r.Code != "" {
		t.Fatalf("expected cooldown cleared after inspect, got %+v", r)
	}

	// Trigger again and verify release_session clears cooldown.
	g.TriggerCooldown("douyin")
	if r := g.Before(t.Context(), "douyin", "delete_post"); r.Code != "verification" {
		t.Fatalf("expected cooldown block, got %+v", r)
	}
	g.After("douyin", "release_session", DataResult("", map[string]any{"released": true}))
	if r := g.Before(t.Context(), "douyin", "delete_post"); r.Code != "" {
		t.Fatalf("expected cooldown cleared after release_session, got %+v", r)
	}

	// Trigger again and verify expiry works.
	g.TriggerCooldown("douyin")
	now = now.Add(6 * time.Minute)
	if r := g.Before(t.Context(), "douyin", "publish_with_video"); r.Code != "" {
		t.Fatalf("expected cooldown expired, got %+v", r)
	}
}

func TestRiskGuardPacing(t *testing.T) {
	g := NewRiskGuard(RiskPolicy{
		WriteMin:    80 * time.Millisecond,
		InteractMin: 40 * time.Millisecond,
		SearchMin:   40 * time.Millisecond,
	})
	g.After("xiaohongshu", "publish_content", DataResult("u1", nil))

	start := time.Now()
	if r := g.Before(t.Context(), "xiaohongshu", "delete_post"); r.Code != "" {
		t.Fatalf("unexpected error: %+v", r)
	}
	if elapsed := time.Since(start); elapsed < 60*time.Millisecond {
		t.Fatalf("expected write pacing delay, elapsed=%s", elapsed)
	}

	// Cancelled context aborts pacing wait immediately.
	g.After("xiaohongshu", "publish_content", DataResult("u1", nil))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := g.Before(ctx, "xiaohongshu", "delete_post"); r.Code != "cancelled" {
		t.Fatalf("expected cancelled, got %+v", r)
	}
}

func TestRiskGuardPersistenceAcrossRestarts(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tasks.sqlite")
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

	s1, err := New(dbPath, map[string]Session{})
	if err != nil {
		t.Fatal(err)
	}
	g1 := NewRiskGuard(RiskPolicy{Cooldown: 10 * time.Minute, WriteMin: 30 * time.Second})
	g1.now = func() time.Time { return now }
	s1.SetRiskGuard(g1)

	// Trigger cooldown on douyin and write pacing on xiaohongshu:work.
	g1.After("douyin", "publish_with_video", Fail("verification", "account", "需要验证"))
	g1.After("xiaohongshu:work", "publish_content", DataResult("u1", nil))
	if err := s1.Close(); err != nil {
		t.Fatal(err)
	}

	// Reopen a brand new Service + RiskGuard against the same SQLite ledger.
	s2, err := New(dbPath, map[string]Session{})
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	g2 := NewRiskGuard(RiskPolicy{Cooldown: 10 * time.Minute, WriteMin: 30 * time.Second})
	g2.now = func() time.Time { return now.Add(2 * time.Minute) }
	s2.SetRiskGuard(g2)

	// Cooldown on douyin must survive restart.
	if r := g2.Before(t.Context(), "douyin", "publish_with_video"); r.Code != "verification" || r.Stage != "cooldown" {
		t.Fatalf("expected persisted cooldown after restart, got %+v", r)
	}
	// Separate profile slot douyin:brand is isolated from douyin.
	if r := g2.Before(t.Context(), "douyin:brand", "publish_with_video"); r.Code != "" {
		t.Fatalf("expected douyin:brand isolated from douyin cooldown, got %+v", r)
	}
	// Pacing on xiaohongshu:work must survive restart (cancelled context triggers immediately).
	g2.now = func() time.Time { return now.Add(5 * time.Second) }
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := g2.Before(ctx, "xiaohongshu:work", "delete_post"); r.Code != "cancelled" {
		t.Fatalf("expected persisted pacing delay on xiaohongshu:work, got %+v", r)
	}

	// Clearing cooldown via release persists across yet another restart.
	g2.After("douyin", "release_session", DataResult("", map[string]any{"released": true}))
	if err := s2.Close(); err != nil {
		t.Fatal(err)
	}

	s3, err := New(dbPath, map[string]Session{})
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Close()
	g3 := NewRiskGuard(RiskPolicy{Cooldown: 10 * time.Minute})
	g3.now = func() time.Time { return now.Add(3 * time.Minute) }
	s3.SetRiskGuard(g3)
	if r := g3.Before(t.Context(), "douyin", "publish_with_video"); r.Code != "" {
		t.Fatalf("expected cleared cooldown to persist, got %+v", r)
	}
}
