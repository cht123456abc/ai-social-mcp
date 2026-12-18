package sites

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	specpkg "github.com/cht123456abc/ai-social-mcp/sites"
)

const (
	markerNavStart    = "<!-- SITE_NAV_ZH:START -->"
	markerNavEnd      = "<!-- SITE_NAV_ZH:END -->"
	markerTableStart  = "<!-- SITE_TABLE_ZH:START -->"
	markerTableEnd    = "<!-- SITE_TABLE_ZH:END -->"
	markerDocsStart   = "<!-- SITE_DOCS_ZH:START -->"
	markerDocsEnd     = "<!-- SITE_DOCS_ZH:END -->"
	markerListZHStart = "<!-- SITE_LIST_ZH:START -->"
	markerListZHEnd   = "<!-- SITE_LIST_ZH:END -->"
	markerListENStart = "<!-- SITE_LIST_EN:START -->"
	markerListENEnd   = "<!-- SITE_LIST_EN:END -->"
)

// RenderSiteDoc renders docs/<platform>.md deterministically from Spec.
func RenderSiteDoc(spec specpkg.Spec) string {
	name := spec.DisplayName
	if name == "" {
		name = spec.Platform
	}
	d := spec.Docs
	if d == nil {
		d = &specpkg.DocsMeta{}
	}
	summary := d.Summary
	if summary == "" {
		summary = fmt.Sprintf("%s 内置只读驱动，基于声明式站点引擎（`sites/%s/site.json`），默认严格只读。", name, spec.Platform)
	}
	caps := d.ReadCapabilities
	if len(caps) == 0 {
		caps = []string{
			fmt.Sprintf("`social_inspect` / `social_account(status / me / release)`：核验登录态与不可变账号标识。"),
		}
		if spec.HasMetrics() {
			caps = append(caps, fmt.Sprintf("`social_posts(list / detail)`、`social_search`、`social_analytics(note)`：读取本人作品列表（`%s`）、详情与单篇互动指标。", spec.List))
		} else {
			caps = append(caps, fmt.Sprintf("`social_posts(list / detail)`、`social_search`：读取本人作品列表（`%s`）与详情。", spec.List))
		}
		if spec.Notice != nil {
			caps = append(caps, "`social_notifications(unread)`：识别未读通知指示。")
		}
	}
	fallback := d.BrowserFallback
	if fallback == "" {
		fallback = "如需发帖、回复、互动或删除，直接使用内置 `social_browser`（`open`/`snapshot`/`screenshot`/`act`/`wait`/`close`），无需安装额外浏览器 MCP。"
	}
	loginInst := d.LoginInstructions
	if loginInst == "" {
		loginInst = spec.EffectiveLoginAdvice()
	}

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "# %s（内置只读驱动）\n\n", name)
	fmt.Fprintf(&buf, "%s\n\n", summary)
	fmt.Fprintf(&buf, "## 能力范围\n\n")
	for _, c := range caps {
		fmt.Fprintf(&buf, "- %s\n", c)
	}
	fmt.Fprintf(&buf, "- **默认严格只读**：写入类操作自动拦截返回 `unsupported`。\n\n")
	fmt.Fprintf(&buf, "## 登录与环境变量\n\n")
	fmt.Fprintf(&buf, "- **登录方式**：%s\n", loginInst)
	fmt.Fprintf(&buf, "- **开关与多账号**：`%s_MODE=rod|off`（默认 `rod`）、`%s_PROFILES=work,alt`、`%s_CDP_URL=http://127.0.0.1:<port>`。\n",
		spec.EffectiveEnvPrefix(), spec.EffectiveEnvPrefix(), spec.EffectiveEnvPrefix())
	fmt.Fprintf(&buf, "- **域名白名单**：`%s`。\n\n", strings.Join(spec.AllowedDomains, "`, `"))
	fmt.Fprintf(&buf, "## 低频与写入兜底\n\n")
	fmt.Fprintf(&buf, "%s\n", fallback)
	for _, note := range d.ExtraNotes {
		fmt.Fprintf(&buf, "\n- %s\n", note)
	}
	return buf.String()
}

