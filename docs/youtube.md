# YouTube Studio 只读查询

## 五工具模式

用 `social_inspect(platform="youtube", live=true)` 核对本人账号。按需用 `social_inspect(platform="youtube", action="post.own.list")` 查看参数。

查询本人作品示例为 `social_run(platform="youtube", action="post.own.list", args={"limit": 3})`。

本平台支持 `account.profile`、`post.own.list`、`post.own.search`、`post.detail`、`post.stats`、`account.stats`。

[登录与会话管理](configuration.md) · [模式切换](../README.md#五个工具如何分工)

> 下文中的 `social_account`、`social_posts` 等专用工具属于默认兼容模式。五工具模式遇到未迁移的写入时，请停止操作，勿改用浏览器提交。

兼容模式首次调用 `social_inspect(platform="youtube")`，核对频道名和频道 ID，后续复用返回的 `account`。切换频道后重新核验。副账号可用 `youtube:work` 等独立配置。首次使用时核对原登记首页是否与 `https://studio.youtube.com/` 一致。若返回 `platform_conflict`，先核实网址，保留原登记。

## 常用查询

以下调用均传 `platform="youtube"` 和已核验的 `account`。

| 需求 | 工具和参数 |
|---|---|
| 频道概况及逐条数据 | `social_posts(action="list")` |
| 只看频道汇总 | `social_analytics(action="creator", days=28)`，可省略天数 |
| 单条播放、点赞、评论 | `social_analytics(action="note", note_id=视频ID)` |
| 标题、日期、可见范围、分类与指标 | `social_posts(action="detail", feed_id=视频ID)` |
| 按本人视频标题搜索，最多五条 | `social_search(keyword=关键词)` |

列表按普通视频、Shorts、直播的顺序读取 Studio 各页。默认返回全部条目，传 `limit=1..50` 可减少输出。汇总仍覆盖全部条目。结果被截短时 `data.truncated=true`，`data.count` 表示实际返回条数。

- `items` 含稳定视频 ID、标题、Studio 显示日期、可见范围、分类和 `metrics`。播放、点赞、评论对应 `views`、`likes`、`comments`，计数为十进制字符串。无法确认的指标省略，点赞率不折算为点赞数。
- 列表的 `data.channel` 和频道分析的 `data` 包含当前订阅数 `subscribers`、近 28 天的播放量 `views_28d` 和观看小时数 `watch_hours_28d`。这三项保留信息中心的显示格式。
- `video_count` 为三个列表的条目总数，含后台可见的非公开内容。`total_views` 仅在每条播放量均可读取时给出，表示这些条目的播放量之和，可能与包含已删除视频的历史频道统计不同。
- `observed_at` 为 UTC 采集时间。每次按需查询，不自动保存历史快照。

## 登录和验证

遇到登录失效或本人验证，先用 `social_account(platform="youtube", action="release")` 释放会话，再用 `social_browser(platform="youtube", action="open", url="https://studio.youtube.com/", headed=true)` 打开独立窗口，由本人完成验证后重新核验频道。若查询中途遇到验证，结果为 `verification`，已读到的信息中心数据可能保留在 `data.dashboard`。此时不能据此判断频道没有视频。

本平台仅提供只读查询。环境变量 `AI_SOCIAL_YOUTUBE_MODE=off` 可禁用。已手工配置 `AI_SOCIAL_EXTRA_PLATFORMS` 的用户需移除其中的 `youtube`，避免与内置平台重名。
