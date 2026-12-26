<p align="center"><img src="assets/logo.png" alt="AI Social MCP" width="88"></p>
<h1 align="center">AI Social MCP · v3.12.0</h1>

<p align="center">
  <strong>AI 原生的社媒矩阵自动化运营工具</strong><br>
  用自然语言管理多个社交平台和账号，让 AI 完成内容分发、信息获取与日常运营，构建属于你的自动化工作流。
</p>

<p align="center"><strong>AI 原生 · 轻量化 · 自我进化 · 高扩展性</strong></p>

<p align="center">
  <a href="https://github.com/cht123456abc/ai-social-mcp/releases/latest">下载</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="VISION.md">项目愿景</a> ·
  <a href="README_EN.md">English</a>
</p>

## 核心特性

### AI 原生

直接在你常用的 AI 客户端中运营社交媒体。你描述目标，AI 自主规划、选择工具并执行任务。

结合 AI Agent、定时任务、知识库和其他 MCP 工具，构建从内容创作到跨平台分发的自动化工作流。

### 轻量化

一个 Go 程序，五个 MCP 工具，本地运行，浏览器按需启动。

常用操作由内置流程直接执行，减少上下文消耗、推理成本和工具调用次数。

### 自我进化

- **自主探索**　遇到未知任务，AI 根据实时页面寻找操作方式。
- **自主修复**　网站改版导致流程失效时，AI 可接手任务，并根据成功路径修复原有能力。
- **能力沉淀**　重复完成的任务，可以经你同意开发为内置能力。

新增与修复内置能力需要源码及开发权限。

### 高扩展性

提供官方网站，完成登录，即可接入新平台，无需预先编写适配代码。

支持多平台、多账号独立管理。随着运营需求变化，持续扩展新的平台和业务能力。

## 应用场景

| 场景 | 能力 |
| --- | --- |
| 内容分发 | 根据平台特点和账号定位，差异化发布图文、视频和文字 |
| 矩阵运营 | 统一管理多个平台和账号，执行不同的内容策略 |
| 信息获取 | 查询作品、浏览内容、收集公开信息 |
| 运营分析 | 获取可访问的数据，结合 AI 进行整理和分析 |
| 自动化运营 | 配合 AI 客户端的定时任务，执行周期性工作 |
| 自定义工作流 | 连接本地文件、知识库及其他工具，组合业务流程 |

部分场景由 AI 自主探索或配合外部工具完成，实际能力取决于平台页面和账号权限。

## 工作原理

```mermaid
flowchart TD
    A[用户描述目标] --> B[AI Agent]
    B --> C[AI Social MCP]
    C --> D[内置能力]
    C --> E[自主探索]
    D --> F[多平台 · 多账号]
    E --> F
    E -.->|能力扩展与修复| D
```

内置能力负责高效执行，AI 负责处理变化和探索未知任务。

## 平台支持

支持通过官方网站接入新平台。以下为当前已内置的发布能力。

| 平台 | 图文 | 视频 | 纯文字 |
| --- | :---: | :---: | :---: |
| 小红书 | ✓ | ✓ | — |
| 抖音 | — | ✓ | — |
| 微信视频号 | — | ✓ | — |
| X | — | — | ✓ |

未列出的平台和业务同样可以接入探索，并按需扩展。

## 快速开始

### 1. 下载安装

准备 Chrome 或 Chromium，以及支持本地 stdio 和结构化结果的 MCP 客户端。

前往 [GitHub Releases](https://github.com/cht123456abc/ai-social-mcp/releases/latest) 下载对应版本，解压后保留完整目录。

支持 macOS（Apple 芯片及 Intel）、Windows x64 和 Linux x64。

### 2. 配置 MCP

将以下配置添加到支持 `mcpServers` 的客户端中，替换为本机绝对路径。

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

Windows 程序名需添加 `.exe`。建议将数据目录独立存放，方便升级。

### 3. 接入账号

重新连接 MCP，直接告诉 AI。

> 帮我接入小红书。

也可以指定新的平台。

> 帮我接入这个网站，官网是 https://example.com/

在弹出的浏览器中完成登录，关闭本次打开的所有登录窗口即可。

### 4. 开启写入

写入默认关闭。需要发布内容时，在 `env` 中添加对应账号。

```json
{
  "AI_SOCIAL_DATA_DIR": "/absolute/path/social-data",
  "AI_SOCIAL_CONNECTED_WRITES": "xiaohongshu,douyin,wechat_channels,x"
}
```

只保留需要开启写入的账号。多账号可使用完整配置名，例如 `douyin:work`。修改后重新连接 MCP。

更多设置见[配置指南](docs/configuration.md)。

## 安全与隐私

- 登录状态与任务记录保存在本机。
- 不同账号独立隔离，写入权限按需开启。
- 登录、身份验证和授权由用户控制。
- 提交结果不明确时，避免重复发布。

AI 客户端会收到操作结果和按需获取的截图。详情见[安全说明](SECURITY.md)。

## 开发与贡献

安装 Go 1.27.5+，从源码构建。

```sh
git clone https://github.com/cht123456abc/ai-social-mcp.git
cd ai-social-mcp
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/ai-social-mcp .
```

欢迎贡献新的平台、业务能力和自动化实践。

[扩展指南](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/add-capability.md) · [贡献指南](https://github.com/cht123456abc/ai-social-mcp/blob/main/CONTRIBUTING.md) · [反馈问题](https://github.com/cht123456abc/ai-social-mcp/issues) · [Apache 2.0](LICENSE)