// RenderZHPlatformTable renders the README.md capability matrix dynamically for all built-in platforms.
func RenderZHPlatformTable(specs []specpkg.Spec) string {
	type col struct {
		Header   string
		Login    string
		PostID   string
		Notice   string
		Metrics  string
		Publish  string
		Delete   string
		Receipt  string
		Inspect  string
		Profile  string
		Search   string
		Interact string
		Smart    string
		CDP      string
	}
	cols := []col{
		{
			Header: "小红书", Inspect: "✅", Login: "✅ 会话内扫码", Profile: "✅（笔记/收藏/赞）",
			PostID: "✅", Search: "✅（含筛选面板）", Interact: "✅", Notice: "✅（`unread` / `list`）",
			Metrics: "✅（7/30 天 + 单篇）", Publish: "✅ 图文 / 视频", Delete: "✅", Receipt: "✅ 查回执",
			Smart: "✅", CDP: "需 `AI_SOCIAL_CDP=1`",
		},
		{
			Header: "抖音", Inspect: "✅", Login: "✅ 会话内扫码", Profile: "✅",
			PostID: "✅", Search: "⚠️ 仅本人当前页", Interact: "`social_browser`", Notice: "⚠️ 首页红点",
			Metrics: "✅ 单篇指标", Publish: "✅ 视频（公开/私密）", Delete: "✅", Receipt: "✅ 查回执 + `verify`",
			Smart: "✅", CDP: "需 `AI_SOCIAL_CDP=1`",
		},
		{
			Header: "微信视频号", Inspect: "✅", Login: "✅ 会话内扫码", Profile: "✅",
			PostID: "✅", Search: "⚠️ 仅本人当前页", Interact: "`social_browser`", Notice: "⚠️ 首页红点",
			Metrics: "✅ 单篇指标", Publish: "✅ 视频（公开）", Delete: "✅", Receipt: "✅ 查回执 + `verify`",
			Smart: "✅", CDP: "需 `AI_SOCIAL_CDP=1`",
		},
	}
	for _, s := range specs {
		name := s.DisplayName
		if name == "" {
			name = s.Platform
		}
		d := s.Docs
		if d == nil {
			d = &specpkg.DocsMeta{}
		}
		login := d.LoginSummary
		if login == "" {
			if s.QRSelector != "" {
				login = "✅ 会话内扫码"
			} else {
				login = "`social_browser` 窗口登录"
			}
		}
		postID := d.PostIDLabel
		if postID == "" {
			postID = "✅"
		}
		notice := d.NoticeSummary
		if notice == "" {
			if s.Notice != nil {
				notice = "⚠️ 未读标"
			} else {
				notice = "`social_browser`"
			}
		}
		metrics := d.MetricsSummary
		if metrics == "" {
			if s.HasMetrics() {
				metrics = "✅ 单篇指标"
			} else {
				metrics = "—"
			}
		}
		cols = append(cols, col{
			Header: name, Inspect: "✅", Login: login, Profile: "✅",
			PostID: postID, Search: "⚠️ 仅本人当前页", Interact: "`social_browser`", Notice: notice,
			Metrics: metrics, Publish: "`social_browser`", Delete: "`social_browser`", Receipt: "—",
			Smart: "✅", CDP: "需 `AI_SOCIAL_CDP=1`",
		})
	}
	// Final column: Stage-1 / Hot-solidified extra platforms
	cols = append(cols, col{
		Header: "新平台（热固化 / 探索态）", Inspect: "✅", Login: "`social_browser` 登录", Profile: "✅（热固化）",
		PostID: "✅（热固化）", Search: "⚠️ 热固化 / `social_browser`", Interact: "`social_browser`", Notice: "⚠️ 热固化 / `social_browser`",
		Metrics: "✅（热固化）", Publish: "`social_browser`", Delete: "`social_browser`", Receipt: "—",
		Smart: "✅", CDP: "需 `AI_SOCIAL_CDP=1`",
	})

	row := func(label, tool string, pick func(col) string) string {
		var b strings.Builder
		b.WriteString("| ")
		b.WriteString(label)
		for _, c := range cols {
			b.WriteString(" | ")
			b.WriteString(pick(c))
		}
		b.WriteString(" | ")
		b.WriteString(tool)
		b.WriteString(" |\n")
		return b.String()
	}

	var out strings.Builder
	out.WriteString("| 能力")
	for _, c := range cols {
		out.WriteString(" | " + c.Header)
	}
	out.WriteString(" | 工具入口 |\n|---")
	for range cols {
		out.WriteString("|:---:")
	}
	out.WriteString("|---|\n")
	out.WriteString(row("渠道 / 账号 / 能力核验", "`social_inspect`", func(c col) string { return c.Inspect }))
	out.WriteString(row("登录方式", "`social_account(qr / status)`", func(c col) string { return c.Login }))
	out.WriteString(row("账号主页与作品概览", "`social_account(me)`", func(c col) string { return c.Profile }))
	out.WriteString(row("作品列表与详情（支持 `brief`）", "`social_posts(list / detail)`", func(c col) string { return c.PostID }))
	out.WriteString(row("搜索", "`social_search`", func(c col) string { return c.Search }))
	out.WriteString(row("点赞 / 收藏 / 评论 / 回复", "`social_interact`", func(c col) string { return c.Interact }))
	out.WriteString(row("未读与通知", "`social_notifications`", func(c col) string { return c.Notice }))
	out.WriteString(row("创作者 / 单篇数据分析", "`social_analytics`", func(c col) string { return c.Metrics }))
	out.WriteString(row("授权发布", "`social_publish`", func(c col) string { return c.Publish }))
	out.WriteString(row("单条安全删除（重载复核）", "`social_posts(delete)`", func(c col) string { return c.Delete }))
	out.WriteString(row("回执查询 / 事后只读复核", "`social_task`", func(c col) string { return c.Receipt }))
	out.WriteString(row("内置极简智能层（开箱零依赖）", "`social_browser`", func(c col) string { return c.Smart }))
	out.WriteString(row("外部 CDP 借出（开发者按需）", "`social_account(cdp / release)`", func(c col) string { return c.CDP }))
	return strings.TrimRight(out.String(), "\n")
}

