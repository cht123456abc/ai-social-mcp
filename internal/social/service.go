package social

import "sync"

type Service struct {
	platforms    map[string]Platform
	newBrowser   func(string, string) Connector
	readFailures sync.Map // most recent failed read per profile
	offers       sync.Map // one expiring protected continuation per slot
	sessions     sync.Map // exact account slot -> Session
	store        *ledger
	guard        *RiskGuard
	cdpEnabled   bool
}

func New(path string, sessions map[string]Session) (*Service, error) {
	store, err := openLedger(path)
	if err != nil {
		return nil, err
	}
	s := &Service{store: store}
	for slot, d := range sessions {
		s.sessions.Store(slot, d)
	}
	return s, nil
}

// SetRiskGuard attaches a per-platform pacing and verification-cooldown guard
// and restores any persisted cooldown/pacing state from the SQLite ledger.
func (s *Service) SetRiskGuard(g *RiskGuard) {
	s.guard = g
	if g != nil && s.store != nil {
		g.attachStore(s.store)
	}
}

// SetCDPEnabled toggles loopback CDP handoff (default off; enabled by AI_SOCIAL_CDP=1).
func (s *Service) SetCDPEnabled(enabled bool) { s.cdpEnabled = enabled }

func (s *Service) Close() error {
	s.sessions.Range(func(_, d any) bool { d.(Session).Close(); return true })
	s.offers.Range(func(k, _ any) bool { s.forget(k.(string)); return true })
	return s.store.Close()
}

func (s *Service) TaskStatus(id string) Result { return s.store.status(id) }
