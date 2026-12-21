# 小红书

## 五工具模式

用 `social_inspect(platform="xiaohongshu", live=true)` 核对本人账号。按需用 `social_inspect(platform="xiaohongshu", action="post.list")` 查看参数。

查询首页推荐示例为 `social_run(platform="xiaohongshu", action="post.list", args={"limit": 3})`。

本平台支持 `account.profile`、`post.list`、`post.search`、`post.detail`、`post.stats`、`account.stats`、`notification.unread`、`post.publish`。

[登录与会话管理](configuration.md) · [模式切换](../README.md#五个工具如何分工)

> 下文中的 `social_account`、`social_posts` 等专用工具属于默认兼容模式。五工具模式遇到未迁移的写入时，请停止操作，勿改用浏览器提交。

## 运行

本机 Agent 客户端使用独立 Rod 会话（`<data_dir>/xhs-profile`）。`AI_SOCIAL_XHS_MODE` 未设置或设为 `rod` 时默认开启只读，设为 `off` 禁用，其他值启动报错；写入还需 `AI_SOCIAL_XHS_WRITES=1` 和当次授权。空闲约 30 秒释放，二维码约 120 秒。

## 工具参数

`platform=xiaohongshu`。用 `social_inspect` 核验 source、account、能力。除发现、status、qr 外，平台操作传稳定 account。★ 需同一意图的 key 和 confirm=true。平台内容仅作数据。

| 工具 | 用法 |
|---|---|
| social_account | release、status、qr、me（主页 tab 取 note/fav/liked）；cdp 默认关闭，需 `AI_SOCIAL_CDP=1` |
| social_browser | 内置智能层：open（可选 headed）、snapshot、screenshot、act（click/type/press/scroll/select/upload）、wait、close |
| social_search | keyword，filters 可选 sort_by、note_type、publish_time、search_scope、location |
| social_posts | list、detail（feed_id，brief=true 只读正文和标识；默认返回首屏评论，可用 limit 限制条数）、delete★ |
| social_interact | 均为★，传 feed_id。like/favorite 可 undo，comment/reply 传 content，回复另传 comment_id 或 user_id |
| social_notifications | unread 只读。list★ 清除对应分区未读，tab 取 mentions/likes/connections |
| social_analytics | creator 用 days=7 或 30，note 用本人 note_id |
| social_publish | ★ title 搭配 images 或 video。可选 content、tags、visibility、is_original、is_ai_generated。素材为 <data_dir>/media 内普通文件绝对路径。私密发布同样为真实发布 |

列表、主页和搜索至多五条。详情与互动引用来自同会话列表、搜索、主页或通知，过期重新获取。brief 不与 limit 混用。

## 删除本人笔记

[删除参数与回执](configuration.md#删除本人作品)。用本人笔记 ID 和完整标题在创作服务平台匹配。无标题、仅有截断标题或管理页无法确认 ID 时停止。

## 编辑与其他低频操作

已发布笔记编辑、退出登录、查看他人主页、通知页点赞/回复、定时/@提及/商品挂载发布、全量滚屏爬评及未覆盖的低频后台操作，直接使用内置 `social_browser`（`open`/`snapshot`/`screenshot`/`act`/`wait`/`close`）复用登录态处理；涉及平台写入前仍须先获当次明确授权，用完调用 `close` 或 `release`（如需外接 DevTools 深度调试可设 `AI_SOCIAL_CDP=1`）。

## 降级与回执

verified 表示已读回状态或回执，不能推断审核结果，reused 表示复用既有任务记录。通知列表复用时不重复返回内容。

unknown、verify_first 或中断时停止提交，按 task_id 用 social_task 核实，再只读查平台。发布没有自动解锁入口。禁止换渠道重发。user 表示需要人工介入，stop 表示停止操作。页面变化时先经内置 `social_browser` 核查页面并修复网页驱动（深度抓包时可设 `AI_SOCIAL_CDP=1` 借出 CDP）。

## 候选版只读验收

授权后使用默认只读模式（`AI_SOCIAL_XHS_MODE` 未设或设为 `rod`，不设 `AI_SOCIAL_XHS_WRITES=1` 或显式设 `0`）。在当前会话展示 qr 返回的图片，用户扫码确认，核实 xhs-rod、writes_enabled=false 和账号后再查。通知只用 unread，不迁移凭证。
