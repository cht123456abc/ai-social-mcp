package social

import "sync"

type Service struct {
	mu            sync.RWMutex
	drivers       map[string]Driver
	dynamicLoader func(platform string, current Driver) (Driver, bool)
	store         *ledger
	guard         *RiskGuard
	cdpEnabled    bool
}

func New(path string, drivers map[string]Driver) (*Service, error) {
	store, err := openLedger(path)
	if err != nil {
		return nil, err
	}
	if drivers == nil {
		drivers = map[string]Driver{}
	}
	return &Service{drivers: drivers, store: store}, nil
}

// SetDynamicLoader registers a hot-reload callback for local declarative site packs.
// When invoked with a platform and its current driver, returning (next, true) atomically
// installs or swaps the driver (closing the superseded driver if non-nil).
func (s *Service) SetDynamicLoader(fn func(platform string, current Driver) (Driver, bool)) {
	s.mu.Lock()
	s.dynamicLoader = fn
	s.mu.Unlock()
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
	s.mu.Lock()
	drivers := make([]Driver, 0, len(s.drivers))
	for _, d := range s.drivers {
		drivers = append(drivers, d)
	}
	s.mu.Unlock()
	for _, d := range drivers {
		d.Close()
	}
	return s.store.Close()
}

func (s *Service) TaskStatus(id string) Result { return s.store.status(id) }
