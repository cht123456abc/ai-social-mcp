# Configuration

[English overview](../README_EN.md) · [中文](configuration.md)

Set variables under the MCP server’s `env` and restart it. Braces denote alternatives, for example `AI_SOCIAL_XHS_MODE`. Keep the same data directory when upgrading or changing modes.

| Variable | Description | Default |
|---|---|---|
| `AI_SOCIAL_TOOLS` | Set to `5` to enable the five-tool interface. Unset it to restore the compatibility tools. | 11 compatibility tools |
| `AI_SOCIAL_DATA_DIR` | Data directory for isolated Chrome profiles, `tasks.sqlite`, and `media/` (supports `~/`) | `.local/data` inside repo `bin/`; `~/.ai-social-mcp` for standalone binaries |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS,BILIBILI,X,YOUTUBE}_MODE` | Built-in platform toggle: `rod` (enabled, read-only) or `off` | `rod` |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS}_WRITES` | Set `1` to unlock deterministic write operations (still requires `confirm=true` and unique `key`) | Disabled |
| `AI_SOCIAL_<PREFIX>_PROFILES` | Comma-separated secondary account aliases (e.g. `work,brand` → `xiaohongshu:work`) with separate browser profiles and account-scoped task records | Unset |
| `AI_SOCIAL_CONNECTED_WRITES` | For compiled writes on extra platforms only. Comma-separated exact slots such as `demo:work`. Account verification and per-operation confirmation still apply. The slug `xhs` is reserved for the historical browser directory. | Disabled |
| `AI_SOCIAL_EXTRA_PLATFORMS` | Comma-separated slugs for zero-code extra platforms via `social_browser` | Unset |
| `AI_SOCIAL_CDP` | Set `1` to enable loopback-only (`127.0.0.1`) external CDP handoff for developer debugging (`cmd/platform-probe`) | Off |
| `AI_SOCIAL_TZ` | Default timezone for naive timestamps (IANA name, `Local`, or `+08:00`) | `CST (+08:00)` |
| `AI_SOCIAL_CHROME` | Custom Chrome/Chromium executable path | Auto-detected |
| `AI_SOCIAL_FULL_TEXT` | Set to `1` for clients that need full JSON in text responses | Off |
| `AI_SOCIAL_<PLATFORM>_CDP_URL` | Attach to an existing local Chrome over loopback HTTP or WebSocket | Unset |

## Accounts and sessions

Set `AI_SOCIAL_XHS_PROFILES=work,brand` to add `xiaohongshu:work` and `xiaohongshu:brand` alongside the main account. Each has its own Chrome profile. Always verify the selected account before writing.

| Task | Five tools | Default compatibility mode |
|---|---|---|
| Check a built-in account | `social_inspect(platform, live=true)` | `social_inspect(platform)` |
| Request a QR code where supported | `social_inspect(platform, session="qr")` | `social_account(platform, action="qr")` |
| Release Chrome | `social_inspect(platform, session="release")` | `social_account(platform, action="release")` |
| Sign in again on an additional site | Release first, then `social_connect(platform, relogin=true)` | Release first, then `social_account(platform, action="connect", relogin=true)` |

Releasing a session preserves the local profile and invalidates temporary tabs and references. For a new site, supply the official HTTPS homepage once. Close all sign-in windows opened for that connection to finish, or cancel the call to abandon it. The timeout is five minutes. Check any homepage conflict before proceeding.

## Publishing and receipts

Place media under `<data_dir>/media/`. Verify the account, target, files and visibility before authorizing a write. Enable only the intended profile and supply `confirm=true` and a unique `key`. For `unknown`, `verify_first` or an interrupted submission, keep the task ID and use `social_task` for read-only verification. Never resubmit through another key, account, tool or channel. Keep the latest `tasks.sqlite` even when rolling back.

The compatibility interface supports single-post deletion on Xiaohongshu, Douyin and WeChat Channels. Verify the full title, account and post ID before authorizing `social_posts(action="delete")`. Deletion may be permanent.

## Frequent tasks

Report a completed browser task once on the final `social_browser(action="close", business="repository.releases")` call, using the relevant category. Skip failed or partial work. Reuse the same key for one task across tabs. After three reported successes in 30 days, check `data.evolution.suggest` and ask the user before developing a reusable action. Use `social_browser(action="decline", platform=…, business=…)` for a decline. Suggestions stay quiet for 30 days after a prompt or decline.