// RenderZHNavLinks renders the top navigation platform links for README.md.
func RenderZHNavLinks(specs []specpkg.Spec) string {
	links := []string{
		"[小红书](docs/xiaohongshu.md)",
		"[抖音](docs/douyin.md)",
		"[微信视频号](docs/wechat_channels.md)",
	}
	for _, s := range specs {
		name := s.DisplayName
		if name == "" {
			name = s.Platform
		}
		links = append(links, fmt.Sprintf("[%s](docs/%s.md)", name, s.Platform))
	}
	return strings.Join(links, " · ")
}

// RenderZHDocsLinks renders the comma-separated platform doc links for README.md.
func RenderZHDocsLinks(specs []specpkg.Spec) string {
	links := []string{
		"[小红书](docs/xiaohongshu.md)",
		"[抖音](docs/douyin.md)",
		"[微信视频号](docs/wechat_channels.md)",
	}
	for _, s := range specs {
		name := s.DisplayName
		if name == "" {
			name = s.Platform
		}
		links = append(links, fmt.Sprintf("[%s](docs/%s.md)", name, s.Platform))
	}
	return strings.Join(links, "、")
}

// RenderZHNameList renders the dot-separated platform names for README.md.
func RenderZHNameList(specs []specpkg.Spec) string {
	names := []string{"小红书", "抖音", "微信视频号"}
	for _, s := range specs {
		name := s.DisplayName
		if name == "" {
			name = s.Platform
		}
		names = append(names, name)
	}
	return strings.Join(names, " · ")
}

// RenderENNameList renders the dot-separated English platform names for README_EN.md.
func RenderENNameList(specs []specpkg.Spec) string {
	names := []string{"Xiaohongshu (RedNote)", "Douyin", "WeChat Channels"}
	for _, s := range specs {
		name := s.DisplayNameEN
		if name == "" {
			name = s.DisplayName
		}
		if name == "" {
			name = s.Platform
		}
		names = append(names, name)
	}
	return strings.Join(names, " · ")
}

// ReplaceBetweenMarkers replaces content between start and end HTML comment markers.
func ReplaceBetweenMarkers(content, startMarker, endMarker, replacement string) (string, bool) {
	sIdx := strings.Index(content, startMarker)
	if sIdx < 0 {
		return content, false
	}
	afterStart := sIdx + len(startMarker)
	eIdx := strings.Index(content[afterStart:], endMarker)
	if eIdx < 0 {
		return content, false
	}
	eIdx += afterStart
	isBlock := strings.Contains(replacement, "\n")
	if isBlock {
		return content[:afterStart] + "\n" + replacement + "\n" + content[eIdx:], true
	}
	return content[:afterStart] + replacement + content[eIdx:], true
}

