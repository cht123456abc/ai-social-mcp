package xiaohongshu

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/legacyconfig"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func New(root, chrome string, writes bool) social.Session { return newRodSession(root, chrome, writes) }

// A project-owned browser profile. Neither the user's daily Chrome nor any external
// cookie file is attached. The page lease spans identity check and action.
type rodSession struct {
	*browser.Session
	profile   string
	owner     string
	writes    bool
	tokens    map[string]string
	uploadDir string
	uploads   []string
}

func newRodSession(root, chrome string, writes bool) *rodSession {
	s := browser.New(root, legacyconfig.XHSProfile, chrome)
	s.PlatformName = "xiaohongshu"
	d := &rodSession{Session: s, tokens: map[string]string{}, writes: writes}
	d.OnStop = func() { clear(d.tokens) }
	return d
}

func (d *rodSession) SetProfile(alias string) {
	if alias == "" {
		return
	}
	d.profile = alias
	d.SetProfileSuffix(alias)
}

func (d *rodSession) Source() string { return "xhs-rod" }

func browserFailure(e error) social.Result {
	switch {
	case errors.Is(e, errVerificationRequired):
		return social.Fail("verification", "account", "需用户完成平台验证。")
	case errors.Is(e, errLoginRequired):
		return social.Fail("login_required", "account", "需用户重新登录。")
	case errors.Is(e, errStatsPermRequired), errors.Is(e, errStatsPermPending):
		return social.Fail("permission", "account", "请由用户核对创作者权限。")
	case errors.Is(e, context.Canceled), errors.Is(e, context.DeadlineExceeded):
		return social.Fail("timeout", "read", "核对页面状态。")
	default:
		return social.PageError()
	}
}

func (d *rodSession) Prepare(ctx context.Context, c social.Command) social.Result {
	d.Acquire(30 * time.Second)
	if c.Mutation() && !d.writes {
		return social.Fail("permission", "preflight", "独立浏览器当前禁止写入。")
	}
	if ctx.Err() != nil {
		return social.Fail("cancelled", "preflight", "本次操作已取消。")
	}
	if d.Start() != nil {
		return social.Fail("browser_unavailable", "browser", "检查 Chrome 和独立会话占用。")
	}
	ok, err := checkLogin(ctx, d.Page)
	if err != nil {
		return browserFailure(err)
	}
	if e := checkPageBlocked(d.Page.Context(ctx)); e != nil && !errors.Is(e, errLoginRequired) {
		return browserFailure(e)
	}
	id := ""
	name := ""
	if ok {
		me, e := currentUser(ctx, d.Page)
		if e != nil || me == nil || !social.Valid(me.UserID, 128) {
			return social.Fail("identity_unknown", "account", "无法读取稳定用户 ID。")
		}
		id = me.UserID
		name = strings.TrimSpace(me.Nickname)
	}
	if d.owner != id {
		clear(d.tokens)
		d.owner = id
	}
	data := map[string]any{"logged_in": ok, "writes_enabled": d.writes}
	if d.profile != "" {
		data["profile"] = d.profile
	}
	if name != "" {
		data["nickname"] = name
	}
	r := social.DataResult(id, data)
	if c.Op == social.Inspect {
		r.Capabilities = social.FilterCapabilities(social.Capabilities(), ok, d.writes)
		return r
	}
	if c.Anonymous() || c.Account != id {
		return r
	}
	if c.Feed != "" && c.Op != "get_note_stats" && c.Op != "delete_post" && d.tokens["n:"+c.Feed] == "" {
		return social.Fail("reference_required", "preflight", "先在本会话通过首页、主页、搜索或通知获取该笔记。")
	}
	if c.Op == "publish_content" || c.Op == "publish_with_video" {
		for _, path := range append(slices.Clone(c.Images), c.Media.Video) {
			if path == "" {
				continue
			}
			if !d.asset(path) {
				return social.Fail("invalid_asset", "preflight", "仅可使用项目 .local/data/media 内的普通素材文件。")
			}
		}
	}
	return r
}

func (d *rodSession) asset(path string) bool { return media.Valid(d.Root, path) }

func (d *rodSession) remember(kind, id, token string) {
	if id == "" || token == "" {
		return
	}
	if len(d.tokens) >= 512 {
		clear(d.tokens)
	}
	d.tokens[kind+id] = token
}

func (d *rodSession) feeds(feeds []feed) social.Result {
	return feedResult(d.owner, feeds, d.remember)
}

