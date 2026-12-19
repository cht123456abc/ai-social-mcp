<div align="center">

<img src="assets/logo.png" alt="AI Social MCP Logo" width="96" height="96" />

# AI Social MCP

**轻量化、可自我进化、高扩展性的 AI 原生社媒 MCP 服务器**

单一 Go 二进制统一驱动 **小红书 · 抖音 · 微信视频号 · B站 · X · YouTube · Reddit**，并支持任意新平台通过 **内置智能层零代码开箱接入**；以 **「确定层业务工具 + 内置极简智能层 `social_browser`」** 双层架构兼顾单文件零依赖、极低 Token 成本、强安全护栏与持续演进能力。

![Version](https://img.shields.io/badge/version-v2.7.0-0f172a)
![License](https://img.shields.io/badge/license-Apache--2.0-0284c7)
![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)
![Binary](https://img.shields.io/badge/binary-~18%20MB-16a34a)
![Deps](https://img.shields.io/badge/direct%20deps-3-2563eb)
![Tools](https://img.shields.io/badge/MCP%20tools-10-7c3aed)
![Safety](https://img.shields.io/badge/default-read--only-f59e0b)

[English](README_EN.md) · [宗旨](VISION.md) · [路线](ROADMAP.md) · [小红书](docs/xiaohongshu.md) · [抖音](docs/douyin.md) · [微信视频号](docs/wechat_channels.md) · [B站](docs/bilibili.md) · [X](docs/x.md) · [YouTube](docs/youtube.md) · [Reddit](docs/reddit.md) · [验收记录](docs/operations.md) · [贡献指南](CONTRIBUTING.md) · [安全策略](SECURITY.md) · [运营卡](.agents/skills/ai-social-ops/SKILL.md) · [维护卡](.agents/skills/ai-social-maintenance/SKILL.md)

</div>

---

## 项目简介

**AI Social MCP** 是一个面向 AI Agent（Claude Desktop、Cursor、Cherry Studio、Antigravity 等）的**本地优先（Local-First）跨平台社媒 MCP 服务器**，旨在让 AI 用极低的上下文成本与严格的安全护栏，统一完成多平台账号管理、内容调研、数据分析与授权发布。

针对传统社媒自动化工具普遍存在的**多套脚本难维护、依赖笨重、页面改版即瘫痪、写入易误发或重发**等痛点，本项目以单一 Go 二进制（~18 MB，零 Python/Node 依赖）收敛出 **10 个共享 MCP 工具**，内置**小红书、抖音、微信视频号、B站、X、YouTube、Reddit**七平台驱动，并通过内置受限智能浏览器 `social_browser` 支持任意新平台**零代码开箱扩展**与页面改版自愈。所有登录会话、SQLite 任务账本与素材均严格保留在用户本机，默认只读运行，不上传任何凭证或第三方云端数据。

---

## 核心理念：轻量化 × 自我进化 × 高扩展性

### 1. 双维度轻量化（程序资源 + AI 上下文）
- **极简底座**：纯 Go 单文件二进制（约 **18 MB**），零 Python/Node 运行时，全仓仅 **3 个直接依赖**（`rod`、`modelcontextprotocol/go-sdk`、`modernc.org/sqlite`）。按需启动独立 Chrome，空闲自动释放，主进程空闲 CPU 趋近于零。
- **极低 Token 成本**：所有平台收敛为 **10 个共享工具**（9 个确定层业务工具 + 1 个内置极简智能层 `social_browser`）；完整数据放在 `structuredContent`，文本默认只返回摘要；二维码与截图仅通过标准 `ImageContent` 附带，默认从 `structuredContent` 剔除原始 Base64 仅保留紧凑元信息（`image_attached`/`image_mime`/`image_bytes`），媒体与页面快照自动去噪，减少 AI 的上下文占用与调用往返。

### 2. 原生自我进化（确定层业务工具 + 内置极简智能层）
- **确定层（9 个业务工具）**：承接高频、高风险、强护栏操作——账号核验、默认只读开关、幂等 `key` 与 SQLite 任务账本、`unknown` 自动冻结禁重发、平台节流冷却与拟人化交互。
- **内置极简智能层（`social_browser`）**：直接复用本进程各平台已登录的隔离 Chrome（独立临时标签页），提供 `open` / `snapshot` / `screenshot` / `act` / `wait` / `close` 六个原子动作。**无需 Node.js、无需额外安装 Chrome DevTools MCP 或配置端口**，在任意 MCP 客户端（含无终端聊天客户端）均可单二进制开箱即用，承接低频运营、页面改版排障与新平台探路。
- **开发者外接逃生舱（`AI_SOCIAL_CDP=1`，默认关闭）**：对外借出 `127.0.0.1` CDP 端口默认关闭以缩小安全面；开发者如需用 `cmd/platform-probe` 或 Chrome DevTools / Playwright 深度抓包调试，设 `AI_SOCIAL_CDP=1` 一键开启。
- **自我进化闭环**：`页面改版 / 新需求 → social_browser（或开发者 platform-probe）实机探路 → 提取脱敏线索 → 按维护卡固化进驱动并补离线回归测试 → 重编切换`。高频稳定路径沉淀为确定层，低频边缘路径留在智能层，系统越用越稳而不膨胀。

### 3. 高扩展性（新平台两阶段快速接入）
- **阶段一 · 一次调用接入**。v2.5.0 新增 `social_account` 的 `connect` 动作。按[接入卡](.agents/skills/ai-social-connect/SKILL.md)保存并复验登录态后即可使用 `social_browser`。保留 `AI_SOCIAL_EXTRA_PLATFORMS` 兼容已有配置。
- **阶段二 · 渐进固化进确定层（开发者 / Coding Agent 按需沉淀）**：跑熟高频路径后，用 `cmd/platform-probe` 提取脱敏页面线索，创作者后台与内容主页类平台仅需约 80–160 行配置与页面脚本即可复用 `internal/creator` 引擎（支持跨域 `LoginOrigin`、自定义身份源、动态 `/{handle}` 主页路由、可选扫码与按能力渐进开放）平滑升级为完整双层驱动，不需要新增 MCP 工具（B站 `internal/platforms/bilibili`、X `internal/platforms/x`、YouTube `internal/platforms/youtube` 与 Reddit `internal/platforms/reddit` 均经此两阶段实机验证落地）。

#### 接入一个新平台

**已登记平台**直接向 `social_account` 发送 `{"action":"connect","platform":"demo_site"}`。v2.7.0 在工具列表中提示最多 12 个已登记标识，不附网址或账号。即使提示中没有列出，已登记的平台仍可省略 `url`。程序用原目录启动一次无头 Chrome，连续两次识别到一致的登录证据就释放并返回 `data.silent=true`。证据不足时转入下方窗口流程。

**首次接入**请将示例地址换成平台的正式 HTTPS 首页（只含主机名）。

```json
{"action":"connect","platform":"demo_site","url":"https://demo.example/"}
```

1. 如果打开官网时就能看到自己的账号，在引导中点「打开时已登录」。仅已有本地 Chrome 环境且当前官网状态不明确时提供此选项。程序再次核对官网和登录提示，确认通过后直接结束。
2. 需要登录时，在官网正常登录，程序会自动继续。若没有反应，点「我已登录」。若刚登录时仍停留在上一个问题，点「我刚刚登录，重新检查」。新登录都会用原目录重开 Chrome 检查。若仍需人工确认，只有无需再次登录就能看到自己账号时才点「仍已登录」。
3. 结构化结果以 `state=ok` 且 `data.login=verified` 为准。纯文本成功回执以 `ok login=verified` 开头。`verification` 区分页面控件判断和人工确认。窗口自动释放，登录环境保留。请勿把 `social_inspect` 的 `browser_only` 当作实时登录证明。

接入耗时以毫秒计。`elapsed_ms` 为服务端总耗时，减去登录引导与人工复核的等待时间之和 `wait_ms` 得到 `active_ms`。本地 `diagnostics.connect_timing` 还记录首次打开 `open_ms`、等待登录（含自动检测） `login_wait_ms`、复验及释放（扣除等待）`verify_ms`、人工复核等待 `review_wait_ms`。v2.7.0 起同时记录初始方式 `login_method`（`silent` 静默、`existing` 确认打开时已登录、`auto` 自动检测、`manual` 手动推进）和最终复验依据 `verification`。旧记录不补记。

使用默认账号环境，不支持外接 CDP。首次接入成功后立即可用，后续复验可省略 `url`。平台与官网绑定保存在现有本地 SQLite 中，登录资料留在独立 Chrome 目录。接入不写业务代码，不读取帖子。引导窗口显示本次接入的剩余时间（最长 5 分钟，客户端可能提前中断）。短暂的窗口读取错误最多重试两次。诊断按登录与复核阶段区分用户取消、调用中断、超时和窗口异常。取消或验证失败后不会重启接入。不会因失败删除原环境。

```mermaid
flowchart LR
    Agent["Agent 客户端"] -->|"9 个业务工具 + social_browser (stdio)"| MCP["Go 单二进制 MCP"]
    MCP --> Guard["风控守卫 · 幂等账本 (SQLite)"]
    Guard --> Drivers["内置平台驱动 (小红书 / 抖音 / 视频号 / B站 / X / YouTube / Reddit)"]
    Guard --> Extra["新平台 (connect / 环境变量)"]
    Guard --> Smart["内置极简智能层 (social_browser · 独立标签页)"]
    Drivers --> Chrome["独立 Chrome 会话 (按需启停)"]
    Extra --> Chrome
    Smart --> Chrome
    Chrome -. "可选开关 AI_SOCIAL_CDP=1 (127.0.0.1)" .-> Dev["开发者外接调试 (platform-probe / DevTools)"]
```

---

## 平台能力矩阵

| 能力 | 小红书 | 抖音 | 微信视频号 | B站 | X | YouTube | Reddit | 新平台（探索态） | 工具入口 |
|---|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|---|
| 渠道 / 账号 / 能力核验 | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅（不启 Chrome） | `social_inspect` |
| 登录方式 | ✅ 会话内扫码 | ✅ 会话内扫码 | ✅ 会话内扫码 | ✅ 跨域扫码 | `social_browser` 窗口登录 | `social_browser` 窗口登录 | `social_browser` 窗口登录 | `social_browser` 截图/窗口登录 | `social_account(qr / status)` |
| 账号主页与作品概览 | ✅（笔记/收藏/赞） | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | `social_browser` | `social_account(me)` |
| 作品列表与详情（支持 `brief`） | ✅ | ✅ | ✅ | ✅（BV 号） | ✅（状态 ID） | ✅（视频 ID） | ✅（`t3_` ID） | `social_browser` | `social_posts(list / detail)` |
| 搜索 | ✅（含筛选面板） | ⚠️ 仅本人当前页 | ⚠️ 仅本人当前页 | ⚠️ 仅本人当前页 | ⚠️ 仅本人当前页 | ⚠️ 仅本人当前页 | ⚠️ 仅本人当前页 | `social_browser` | `social_search` |
| 点赞 / 收藏 / 评论 / 回复 | ✅ | `social_browser` | `social_browser` | `social_browser` | `social_browser` | `social_browser` | `social_browser` | `social_browser` | `social_interact` |
| 未读与通知 | ✅（`unread` / `list`） | ⚠️ 首页红点 | ⚠️ 首页红点 | ⚠️ 顶栏未读标 | ⚠️ 侧栏未读标 | ⚠️ 顶栏通知标 | ⚠️ 顶栏收件箱标 | `social_browser` | `social_notifications` |
| 创作者 / 单篇数据分析 | ✅（7/30 天 + 单篇） | ✅ 单篇指标 | ✅ 单篇指标 | ✅ 单篇 7 项指标 | ✅ 单篇互动/浏览 | ✅ 单篇观看/评论/赞 | ✅ 单篇分值/评论/赞率 | `social_browser` | `social_analytics` |
| 授权发布 | ✅ 图文 / 视频 | ✅ 视频（公开/私密） | ✅ 视频（公开） | `social_browser` | `social_browser` | `social_browser` | `social_browser` | `social_browser` | `social_publish` |
| 单条安全删除（重载复核） | ✅ | ✅ | ✅ | `social_browser` | `social_browser` | `social_browser` | `social_browser` | `social_browser` | `social_posts(delete)` |
| 回执查询 / 事后只读复核 | ✅ 查回执 | ✅ 查回执 + `verify` | ✅ 查回执 + `verify` | — | — | — | — | — | `social_task` |
| 内置极简智能层（开箱零依赖） | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | `social_browser` |
| 外部 CDP 借出（开发者按需） | 需 `AI_SOCIAL_CDP=1` | 需 `AI_SOCIAL_CDP=1` | 需 `AI_SOCIAL_CDP=1` | 需 `AI_SOCIAL_CDP=1` | 需 `AI_SOCIAL_CDP=1` | 需 `AI_SOCIAL_CDP=1` | 需 `AI_SOCIAL_CDP=1` | 需 `AI_SOCIAL_CDP=1` | `social_account(cdp / release)` |

> 编辑已发布作品、低频后台设置、页面改版诊断与未覆盖新路径默认直接经内置 `social_browser` 处理，无需安装外部浏览器工具。详细参数见 [小红书](docs/xiaohongshu.md)、[抖音](docs/douyin.md)、[微信视频号](docs/wechat_channels.md)、[B站](docs/bilibili.md)、[X](docs/x.md)、[YouTube](docs/youtube.md)、[Reddit](docs/reddit.md)。

---

## 快速开始与配置

当前正式版 **v2.7.0**。支持 macOS / Linux / Windows 跨平台自动探测 Chrome/Chromium 与隔离进程环境，仅需本机已安装 Chrome/Chromium。

### 1. 获取二进制（三选一）

- **方式 A · 下载预编译二进制（推荐，零依赖）**：从 [GitHub Releases](https://github.com/cht123456abc/ai-social-mcp/releases) 下载对应平台压缩包并解压出 `ai-social-mcp`（macOS 首次运行如遇系统拦截，可执行 `xattr -dr com.apple.quarantine /path/to/ai-social-mcp`）。
- **方式 B · `go install`（需 Go 1.27+）**：
  ```sh
  go install github.com/cht123456abc/ai-social-mcp@latest
  ```
- **方式 C · 从源码编译**：
  ```sh
  git clone https://github.com/cht123456abc/ai-social-mcp.git
  cd ai-social-mcp
  go build -trimpath -ldflags='-s -w' -o bin/ai-social-mcp .
  ```

### 2. 接入任意 MCP 客户端（stdio）

在 Claude Desktop、Cursor、Cherry Studio、Antigravity 等客户端中配置二进制绝对路径（无参数），按需连接平台，输入关闭即退出：

```json
{
  "mcpServers": {
    "ai-social-mcp": {
      "command": "/path/to/ai-social-mcp",
      "env": {
        "AI_SOCIAL_XHS_MODE": "rod",
        "AI_SOCIAL_DOUYIN_MODE": "rod",
        "AI_SOCIAL_CHANNELS_MODE": "rod",
        "AI_SOCIAL_BILIBILI_MODE": "rod",
        "AI_SOCIAL_X_MODE": "rod",
        "AI_SOCIAL_YOUTUBE_MODE": "rod",
        "AI_SOCIAL_REDDIT_MODE": "rod",
        "AI_SOCIAL_EXTRA_PLATFORMS": "weibo"
      }
    }
  }
}
```

使用内置平台时让 AI 调用 `social_inspect` 查看状态，未登录时调 `social_account(platform, action="qr")` 在会话内扫码即可（默认严格只读，写入需显式开启 `*_WRITES=1`）。

> **数据目录解析顺序**：优先使用 `AI_SOCIAL_DATA_DIR`（支持 `~/` 展开）；未设置时，若从源码仓库 `bin/ai-social-mcp` 运行则自动使用仓库内 `.local/data`，独立预编译二进制默认落盘至 `~/.ai-social-mcp`。上传素材统一放在 `<data_dir>/media/`。

| 环境变量 | 说明 | 默认值 |
|---|---|---|
| `AI_SOCIAL_DATA_DIR` | 指定运行数据目录（存放隔离 Chrome Profile、SQLite 账本与 `media/` 素材目录，支持 `~/`） | 仓库内 `bin/` 为 `.local/data`，独立二进制为 `~/.ai-social-mcp` |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS,BILIBILI,X,YOUTUBE,REDDIT}_MODE` | 内置平台开关：未设或 `rod` 开启只读，`off` 禁用并返回 `offline`，其他值启动报错 | `rod`（只读） |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS}_WRITES` | 设为 `1` 开启对应平台确定层写入；仍须当次授权、`confirm=true` 与唯一 `key`（B站/X/YouTube/Reddit 写入走 `social_browser`） | 禁用 |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS,BILIBILI,X,YOUTUBE,REDDIT}_PROFILES` | 逗号分隔的副账号 Profile 别名（如 `work,brand`），以 `<platform>:<profile>` 挂载（如 `xiaohongshu:work`），独立隔离 Chrome 目录、会话引用、风控状态与账本；支持 `AI_SOCIAL_<PREFIX>_<PROFILE>_WRITES=1`（默认只读）与 `*_CDP_URL`（额外平台同理支持 `AI_SOCIAL_<PLATFORM>_PROFILES`） | 未启用 |
| `AI_SOCIAL_EXTRA_PLATFORMS` | 逗号分隔的新平台标识（小写字母/数字/下划线，≤32 字符，不可与内置重名），自动以内置智能层探索态挂载隔离会话 | 未启用 |
| `AI_SOCIAL_CDP` | 设为 `1` 开启对外 CDP 借出（`social_account(action=cdp)`，仅监听 `127.0.0.1`）；普通用户无需开启 | 关闭 |
| `AI_SOCIAL_<PLATFORM>_CDP_URL` | 反向附着外部常驻 Chrome（支持内置 `XHS`/`DOUYIN`/`CHANNELS`/`BILIBILI`/`X`/`YOUTUBE`/`REDDIT` 及额外平台大写名，仅允许回环 `http`/`ws`） | 未启用 |
| `AI_SOCIAL_TZ` | 事后复核与无偏移时间戳的默认时区（IANA 时区名如 `Asia/Shanghai`/`UTC`/`America/New_York`、`Local` 或 `+08:00`；带显式偏移的 RFC3339 自动按自身偏移解析） | `CST (+08:00)` |
| `AI_SOCIAL_FULL_TEXT` | 设为 `1` 时在文本内容中输出完整 JSON 并保留 `image` Data URI，兼容仅读文本或依赖完整输出模式的客户端 | 关闭（仅摘要，图片仅附带 `ImageContent`） |
| `AI_SOCIAL_CHROME` | 指定本机 Chrome 可执行文件路径 | 自动探测（macOS / Linux / Windows） |

---

## 核心操作与安全边界

### 扫码登录与立即释放会话
- **会话内扫码**：内置平台调用 `social_account(platform, action="qr")`，直接在当前 Agent 会话展示返回的二维码图片，不弹出浏览器；扫码确认后再查 `status`。
- **立即释放**：调用 `social_account(platform, action="release")`（仅传 `platform` 与 `action`）。等待在途操作完成后关闭当前进程中该平台的独立浏览器并保留本地登录资料；重复调用不会启动浏览器，不会影响其他平台、其他进程或日常 Chrome。已展示的扫码页、临时验证和会话内引用会失效，下次访问自动重启并核验登录状态。

### 内置极简智能层（`social_browser`）、新平台接入与开发者 CDP 开关
- **内置智能层（默认开箱可用）**：调用 `social_browser(platform, action=...)` 在该平台隔离 Chrome 中自动管理**独立临时标签页**（不污染确定层主标签页），支持 `open`（可选 `headed=true`）、`snapshot`（去噪文本与编号 `[e1..eN]` 控件列表，支持同源 `iframe`，密码自动脱敏）、`screenshot`（会话内展示 JPEG 截图）、`act`（`click`/`type`/`press`/`scroll`/`select`/`upload`，走拟人化节奏）、`wait`、`close`。
- **内置安全边界**：不开放任意 JS `eval`；内置七平台强制官方域名白名单，额外新平台禁止 `file://`、凭据与私网/回环 SSRF（跳转后亦二次核验）；`upload` 强制 `confirm=true` 且限定 `<data_dir>/media` 合法普通文件；任何会修改、发布或删除平台内容的交互前仍须取得用户当次明确授权。
- **开发者外接 CDP（一键开关，默认关闭）**：日常运营与常规改版排查无需开启；仅在需要运行 `cmd/platform-probe` 或外接 Chrome DevTools / Playwright 深度抓包调试时，设置 `AI_SOCIAL_CDP=1` 开启 `social_account(platform, action="cdp")`（仅监听 `127.0.0.1`，默认租约 15 分钟，`platform-probe` 自动注入该开关）。
- **自我进化闭环**：通过 `social_browser` 或 `platform-probe` 跑通新功能路径、定位页面改版或摸清新平台页面结构后，整理脱敏页面线索，按 [维护卡](.agents/skills/ai-social-maintenance/SKILL.md) 沉淀进对应驱动或基于 `internal/creator` 新建平台适配器，并补充离线回归测试。

## 删除本人作品

三平台通过 `social_posts` 的 `action=delete` 逐条删除。先核对账号和作品详情，获得本次明确授权后传 `platform`、`account`、`feed_id`、完整 `title`、`confirm=true` 和唯一 `key`。沿用各平台的写入开关，未开启时拒绝操作。删除可能无法恢复，不支持批量删除。

只处理创作者管理页当前可见、唯一匹配且有直接删除按钮的作品。页面要求额外验证或菜单无法识别时在 `delete_preflight` 停止（不点击控件或弹窗）。成功提示（或弹窗关闭且当前列表目标消失）后，再经重新加载后的列表核对无残留才返回 `verified`。如返回 `unknown`，按原任务号查回执并人工核对，不再提交。三平台均已完成真实管理页与单条实删验证。

---

## 项目结构

```text
cmd/
└── platform-probe/          # 新平台标准化脱敏探路（probe）与只读验收（verify）CLI（不编入 MCP 入口）
internal/
├── app/                     # MCP stdio 入口、平台注册（含 AI_SOCIAL_EXTRA_PLATFORMS、AI_SOCIAL_CDP）与 10 个统一工具
├── social/                  # 参数校验、调度、风控节流冷却、SQLite 幂等账本与事后复核
├── browser/                 # 独立 Chrome 会话管理、内置 social_browser 引擎与域名/SSRF 守卫、可选 CDP 借出、拟人化交互、通用删除引擎
├── media/                   # 本地素材安全校验与内容指纹哈希
├── creator/                 # 创作者后台通用驱动引擎（登录/列表/发布/复核）
└── platforms/
    ├── xiaohongshu/         # 小红书网页驱动
    ├── douyin/              # 抖音站点契约与页面脚本
    ├── wechat_channels/     # 微信视频号站点契约与页面脚本
    ├── bilibili/            # B站站点契约与页面脚本（复用 creator 引擎）
    ├── x/                   # X 站点契约与页面脚本（复用 creator 引擎）
    ├── youtube/             # YouTube Studio 站点契约与页面脚本（复用 creator 引擎）
    └── reddit/              # Reddit 站点契约与页面脚本（复用 creator 引擎）
```

SQLite（`<data_dir>/tasks.sqlite`）保存任务、去重记录、事后复核、跨进程持久化的风控冷却/节流状态（`risk_states`）和最近 256 条脱敏诊断，升级时保留。每个独立 Chrome 配置目录启动时请求 32 MiB HTTP 磁盘缓存（代码缓存和登录资料另计）。

---

## 开发构建与测试

需要 Go 1.27+ 与本机 Chrome/Chromium（可用 `AI_SOCIAL_CHROME` 指定路径）。从项目根目录执行：

```sh
go build -trimpath -ldflags='-s -w' -o bin/ai-social-mcp-candidate .
go test ./internal/app -run 'Test(Stdio|OfflineActions|ResolveDataDir)' -count=1

# 标准化新平台脱敏探路（阶段一 -> 阶段二）与只读验收
go run ./cmd/platform-probe probe -platform weibo -home https://creator.weibo.com -headed
go run ./cmd/platform-probe verify -platform bilibili -extra weibo
```

> 如需在仓库内使用隔离的 Go 工具链（`.local/go`），可按需加载 [env.sh](env.sh)。

按风险选测。验收通过后直接将候选程序移至 `bin/ai-social-mcp`，核对新进程版本与工具，无需重复全量测试；旧进程重启生效。历史版本从 Git 重建，先验证兼容性，保留最新账本。

| 改动范围 | 对应测试与检查 |
|---|---|
| 发现、参数、数据目录、额外平台 | `internal/app`：`TestStdio`、`TestLoadDriversModesAndWrites`、`TestResolveDataDir` |
| 账号、去重、异常恢复 | `internal/social`、`internal/app`：`TestDeleteGuard` / `TestConcurrentDedup` |
| 浏览器会话、内置智能层与 CDP 开关 | `internal/browser`：`TestValidateSmartURL`、`TestSmartBrowserOfflineWorkflow`、`TestCDPDriverLifecycle`、`TestSessionCDPHandoffAndExternalAttach` |
| 小红书页面 | `internal/platforms/xiaohongshu`：`TestRodOffline`、`TestRodOfflineCreator`、`TestDeleteNote`、`TestNoteCardHoverDelete` |
| 抖音、视频号、B站、X、YouTube与Reddit页面 | `internal/creator`：`TestLocalWorkflow`、`TestBilibiliWorkflow`、`TestXWorkflow`、`TestYouTubeReadOnlyWorkflow`、`TestRedditReadOnlyWorkflow` |
| 跨层或并发改动 | 按需执行 `go vet ./...`、`go test -race ./...` |

---

## 协议与免责声明

- **开源协议**：本项目基于 [Apache License 2.0](LICENSE) 开源，欢迎通过 [CONTRIBUTING.md](CONTRIBUTING.md) 参与贡献。
- **免责声明**：本项目仅用于个人学习研究与已授权自有账号的辅助操作。所有内置平台默认严格只读，不提供任何绕过平台验证码、登录校验或风控机制的能力；用户须自行遵守各目标平台的服务条款与相关法律法规，因违规使用导致的账号受限或其他风险由使用者自行承担。
