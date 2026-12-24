# v3 配置指南

[English](configuration-en.md) · [使用入口](../README.md) · [离线验收](operations.md)

## 账号和配置

程序运行数据存放在 `AI_SOCIAL_DATA_DIR` 下的 `v3/` 子目录。仓库 bin 下的程序默认使用 `.local/data/v3/`，独立程序默认使用 `~/.ai-social-mcp/v3/`。其中包含 Chrome 配置和 `tasks.sqlite`。可用 `AI_SOCIAL_CHROME` 指定浏览器。

- 首次接入只调一次 `social_connect`。新站使用小写标识和规范 HTTPS 首页，例如 `{"platform":"community","url":"https://community.example/"}`，请替换示例域名。只有官方主机名，无路径、查询串、认证信息或自定义端口。登录后关闭本次打开的所有窗口，放弃时取消调用。成功后停止，不验证业务。
- 副账号用 `platform:profile`，账号标识和配置名使用小写字母开头的字母、数字和下划线，各至多 32 个字符，副配置名不能为 `default`。同一平台的所有配置绑定同一官网。独立目录追加 `-profile名`，例如 `xiaohongshu-profile-work`。
- 写入默认关闭。设置 `AI_SOCIAL_CONNECTED_WRITES` 为逗号分隔的完整配置名并重启。例如 `xiaohongshu,douyin:work` 仅开启小红书主账号和抖音 work 副账号。开关不能替代当次授权。
- `social_inspect` 传 `platform` 和 `live=true` 核对账号，二维码登录用 `session="qr"`。掉线时先用 `session="release"` 释放，再调 `social_connect` 传原槽位和 `relogin=true`，省略网址。接入超时或中断不自动重试。
- `AI_SOCIAL_TZ` 用于无时区的管理页时间，默认 UTC+8，可传 IANA 地区名或偏移。本机 CDP 默认关闭。仅受信开发者可显式启用 `AI_SOCIAL_CDP=1` 后使用 `session="cdp"`。调试端点能控制整个浏览器，不得用于替代写入。

## 发布和核实

用户明确说“发布”或“发到某平台”即授权这次发布。Agent 根据上下文核对平台、账号、文案、素材和可见范围，自动传 `confirm=true`。只问尚不明确或互相冲突的内容。拟稿、查看、排障不授权发布。以下 `social_run` 示例需替换占位值。每次调用独立执行。用户可明确委托选材或拟稿。Agent 直接传入选定的非空普通文件的规范绝对路径，路径中不能含符号链接。无需配置素材目录，原有 `v3/media/` 下的文件仍可用。程序上传临时快照，结束后清理快照，保留原文件供后续复核。

```json
{
  "platform": "douyin:work",
  "action": "post.publish",
  "account": "<已核对的本人账号>",
  "confirm": true,
  "args": {
    "title": "<已批准标题>",
    "content": "<已批准正文>",
    "video": "/absolute/path/to/video.mp4",
    "visibility": "仅自己可见"
  }
}
```

小红书 `images` 数组与 `video` 二选一。可传 `tags`、`is_original`、`is_ai_generated`。可见范围为 `公开可见`（默认）、`仅自己可见` 或 `仅互关好友可见`。视频号和抖音必须指定范围，视频号只支持立即公开发表且不显示位置。用户明确要求发布到视频号、未指定范围时，Agent 填入 `公开可见`。要求私密或定时则停止。抖音还支持 `仅自己可见`。

按 `submission` 判断结果。`verified` 停止写入并交付。`not_sent` 优先按接管提示继续。`unknown`、断线或证据冲突先核实。用 `social_task` 传 `task_id` 查状态。若断线未收到任务号，到原账号的作品管理页核实。省略 `verify` 只查 SQLite，不打开浏览器。

抖音和视频号可另传 `verify` 对象，字段为原 `title`、`content`、`video`、`visibility` 和作品实际显示的 `published` 时间。复核会核对本人、素材摘要、时间、编辑器成功信息的作品 ID 摘要和新作品。缺少提交关联证据时保留未知状态。

抖音私密视频在本次发布中另支持无 ID 卡片。确认点击后，编辑器提示成功或跳转作品管理，程序核对原账号新增的唯一作品，检查完整文案、发布时间、视频时长、私密标记和处理状态。`card_` 开头的回执是本地凭据，不代表平台作品 ID。历史任务不会仅凭同名作品补记成功。

### 小红书复核

私密和好友可见的笔记在创作者中心对比提交前后的作品 ID，登录页提供本人小红书号时跳过个人主页。公开笔记先核实本人主页，必要时查管理页。在发布前核对账号。编辑器明确报告成功后，优先使用回执中的作品 ID。非公开笔记的成功页未提供 ID 时，要求原账号管理页出现唯一新增的同标题笔记，可见范围一致，发布时间落在提交到核实之间的分钟内。获得 ID 后保存 ID、标题和范围组成的摘要。可用如下参数复核，沿用任务原配置，不要求写入权限。

```json
{"task_id":"<原任务号>","verify":{}}
```

`stage` 表示最后记录的进度。准备完成、已尝试提交、点击已确认和已取得编辑器证据分别是 `prepared`、`submit_attempted`、`click_confirmed`、`accepted`。只有 `submission=verified` 表示已核实。审核中（`processing`）可稍后只读复核。缺少回执（`receipt_missing`）、证据冲突、管理页不可用、平台拒绝或未能核对可见范围时保留原任务。旧版缺少关联摘要的任务不能按标题补认成功。

`social_inspect` 返回的 `read_pages` 包含笔记管理页 `https://creator.xiaohongshu.com/new/note-manager`。只读查看时用同一 `platform` 的 `social_browser` 打开原网址，必要时等待加载，完成后关闭。

## 智能层接管

- 查询缺失或返回 `next=explore` 时，在原配置 `open` 登记地址。用 `act` 传当前控件的 `ref` 和 `ops` 中的一个 `op`。支持 `scroll`、标签或展开控件的 `click`、搜索框的 `type` 和 `press`、下拉框的 `select`。后三项用 `text` 传搜索词、ArrowUp / ArrowDown / Escape 或选项标签。动作后使用新快照。仅完整成功时 `close` 传 `business` 和稳定的 `key`。
- 发布仅在 `submission=not_sent` 且 `next=act` 时，立即调用 `social_browser`，传原 `platform`、`action=act` 及返回的 `data.op` 和 `data.ref`。不再传文件、文案或其他参数。仅授权这次接管，可能直接提交。编号两分钟内有效，使用、释放、重启或重新使用编辑器后失效。不要插入验登或重新发布。
- 抖音和视频号可接管通过无障碍名称定位的标题框或提交按钮，小红书可通过标签角色接管上传。缺少可靠证据时停止写入。普通探索页不能上传文件或提交作品。
- `deliver_then_repair` 先交付并分别计时，再按 `data.repair_path` 和故障现场修复。写入仅离线回归。未核实的结果禁止重发。
