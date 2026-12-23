<img src="assets/logo.png" alt="AI Social MCP" width="72" />

# AI Social MCP · v3.3.2

[English](README_EN.md) · [配置指南](docs/configuration.md) · [验收数据](docs/operations.md) · [开发能力](docs/add-capability.md)

本地 stdio MCP 服务。一次调用即可接入网站，在独立 Chrome 配置里登录。预置业务只有 `post.publish`，已知账号和参数时一次调用即可发布。写入默认关闭。

| 平台 | 发布范围 |
|---|---|
| 小红书 `xiaohongshu` | 1–18 张图片或单个视频。支持话题、原创和 AI 声明，公开、仅自己或仅互关好友可见 |
| 微信视频号 `wechat_channels` | 公开 MP4，立即发表，不显示位置 |
| 抖音 `douyin` | MP4，公开或仅自己可见 |

## 三大宗旨

- **轻量化**。单个 Go 程序，浏览器按需启动，常规任务少读文档、少调用。
- **自我进化**。未覆盖的只读需求先探索，高频任务经用户同意后固化。已有能力因程序缺陷阻塞交付且无可靠替代时，具备源码和开发权限的 Agent 主动修复并复验。未知提交只读核实，禁止重发。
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
- `social_inspect` 不带参数列平台，传 `platform` 列能力，再加 `action` 查参数。实际任务需要账号时传 `live=true`。副账号写作 `douyin:work`。
- `social_browser` 在原账号配置中只读探索登记主机和平台声明的具体页面（见 `social_inspect` 的 `read_pages`）。未覆盖的查询可用 `open`、`snapshot`、`screenshot`、`wait` 和 `close`。不得借浏览器执行写入。高频需求经同意后[固化](docs/add-capability.md)。
- `social_run` 执行已注册能力。发布需要对应账号开启写入、本人账号标识、稳定的 `key` 和当次明确授权。授权覆盖平台、账号、素材、文案及可见范围。用户可委托选材或拟稿，Agent 将选定素材的绝对路径传给工具。预检明确返回 `not_sent` 且修复验证通过时，同一笔发布沿用有效授权与原键。
- `social_task` 按 `task_id` 查原账本。断线丢失任务号时可用原 `platform`、`account`、`action`、`key`。小红书传 `verify: {}` 可在原账号复核关联作品。已核实的回执无需再查。遇到未知、断线或回执矛盾就停止，只读核实，禁止换键或换渠道重发。

例如，向 `social_inspect` 传入以下内容可静态查询抖音发布参数，不会启动 Chrome。

```json
{"platform":"douyin","action":"post.publish"}
```

v3 独立使用 `AI_SOCIAL_DATA_DIR` 下的 `v3/` 目录。每个账号都要首次接入。写入仅按 `AI_SOCIAL_CONNECTED_WRITES` 中的完整账号配置名开启。不要重发其他系统中结果不明的任务。

[项目宗旨](VISION.md) · [路线](ROADMAP.md) · [贡献](CONTRIBUTING.md) · [安全](SECURITY.md) · [Apache 2.0](LICENSE)
