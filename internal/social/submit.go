package social

import (
	"context"
	"errors"
	"sync"
)

// A grant is scoped to one durable reservation. It never enters the legacy
// serialized Command or its digest. Copies of a command share the same grant.
type submission struct {
	mu                           sync.Mutex
	closed, attempted, delivered bool
}

// Submit crosses the irreversible boundary once. Even a failed click may have
// reached the site, so no failure after this point can release the reservation.
func (c Command) Submit(ctx context.Context, click func() error) error {
	g := c.grant
	if g == nil || click == nil {
		return errors.New("missing submission grant")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed || g.attempted {
		return errors.New("submission grant unavailable")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	g.attempted = true
	err := click()
	g.delivered = err == nil
	return err
}

func (g *submission) close() (attempted, delivered bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
	return g.attempted, g.delivered
}

func (s *Service) lockWrite(ctx context.Context, platform string) func() {
	slot, _ := s.writes.LoadOrStore(platform, make(chan struct{}, 1))
	lock := slot.(chan struct{})
	select {
	case lock <- struct{}{}:
		return func() { <-lock }
	case <-ctx.Done():
		return nil
	}
}

// Every submitted capability uses the same durable reservation and one-shot
// grant. Historical actions keep their v2 fingerprint and receipt rules.
func (s *Service) commit(ctx context.Context, c Command, pending Result, key, guard string, equivalent []string, registered bool, perform Operation) (out Result) {
	id, source := pending.ID, pending.Source
	defer func() {
		if recover() != nil {
			out = pending
		}
	}()
	if old, won := s.store.reserveIntent(id, key, guard, pending, equivalent); !won {
		return old
	}
	c.grant = &submission{}
	defer c.grant.close()
	r := perform(ctx, c)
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
