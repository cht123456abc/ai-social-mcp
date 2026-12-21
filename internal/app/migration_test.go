package app

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestReadMigration(t *testing.T) {
	root := t.TempDir()
	defs := platforms.Registry()
	sessions, err := openSessions(defs, root, "/no-browser", mapEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	s, err := social.New(filepath.Join(root, "db"), sessions)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install(defs); err != nil {
		t.Fatal(err)
	}
	for slot, d := range sessions {
		for op := range social.LegacyOperations(d) {
			if op != "check_login_status" && op != "get_login_qrcode" && !(social.Command{Op: op}).Mutation() {
				t.Errorf("unmigrated read %s/%s", slot, op)
			}
		}
		for _, action := range []string{"account.profile", "post.detail", "post.stats"} {
			if !slices.Contains(s.Discover(slot, "").Capabilities, action) {
				t.Error(slot, action)
			}
		}
		for action, args := range map[string]map[string]any{
			"post.list":           {"limit": 6},
			"post.own.list":       {"limit": 51},
			"post.own.search":     {"keyword": " "},
			"post.detail":         {"feed_id": "../x"},
			"post.stats":          {"note_id": ""},
			"account.stats":       {"days": 6},
			"notification.unread": {"tab": "likes"},
			"post.search":         {"keyword": "test", "filters": map[string]any{"location": "invalid"}},
		} {
			if !slices.Contains(s.Discover(slot, "").Capabilities, action) {
				continue
			}
			if got := s.Run(t.Context(), social.RunArgs{Scope: social.Scope{Platform: slot, Action: action}, Args: args}); got.Code != "invalid_input" {
				t.Errorf("%s/%s: %+v", slot, action, got)
			}
		}
	}
	bad := social.Platform{Name: "demo", Home: "https://example.com/", Open: defs[0].Open}
	if _, err = openSessions(append(defs, bad), root, "unused", mapEnv(nil)); err == nil {
		t.Fatal("unreachable connected session allowed")
	}
}

type disabledPublication struct{ *publicationFixture }

func (disabledPublication) WritesEnabled() bool { return false }
func (disabledPublication) Prepare(context.Context, social.Command) social.Result {
	panic("must not prepare")
}

type missingGate struct {
	social.Session
	social.Preparer
}

func (missingGate) Fingerprint(context.Context, *social.Command) error    { return nil }
func (missingGate) Publish(context.Context, social.Command) social.Result { return social.Success() }

func TestRegisteredPublisherRequiresGate(t *testing.T) {
	f := &publicationFixture{fixtureDriver: newFixture()}
	for _, d := range []social.Session{missingGate{f, f}, disabledPublication{f}} {
		s, e := social.New(filepath.Join(t.TempDir(), "tasks.sqlite"), map[string]social.Session{"douyin": d})
		if e != nil {
			t.Fatal(e)
		}
		defer s.Close()
		err := s.Install(platforms.Registry())
		if _, missing := d.(missingGate); missing {
			if err == nil {
				t.Fatal("missing write gate accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		r := s.Run(t.Context(), social.RunArgs{Scope: social.Scope{Platform: "douyin", Action: "post.publish", Account: "owner", Confirm: true, Key: "first"}, Args: map[string]any{"video": "test.mp4", "title": "title", "visibility": "仅自己可见"}})
		if r.Code != "permission" || r.ID != "" || f.clicks.Load() != 0 {
			t.Fatal(r)
		}
	}
}
