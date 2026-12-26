package xiaohongshu

import (
	"net/url"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestManagerEvidence(t *testing.T) {
	const when = "2026-01-01 12:00"
	auth := social.Authorization{Values: []string{"n", "target", when, "owner"}}
	if managerPolicy("video.delete", auth) == nil || managerPolicy("post.publish", auth) != nil || managerPolicy("video.delete", social.Authorization{}) != nil {
		t.Fatal("scope")
	}
	notes := []feed{{ID: "n", NoteCard: noteCard{Type: "video", DisplayTitle: "target"}}, {ID: "k", NoteCard: noteCard{Type: "normal", DisplayTitle: "keep"}}}
	rows := map[string]managedNote{"n": {ID: "n", Title: "target", Published: when}, "k": {ID: "k", Title: "keep"}}
	check := func(removed bool) bool {
		_, ok := videoInventory(notes, rows, "n", "target", when, removed)
		return ok == ""
	}
	if !check(false) || check(true) {
		t.Fatal("unchanged")
	}
	rows["k"] = managedNote{ID: "k", Title: "target"}
	if check(false) {
		t.Fatal("ambiguous title")
	}
	rows["k"] = managedNote{ID: "k", Title: "keep"}
	notes[0].NoteCard.Type = "normal"
	if check(false) {
		t.Fatal("not a video")
	}
	notes[0].NoteCard.Type = "video"
	rows["n"] = managedNote{ID: "n", Title: "target", Published: "2025-01-01 00:00"}
	if check(false) {
		t.Fatal("wrong timestamp")
	}
	delete(rows, "n")
	if check(true) {
		t.Fatal("only one view changed")
	}
	notes = notes[1:]
	if !check(true) || check(false) {
		t.Fatal("removed")
	}
}

func TestManagerScope(t *testing.T) {
	const prompt = "删除后将无法恢复，确定要删除《示例》这篇笔记吗"
	if !matchesRemoval("删除笔记\n"+prompt+"\n取消\n确定", "示例") || matchesRemoval(prompt, "例") || matchesRemoval(prompt+"\n"+prompt, "示例") {
		t.Fatal("confirmation context")
	}
	u := &url.URL{Scheme: "https", Host: "edith.xiaohongshu.com", Path: "/web_api/sns/capa/postgw/permission/validate"}
	if !managerRequest(u, "POST", false) || managerRequest(u, "DELETE", false) {
		t.Fatal("validation")
	}
	u.Path = "/web_api/sns/capa/postgw/note/delete"
	if managerRequest(u, "POST", false) || !managerRequest(u, "POST", true) {
		t.Fatal("timing")
	}
	u.Host = "other.example"
	if managerRequest(u, "POST", true) {
		t.Fatal("foreign origin")
	}
	u.Host = creatorHost
	u.Path = "/api/note/publish"
	if managerRequest(u, "POST", true) {
		t.Fatal("unexpected operation")
	}
}

func TestManagerDiscoveryContract(t *testing.T) {
	p := Platform()
	if len(p.BrowserActions) != 1 {
		t.Fatal(p.BrowserActions)
	}
	a := p.BrowserActions[0]
	fields := map[string]string{"video_id": "n1", "title": "note title", "published": "2026-01-01 12:00", "owner_id": "owner"}
	auth := social.Authorization{Account: "owner", Confirm: true}
	for _, name := range a.Values {
		auth.Values = append(auth.Values, fields[name])
	}
	if a.URL != managerURL || a.PagePolicy(a.Business, auth) == nil {
		t.Fatal("advertised grant rejected")
	}
	auth.Files = []string{"/unused"}
	if a.PagePolicy(a.Business, auth) != nil {
		t.Fatal("files accepted")
	}
}
