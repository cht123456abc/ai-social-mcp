# Reddit

## 运行

网页端：[reddit.com](https://www.reddit.com/)（兼容 `old.reddit.com` 与 `accounts.google.com` 登录流程）。使用独立 Rod 会话（`<data_dir>/reddit-profile`），底层复用 `internal/creator` 通用驱动引擎（动态 `/user/{handle}/submitted/` 路由 + 无二维码登录能力声明）。

`AI_SOCIAL_REDDIT_MODE` 未设置或设为 `rod` 时默认开启只读，设为 `off` 禁用，其他值启动报错；修改后重启 MCP。未登录时闲置 20 分钟、其他情况闲置 5 分钟关闭浏览器并保留会话。支持通过 `AI_SOCIAL_REDDIT_PROFILES` 挂载多账号（如 `reddit:work`），也支持 `AI_SOCIAL_REDDIT_CDP_URL` 附着本地回环 Chrome。

## 登录与只读

1. 用 `social_inspect` 传 `platform=reddit`，核验 `source`（`reddit-rod`）、`data.logged_in`、`data.writes_enabled` 和 `capabilities`。
2. **登录方式**：Reddit 不提供网页扫码登录，`social_account(platform="reddit", action="qr")` 明确返回 `unsupported`。未登录时调用 `social_browser(platform="reddit", action="open", url="https://www.reddit.com/login/", headed=true)` 在独立隔离窗口完成账号/Google/二次验证登录，完成后调用 `social_browser(platform="reddit", action="close")` 并用 `social_account(platform="reddit", action="status")` 复核；也可通过 `AI_SOCIAL_REDDIT_CDP_URL` 附着已登录的本地 Chrome。遇 `/challenge`、`/verify`、可见验证码或网络风控拦截页时返回 `verification` 并暂停操作，不绕过任何平台验证（页面内常规不可见 `reCAPTCHA` 不会误判）。
3. 核对 `data.handle`（Reddit 不可变用户名，不含 `u/`）与展示用 `data.nickname`（`u/<handle>`）。`account` 由平台和唯一用户名派生，不以昵称推导；改号后需重新核验，无法确认唯一标识时停止。
4. 用已核验的 `account` 调用只读与会话工具：
   - `social_account`：`release`、`status`、`me`（`qr` 返回 `unsupported`；`cdp` 默认关闭，需 `AI_SOCIAL_CDP=1`）。
   - `social_browser`：内置智能层 `open`/`snapshot`/`screenshot`/`act`/`wait`/`close`（域名白名单限定 `reddit.com`/`redd.it`/`redditmedia.com`/`redditstatic.com`/`accounts.google.com`）。
   - `social_posts`：`list`（动态访问个人发帖页 `/user/<handle>/submitted/`，解析 `shreddit-post` 组件并返回帖子 fullname ID 如 `t3_...` 与标题，重复项与推广帖自动跳过；默认 5 条，最多 50）、`detail`（返回标题、UTC ISO8601 发布时间、可见范围与已锁定/已归档/已移除等状态）。
   - `social_search`：仅搜本人当前发帖页可见帖子标题，不接受筛选项。
   - `social_analytics`：`note` 读取单条帖子指标原值（`score`、`comments`，可用时附带 `upvote_ratio` 与大于 0 的 `awards`）。
   - `social_notifications`：`unread` 返回 `has_indicator`，表示顶栏收件箱入口（`#notifications-inbox-button` / `dynamic-badge[data-id="notification-count-element"]`）有无未读标记，不代表未读条数。

## 发帖、评论、投票、删除与低频操作（内置 `social_browser` 智能层）

Reddit 发帖（含选择子版块、Flair 与规则确认）、评论、投票、删帖以及全站/子版块搜索均高度依赖社区规则与反垃圾风控；当前确定层仅固化高频只读路径，`social_publish`、`social_interact` 与 `social_posts(action="delete")` 明确返回 `unsupported`，不会误触页面控件。

如需发帖、回复评论、投票、删帖或浏览指定 Subreddit，直接使用 `social_browser`（`open`/`snapshot`/`screenshot`/`act`/`wait`/`close`）在独立标签页复用登录态处理（零外部依赖）；涉及平台写入前仍须先获当次明确授权，`upload` 必传 `confirm=true` 且限 `<data_dir>/media`，用完调用 `close` 或 `release`。如需外接 DevTools 深度调试，设置 `AI_SOCIAL_CDP=1` 开启 `action=cdp`。详见[验收记录](operations.md)。
