<div align="center">

<img src="assets/logo.png" alt="AI Social MCP" width="88" />

# AI Social MCP

**让 AI 帮你找选题、看数据、管理多个社媒账号。**

小红书 · 抖音 · 微信视频号 · B 站 · X · YouTube · Reddit · GitHub

[![Release](https://img.shields.io/github/v/release/cht123456abc/ai-social-mcp)](https://github.com/cht123456abc/ai-social-mcp/releases/latest)
[![CI](https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache_2.0-blue)](LICENSE)

[下载最新版](https://github.com/cht123456abc/ai-social-mcp/releases/latest) · [快速开始](#快速开始) · [平台能力](#平台能力) · [配置指南](docs/configuration.md) · [English](README_EN.md)

</div>

> 帮我对比抖音和 B 站最近各 5 条作品。按平台列出标题和可见的互动数据，找出值得继续做的选题。缺失数据标明未提供，不要当作零。

**AI Social MCP** 是一个在本机运行的社交媒体 MCP 服务器。把这段话发给已连接的 AI 助手，它就能通过独立的 Chrome 会话核对已登录的账号，读取作品和指标，再把结果整理成对照表。你也可以只查一个账号，或让 AI 在发布前逐项核对素材和可见范围。

- **安装一个程序。** 单个 Go 可执行文件，macOS、Linux、Windows 均有预编译包。只需本机 Chrome 或 Chromium，无需安装 Python、Node.js 或数据库服务。
- **用 5 个工具访问 43 项平台能力。** AI 可以按需查询参数，已知参数时直接执行。v2.17.0 的[模拟任务对照](docs/capability-audit.md)中，五工具模式首次任务的协议字节数比 v2.16.0 减少约 31%～38%。实际费用取决于客户端和模型。
- **保留对账号的控制。** 登录资料、素材和任务记录保存在本机。内置发布默认关闭，提交结果不明时保留任务号，支持查询和只读核实。
- **新网站也能接入。** 用 `social_connect` 打开官网，登录后即可让 AI 使用浏览器处理未覆盖的查询。常用操作可以进一步开发成可重复调用的能力。

## 快速开始

### 1. 下载程序

从 [GitHub Releases](https://github.com/cht123456abc/ai-social-mcp/releases/latest) 下载并解压对应的压缩包。可用同一发布页的 `SHA256SUMS.txt` 核对下载文件。

| 系统 | 文件名包含 |
|---|---|
| macOS · Apple 芯片 / Intel | `darwin_arm64` / `darwin_amd64` |
| Linux · x86-64 | `linux_amd64` |
| Windows · x86-64 | `windows_amd64` |

<details>
<summary>从源码安装 · Go 1.27.5+</summary>

```sh
go install github.com/cht123456abc/ai-social-mcp@v2.17.0
```

</details>

### 2. 连接 MCP 客户端

在支持本地 stdio 的客户端中添加服务。将 `command` 换成解压后程序的**绝对路径**，Windows 路径包含 `.exe`。下面的配置启用五工具模式。

```json
{
  "mcpServers": {
    "ai-social-mcp": {
      "command": "/absolute/path/to/ai-social-mcp",
      "env": { "AI_SOCIAL_TOOLS": "5" }
    }
  }
}
```

<details>
<summary>使用 Codex 的 config.toml</summary>

```toml
[mcp_servers.ai-social-mcp]
command = "/absolute/path/to/ai-social-mcp"
env = { AI_SOCIAL_TOOLS = "5" }
```

已有同名服务时，更新原配置并保留已有环境变量。

</details>

### 3. 试一次无需登录的查询

重启 MCP 服务后，先让 AI 列出可用操作。

> 用 social_inspect 列出小红书支持的操作，先不要打开浏览器。

看到 `account.profile`、`post.search`、`post.publish` 等动作就说明服务已连接。静态列表展示程序支持的功能，实际执行仍会核对登录状态与权限。

接下来可以试试自己的账号。

> 核对我的小红书账号。如果需要登录，请展示二维码。登录后只读查询昵称和粉丝数。

## 平台能力

v2.17.0 共注册 **8 个站点、43 项能力**，按平台和动作组合计数。前六个平台已预置，Reddit 和 GitHub 首次使用请先接入。可读范围受账号权限、页面布局和当前加载内容影响。

| 平台 | 可以让 AI 做什么 | 内置发布 |
|---|---|---|
| [小红书](docs/xiaohongshu.md) | 查本人资料、推荐、全站搜索、笔记详情、账号与单篇数据、未读数 | 图文、视频 |
| [抖音](docs/douyin.md) | 查本人作品、按标题搜索当前页、看详情和单条指标、查未读提示 | 视频，公开或私密 |
| [微信视频号](docs/wechat_channels.md) | 查本人作品、搜索当前页、看详情和单条指标、查未读提示 | 公开视频 |
| [B 站](docs/bilibili.md) · [X](docs/x.md) | 查本人资料和作品、搜索当前页、看单条指标和未读提示 | — |
| [YouTube](docs/youtube.md) | 查频道资料、视频、Shorts、直播、单条指标和近 28 天概览 | — |
| Reddit | 读取本人资料页的名称和粉丝数 | — |
| GitHub | 读取公开仓库的简介和主题标签 | — |

**再试两个任务**

> 在小红书搜索「周末轻徒步」，从返回的笔记中提炼 3 个选题。每个选题附上参考标题，不要点赞或收藏。

> 查看我的 YouTube 频道近 28 天概览，把视频、Shorts 和直播分开整理。标出哪些指标无法直接比较。

### 接入另一个网站

例如，发送「帮我接入 GitHub，官网是 `https://github.com/`」。AI 调用一次 `social_connect`。按需登录，关闭本次打开的全部登录窗口即可完成接入。接入成功表示已登记网站，登录状态在执行任务时核验。

再发送「读取 golang/go 的仓库简介和主题标签」。其他没有专用能力的网站，可通过 `social_browser` 探索公开或已授权的页面。网站验证、权限限制和页面变化都可能影响结果。

### 五个工具如何分工

| 工具 | 用途 |
|---|---|
| `social_connect` | 注册网站或重新登录 |
| `social_inspect` | 查看平台、动作和参数，核验账号或释放会话 |
| `social_run` | 调用具体能力，例如 `account.profile` 或 `post.own.list` |
| `social_browser` | 通过独立标签页补充未覆盖的查询 |
| `social_task` | 查询提交状态，对支持的任务做只读复核 |

**老用户升级**　未设置 `AI_SOCIAL_TOOLS` 时默认提供 11 个兼容工具。删除作品、小红书互动和会清除未读状态的通知列表仍需兼容模式。移除变量并重启即可切回，保留原数据目录。平台指南中的 `social_posts` 等调用示例适用于兼容模式。

## 数据与发布安全

- 独立程序默认使用 `~/.ai-social-mcp`，仓库内 `bin/` 构建默认使用 `.local/data`。可用 `AI_SOCIAL_DATA_DIR` 指定位置。多账号分别使用独立浏览器配置。工具结果会返回给 MCP 客户端，请确认客户端与模型的数据处理方式。
- 发布前核对账号、目标、素材和可见范围。开启对应写入开关后，仍须当次授权、`confirm=true` 和唯一 `key`。浏览器交互也可能改变账号状态，请勿绕过保护。
- 提交中断或收到 `unknown`、`verify_first` 时，**不要重发**。用原任务号查询 `social_task`。升级和回退时保留最新账本。请只操作获授权的账号，遵守平台规则。

[多账号与环境变量](docs/configuration.md) · [安全策略](SECURITY.md) · [实站与模拟验证范围](docs/capability-audit.md)

## 把常用操作变成新能力

同一平台配置下，AI 在 30 天内上报 3 次同类浏览器任务成功后，服务会提示 AI 询问你是否值得把它做成专用能力。经你同意，具备源码权限的编程助手可以编写、测试并重新构建程序。运行中的服务不会自行修改代码。

例如，GitHub 的 `repository.topics` 只改动了平台目录里的 3 个文件。想贡献自己的平台？从[能力开发指南](docs/add-capability.md)和 [GitHub 示例](internal/platforms/github/platform.go)开始。

[贡献指南](CONTRIBUTING.md) · [项目宗旨](VISION.md) · [路线图](ROADMAP.md) · [报告问题](https://github.com/cht123456abc/ai-social-mcp/issues) · [Apache 2.0](LICENSE)
