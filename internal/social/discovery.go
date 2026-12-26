package social

import (
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
)

// Description is passive documentation. Dispatch and authorization always
// consult the installed capability, never the discovery response.
type Description struct {
	summary string
	review  *jsonschema.Schema
	note    string
}

// WithReview describes the verify object accepted by social_task. The
// platform's existing Review remains responsible for historical evidence.
func WithReview[T any](c Capability, note string) Capability {
	schema, err := jsonschema.For[T](nil)
	if err != nil || schema.Type != "object" || !c.write || !Valid(note, 512) {
		return Capability{}
	}
	c.Description.review, c.Description.note = schema, note
	return c
}

// BrowserAction binds the advertised business and exact entry to its
// proof and request rules. It never adds an executable social_run action.
type BrowserAction struct {
	Business, URL, Summary string
	Values                 []string
	Verify, Resume         string
	AllowResume            bool
	PagePolicy             func(string, Authorization) PageCheck
	PageRequest            PageRequest
}

func (a BrowserAction) valid(p Platform) bool {
	if !validBusiness(a.Business) || a.URL == "" || !slices.Contains(p.ReadPages, a.URL) || a.PagePolicy == nil || a.PageRequest == nil || a.AllowResume != (a.Resume != "") || !Valid(a.Summary, 512) || !Valid(a.Verify, 512) || len(a.Resume) > 512 || len(a.Values) > 64 {
		return false
	}
	seen := map[string]bool{}
	for _, name := range a.Values {
		if !ValidName(name) || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}

func (a BrowserAction) describe() Result {
	data := map[string]any{
		"tool": "social_browser", "action": "begin", "business": a.Business, "url": a.URL,
		"summary": a.Summary, "access": Self, "effect": "write",
		"authorize": map[string]any{"values": slices.Clone(a.Values)},
		"verify":    map[string]any{"tool": "social_browser", "action": "verify", "note": a.Verify},
	}
	if a.Resume != "" {
		data["resume"] = a.Resume
	}
	return DataResult("", data)
}

func (s *Service) IsWriteCapability(slot, action string) bool {
	c, ok := s.platform(slot).find(action)
	return ok && c.write
}

func (c Capability) describe() Result {
	effect := "read"
	if c.write {
		effect = "write"
	}
	d := c.Description
	data := map[string]any{"tool": "social_run", "summary": d.summary, "access": c.access, "effect": effect, "args": c.schema.Schema()}
	if d.review != nil {
		data["verify"] = map[string]any{"tool": "social_task", "args": d.review, "note": d.note}
	}
	return DataResult("", data)
}

// Older clients can safely use write_page only for a unique entry.
func (p Platform) singleEntry() string {
	entry := ""
	for _, a := range p.BrowserActions {
		if entry != "" && entry != a.URL {
			return ""
		}
		entry = a.URL
	}
	return entry
}
