<p align="center"><img src="assets/logo.png" alt="AI Social MCP" width="88"></p>
<h1 align="center">AI Social MCP · v3.12.0</h1>

<p align="center">
  <strong>让 AI 成为你的社交媒体运营助手。</strong><br>
  通过本地 MCP 服务管理多个账号，跨平台发布并逐条核实结果。<br>
  提供官网并登录，就能让 AI 探索新站点。
</p>

<p align="center">
  <a href="https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml"><img src="https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0-2563eb" alt="Apache 2.0"></a>
</p>

<p align="center">
  <a href="https://github.com/cht123456abc/ai-social-mcp/releases/latest">下载</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#内置发布能力">支持平台</a> ·
  <a href="VISION.md">项目愿景</a> ·
  <a href="README_EN.md">English</a>
</p>

## 一条视频，三个平台

> 把这条徒步视频发到小红书、抖音和微信视频号。小红书帮我拟个标题，带上「周末徒步」话题。抖音仅自己可见，另外两个平台公开。

AI 分别核对账号、上传视频、设置可见范围，再查每个平台的作品记录。假设视频号提交后断线，你会收到这样的回复。

| 平台 | 发布设置 | 结果示例 |
| --- | --- | --- |
| 小红书 | 公开 · 《周末徒步，走进云雾里的山谷》 · #周末徒步 | **已核实** |
| 抖音 | 仅自己可见 | **已核实** |
| 微信视频号 | 公开 · 不显示位置 | **待核实**，提交后连接中断 |

接着说 **“再查一下刚才那条视频号作品”**。AI 会根据本机任务记录只读复核。结果仍不明确时，保留待核实状态，避免重复发布。

## 为什么选择 AI Social MCP

- **轻量化**　一个 Go 程序提供五个 MCP 工具，按需启动 Chrome。在[离线测试](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/operations.md)中，参数齐全时，发布并核实一条作品只需 **1 次工具调用**。测试覆盖小红书图文和视频、抖音视频、视频号视频。
- **自我进化**　网站改版后，AI 可以根据当前页面接手。成功走通的步骤能帮助开发者修复原流程，经常重复的操作也能按你的意愿做成内置功能。
- **高扩展性**　即使没有现成的平台包，也能接入官网，让 AI 试着找投稿入口、查规则或跟进稿件。能做什么取决于页面和账号权限。

## 还可以这样用

| 场景 | 试着对 AI 说 |
| --- | --- |
| 分开使用工作号和个人号 | “帮我接入抖音工作号，配置名用 `douyin:work`。” |
| 查询自己的作品 | “看看我最近发的小红书笔记，按发布时间列出标题。” |
| 在 X 发文字帖 | “把「周六早上八点，山脚见。」发到我的 X 工作号。” |
| 探索新社区 | “这是社区官网，帮我接入。” 登录后再问“查查这里的游记投稿规则，重点看图片要求。” |

## 内置发布能力

下表列出内置流程。查询作品、浏览新站点等任务由 AI 根据实际页面探索。

| 平台 | 内容 | 可见范围 |
| --- | --- | --- |
| 小红书 `xiaohongshu` | 1–18 张图片或单个视频，支持话题、原创和 AI 声明 | 公开、仅自己、仅互关好友 |
| 抖音 `douyin` | MP4 视频 | 公开、仅自己 |
| 微信视频号 `wechat_channels` | MP4 视频，立即发表，不显示位置 | 公开 |
| X `x` | 单条纯文字，立即发布，最多 280 字符，以页面限制为准 | 账号默认受众 |

## 快速开始

准备 Chrome 或 Chromium，以及支持本地 stdio 和结构化结果的 MCP 客户端。

### 1. 下载并解压

从 [GitHub Releases](https://github.com/cht123456abc/ai-social-mcp/releases/latest) 下载对应的压缩包，解压后保留整个目录。

| macOS（Apple 芯片） | macOS（Intel） | Linux x64 | Windows x64 |
| --- | --- | --- | --- |
| `darwin_arm64` | `darwin_amd64` | `linux_amd64` | `windows_amd64` |

### 2. 配置 MCP 客户端

如果客户端使用 `mcpServers`，将下面的配置合并进去。把两个路径换成本机绝对路径。Windows 程序名加 `.exe`。数据目录放在解压目录之外，升级时沿用。

```json
{
  "mcpServers": {
    "ai-social-mcp": {
      "command": "/absolute/path/ai-social-mcp",
      "env": {
        "AI_SOCIAL_DATA_DIR": "/absolute/path/social-data"
      }
    }
  }
}
```

如果客户端支持本地项目指令，可加载解压目录里的 [AGENTS.md](AGENTS.md)。

### 3. 登录并试一次只读查询

重新连接 MCP，告诉 AI **“帮我接入小红书”**。在弹出的浏览器窗口中自行登录，完成后关闭本次打开的所有登录窗口。接入完成后，单独问一句 **“我最近发了哪些笔记？”**

### 4. 按需开启发布

写入默认关闭。把上面的 `env` 替换为下面的配置，改好路径和账号后重连。示例只开启小红书默认账号和抖音工作号的写入权限，抖音默认账号仍保持只读。

```json
{
  "AI_SOCIAL_DATA_DIR": "/absolute/path/social-data",
  "AI_SOCIAL_CONNECTED_WRITES": "xiaohongshu,douyin:work"
}
```

明确要求发布即授权这一次操作。只想看文案时，说 **“只拟稿，不上传、不发布”**。长期授权的范围和撤销方法见[账号和配置](docs/configuration.md#账号和配置)。

## AI 如何完成任务

```mermaid
flowchart TD
    A[核对账号、目标与权限] --> B{有内置流程吗？}
    B -->|有| C[运行内置流程]
    B -->|没有| D[AI 根据页面探索]
    C -->|流程中断且允许接手| D
    C --> E[核实结果]
    D --> E
    E --> F[逐平台报告结果和未完成项]
    F -.->|接手成功且具备开发条件| G[修复流程并离线验证]
```

**页面改版后，AI 能继续发布吗？**

只有确认尚未提交、原授权仍有效且工具允许接手时，AI 才能继续操作。接手成功后先报告结果。具备源码和开发权限的 AI 可以再修复流程，用隔离页面验证。

**常做的事能变成内置功能吗？**

假设 AI 在投稿后台帮你查到了三篇不同稿件的进度。如果这三次查询都在最近 30 天内通过同一账号配置探索完成，系统就会建议把「查稿件进度」做成内置功能。重复查询同一篇只计一次。开发需要你的同意、源码和开发权限。

## 安全与隐私

- 每个账号配置有独立的浏览器登录状态和写入开关。登录、验证码和权限确认由你完成。
- 登录状态与任务记录保存在本机数据目录，请妥善保管。AI 客户端会收到工具结果和按需获取的截图。
- 填表阶段就可能上传素材或触发自动保存。最终提交只执行一次，结果不明时只读复核。详见[安全边界](SECURITY.md)。

## 开发与贡献

安装 Go 1.27.5+ 后从源码构建，再将客户端的 `command` 指向生成的程序。

```sh
git clone https://github.com/cht123456abc/ai-social-mcp.git
cd ai-social-mcp
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/ai-social-mcp .
```

[扩展平台能力](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/add-capability.md) · [贡献指南](https://github.com/cht123456abc/ai-social-mcp/blob/main/CONTRIBUTING.md) · [反馈问题或建议新平台](https://github.com/cht123456abc/ai-social-mcp/issues/new/choose) · [发行说明](https://github.com/cht123456abc/ai-social-mcp/releases) · [Apache 2.0](LICENSE)