var (
	versionBadgeRE = regexp.MustCompile(`version-v[0-9]+\.[0-9]+\.[0-9]+-`)
	versionZHRE    = regexp.MustCompile(`当前正式版 \*\*v[0-9]+\.[0-9]+\.[0-9]+\*\*`)
	actionsVerRE   = regexp.MustCompile(`const Version = "[0-9]+\.[0-9]+\.[0-9]+"`)
)

// SyncRepoDocs deterministically regenerates platform tables, docs/<platform>.md,
// and version strings across the repository in milliseconds (zero LLM tokens).
func SyncRepoDocs(repoRoot string, specs []specpkg.Spec, newVersion string, onlyDocPlatform string) error {
	for _, s := range specs {
		if onlyDocPlatform != "" && s.Platform != onlyDocPlatform {
			continue
		}
		docPath := filepath.Join(repoRoot, "docs", s.Platform+".md")
		if err := os.WriteFile(docPath, []byte(RenderSiteDoc(s)), 0644); err != nil {
			return err
		}
	}

	// Update README.md
	readmePath := filepath.Join(repoRoot, "README.md")
	if raw, err := os.ReadFile(readmePath); err == nil {
		txt := string(raw)
		txt, _ = ReplaceBetweenMarkers(txt, markerListZHStart, markerListZHEnd, RenderZHNameList(specs))
		txt, _ = ReplaceBetweenMarkers(txt, markerNavStart, markerNavEnd, RenderZHNavLinks(specs))
		txt, _ = ReplaceBetweenMarkers(txt, markerTableStart, markerTableEnd, RenderZHPlatformTable(specs))
		txt, _ = ReplaceBetweenMarkers(txt, markerDocsStart, markerDocsEnd, RenderZHDocsLinks(specs))
		if newVersion != "" {
			txt = versionBadgeRE.ReplaceAllString(txt, "version-v"+newVersion+"-")
			txt = versionZHRE.ReplaceAllString(txt, "当前正式版 **v"+newVersion+"**")
		}
		if err := os.WriteFile(readmePath, []byte(txt), 0644); err != nil {
			return err
		}
	}

	// Update README_EN.md
	readmeENPath := filepath.Join(repoRoot, "README_EN.md")
	if raw, err := os.ReadFile(readmeENPath); err == nil {
		txt := string(raw)
		txt, _ = ReplaceBetweenMarkers(txt, markerListENStart, markerListENEnd, RenderENNameList(specs))
		if newVersion != "" {
			txt = versionBadgeRE.ReplaceAllString(txt, "version-v"+newVersion+"-")
		}
		if err := os.WriteFile(readmeENPath, []byte(txt), 0644); err != nil {
			return err
		}
	}

	// Update internal/social/actions.go Version if requested
	if newVersion != "" {
		actPath := filepath.Join(repoRoot, "internal", "social", "actions.go")
		if raw, err := os.ReadFile(actPath); err == nil {
			updated := actionsVerRE.ReplaceAllString(string(raw), fmt.Sprintf(`const Version = %q`, newVersion))
			if err := os.WriteFile(actPath, []byte(updated), 0644); err != nil {
				return err
			}
		}
	}
	return nil
}

// AppendOperationLog prepends a sanitized verification entry to docs/operations.md.
func AppendOperationLog(repoRoot, heading, summary, verifyLine string) error {
	opsPath := filepath.Join(repoRoot, "docs", "operations.md")
	raw, err := os.ReadFile(opsPath)
	if err != nil {
		return err
	}
	const tmplSrc = "\n## {{.Heading}}\n\n- **改动**：{{.Summary}}\n- **验证**：{{.Verify}}\n"
	t := template.Must(template.New("ops").Parse(tmplSrc))
	var entry bytes.Buffer
	_ = t.Execute(&entry, map[string]string{
		"Heading": heading,
		"Summary": summary,
		"Verify":  verifyLine,
	})
	txt := string(raw)
	// Insert right after the first H1 header line.
	idx := strings.Index(txt, "\n")
	if idx < 0 {
		txt += entry.String()
	} else {
		txt = txt[:idx+1] + entry.String() + txt[idx+1:]
	}
	return os.WriteFile(opsPath, []byte(txt), 0644)
}
