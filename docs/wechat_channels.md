# 微信视频号

## 五工具模式

用 `social_inspect(platform="wechat_channels", live=true)` 核对本人账号。按需用 `social_inspect(platform="wechat_channels", action="post.own.list")` 查看参数。

查询本人作品示例为 `social_run(platform="wechat_channels", action="post.own.list", args={"limit": 3})`。

本平台支持 `account.profile`、`post.own.list`、`post.own.search`、`post.detail`、`post.stats`、`notification.unread`、`post.publish`。

[登录与会话管理](configuration.md) · [模式切换](../README.md#五个工具如何分工)

> 下文中的 `social_account`、`social_posts` 等专用工具属于默认兼容模式。五工具模式遇到未迁移的写入时，请停止操作，勿改用浏览器提交。

## 运行

创作者中心：[视频号助手](https://channels.weixin.qq.com/platform)。使用独立 Rod 会话（`<data_dir>/wechat_channels-profile`），底层复用 `internal/creator` 创作者后台辅助函数。

`AI_SOCIAL_CHANNELS_MODE` 未设置或设为 `rod` 时默认开启只读，设为 `off` 禁用，其他值启动报错；写入还需 `AI_SOCIAL_CHANNELS_WRITES=1` 和当次授权，修改后重启 MCP。未登录时闲置 20 分钟、其他情况闲置 5 分钟关闭浏览器并保留会话。

## 登录与只读

1. 用 `social_inspect` 传 `platform=wechat_channels`，核验 `source`、`data.logged_in`、`data.writes_enabled` 和 `capabilities`。
2. 未登录时用 `social_account(platform="wechat_channels", action="qr")`，直接在当前会话展示二维码图片（后台保留登录页，不弹浏览器）。本机同时运行微信桌面端时，登录框可能默认展示「微信快捷登录」；`action=qr` 仅会自动点击官方的「切换为二维码」按钮（`button.js_switchToNormal`），绝不代点快捷登录。扫码确认后再调 `action=status`，避免提前刷新导致旧码失效；不要记录或转发二维码与 Cookie。
3. 核对 `data.handle`（视频号 ID）。`account` 由平台和页面展示的唯一账号标识派生，改号后需重新核验；无法确认唯一标识时停止。
4. 用已核验的 `account` 调用只读工具：
   - `social_account`：`release`、`status`、`qr`、`me`（`cdp` 默认关闭，需 `AI_SOCIAL_CDP=1`）。
   - `social_browser`：内置智能层 `open`/`snapshot`/`screenshot`/`act`/`wait`/`close`。
   - `social_posts`：`list`（仅当前管理页，默认 5 条，最多 50）、`detail`（返回标题和发布时间，有明确标签时附可见范围）、`delete`★。
   - `social_search`：仅搜本人当前页标题，不接受筛选项。
   - `social_analytics`：`note` 读取单篇指标原值，横杠不代表零。
   - `social_notifications`：`unread` 返回 `has_indicator`，表示首页有无红点，不代表未读条数。

缺少平台 ID 时以账号、标题和发布时间生成 `local_` 引用，可用于读取和删除；改标题后需重查。

## 删除本人作品

[删除参数与回执](configuration.md#删除本人作品)。视频号助手管理页运行在 `wujie-app` 微前端内，作品行操作栏（`.opr`）默认透明隐藏，悬停在已核对的作品行后显示含文字标签的 `.opr-item-wrap` 操作项（点击内部 `.opr-item` 触发确认弹窗）。仅识别作品行内唯一匹配的删除控件；无标签图标、独立菜单、遮挡或无法确认目标时在 `delete_preflight` 停止。确认删除后，驱动在成功提示或弹窗关闭且列表目标消失后再整页重载复核。

## 发布与复核

发布默认禁用，开启 `AI_SOCIAL_CHANNELS_WRITES=1` 后仍须单次明确授权。用 `social_publish` 传 `platform=wechat_channels`、`account`、`title`、可选 `content`、`<data_dir>/media` 下普通 MP4 绝对路径 `video`、`visibility`（仅接受「公开可见」；网页无发布前私密选项，不接受私密请求）、唯一 `key` 和 `confirm=true`。不支持话题参数、声明、定时或其他选项。

提交前要求不显示位置、不定时。发布后核对账号、管理页新增作品、唯一标题和发布时间。`verified` 仅确认作品存在，`unknown` 禁止重发。用 `social_task` 查 `task_id`，需要复核时加 `verify`（传原 `video` 绝对路径、`title`、`content`、`visibility` 和 `detail` 返回的 `published`）。复核只读平台，匹配原任务指纹后追加本地复核结果，新任务仅核对发起后 25 分钟内发表的作品。

## 编辑与其他低频操作

排查页面改版、编辑已发布作品或其他低频后台操作时，直接使用内置 `social_browser`（`open`/`snapshot`/`screenshot`/`act`/`wait`/`close`）复用登录态处理；涉及平台写入前仍须先获当次明确授权，用完调用 `close` 或 `release`（如需外接 DevTools 深度调试可设 `AI_SOCIAL_CDP=1`）。详见[验收记录](operations.md)。
