package sites

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

//go:embed */site.json
var builtinFS embed.FS

var builtinSpecs []Spec

func init() {
	matches, err := fs.Glob(builtinFS, "*/site.json")
	if err != nil {
		panic(fmt.Errorf("sites: glob embedded specs: %w", err))
	}
	sort.Strings(matches)
	out := make([]Spec, 0, len(matches))
	for _, path := range matches {
		raw, err := builtinFS.ReadFile(path)
		if err != nil {
			panic(fmt.Errorf("sites: read %s: %w", path, err))
		}
		var spec Spec
		if err := json.Unmarshal(raw, &spec); err != nil {
			panic(fmt.Errorf("sites: parse %s: %w", path, err))
		}
		if err := Validate(spec); err != nil {
			panic(fmt.Errorf("sites: validate %s: %w", path, err))
		}
		dir := strings.Split(path, "/")[0]
		if spec.Platform != dir {
			panic(fmt.Errorf("sites: %s platform %q does not match directory %q", path, spec.Platform, dir))
		}
		out = append(out, spec)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			if out[i].Order == 0 {
				return false
			}
			if out[j].Order == 0 {
				return true
			}
			return out[i].Order < out[j].Order
		}
		return out[i].Platform < out[j].Platform
	})
	builtinSpecs = out
}

// BuiltinSpecs returns a copy of all embedded declarative built-in platform specs
// ordered by Spec.Order then Platform slug.
func BuiltinSpecs() []Spec {
	out := make([]Spec, len(builtinSpecs))
	copy(out, builtinSpecs)
	return out
}

// LookupBuiltin finds an embedded declarative built-in platform spec by slug.
func LookupBuiltin(platform string) (Spec, bool) {
	for _, s := range builtinSpecs {
		if s.Platform == platform {
			return s, true
		}
	}
	return Spec{}, false
}
