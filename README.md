<img src="assets/logo.png" alt="AI Social MCP" width="72" />

# AI Social MCP · v3.11.1

[English](README_EN.md) · [配置指南](docs/configuration.md) · [验收数据](docs/operations.md) · [开发能力](docs/add-capability.md)

本地 stdio MCP 服务。一次调用即可接入网站，在独立 Chrome 配置里登录。预置业务只有 `post.publish`，已知账号和参数时一次调用即可发布。写入默认关闭。

| 平台 | 发布范围 |
|---|---|
| 小红书 `xiaohongshu` | 1–18 张图片或单个视频。支持话题、原创和 AI 声明，公开、仅自己或仅互关好友可见 |
| 微信视频号 `wechat_channels` | 公开 MP4，立即发表，不显示位置 |
| 抖音 `douyin` | MP4，公开或仅自己可见 |

v3.11.1 修复智能层同源任务的账号核验。支持本人核验的平台可使用 `social_inspect(live=true)` 返回的账号标识，管理页无需显示该标识。升级后请重连 MCP。

v3.11.0 智能层可在同站管理后台按任务授权探索、操作和复核，无需新增平台驱动。支持用稳定记录 ID 核实状态变化和删除。升级后请重连 MCP。[后台授权示例](docs/configuration.md#通用管理后台)

v3.10.0 小红书智能层可在单独授权的笔记管理页核对账号、悬停查看操作并复核视频移除结果。普通浏览仍为只读。升级后请重连 MCP。

v3.9.1 小红书发布预检等待笔记列表加载。智能层选择授权文件后，允许创作页向指定媒体存储域上传。升级后请重连 MCP。

v3.9.0 支持在无平台驱动的站点自主探索和执行授权任务。已有能力失效时从现场接管，沿真实成功路径修复。升级后请重连 MCP。

v3.8.0 恢复智能层控件操作，兼容抖音空替换控件和小红书视频预览。

v3.7.2 修复视频号回执识别。编辑器缺少作品编号时，自动比对原账号作品列表、发表时间、短标题、正文、公开状态和原视频校验值。更新后重连 MCP。

视频号回执延迟时，用 `social_task` 传入原 `task_id` 和 `verify`，其中填写发布时的 `title`、`content`、`video` 和 `visibility`。旧任务缺少提交摘要时，`data.matched_receipt` 仅表示找到了唯一匹配作品，保留原账本状态，禁止重发。

v3.7.1 兼容视频号空正文作品卡片，避免阻塞下次发布。只读页跳转登录时提示先核对账号。

v3.7.0 修复视频号上传校验和位置选择，等待短暂的登录跳转结束再判断账号。

视频号和抖音正常发布仍只需一次调用。排障时可在 `post.publish` 的 `args` 中传 `"preflight_only": true`。仍需写入授权，会上传视频、填写表单并核对账号，但不会点击发表。成功返回 `ready=true` 和 `submission=not_sent`。表单失败时可从 `data.issues` 查看同时发现的问题。

v3.6.0 将明确的发布指令视为当次授权，修复微信视频号作品列表和编辑器识别，在 macOS 的 Codex 受限命令沙箱中提前拦截 Chrome 启动。

v3.5.1 为 Linux 的隔离 Chrome 设置 UTF-8，支持中文素材文件名。

v3.5.0 支持一次查齐发布条件。抖音私密视频可凭新增作品卡片核实。点击异常保留具体阶段。升级后在客户端重连，核对 `social_inspect` 的 `data.version`。

## 三大宗旨

- **轻量化**。单个 Go 程序，浏览器按需启动，常规任务少读文档、少调用。
- **自我进化**。智能层观察页面并自主操作，先交付再修复。未覆盖业务也可在授权内完成，高频需求经同意后固化。
- **高扩展性**。平台包独立增删，共享会话、授权和任务账本。详见[项目宗旨](VISION.md)。

## 安装

安装 Chrome 或 Chromium，在 [Releases](https://github.com/cht123456abc/ai-social-mcp/releases) 下载对应系统的压缩包并解压。若所需版本尚未发布，安装 Go 1.27.5+ 后在仓库根目录构建。

```sh
go build -trimpath -buildvcs=false -ldflags='-s -w' -o bin/ai-social-mcp .
```

在支持结构化结果的 MCP 客户端里使用绝对路径。将示例路径替换为程序路径和固定的数据根目录。

```json
{
  "mcpServers": {
    "ai-social-mcp": {
      "command": "/absolute/path/bin/ai-social-mcp",
      "env": {"AI_SOCIAL_DATA_DIR": "/absolute/path/.local/data"}
    }
  }
}
```

## 使用五个工具

- `social_connect` 接收 `platform` 和官方 HTTPS 首页 `url`。预置或已登记站点可省略网址。提示用户登录后关闭本次所有窗口，放弃时取消调用。接入成功即停，登录状态留待实际任务核验。
- `social_inspect` 返回当前连接的运行版本。传 `platform` 列能力，加 `action` 查参数，可同时传 `live=true` 核对账号和写入开关。副账号写作 `douyin:work`。
- `social_browser` 在登记站点自主探索。查询用 `open`，未覆盖的授权写入用 `begin`，确定层未提交且返回 `next=act` 时用原 `grant` 取快照。按页面反馈选择操作，最终用 `submit`，独立核实用 `verify`。见[接管说明](docs/configuration.md#智能层接管)。
- `social_run` 执行已注册能力。在已启用写入的配置中，用户明确说“发布”或“发到某平台”即授权本次发布。Agent 核对本人账号、素材、文案和可见范围后直接传 `confirm=true`，只问缺失或冲突的内容。用户可委托选材或拟稿，Agent 将选定素材的绝对路径传给工具。
- `social_task` 按 `task_id` 查原账本。断线丢失任务号时，到原账号的作品管理页核实。小红书传 `verify: {}` 可在原账号复核关联作品。已核实的回执无需再查。结果不明时，在原账号只读核实。

例如，向 `social_inspect` 传入以下内容可静态查询抖音发布参数，不会启动 Chrome。

```json
{"platform":"douyin","action":"post.publish"}
```

v3 独立使用 `AI_SOCIAL_DATA_DIR` 下的 `v3/` 目录。每个账号都要首次接入。写入仅按 `AI_SOCIAL_CONNECTED_WRITES` 中的完整账号配置名开启。

[项目宗旨](VISION.md) · [路线](ROADMAP.md) · [贡献](CONTRIBUTING.md) · [安全](SECURITY.md) · [Apache 2.0](LICENSE)
