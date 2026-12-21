package social

import "sync"

type Service struct {
	platforms  map[string]Platform
	newBrowser func(string) Connector
	writes     sync.Map // serialize guard, session and cooldown per slot
	dynamic    sync.Map // dynamically registered default profiles only
	sessions   map[string]Session
	store      *ledger
	guard      *RiskGuard
	cdpEnabled bool
}

func New(path string, sessions map[string]Session) (*Service, error) {
	store, err := openLedger(path)
	if err != nil {
		return nil, err
	}
	return &Service{sessions: sessions, store: store}, nil
}

// SetRiskGuard attaches a per-platform pacing and verification-cooldown guard
// and restores any persisted cooldown/pacing state from the SQLite ledger.
func (s *Service) SetRiskGuard(g *RiskGuard) {
	s.guard = g
	if g != nil && s.store != nil {
		g.attachStore(s.store)
	}
}

// SetCDPEnabled toggles external CDP handoff (default off; enabled by AI_SOCIAL_CDP=1).
func (s *Service) SetCDPEnabled(enabled bool) { s.cdpEnabled = enabled }

// CDPEnabled reports whether external CDP handoff is enabled.
func (s *Service) CDPEnabled() bool { return s.cdpEnabled }

func (s *Service) Close() error {
	for _, d := range s.sessions {
		d.Close()
	}
	s.dynamic.Range(func(_, d any) bool { d.(Session).Close(); return true })
	return s.store.Close()
}

func (s *Service) TaskStatus(id string) Result { return s.store.status(id) }
