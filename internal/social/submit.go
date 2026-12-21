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
