<p align="center"><img src="assets/logo.png" alt="AI Social MCP" width="88"></p>

# AI Social MCP · v3.12.0

**在一次对话里，让 AI 把作品发到小红书、抖音、微信视频号和 X，逐个平台核实结果。**

[下载发行版](https://github.com/cht123456abc/ai-social-mcp/releases/latest) · [快速开始](#快速开始) · [项目愿景](VISION.md) · [English](README_EN.md)

> “把这条徒步视频发到三个平台。小红书帮我拟个标题，加上‘周末徒步’话题，公开发布。抖音仅自己可见，视频号公开。”

AI Social MCP 在你的电脑上运行。你只需说一次要求，AI 就会用各平台指定的账号上传素材、填写文案、设置可见范围，再核对作品记录。

**提交后断线了怎么办？** 假如小红书和抖音已核实，视频号却没收到回执，AI 会先报告前两项，把视频号标为待核实。你可以接着说“再查一下刚才发到视频号的作品”。AI 会根据本机任务记录复核，结果不明时只查不重发。

## 和同类 MCP 有什么区别

| 你的主要需求 | 项目侧重点 |
| --- | --- |
| 同一份素材发到多个平台，分别控制账号和受众 | **AI Social MCP** 在本机执行发布，逐条记录和核实结果，页面改版时 AI 可以接手 |
| 用内容日历安排多个渠道的发布时间 | [Postiz](https://docs.postiz.com/general/introduction) 提供跨渠道排期和内容管理 |
| 搜索小红书笔记、查看评论、参与互动 | [xiaohongshu-mcp](https://github.com/xpzouying/xiaohongshu-mcp) 提供小红书专用工具 |
| 让 AI 浏览网页、读取页面快照、操作表单 | [Playwright MCP](https://github.com/microsoft/playwright-mcp) 提供通用浏览器操作 |

## 三大宗旨

### 轻量化

一个 Go 程序提供五个 MCP 工具，Chrome 按需启动。常规发布由内置流程执行，AI 无需逐页读取和反复推理。在[离线测试](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/operations.md)中，参数齐全时，小红书图文、小红书视频、抖音视频和视频号视频各用 **1 次工具调用**完成发布与核实。

### 自我进化

**修复已有流程。** 如果平台改版导致发布中断，确认尚未提交且原授权有效后，AI 可以根据当前页面接手。接手成功后，AI 先报告发布结果。有源码和开发权限时，它还能根据成功步骤修复程序，在隔离页面验证修复效果。

**把常用操作变成内置功能。** 同一账号在 30 天内成功完成 3 个同类任务，例如分三次查到三篇不同稿件的进度，系统就会建议把这项操作做成内置功能。是否开发由你决定，实现它需要源码和开发权限。

### 高扩展性

即使没有内置支持，也能用官网地址接入新站点。登录后就可以让 AI 尝试查询社区的投稿规则。接入和探索无需写代码，能否完成取决于页面和账号权限。开发者只需[添加并注册平台包](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/add-capability.md)，就能复用账号、授权和任务记录机制。

## 内置发布能力

| 平台 | 可以发布 | 可见范围 |
| --- | --- | --- |
| 小红书 | 1–18 张图片或单个视频，可加话题、原创和 AI 声明 | 公开、仅自己、仅互关好友 |
| 抖音 | MP4 视频 | 公开、仅自己 |
| 微信视频号 | MP4 视频，立即发表，不显示位置 | 公开 |
| X | 单条纯文字，立即发布 | 账号默认受众 |

**多账号分开用。** 工作号和个人号各有独立的浏览器配置。你可以只允许工作号发布，个人号保持只读。

## 快速开始

准备 Chrome 或 Chromium，以及支持本地 stdio 和结构化结果的 MCP 客户端。

1. [下载并解压](https://github.com/cht123456abc/ai-social-mcp/releases/latest)与你的系统匹配的版本。支持 macOS（Apple 芯片或 Intel）、Linux x64 和 Windows x64。保留整个目录。
2. 在客户端的 MCP 配置中加入下面这段 JSON。把两个路径换成本机绝对路径，Windows 程序名加 `.exe`。数据目录选在解压目录之外，升级时沿用。
3. 重新连接 MCP，告诉 AI **“帮我接入小红书”**。在弹出的窗口里登录，关掉本次打开的所有登录窗口。可以先试试“帮我看看最近发布了哪些笔记”。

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

**准备发布时再开启写入。** 默认关闭。在 `env` 中添加 `"AI_SOCIAL_CONNECTED_WRITES": "xiaohongshu,douyin,wechat_channels,x"`，仅保留需要的账号，重连后生效。副账号用完整名称，例如 `douyin:work`。明确说“发布”即授权当次操作，只想预览时请说“只拟稿”。

如需长期授权，请查看[写入配置](docs/configuration.md#账号和配置)。

如果客户端支持本地指令文件，可将解压目录里的 `AGENTS.md` 设为项目指令。

## 在自己的电脑上运行

登录状态与任务记录保存在本机数据目录。请妥善保护该目录。AI 客户端会收到操作结果和按需获取的截图，发布素材会上传到目标平台。

想添加平台或改进现有流程？安装 Go 1.27.5+ 后从源码构建，将上面的程序路径指向生成的文件。

```sh
git clone https://github.com/cht123456abc/ai-social-mcp.git
cd ai-social-mcp
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/ai-social-mcp .
```

[查看版本变化](https://github.com/cht123456abc/ai-social-mcp/releases) · [反馈问题或建议新平台](https://github.com/cht123456abc/ai-social-mcp/issues/new/choose) · [Apache 2.0](LICENSE)
