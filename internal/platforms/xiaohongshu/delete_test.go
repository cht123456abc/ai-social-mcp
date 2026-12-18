package xiaohongshu

import (
	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestDeleteNote(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><meta charset=utf-8><body>暂无笔记
 <div class="note-item"><a href="/explore/123456789012345678901234" class="title">样例</a>
 <button onclick="document.querySelector('dialog').showModal()">删除</button></div>
 <dialog>确定删除笔记？<button onclick="localStorage.deleted=1;document.body.innerHTML='<div role=status>删除成功</div>'">确定</button></dialog>
 <script>if(localStorage.deleted)document.querySelector('.note-item').remove()</script>`)
	}))
	defer srv.Close()
	s := browser.New(t.TempDir(), "offline", os.Getenv("AI_SOCIAL_CHROME"))
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := social.Command{Scope: social.Scope{Account: "test", Platform: "xiaohongshu", Confirm: true, Key: "test"}, Op: "delete_post", Feed: "123456789012345678901234", Patch: &social.Edit{Title: "其他"}}
	run := func() social.Result {
		return browser.DeletePost(s.Page.Context(t.Context()), c, srv.URL, "/new/note-manager", ownNotes)
	}
	if r := run(); r.Submission != "not_sent" {
		t.Fatal(r)
	}
	c.Patch.Title = "样例"
	if r := run(); r.Submission != "verified" {
		t.Fatal(r)
	}
	if r := run(); r.Submission != "not_sent" {
		t.Fatal(r)
	}
}

func TestNoteCardHoverDelete(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><meta charset=utf-8><style>
 .note-card{padding:16px;width:400px}
 .note-card__actions{opacity:0}
 .note-card:hover .note-card__actions{opacity:1}
 .note-card__action-btn{display:inline-block;width:20px;height:20px}
</style><body>暂无笔记
 <div class="note-card" data-impression='{"noteTarget":{"value":{"noteId":"abcdef0123456789abcdef01"}}}'>
  <span class="note-card__title">新版卡片</span>
  <div class="note-card__actions">
   <span class="note-card__action-btn"></span>
   <span class="note-card__action-btn note-card__action-btn--del" onclick="document.querySelector('dialog').showModal()"></span>
  </div>
 </div>
 <dialog>确定删除笔记？<button onclick="localStorage.deleted=1;document.body.innerHTML='<div role=status>删除成功</div>'">确定</button></dialog>
 <script>if(localStorage.deleted)document.querySelector('.note-card').remove()</script>
</body></html>`)
	}))
	defer srv.Close()
	s := browser.New(t.TempDir(), "offline", os.Getenv("AI_SOCIAL_CHROME"))
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	page := s.Page.Context(t.Context())
	del := browser.DeletePost(page, social.Command{Scope: social.Scope{Account: "test", Platform: "xiaohongshu", Confirm: true, Key: "k"}, Op: "delete_post", Feed: "abcdef0123456789abcdef01", Patch: &social.Edit{Title: "新版卡片"}}, srv.URL, "/new/note-manager", ownNotes)
	if del.Submission != "verified" {
		t.Fatalf("unexpected delete: %+v", del)
	}
}
