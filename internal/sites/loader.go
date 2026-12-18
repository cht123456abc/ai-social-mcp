package sites

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	specpkg "github.com/cht123456abc/ai-social-mcp/sites"
)

// LocalSite represents a hot-loaded declarative site pack from <data_dir>/sites/<platform>.json.
type LocalSite struct {
	Spec    specpkg.Spec
	Path    string
	ModTime time.Time
}

// LoadLocalFile parses and strictly validates a local hot-loaded site JSON file.
// Local specs cannot collide with built-in platforms and are always strictly read-only.
func LoadLocalFile(path string, isBuiltin func(string) bool) (LocalSite, error) {
	info, err := os.Stat(path)
	if err != nil {
		return LocalSite{}, err
	}
	if info.Size() > 256*1024 {
		return LocalSite{}, fmt.Errorf("local site spec %s exceeds 256KB limit", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return LocalSite{}, err
	}
	var spec specpkg.Spec
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		return LocalSite{}, fmt.Errorf("parse local site %s: %w", path, err)
	}
	if err := specpkg.Validate(spec); err != nil {
		return LocalSite{}, fmt.Errorf("validate local site %s: %w", path, err)
	}
	base := strings.TrimSuffix(filepath.Base(path), ".json")
	if base != spec.Platform {
		return LocalSite{}, fmt.Errorf("local site filename %q does not match platform %q", filepath.Base(path), spec.Platform)
	}
	if isBuiltin != nil && isBuiltin(spec.Platform) {
		return LocalSite{}, fmt.Errorf("local site %q cannot override built-in platform", spec.Platform)
	}
	return LocalSite{Spec: spec, Path: path, ModTime: info.ModTime()}, nil
}

// LoadLocalDir scans <dir>/*.json for hot-loaded declarative site packs.
// Missing directory is treated as empty (no error).
func LoadLocalDir(dir string, isBuiltin func(string) bool) ([]LocalSite, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []LocalSite
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		// Skip temporary draft files created during onboarding.
		if strings.HasSuffix(entry.Name(), ".draft.json") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		ls, err := LoadLocalFile(filepath.Join(dir, entry.Name()), isBuiltin)
		if err != nil {
			return nil, err
		}
		out = append(out, ls)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Spec.Platform < out[j].Spec.Platform
	})
	return out, nil
}

// MetaFromSpec converts a declarative Spec into social.PlatformMeta.
func MetaFromSpec(spec specpkg.Spec) social.PlatformMeta {
	d := spec.WithDefaults()
	return social.PlatformMeta{
		Name:           d.Platform,
		EnvPrefix:      d.EffectiveEnvPrefix(),
		Source:         d.Platform + "-rod",
		VerifyHome:     d.VerifyHomeURL(),
		AllowedDomains: append([]string(nil), d.AllowedDomains...),
		HasWrites:      false,
	}
}
