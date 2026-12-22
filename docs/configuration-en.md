# v3 configuration and migration

[中文](configuration.md) · [Setup](../README_EN.md)

Set `AI_SOCIAL_DATA_DIR` explicitly. A repo binary under `bin/` uses the project's `.local/data` by default. Standalone builds fall back to `~/.ai-social-mcp`. Use an isolated directory for trials. The directory contains Chrome profiles, `media/` and `tasks.sqlite`. Use `AI_SOCIAL_CHROME` to select Chrome. `AI_SOCIAL_TZ` sets the time zone for creator timestamps without offsets, default UTC+8.

| Platform | Official host | Historical directory | Environment prefix |
|---|---|---|---|
| xiaohongshu | www.xiaohongshu.com | xhs-profile | AI_SOCIAL_XHS |
| wechat_channels | channels.weixin.qq.com | wechat_channels-profile | AI_SOCIAL_CHANNELS |
| douyin | creator.douyin.com | douyin-profile | AI_SOCIAL_DOUYIN |

Call `social_connect` once. New sites require a lowercase slug and a public HTTPS homepage without a path or query. Close all windows opened by the call after login. Cancel to abandon. Connection success ends the task. Verify identity when a subsequent task needs it.

A secondary profile uses `platform:alias` and a separate directory with the alias appended. All profiles for a site share the same registered origin. Set the prefix's `_MODE` to `off` to disable a site. Empty and `rod` enable it. Writes require `_WRITES=1` for that profile. For example, a secondary account needs both `AI_SOCIAL_XHS_PROFILES=work` and `AI_SOCIAL_XHS_WORK_WRITES=1`. The primary account's switch never authorizes a secondary account. For new compiled writes, `AI_SOCIAL_CONNECTED_WRITES` lists exact comma-separated slots.

Use `social_inspect` with `live=true` to check identity, or `session="qr"` for supported QR sign-in. On logout, release the profile with `session="release"` and call `social_connect` with the same slot and `relogin=true` without a URL. Developer handoff via `session="cdp"` requires explicit `AI_SOCIAL_CDP=1`. Historical `_CDP_URL` settings accept only loopback HTTP/WS endpoints. Do not use CDP to bypass writes.

## Publication

Only after explicit approval, pass `platform`, `action="post.publish"`, the precise `account`, a stable `key`, `confirm=true` and `args` to `social_run`. Query the platform schema with `social_inspect`. Use absolute canonical paths to regular, nonempty files under `media/`. Xiaohongshu accepts either `images` or `video` with optional topics and declarations. Specify `visibility` explicitly for both MP4 platforms. WeChat Channels requires `公开可见`. Douyin also accepts `仅自己可见`.

Stop after `verified`. If the submission is uncertain, disconnected or contradictory, use `social_task` with the original `task_id`. For WeChat Channels and Douyin, optional `verify` takes the original title, content, video path, visibility and the actual displayed publication time in `published`. The editor success message must identify the same new work as the management list. Missing evidence, including a historical record without a linked receipt, keeps the task frozen. Never retry through a different channel, key or account.

## Migration and rollback

Keep the production executable unchanged until approval. Stop the running service before any switch. Retain the original directory and latest ledger. Remove `AI_SOCIAL_TOOLS`, `AI_SOCIAL_FULL_TEXT` and `AI_SOCIAL_EXTRA_PLATFORMS` from v3 configuration. Update the client to the five tools. Other built-in platforms and separate list, profile, search, interaction, notification and delete actions have been removed. Historical browser directories remain protected. An existing custom directory without a recorded origin requires manual review.

For rollback, stop v3 and restore the v2.17.0 executable and client settings. Keep the latest ledger. Never restore an old database snapshot, discard pending guards, or resend unresolved work.