func feedResult(owner string, feeds []feed, remember func(string, string, string)) social.Result {
	r := social.DataResult(owner, nil)
	for _, f := range feeds {
		if len(r.Items) >= 5 {
			break
		}
		if f.ID == "" {
			continue
		}
		if remember != nil {
			remember("n:", f.ID, f.XsecToken)
		}
		r.Items = append(r.Items, social.Item{ID: f.ID, Title: shorten(f.NoteCard.DisplayTitle, 80)})
	}
	return r
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func (d *rodSession) Publish(ctx context.Context, c social.Command) social.Result {
	if !d.writes || !c.Confirm || c.Account == "" || c.Account != d.owner {
		return social.Fail("permission", "publish_preflight", "核对写入开关、登录账号和授权。")
	}
	if c.Op == "publish_with_video" && len(d.uploads) == 1 {
		c.Media.Video = d.uploads[0]
	} else if c.Op == "publish_content" && len(c.Images) > 0 && len(c.Images) == len(d.uploads) {
		c.Images = d.uploads
	} else {
		return social.Fail("invalid_asset", "publish_preflight", "未取得本次素材快照。")
	}
	page := d.Page.Context(ctx)
	prior, check := publishProfile(ctx, page, c.Account)
	if check.Code != "" {
		return social.Fail(check.Code, "publish_preflight", check.Advice)
	}
	badge, err := creatorIdentity(page, prior.Basic.RedID)
	if err != nil {
		return social.Fail("identity_unknown", "publish_preflight", "未核实创作者首页的小红书账号。")
	}
	remove, err := page.EvalOnNewDocument(publishGuard)
	if err != nil {
		return social.Fail("page_changed", "publish_preflight", "无法启用提交保护。")
	}
	defer remove()
	if c.Visibility == "仅自己可见" {
		removePrivate, err := page.EvalOnNewDocument(privateGuard)
		if err != nil {
			return social.Fail("page_changed", "publish_preflight", "无法启用私密保护。")
		}
		defer removePrivate()
	}
	fn, err := prepareNote(ctx, page, c, badge)
	if err != nil {
		return social.Fail("page_changed", "publish_preflight", "未能核实创作账号、素材或发布表单，请核对页面。")
	}
	if current, err := creatorIdentity(page, prior.Basic.RedID); err != nil || current != badge {
		return social.Fail("account_mismatch", "publish_preflight", "提交前创作者身份变化。")
	}
	if err := c.Submit(ctx, func() error {
		return clickPublish(page, fn)
	}); err != nil {
		return social.Uncertain("")
	}
	id := publishReceipt(page, c.Account, badge)
	if id == "" {
		return social.Uncertain("")
	}
	me := identify(ctx, page)
	if me.Code != "" || me.Account != c.Account {
		return social.Uncertain("")
	}
	after, check := publishProfile(ctx, page, c.Account)
	if check.Code != "" || after.Basic.RedID != prior.Basic.RedID || newPostID(prior.Notes, after.Notes, c) != id {
		return social.Uncertain("")
	}
	d.feeds(after.Notes)
	return social.Receipt(c, id, "verified")
}

func newPostID(before, after []feed, c social.Command) string {
	old := map[string]bool{}
	for _, f := range before {
		old[f.ID] = true
	}
	want := "normal"
	if c.Op == "publish_with_video" {
		want = "video"
	}
	found := ""
	for _, f := range after {
		n := f.NoteCard
		if f.ID == "" || old[f.ID] || n.DisplayTitle != c.Media.Title || n.User.UserID != c.Account || n.Type != want {
			continue
		}
		if found != "" {
			return ""
		}
		found = f.ID
	}
	return found
}

// Hash and snapshot the same stream under the session lease. Keep filenames
// intact for the web upload control, including duplicate names in an album.
func (d *rodSession) Fingerprint(ctx context.Context, c *social.Command) error {
	d.clearUploads()
	if c.Op != "publish_content" && c.Op != "publish_with_video" {
		return nil
	}
	dir, err := os.MkdirTemp(d.Root, "upload-*")
	if err != nil {
		return err
	}
	d.uploadDir = dir
	video := c.Op == "publish_with_video"
	paths := slices.Clone(c.Images)
	if video {
		paths = []string{c.Media.Video}
	}
	for i, path := range paths {
		dst := filepath.Join(dir, strconv.Itoa(i), filepath.Base(path))
		if err := os.Mkdir(filepath.Dir(dst), 0700); err != nil {
			return err
		}
		file, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0400)
		if err != nil {
			return err
		}
		hash, err := media.Hash(ctx, d.Root, path, file)
		if closeErr := file.Close(); err != nil || closeErr != nil {
			return errors.Join(err, closeErr)
		}
		paths[i] = hash
		d.uploads = append(d.uploads, dst)
	}
	if video {
		c.Media.Video = paths[0]
	} else {
		c.Images = paths
	}
	return nil
}

func (d *rodSession) clearUploads() {
	if d.uploadDir != "" {
		_ = os.RemoveAll(d.uploadDir)
		d.uploadDir, d.uploads = "", nil
	}
}

func (d *rodSession) Release() {
	d.clearUploads()
	d.Session.Release()
}

func (d *rodSession) WritesEnabled() bool { return d.writes }
