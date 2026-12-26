<p align="center"><img src="assets/logo.png" alt="AI Social MCP" width="88"></p>
<h1 align="center">AI Social MCP · v3.12.0</h1>

<p align="center">
  <strong>AI 原生的社媒矩阵自动化运营工具</strong><br>
  把目标和素材交给你常用的 AI，让它按账号定位选材、写文案、跨平台发布。<br>
  拓展新平台时，提供官网并登录，AI 就能探索新的运营流程。
</p>

<p align="center">
  <a href="https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml"><img src="https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0-2563eb" alt="Apache 2.0"></a>
</p>

<p align="center">
  <a href="https://github.com/cht123456abc/ai-social-mcp/releases/latest">下载</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#接入平台和账号">接入平台和账号</a> ·
  <a href="VISION.md">项目愿景</a> ·
  <a href="README_EN.md">English</a>
</p>

## 同一场上新，品牌号和门店号怎么配合？

假设你在运营一个咖啡品牌。把新品介绍、门店活动表和素材交给 AI，告诉它各个账号的分工。

> 这周推桂花拿铁。品牌号用新品图，讲讲这次为什么选桂花。门店号各发各店拍的视频，写清试饮地址和时间。没参加活动的门店跳过。先给我看各账号的稿子。

看过各账号的草稿后，你可以随时调整计划。

> 按我改好的版本发布。杭州店的视频还没剪完，先留着。结束后告诉我还缺哪些素材。

**从写稿到操作账号，都在同一段对话里。** 你使用的 AI 负责理解活动表、挑选素材和撰写文案。AI Social MCP 在本机连接各平台账号，让 AI 能按你的要求进入对应后台、上传素材和发布内容。

## 从日常运营到拓展新渠道

- **盘点内容**　“把各门店号这周发过的内容按店整理一下。哪些店还没介绍试饮活动？”
- **开拓新渠道**　“这是本地生活社区的官网，帮我接入。” 登录后再问“商家能发试饮邀请吗？找到相关规则，按要求改一版文案。”
- **跟进投稿**　“去社区后台看看上次的投稿。需要修改的，按编辑意见列出要补的内容。”

**把例行工作交给 AI。** 如果你的 AI 客户端支持定时任务，可以让它每周一自动发起内容盘点。客户端负责定时，AI 通过本机运行的 AI Social MCP 访问各账号后台。

## 接入平台和账号

**同一平台，多个账号。** 可以对 AI 说“帮我接入抖音品牌号，配置名用 `douyin:brand`”。接好后，再用 `douyin:hangzhou` 接入杭州店。两个账号各自保留登录状态，发布权限也可以分开设置。

**接入新平台，无需先写代码。** 把官网地址交给 AI，按提示登录即可开始探索。AI 可以根据页面尝试查询、投稿等操作。能否完成取决于网站功能、账号权限和页面实际情况。

<details>
<summary><strong>查看已内置的发布流程与内容格式</strong></summary>

常用发布流程由程序直接执行，AI 无需每次从头摸索页面。

| 平台 | 内置发布能力 |
| --- | --- |
| 小红书 `xiaohongshu` | 1–18 张图片或单个视频，支持话题、原创和 AI 声明。可选公开、仅自己或仅互关好友可见 |
| 抖音 `douyin` | MP4 视频，公开或仅自己可见 |
| 微信视频号 `wechat_channels` | MP4 视频，立即公开发表，不显示位置 |
| X `x` | 单条纯文字，立即发布，沿用账号默认受众。最多 280 字符，以页面限制为准 |

</details>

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

写入默认关闭。把上面的 `env` 替换为下面的配置，改好路径和账号后重连。示例只开启小红书默认账号和抖音杭州店的写入权限，抖音品牌号仍保持只读。

```json
{
  "AI_SOCIAL_DATA_DIR": "/absolute/path/social-data",
  "AI_SOCIAL_CONNECTED_WRITES": "xiaohongshu,douyin:hangzhou"
}
```

明确要求发布即授权这一次操作。只想看文案时，说 **“只拟稿，不上传、不发布”**。长期授权的范围和撤销方法见[账号和配置](docs/configuration.md#账号和配置)。

## 运营流程如何扩展

接入一个新社区后，AI 可以先在网页上找到投稿进度。以后经常要查，就可以把这项操作做成内置功能，省去反复寻找入口的步骤。

```mermaid
flowchart TD
    A[运营目标与素材] --> B[AI 按平台和账号拆分任务]
    B -->|常用操作| C[运行内置流程]
    B -->|新平台或新任务| D[AI 探索网页]
    C -->|页面改版且允许接手| D
    C --> E[汇总进展和待办]
    D --> E
    D -.->|经你同意开发| F[新增可复用的流程]
```

**轻量运行。** 一个 Go 程序提供五个 MCP 工具，按需启动 Chrome。[离线测试](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/operations.md)覆盖小红书图文和视频、抖音视频、视频号视频。参数齐全时，每条作品的发布只需一次工具调用。

**发现重复任务。** 如果同一账号在最近 30 天内通过网页探索成功完成了 3 个同类任务，例如分别查到三篇稿件的进度，系统就会建议将这项操作做成内置功能。是否开发由你决定。

**适应网站改版。** 如果原流程中断，AI 可以根据当前页面尝试接手。对于发布任务，必须确认尚未提交、原授权有效且工具允许继续。接手成功后，AI 先交付结果，再根据实际步骤修复流程并离线测试。

发行版和源码版都能探索网页、接手任务。新增或修复内置流程需要源码和开发权限。

## 安全与隐私

- 每个账号配置有独立的浏览器登录状态和写入开关。登录、验证码和权限确认由你完成。
- 登录状态与任务记录保存在本机数据目录，请妥善保管。AI 客户端会收到工具结果和按需获取的截图。
- 填表阶段就可能上传素材或触发自动保存。如果发布后断线，AI 会先查作品记录，避免重复发布。详见[安全边界](SECURITY.md)。

## 开发与贡献

安装 Go 1.27.5+ 后从源码构建，再将客户端的 `command` 指向生成的程序。

```sh
git clone https://github.com/cht123456abc/ai-social-mcp.git
cd ai-social-mcp
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/ai-social-mcp .
```

[扩展平台能力](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/add-capability.md) · [贡献指南](https://github.com/cht123456abc/ai-social-mcp/blob/main/CONTRIBUTING.md) · [反馈问题或建议新平台](https://github.com/cht123456abc/ai-social-mcp/issues/new/choose) · [发行说明](https://github.com/cht123456abc/ai-social-mcp/releases) · [Apache 2.0](LICENSE)
