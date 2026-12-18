// Package sites compiles declarative site packs (both embedded built-in and
// hot-loaded local read-only specs) into creator.Driver instances.
package sites

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	specpkg "github.com/cht123456abc/ai-social-mcp/sites"
)

//go:embed runtime.js
var runtimeJS string

// Compile converts a validated declarative Spec into a creator.Site.
// Declarative specs are always strictly read-only (no Upload/Editor/Delete).
func Compile(spec specpkg.Spec) (creator.Site, error) {
	if err := specpkg.Validate(spec); err != nil {
		return creator.Site{}, err
	}
	spec = spec.WithDefaults()
	specJSON, err := json.Marshal(spec)
	if err != nil {
		return creator.Site{}, fmt.Errorf("marshal spec %s: %w", spec.Platform, err)
	}
	idScript := fmt.Sprintf("async (origin, loginOrigin) => {\n%s\nreturn __aiSocialRuntime.evalIdentity(%s, origin, loginOrigin)\n}", runtimeJS, specJSON)
	readScript := fmt.Sprintf("async (origin, path, elements = false) => {\n%s\nreturn __aiSocialRuntime.evalPosts(%s, origin, path, elements)\n}", runtimeJS, specJSON)
	var noticeScript string
	if spec.Notice != nil {
		noticeScript = fmt.Sprintf("origin => {\n%s\nreturn __aiSocialRuntime.evalNotice(%s, origin)\n}", runtimeJS, specJSON)
	}
	return creator.Site{
		Platform:         spec.Platform,
		Origin:           spec.Origin,
		LoginOrigin:      spec.LoginOrigin,
		Home:             spec.Home,
		List:             spec.List,
		QRSelector:       spec.QRSelector,
		QRText:           spec.QRText,
		QRSwitchSelector: spec.QRSwitch,
		LoginAdvice:      spec.EffectiveLoginAdvice(),
		Identity:         idScript,
		Notice:           noticeScript,
		Read:             readScript,
		NoMetrics:        !spec.HasMetrics(),
	}, nil
}

// MustCompile compiles an embedded built-in Spec or panics.
func MustCompile(spec specpkg.Spec) creator.Site {
	site, err := Compile(spec)
	if err != nil {
		panic(fmt.Errorf("sites.MustCompile(%s): %w", spec.Platform, err))
	}
	return site
}

// BuiltinSite returns the compiled creator.Site for a built-in declarative platform.
func BuiltinSite(platform string) (creator.Site, bool) {
	spec, ok := specpkg.LookupBuiltin(platform)
	if !ok {
		return creator.Site{}, false
	}
	return MustCompile(spec), true
}

// NewDriver constructs a strictly read-only creator.Driver from a declarative Spec.
func NewDriver(spec specpkg.Spec, root, chrome string) (social.Driver, error) {
	site, err := Compile(spec)
	if err != nil {
		return nil, err
	}
	return creator.New(site, root, chrome, false), nil
}

// BuiltinOpeners returns driver constructors for all embedded declarative built-in platforms.
func BuiltinOpeners() map[string]func(root, chrome string, writes bool) social.Driver {
	specs := specpkg.BuiltinSpecs()
	out := make(map[string]func(root, chrome string, writes bool) social.Driver, len(specs))
	for _, s := range specs {
		site := MustCompile(s)
		out[s.Platform] = func(root, chrome string, writes bool) social.Driver {
			return creator.New(site, root, chrome, writes)
		}
	}
	return out
}
