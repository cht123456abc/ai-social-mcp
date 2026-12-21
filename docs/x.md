# X (Twitter)

## 五工具模式

用 `social_inspect(platform="x", live=true)` 核对本人账号。按需用 `social_inspect(platform="x", action="post.own.list")` 查看参数。

查询本人作品示例为 `social_run(platform="x", action="post.own.list", args={"limit": 3})`。

本平台支持 `account.profile`、`post.own.list`、`post.own.search`、`post.detail`、`post.stats`、`notification.unread`。

[登录与会话管理](configuration.md) · [模式切换](../README.md#五个工具如何分工)

> 下文中的 `social_account`、`social_posts` 等专用工具属于默认兼容模式。五工具模式遇到未迁移的写入时，请停止操作，勿改用浏览器提交。

## 运行

网页端：[x.com](https://x.com/home)（兼容 `twitter.com` 跳转）。使用独立 Rod 会话（`<data_dir>/x-profile`），底层复用 `internal/creator` 共享辅助函数（动态 `/{handle}` 主页路由 + 无二维码登录能力声明）。

`AI_SOCIAL_X_MODE` 未设置或设为 `rod` 时默认开启只读，设为 `off` 禁用，其他值启动报错；修改后重启 MCP。未登录时闲置 20 分钟、其他情况闲置 5 分钟关闭浏览器并保留会话。支持通过 `AI_SOCIAL_X_PROFILES` 挂载多账号（如 `x:work`），也支持 `AI_SOCIAL_X_CDP_URL` 附着本地回环 Chrome。

## 登录与只读

1. 用 `social_inspect` 传 `platform=x`，核验 `source`（`x-rod`）、`data.logged_in`、`data.writes_enabled` 和 `capabilities`。
2. **登录方式**：X 不提供网页扫码登录，`social_account(platform="x", action="qr")` 明确返回 `unsupported`。未登录时调用 `social_browser(platform="x", action="open", url="https://x.com/i/flow/login", headed=true)` 在独立隔离窗口完成账号/密码/二次验证登录，完成后调用 `social_browser(platform="x", action="close")` 并用 `social_account(platform="x", action="status")` 复核；也可通过 `AI_SOCIAL_X_CDP_URL` 附着已登录的本地 Chrome。遇 `/account/access` 或人机验证时返回 `verification` 并暂停操作，不绕过任何平台验证。
3. 核对 `data.handle`（X `@handle`，不含 `@`）与展示用 `data.nickname`。`account` 由平台和唯一句柄派生，不以昵称推导；改号后需重新核验，无法确认唯一标识时停止。
4. 用已核验的 `account` 调用只读与会话工具：
   - `social_account`：`release`、`status`、`me`（`qr` 返回 `unsupported`；`cdp` 默认关闭，需 `AI_SOCIAL_CDP=1`）。
   - `social_browser`：内置智能层 `open`/`snapshot`/`screenshot`/`act`/`wait`/`close`（域名白名单限定 `x.com`/`twitter.com`/`twimg.com`/`t.co`）。
   - `social_posts`：`list`（动态访问个人主页 `/<handle>`，返回帖子状态 ID 与正文摘要，纯图/视频帖自动补 `[Photo]`/`[Video]`，置顶重复帖自动去重，推广卡片自动跳过；默认 5 条，最多 50）、`detail`（返回正文摘要、UTC ISO8601 发布时间与可见范围）。
   - `social_search`：仅搜本人当前主页可见帖子正文，不接受筛选项。
   - `social_analytics`：`note` 读取单条帖子指标原值（`replies`、`reposts`、`likes`，有展示时附带 `views`、`bookmarks`）。
   - `social_notifications`：`unread` 返回 `has_indicator`，表示左侧导航通知入口有无未读标记，不代表未读条数。

## 发帖、互动、删除与低频操作（内置 `social_browser` 智能层）

X 发帖、转发、点赞、回复、删帖以及全局搜索均高度敏感于风控与页面结构；当前确定层仅固化高频只读路径，`social_publish`、`social_interact` 与 `social_posts(action="delete")` 明确返回 `unsupported`，不会误触页面控件。

如需发帖、回复、删帖、浏览主页时间线或全站搜索，直接使用 `social_browser`（`open`/`snapshot`/`screenshot`/`act`/`wait`/`close`）在独立标签页复用登录态处理（零外部依赖）；涉及平台写入前仍须先获当次明确授权，`upload` 必传 `confirm=true` 且限 `<data_dir>/media`，用完调用 `close` 或 `release`。如需外接 DevTools 深度调试，设置 `AI_SOCIAL_CDP=1` 开启 `action=cdp`。详见[验收记录](operations.md)。
