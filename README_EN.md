# AI Social MCP · v3.0.0 candidate

[中文](README.md) · [Configuration](docs/configuration-en.md) · [Offline results](docs/operations.md)

A local stdio MCP server with five tools. The only bundled action is `post.publish`. Writes are off by default.

| Platform | Supported publication |
|---|---|
| `xiaohongshu` | 1–18 images or one video. Topics, originality and AI declarations. Public, private or mutual followers |
| `wechat_channels` | Public MP4, immediate publication, no location shown |
| `douyin` | Public or private MP4 |

## Try the candidate in isolation

Install Go 1.27.5+ and Chrome or Chromium. Build from this branch and keep your current executable and data intact.

```sh
go build -trimpath -buildvcs=false -ldflags='-s -w' -o .local/ai-social-mcp-v3 .
```

Configure a client that supports structured results. Use absolute paths and an empty trial directory.

```json
{
  "mcpServers": {
    "ai-social-v3": {
      "command": "/absolute/path/.local/ai-social-mcp-v3",
      "env": {"AI_SOCIAL_DATA_DIR": "/absolute/path/.local/v3-trial"}
    }
  }
}
```

- Call `social_connect` once with `platform` and the official HTTPS homepage in `url`. Registered or bundled origins can omit the URL. Ask the user to sign in and close all windows opened by this call, or cancel to abandon it. Stop on connection success.
- Use `social_inspect` for discovery. Supply a platform to list actions, then an action to get its input schema. For example, `{"platform":"douyin","action":"post.publish"}` is static. Use `live=true` for account verification when needed.
- Use `social_browser` for uncovered read-only work on the registered host. Never use it for writes. Report only completed tasks. Ask before implementing a frequent capability.
- Call `social_run` directly when inputs are known. Require the exact account, a stable key, an enabled profile and explicit approval for this publication, its media, text and visibility.
- Query `social_task` by task ID after an uncertain outcome. A verified receipt ends the task. Never resubmit after a disconnect or ambiguous result.

Each profile must connect first. Data lives under `AI_SOCIAL_DATA_DIR/v3/`. Use `v3/media/` for assets and list exact authorized profiles in `AI_SOCIAL_CONNECTED_WRITES`. Never repeat unresolved work from another system. Production activation, mainline merge and release await approval.
