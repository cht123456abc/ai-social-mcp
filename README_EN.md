# AI Social MCP · v3.11.1

[中文](README.md) · [Configuration](docs/configuration-en.md) · [Offline results](docs/operations.md)

v3.11.1 fixes account checks for same-origin smart browser tasks. Platforms with an identity check can use the account from `social_inspect(live=true)` even when the page omits that ID. Reconnect MCP after upgrading.

v3.11.0 adds per-task access to same-site management consoles without a new driver. Verify state changes and removals with stable record IDs. Reconnect MCP after upgrading. See [backend examples](docs/configuration-en.md#management-consoles).

v3.10.0 lets the smart browser work on the explicitly authorized Xiaohongshu note manager, reveal controls on hover and check video removal. Ordinary browsing stays read-only. Reconnect MCP after upgrading.

v3.9.1 waits for Xiaohongshu notes to load during preflight. After an authorized file selection, the editor can upload to designated media storage origins during handoff. Reconnect MCP after upgrading.

v3.9.0 lets an Agent explore live pages and complete authorized tasks without a platform driver. When an existing capability fails, deliver the result first and use the successful steps to repair the adapter. Reconnect MCP after upgrading.

v3.8.0 restored interactive exploration and updated Douyin and Xiaohongshu media checks.

v3.7.2 fixes WeChat Channels receipts when the editor supplies no post ID. The adapter checks the original account, publication time, short title, caption, public visibility and video checksum against the management list. Reconnect after upgrading.

For delayed Channels receipts, call `social_task` with the original `task_id` and a `verify` object containing the original `title`, `content`, `video` and `visibility`. For older tasks without a submission digest, `data.matched_receipt` reports a unique matching post while preserving the original task status. Do not resubmit.

v3.7.1 recognizes captionless WeChat Channels posts so they no longer block subsequent uploads. A login redirect in a read-only tab now prompts an account check.

v3.7.0 fixes video validation and location selection in WeChat Channels and lets transient login redirects settle before checking identity.

WeChat Channels and Douyin still publish in one call. For troubleshooting, pass `"preflight_only": true` in the `args` of `post.publish`. This requires write approval, uploads the video, fills the form and checks the account without clicking Publish. Success returns `ready=true` and `submission=not_sent`. Form failures can include multiple checks in `data.issues`.

v3.6.0 treats an explicit publish request as approval for that post, fixes WeChat Channels list and editor detection, and prevents Chrome launches in the restricted Codex command sandbox on macOS.

v3.5.1 sets a UTF-8 locale for isolated Chrome on Linux to support Chinese media filenames.

In v3.5.0 one inspection can check the publishing requirements. Private Douyin videos can be verified against new creator cards. Click failures retain their stage. Reconnect after upgrading and check `data.version` in `social_inspect`.

A local stdio MCP server with five tools. The only bundled action is `post.publish`. Writes are off by default.

| Platform | Supported publication |
|---|---|
| `xiaohongshu` | 1–18 images or one video. Topics, originality and AI declarations. Public, private or mutual followers |
| `wechat_channels` | Public MP4, immediate publication, no location shown |
| `douyin` | Public or private MP4 |

## Design principles

- **Lightweight operation.** One Go binary starts Chrome on demand and keeps routine calls and context small.
- **AI-driven evolution.** Use the smart layer to finish a blocked task within the original authorization. Deliver the result before repairing the adapter. Ask before implementing a new capability.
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
- Use `social_inspect` for discovery. Supply a platform to list actions, then an action to get its input schema. For example, `{"platform":"douyin","action":"post.publish"}` is static. Add `live=true` to the same request to check the account and write setting.
- Use `social_browser` for live exploration. Start queries with `open` and new authorized writes with `begin`. On `not_sent` plus `next=act`, take a snapshot with the original grant. Choose actions from live feedback, use `submit` once and check the outcome with `verify`. See [handoff](docs/configuration-en.md#smart-handoff).
- Call `social_run` directly when inputs are known. On an enabled profile, an explicit publish request authorizes that post. Check the account, media, text and visibility, then pass `confirm=true` without asking again. Ask only about missing or conflicting details. Users may delegate media selection or drafting.
- Query `social_task` by `task_id`. If a disconnect loses the ID, check the original account’s post list. Add `verify: {}` to recheck a linked Xiaohongshu receipt in the original profile. A verified receipt ends the task.

Each profile must connect first. Data lives under `AI_SOCIAL_DATA_DIR/v3/`. Pass approved absolute file paths directly without staging assets or configuring a media directory. List exact authorized profiles in `AI_SOCIAL_CONNECTED_WRITES`.
