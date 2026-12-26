package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func platformTerms(p social.Platform) *regexp.Regexp {
	terms := []string{regexp.QuoteMeta(p.Name), regexp.QuoteMeta(strings.TrimSuffix(strings.TrimPrefix(p.Home, "https://"), "/"))}
	for _, page := range p.ReadPages {
		terms = append(terms, regexp.QuoteMeta(page))
	}
	for _, a := range p.BrowserActions {
		terms = append(terms, regexp.QuoteMeta(a.Business))
	}
	pattern := "(?i)\\b(?:" + strings.Join(terms, "|") + ")\\b"
	if p.DisplayName != "" && !strings.EqualFold(p.Name, p.DisplayName) {
		pattern += "|" + regexp.QuoteMeta(p.DisplayName)
	}
	return regexp.MustCompile(pattern)
}

func TestSharedGuidance(t *testing.T) {
	demo := social.Platform{Name: "synthetic", Home: "https://synthetic.example/", DisplayName: "合成平台", BrowserActions: []social.BrowserAction{{Business: "item.withdraw"}}}
	for _, sample := range []string{"synthetic:work", "合成平台的页面", "https://synthetic.example/", "item.withdraw", `{"business":"item.withdraw"}`} {
		if !platformTerms(demo).MatchString(sample) {
			t.Fatal(sample)
		}
	}
	community := social.Platform{Name: "community", Home: "https://community.example/", BrowserActions: []social.BrowserAction{{Business: "item.archive"}}}
	registry := append(platforms.Registry(), demo, community)
	for _, name := range []string{"AGENTS.md", "docs/configuration.md", "docs/add-capability.md", "SECURITY.md", ".agents/skills/ai-social-connect/SKILL.md", ".agents/skills/ai-social-ops/SKILL.md", ".agents/skills/ai-social-maintenance/SKILL.md", "internal/app/tools.go"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range registry {
			if found := platformTerms(p).Find(raw); found != nil {
				t.Errorf("%s: platform term %q", name, found)
			}
		}
	}
}
