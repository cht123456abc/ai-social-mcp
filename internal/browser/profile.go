package browser

import "time"

type ProfileSession struct {
	*Session
	AllowWrites bool
	SourceName  string
}

func NewProfile(platform, root, chrome string) *ProfileSession {
	s := New(root, platform+"-profile", chrome)

	return &ProfileSession{Session: s, SourceName: platform + "-browser"}
}
func (d *ProfileSession) SetProfile(alias string) { d.SetProfileSuffix(alias) }
func (d *ProfileSession) Source() string          { return d.SourceName }
func (d *ProfileSession) WritesEnabled() bool     { return d.AllowWrites }
func (d *ProfileSession) DataRoot() string        { return d.Root }

// Leave the challenge or QR tab intact and use a fresh tab for later operations.
func (d *ProfileSession) PreservePage() { d.TTL = 20 * time.Minute; d.Page = nil }
