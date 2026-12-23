# AI Social MCP · v3.4.0

[中文](README.md) · [Configuration](docs/configuration-en.md) · [Offline results](docs/operations.md)

A local stdio MCP server with five tools. The only bundled action is `post.publish`. Writes are off by default.

| Platform | Supported publication |
|---|---|
| `xiaohongshu` | 1–18 images or one video. Topics, originality and AI declarations. Public, private or mutual followers |
| `wechat_channels` | Public MP4, immediate publication, no location shown |
| `douyin` | Public or private MP4 |

## Design principles

- **Lightweight operation.** One Go binary starts Chrome on demand and keeps routine calls and context small.
- **AI-driven evolution.** Explore uncovered read-only tasks and ask before implementing frequent capabilities. When a confirmed defect blocks an existing task with no reliable alternative, an agent with source access and development permission repairs it and verifies the original goal. Review uncertain writes in the original account.
- **Extensibility.** Add or remove platform packages independently while sharing sessions, permissions and the task ledger. See [project principles](VISION.md).

## Installation

Install Chrome or Chromium and unpack a [release](https://github.com/cht123456abc/ai-social-mcp/releases) for your system. Alternatively, build from source with Go 1.27.5+.

```sh
go build -trimpath -buildvcs=false -ldflags='-s -w' -o bin/ai-social-mcp .
```

Configure a client that supports structured results. Use absolute paths for the binary and a persistent data directory.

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

- Call `social_connect` once with `platform` and the official HTTPS homepage in `url`. Registered or bundled origins can omit the URL. Ask the user to sign in and close all windows opened by this call, or cancel to abandon it. Stop on connection success.
- Use `social_inspect` for discovery. Supply a platform to list actions, then an action to get its input schema. For example, `{"platform":"douyin","action":"post.publish"}` is static. Use `live=true` for account verification when needed.
- Use `social_browser` for uncovered read-only work on the registered host and exact `read_pages` declared by the platform. Stay in the original profile. Never use it for writes. Report only completed tasks. Ask before implementing a frequent capability.
- Call `social_run` directly when inputs are known. Require the exact account, an enabled profile and explicit approval for this publication, its media, text and visibility. Each call runs independently, including calls with identical content. Users may delegate media selection or drafting. After an explicit preflight `not_sent` and a verified fix, continue the same publication with its existing approval.
- Query `social_task` by `task_id`. If a disconnect loses the ID, check the original account’s post list. Add `verify: {}` to recheck a linked Xiaohongshu receipt in the original profile. A verified receipt ends the task. Never resubmit after a disconnect or ambiguous result.

Each profile must connect first. Data lives under `AI_SOCIAL_DATA_DIR/v3/`. Pass approved absolute file paths directly without staging assets or configuring a media directory. List exact authorized profiles in `AI_SOCIAL_CONNECTED_WRITES`. Never repeat unresolved work from another system.
