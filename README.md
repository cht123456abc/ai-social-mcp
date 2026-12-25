<p align="center"><img src="assets/logo.png" alt="AI Social MCP" width="88"></p>

# AI Social MCP · v3.11.2

**在一次对话里，把作品发到小红书、抖音和微信视频号，逐个平台核对结果。**

[下载发行版](https://github.com/cht123456abc/ai-social-mcp/releases/latest) · [获取源码](https://github.com/cht123456abc/ai-social-mcp) · [项目愿景](VISION.md) · [English](README_EN.md)

> “把这条视频发到三个平台。小红书帮我拟个标题，加上‘周末徒步’话题。抖音先设为仅自己可见，视频号公开。发完告诉我哪些已经核实。”

你决定发什么、发给谁看。AI 在你的电脑上操作独立的 Chrome，按平台填写和提交，再核对作品记录。某个平台需要你扫码，就先交付其他平台的结果。遇到回执延迟，AI 会保留任务记录，避免重复发布。

## 从一条作品开始

| 平台 | 可以发布 | 可见范围 |
| --- | --- | --- |
| 小红书 | 1–18 张图片或单个视频，可加话题、原创和 AI 声明 | 公开、仅自己、仅互关好友 |
| 抖音 | MP4 视频 | 公开、仅自己 |
| 微信视频号 | MP4 视频，立即发表，不显示位置 | 公开 |

**多账号分开用。** 工作号和个人号各有独立的浏览器配置。你可以只允许工作号发布，个人号保持只读。

**新网站也能试。** 把官网地址交给 AI，登录后就能尝试“帮我查一下这个社区最新的投稿规则”。能否完成取决于网页、账号权限和可核实的证据。

**页面变了，AI 可以现场找路。** 常用发布流程已内置。遇到改版，AI 可在原授权内尝试接手。使用源码且具备开发权限的 Agent 还能根据成功步骤修复程序，或经你同意把高频需求做成新功能。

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

**准备发布时再开启写入。** 默认关闭。在 `env` 中添加 `"AI_SOCIAL_CONNECTED_WRITES": "xiaohongshu,douyin,wechat_channels"`，仅保留需要的账号，重连后生效。副账号用完整名称，例如 `douyin:work`。明确说“发布”即授权当次操作，只想预览时请说“只拟稿”。

**v3.11.2 随包附带完整的 Agent 操作指引。** 解压时保留隐藏的 `.agents` 目录和 `docs` 目录。若客户端支持本地指令文件，可将解压目录里的 `AGENTS.md` 指定为项目指令。仅配置 MCP 时，客户端仍会收到服务内置指引。

## 在自己的电脑上运行

一个 Go 程序，浏览器按需启动。登录状态与任务记录保存在本机数据目录。请妥善保护该目录。AI 客户端会收到操作结果和按需获取的截图，发布素材会上传到目标平台。

想添加平台或改进现有流程？安装 Go 1.27.5+ 后从源码构建，将上面的程序路径指向生成的文件。

```sh
git clone https://github.com/cht123456abc/ai-social-mcp.git
cd ai-social-mcp
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/ai-social-mcp .
```

[查看版本变化](https://github.com/cht123456abc/ai-social-mcp/releases) · [反馈问题或建议新平台](https://github.com/cht123456abc/ai-social-mcp/issues/new/choose) · [Apache 2.0](LICENSE)
