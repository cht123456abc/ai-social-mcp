# v3 配置与迁移

[English](configuration-en.md) · [使用入口](../README.md) · [离线验收](operations.md)

## 账号和配置

程序通过 stdio 服务支持结构化结果的 MCP 客户端。优先使用 `AI_SOCIAL_DATA_DIR`。仓库 `bin/` 下的程序沿用项目 `.local/data`，独立程序默认使用 `~/.ai-social-mcp`。试验程序务必显式指定隔离目录。目录含 `tasks.sqlite`、独立 Chrome 配置和 `media/`。必要时用 `AI_SOCIAL_CHROME` 指定 Chrome 可执行文件。

| 标识 | 官网 | 旧目录 | 配置前缀 |
|---|---|---|---|
| xiaohongshu | www.xiaohongshu.com | xhs-profile | AI_SOCIAL_XHS |
| wechat_channels | channels.weixin.qq.com | wechat_channels-profile | AI_SOCIAL_CHANNELS |
| douyin | creator.douyin.com | douyin-profile | AI_SOCIAL_DOUYIN |

- 首次接入只调一次 `social_connect`。新站使用小写标识和规范 HTTPS 首页，例如 `{"platform":"community","url":"https://community.example/"}`，请替换示例域名。只有官方主机名，无路径、查询串、认证信息或自定义端口。登录后关闭本次打开的所有窗口，放弃时取消调用。成功后停止，不验证业务。
- 副账号用 `platform:profile`，账号标识和配置名使用小写字母开头的字母、数字和下划线，各至多 32 个字符，副配置名不能为 `default`。同一平台的所有配置绑定同一官网。独立目录追加 `-profile名`，例如 `xhs-profile-work`。
- 前缀后加 `_MODE`，空值或 `rod` 启用，`off` 禁用。主配置 `_WRITES=1` 只开启主账号。旧三站副配置列入 `_PROFILES`，用逗号分隔，另设副账号开关。如 `AI_SOCIAL_XHS_PROFILES=work` 和 `AI_SOCIAL_XHS_WORK_WRITES=1`。其他站点未来固化写入时，仅按 `AI_SOCIAL_CONNECTED_WRITES` 的逗号分隔完整槽位授权，例如 `community:work`。开关不能替代当次用户授权。
- `social_inspect` 传 `platform` 和 `live=true` 核对账号，二维码登录用 `session="qr"`。掉线时先用 `session="release"` 释放，再调 `social_connect` 传原槽位和 `relogin=true`，省略网址。接入超时或中断不自动重试。
- `AI_SOCIAL_TZ` 用于无时区的管理页时间，默认 UTC+8，可传 IANA 地区名或偏移。外接 CDP 默认关闭。仅受信开发者可显式启用 `AI_SOCIAL_CDP=1` 后使用 `session="cdp"`。历史 `_CDP_URL` 必须为本机回环 HTTP 或 WS 地址，外接配置不能用于登录接入。调试端点能控制整个浏览器，不得用于替代写入。

## 发布和核实

先取得用户对具体平台、账号、文案、素材和可见范围的明确授权。只有授权后才可构造如下 `social_run` 输入，替换所有占位值。同一意图使用同一键。仅使用数据目录 `media/` 下非空普通文件的规范绝对路径，不接受符号链接。

```json
{
  "platform": "douyin:work",
  "action": "post.publish",
  "account": "<已核对的本人账号>",
  "key": "<本次唯一稳定键>",
  "confirm": true,
  "args": {
    "title": "<已批准标题>",
    "content": "<已批准正文>",
    "video": "/absolute/data/media/video.mp4",
    "visibility": "仅自己可见"
  }
}
```

小红书 `images` 数组与 `video` 二选一。可传 `tags`、`is_original`、`is_ai_generated`。可见范围为 `公开可见`（默认）、`仅自己可见` 或 `仅互关好友可见`。视频号和抖音必须指定范围，视频号只支持 `公开可见`，抖音还支持 `仅自己可见`。

按 `submission` 判断结果。`verified` 结束，`not_sent` 查清失败原因后再决定，`unknown`、断线或证据冲突立即冻结。用 `social_task` 传 `task_id` 查状态。抖音和视频号可另传 `verify` 对象，字段为原 `title`、`content`、`video`、`visibility` 和作品实际显示的 `published` 时间。复核会核对本人、素材摘要、时间、编辑器成功信息的作品 ID 摘要和新作品。缺少提交关联证据的历史记录、自动跳回列表、站点未展示 ID、范围或完整文案时保持未知。小红书仅查原账本。查不到任务也不得自动重发。

## 从 v2.17.0 切换及回退

1. 当前候选版只在隔离目录验收。正式切换获批后，停止旧进程，记录原程序及客户端配置，保留原目录和最新账本。禁止两个版本同时操作同一账号。
2. 让新入口显式指向同一原目录。删除 `AI_SOCIAL_TOOLS`、`AI_SOCIAL_FULL_TEXT` 和 `AI_SOCIAL_EXTRA_PLATFORMS`。已接入账号按原官网和配置复用。退出的旧站点不再注册能力，原目录的来源仍受保护。无官网登记的旧额外目录拒绝自动接管，保留原目录并手动核对，不能借换槽位重发历史任务。
3. 移除客户端旧十一工具调用和旧业务名。接入、会话和发布分别改用 `social_connect`、`social_inspect` 和 `social_run`。独立作品查询、资料、搜索、互动、删除、通知等没有兼容入口。探索仅用于只读需求。验证未决任务号和账号后才考虑启用写入。
4. 回退时停止 v3，恢复已验证的 v2.17.0 程序及原客户端配置，沿用最新数据目录和账本。禁止恢复旧库快照、删除冻结记录或重复提交。v2 不认识新扩展的语义，切换期间只读核实。
