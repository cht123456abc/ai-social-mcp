# YouTube

## 运行

网页端：[YouTube Studio](https://studio.youtube.com/)（兼容 `accounts.google.com` 跨域登录跳转）。使用独立 Rod 会话（`<data_dir>/youtube-profile`），底层复用 `internal/creator` 通用驱动引擎（动态 `/channel/{handle}/videos/upload` 路由 + 无二维码登录能力声明）。

`AI_SOCIAL_YOUTUBE_MODE` 未设置或设为 `rod` 时默认开启只读，设为 `off` 禁用，其他值启动报错；修改后重启 MCP。未登录时闲置 20 分钟、其他情况闲置 5 分钟关闭浏览器并保留会话。支持通过 `AI_SOCIAL_YOUTUBE_PROFILES` 挂载多账号（如 `youtube:work`），也支持 `AI_SOCIAL_YOUTUBE_CDP_URL` 附着本地回环 Chrome。

## 登录与只读

1. 用 `social_inspect` 传 `platform=youtube`，核验 `source`（`youtube-rod`）、`data.logged_in`、`data.writes_enabled` 和 `capabilities`。
2. **登录方式**：YouTube 不提供网页扫码登录，`social_account(platform="youtube", action="qr")` 明确返回 `unsupported`。未登录时调用 `social_browser(platform="youtube", action="open", url="https://studio.youtube.com/", headed=true)` 在独立隔离窗口完成 Google 账号/二次验证登录，完成后调用 `social_browser(platform="youtube", action="close")` 并用 `social_account(platform="youtube", action="status")` 复核；也可通过 `AI_SOCIAL_YOUTUBE_CDP_URL` 附着已登录的本地 Chrome。遇 `/v3/signin/challenge`、`/sorry` 或人机验证时返回 `verification` 并暂停操作，不绕过任何平台验证。
3. 核对 `data.handle`（YouTube 频道 ID，形如 `UC...`）与展示用 `data.nickname`（频道名称）。`account` 由平台和唯一频道 ID 派生，不以昵称推导；切换频道或改号后需重新核验，无法确认唯一标识时停止。
4. 用已核验的 `account` 调用只读与会话工具：
   - `social_account`：`release`、`status`、`me`（`qr` 返回 `unsupported`；`cdp` 默认关闭，需 `AI_SOCIAL_CDP=1`）。
   - `social_browser`：内置智能层 `open`/`snapshot`/`screenshot`/`act`/`wait`/`close`（域名白名单限定 `youtube.com`/`youtu.be`/`accounts.google.com`）。
   - `social_posts`：`list`（动态访问创作者后台 `/channel/<UC...>/videos/upload`，返回视频 ID 与标题，重复行自动去重；默认 5 条，最多 50）、`detail`（返回标题、发布日期、可见范围与草稿/定时等状态）。
   - `social_search`：仅搜本人当前内容管理页可见视频标题，不接受筛选项。
   - `social_analytics`：`note` 读取单条视频指标原值（`views`、`comments`，表格展示时附带 `likes`；草稿或占位符 `—` 自动跳过）。
   - `social_notifications`：`unread` 返回 `has_indicator`，表示 Studio 顶栏通知入口（`ytcp-inbox-trigger`）有无未读标记，不代表未读条数。

## 上传、编辑、删除与低频操作（内置 `social_browser` 智能层）

YouTube 视频上传、Shorts/直播/帖子管理、编辑元数据、回复评论与删视频均涉及多步骤创作者向导与风控校验；当前确定层仅固化高频只读路径，`social_publish`、`social_interact` 与 `social_posts(action="delete")` 明确返回 `unsupported`，不会误触页面控件。

如需上传视频、编辑标题简介、管理 Shorts 或删稿，直接使用 `social_browser`（`open`/`snapshot`/`screenshot`/`act`/`wait`/`close`）在独立标签页复用登录态处理（零外部依赖）；涉及平台写入前仍须先获当次明确授权，`upload` 必传 `confirm=true` 且限 `<data_dir>/media`，用完调用 `close` 或 `release`。如需外接 DevTools 深度调试，设置 `AI_SOCIAL_CDP=1` 开启 `action=cdp`。详见[验收记录](operations.md)。
