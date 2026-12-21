package social

import "sync"

type Service struct {
	platforms  map[string]Platform
	newBrowser func(string) ConnectDriver
	writes     sync.Map // serialize guard, session and cooldown per slot
	dynamic    sync.Map // dynamically registered default profiles only
	drivers    map[string]Driver
	store      *ledger
	guard      *RiskGuard
	cdpEnabled bool
}

func New(path string, drivers map[string]Driver) (*Service, error) {
	store, err := openLedger(path)
	if err != nil {
		return nil, err
	}
	return &Service{drivers: drivers, store: store}, nil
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
	for _, d := range s.drivers {
		d.Close()
	}
	s.dynamic.Range(func(_, d any) bool { d.(Driver).Close(); return true })
	return s.store.Close()
}

func (s *Service) TaskStatus(id string) Result { return s.store.status(id) }
