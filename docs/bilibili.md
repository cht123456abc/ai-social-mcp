# B站

## 五工具模式

用 `social_inspect(platform="bilibili", live=true)` 核对本人账号。按需用 `social_inspect(platform="bilibili", action="post.own.list")` 查看参数。

查询本人作品示例为 `social_run(platform="bilibili", action="post.own.list", args={"limit": 3})`。

本平台支持 `account.profile`、`post.own.list`、`post.own.search`、`post.detail`、`post.stats`、`notification.unread`。

[登录与会话管理](configuration.md) · [模式切换](../README.md#五个工具如何分工)

> 下文中的 `social_account`、`social_posts` 等专用工具属于默认兼容模式。五工具模式遇到未迁移的写入时，请停止操作，勿改用浏览器提交。

## 运行

创作者中心：[member.bilibili.com](https://member.bilibili.com/platform/home)（登录页跨域跳转至 `passport.bilibili.com/login`）。使用独立 Rod 会话（`<data_dir>/bilibili-profile`），底层复用 `internal/creator` 创作者后台辅助函数。

`AI_SOCIAL_BILIBILI_MODE` 未设置或设为 `rod` 时默认开启只读，设为 `off` 禁用，其他值启动报错；修改后重启 MCP。未登录时闲置 20 分钟、其他情况闲置 5 分钟关闭浏览器并保留会话。

## 登录与只读

1. 用 `social_inspect` 传 `platform=bilibili`，核验 `source`（`bilibili-rod`）、`data.logged_in`、`data.writes_enabled` 和 `capabilities`。
2. 未登录时用 `social_account(platform="bilibili", action="qr")`，直接在当前会话展示 `passport.bilibili.com` 返回的二维码图片（后台保留登录页，不弹浏览器）。扫码确认后再调 `action=status`，避免提前刷新导致旧码失效；过期重取，不要记录或转发二维码与 Cookie。
3. 核对 `data.handle`（B站数字 UID / `mid`）与展示用 `data.nickname`。`account` 由平台和唯一 UID 派生，不以昵称推导；改号后需重新核验，无法确认唯一标识时停止。
4. 用已核验的 `account` 调用只读与会话工具：
   - `social_account`：`release`、`status`、`qr`、`me`（`cdp` 默认关闭，需 `AI_SOCIAL_CDP=1`）。
   - `social_browser`：内置智能层 `open`/`snapshot`/`screenshot`/`act`/`wait`/`close`。
   - `social_posts`：`list`（当前视频管理页，返回 BV 号与标题，默认 5 条，最多 50）、`detail`（返回标题、发布时间、可见范围与状态）。
   - `social_search`：仅搜本人当前页标题，不接受筛选项。
   - `social_analytics`：`note` 读取单篇视频 7 项指标原值（播放、点赞、弹幕、评论、硬币、收藏、分享）。
   - `social_notifications`：`unread` 返回 `has_indicator`，表示创作中心顶栏消息入口有无未读标记，不代表未读条数。

## 发布、删除与低频操作（内置 `social_browser` 智能层）

B站视频投稿涉及分区、类型与标签必填项，稿件删除位于「更多」菜单且可能触发账号二次验证；当前确定层仅固化高频只读与扫码登录路径，`social_publish` 与 `social_posts(action="delete")` 明确返回 `unsupported`，不会误触页面控件。

如需投稿、编辑已发布稿件、删除稿件或排查页面改版，直接使用 `social_browser`（`open`/`snapshot`/`screenshot`/`act`/`wait`/`close`）在独立标签页复用登录态处理（零外部依赖）；涉及平台写入前仍须先获当次明确授权，`upload` 必传 `confirm=true` 且限 `<data_dir>/media`，用完调用 `close` 或 `release`。如需外接 DevTools 深度调试，设置 `AI_SOCIAL_CDP=1` 开启 `action=cdp`。详见[验收记录](operations.md)。
