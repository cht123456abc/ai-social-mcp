# 配置与操作指南

[中文首页](../README.md) · [English](configuration-en.md)

把下表中需要的变量放进 MCP 服务的 `env`，保存后重启服务。花括号表示可选前缀，例如 `AI_SOCIAL_DOUYIN_MODE`。升级或换模式时保持数据目录不变。

| 环境变量 | 说明 | 默认值 |
|---|---|---|
| `AI_SOCIAL_TOOLS` | 设为 `5` 启用五工具，移除后恢复默认兼容入口 | 11 个兼容工具 |
| `AI_SOCIAL_DATA_DIR` | 指定运行数据目录（存放隔离 Chrome Profile、SQLite 账本与 `media/` 素材目录，支持 `~/`） | 仓库内 `bin/` 为 `.local/data`，独立二进制为 `~/.ai-social-mcp` |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS,BILIBILI,X,YOUTUBE}_MODE` | 内置平台开关：未设或 `rod` 开启只读，`off` 禁用并返回 `offline`，其他值启动报错 | `rod`（只读） |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS}_WRITES` | 设为 `1` 开启对应平台确定层写入，仍须当次授权、`confirm=true` 与唯一 `key` | 禁用 |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS,BILIBILI,X,YOUTUBE}_PROFILES` | 逗号分隔的副账号 Profile 别名（如 `work,brand`），以 `<platform>:<profile>` 挂载（如 `xiaohongshu:work`），独立隔离 Chrome 目录、会话引用、风控状态与账本，支持 `AI_SOCIAL_<PREFIX>_<PROFILE>_WRITES=1`（默认只读）与 `*_CDP_URL`（额外平台同理支持 `AI_SOCIAL_<PLATFORM>_PROFILES`） | 未启用 |
| `AI_SOCIAL_CONNECTED_WRITES` | 仅用于额外平台已编译的写入能力。用逗号分隔完整配置名，如 `demo:work` 仅授权该副配置。仍须核验账号及当次确认。保留 `xhs` 给历史浏览器目录 | 禁用 |
| `AI_SOCIAL_EXTRA_PLATFORMS` | 逗号分隔的新平台标识（小写字母/数字/下划线，≤32 字符，不可与内置重名），自动以内置智能层探索态挂载隔离会话 | 未启用 |
| `AI_SOCIAL_CDP` | 设为 `1` 开启对外 CDP 借出（五工具用 `social_inspect(session="cdp")`，兼容模式用 `social_account(action="cdp")`，仅监听 `127.0.0.1`），普通用户无需开启 | 关闭 |
| `AI_SOCIAL_<PLATFORM>_CDP_URL` | 反向附着外部常驻 Chrome（支持内置 `XHS`/`DOUYIN`/`CHANNELS`/`BILIBILI`/`X`/`YOUTUBE` 及额外平台大写名，仅允许回环 `http`/`ws`） | 未启用 |
| `AI_SOCIAL_TZ` | 事后复核与无偏移时间戳的默认时区（IANA 时区名如 `Asia/Shanghai`/`UTC`/`America/New_York`、`Local` 或 `+08:00`，带显式偏移的 RFC3339 自动按自身偏移解析） | `CST (+08:00)` |
| `AI_SOCIAL_FULL_TEXT` | 设为 `1` 时在文本内容中输出完整 JSON 并保留 `image` Data URI，兼容仅读文本或依赖完整输出模式的客户端 | 关闭（仅摘要，图片仅附带 `ImageContent`） |
| `AI_SOCIAL_CHROME` | 指定本机 Chrome 可执行文件路径 | 自动探测（macOS / Linux / Windows） |

## 账号与登录

```json
{
  "AI_SOCIAL_TOOLS": "5",
  "AI_SOCIAL_XHS_PROFILES": "work,brand"
}
```

以上配置创建两个独立副账号入口。`xiaohongshu`、`xiaohongshu:work` 和 `xiaohongshu:brand` 使用不同浏览器目录。使用时明确指定配置，写入前核对实际账号。

| 目的 | 五工具模式 | 默认兼容模式 |
|---|---|---|
| 检查内置平台账号 | `social_inspect(platform, live=true)` | `social_inspect(platform)` |
| 请求二维码（支持的平台） | `social_inspect(platform, session="qr")` | `social_account(platform, action="qr")` |
| 释放浏览器 | `social_inspect(platform, session="release")` | `social_account(platform, action="release")` |
| 额外平台重新登录 | 先释放，再用 `social_connect(platform, relogin=true)` | 先释放，再用 `social_account(platform, action="connect", relogin=true)` |

释放保留登录资料，临时标签页和会话引用会失效。额外平台首次接入需官方 HTTPS 首页。再次接入同一标识可以省略网址。登录后关闭本次全部窗口，放弃请取消调用。接入最长等待五分钟。绑定冲突时先核对官网，不覆盖已有配置。

## 写入与回执

素材放入 `<data_dir>/media/`。内置发布需开启对应配置的写入开关，核对账号、素材、可见范围和目标，获得当次授权后传 `confirm=true` 与唯一 `key`。出现 `unknown`、`verify_first` 或提交中断时保留任务号，使用 `social_task` 查询并只读核实。不要换键、账号、工具或渠道重发。升级和回退均保留最新 `tasks.sqlite`。

### 删除本人作品

仅默认兼容模式支持此操作。

小红书、抖音和微信视频号通过 `social_posts` 的 `action=delete` 逐条删除。先核对账号和作品详情，获得本次明确授权后传 `platform`、`account`、`feed_id`、完整 `title`、`confirm=true` 和唯一 `key`。沿用各平台的写入开关，未开启时拒绝操作。删除可能无法恢复，不支持批量删除。

只处理创作者管理页当前可见、唯一匹配且有直接删除按钮的作品。页面要求额外验证或菜单无法识别时在 `delete_preflight` 停止（不点击控件或弹窗）。成功提示（或弹窗关闭且当前列表目标消失）后，再经重新加载后的列表核对无残留才返回 `verified`。如返回 `unknown`，按原任务号查回执并人工核对，不再提交。v2.16.0 正式版发布前，三平台均完成过真实管理页与单条实删验证。

## 浏览器与高频提醒

`social_browser` 支持打开临时标签页、读取快照、截图、操作控件、等待与关闭。网页交互可能改变账号状态。上传须传 `confirm=true`，限素材目录内的普通文件。不要使用浏览器替代被阻止的写入。

AI 按用户目标归类，未内置任务完整成功后仅在最后一次 `social_browser(action="close", business="channel_analytics")` 上报一次（例为频道或多条作品数据）。失败、部分结果和中途关页省略 `business`。同一任务跨标签页重试复用唯一 `key`。兼容历史类别，新业务可用受限的点分标识，如 `repository.releases`。只有精确覆盖才跳过统计，部分覆盖用细分名。本地 SQLite 按平台配置和业务类别统计近 30 天，保留完成时间、提醒和拒绝时间及可选 key 摘要。无需后台扫描或额外查询。

满足提醒条件时，MCP 返回 `data.evolution.suggest=true` 和次数。提醒后 30 天内不重复询问。明确拒绝时调用 `social_browser(action="decline", platform=原平台, business=原类别)`，从拒绝起静默 30 天。旧客户端省略业务类别时不计数。
