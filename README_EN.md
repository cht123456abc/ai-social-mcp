<div align="center">

<img src="assets/logo.png" alt="AI Social MCP Logo" width="96" height="96" />

# AI Social MCP

**Lightweight, self-evolving, highly extensible AI-native social media MCP server**

A single Go binary (~18 MB, 3 direct dependencies) supporting **Xiaohongshu (RedNote) · Douyin · WeChat Channels · Bilibili · X · YouTube**, with **zero-code onboarding** via `social_connect` and a built-in sandboxed browser for subsequent work (`social_browser`).

![Version](https://img.shields.io/badge/version-v2.16.0-0f172a)
![License](https://img.shields.io/badge/license-Apache--2.0-0284c7)
![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)
![Binary](https://img.shields.io/badge/binary-~18%20MB-16a34a)
![Deps](https://img.shields.io/badge/direct%20deps-3-2563eb)
![Tools](https://img.shields.io/badge/MCP%20tools-11-7c3aed)
![Safety](https://img.shields.io/badge/default-read--only-f59e0b)

[简体中文](README.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [License](LICENSE)

</div>

---

## Overview

**AI Social MCP** is a **local-first, cross-platform social media MCP server** built for AI agents (Claude Desktop, Cursor, Cherry Studio, Antigravity, and any stdio MCP host). It gives agents a unified, token-efficient, and safety-guarded interface to inspect accounts, research feeds, read creator analytics, and perform explicitly authorized publishing across platforms.

Instead of juggling fragile per-platform scripts or heavy Python/Node browser runtimes, AI Social MCP packages **Xiaohongshu (RedNote), Douyin, WeChat Channels, Bilibili, X, and YouTube** into a single ~18 MB Go binary exposing the **11 v2.16.0 MCP tools by default**, including a built-in sandboxed browser smart layer (`social_browser`) that unlocks **zero-code onboarding for any additional platform** and resilient fallback when pages change. All browser profiles, SQLite idempotency ledgers, and media stay strictly local on your machine, running read-only by default.

---

## Why AI Social MCP?

- **Lightweight in both runtime & AI tokens**. A single Go binary (`rod`, `modelcontextprotocol/go-sdk`, `modernc.org/sqlite`) launches Chrome on demand and releases it when idle. QR codes and screenshots are attached via standard `ImageContent` (stripped of raw Base64 from `structuredContent` by default) to keep AI context minimal.
- **Two layers**. The default compatibility tools (`social_inspect`, `social_connect`, `social_account`, `social_posts`, `social_search`, `social_interact`, `social_notifications`, `social_analytics`, `social_publish`, `social_task`) handle routine operations with account checks, deduplication and receipt verification. `social_browser` reuses the platform’s isolated Chrome session.
- **AI-driven self-evolution**. The agent uses `social_browser` to explore new platforms and tasks beyond the built-in tools. Developing or repairing capabilities requires source access and permission to edit, test and build the project.
  - **Ask before adding a capability.** MCP counts successful tasks reported by the agent across sessions. After three completions in 30 days for the same platform profile and task category, the agent asks whether to add built-in support. Only with explicit approval does it implement, test and build the capability for future sessions.
  - **Repair only when blocked.** The agent tries existing tools first. If a software fault still prevents a complete, reliable result, it fixes the affected code and verifies the original task again. Sign-in, identity checks and permission issues require user action.
- **Two-stage extensibility for new platforms**.
  - **Stage 1** uses one `social_connect` call to connect a new platform. Use `social_browser` for subsequent tasks. Existing `AI_SOCIAL_EXTRA_PLATFORMS` settings still work.
  - **Stage 2**. With user approval, developers can collect sanitized page details with `cmd/platform-probe`. Register a regular Go function with typed inputs and an access policy in the platform package. Capabilities share sessions, identity checks, and the task ledger. See the [capability development guide](docs/add-capability.md).

### Frequent task suggestions

The agent classifies the user’s goal and reports a completed browser-only task once on the final close, e.g. `social_browser(action="close", business="channel_analytics")` for channel or multi-post metrics. Omit the label for intermediate closes, partial results or failures. Reuse a unique `key` for retries across tabs. Existing categories still work. New categories can use a constrained dotted name such as `repository.topics`. Exact coverage suppresses reporting. Use a more specific name to report an unsupported variant. Local SQLite tracks completion, prompt and decline times and optional key digests by platform profile and category. No background scan or extra lookup is required.

When a suggestion is due, MCP returns `data.evolution.suggest=true` and the rolling 30-day count. Each prompt suppresses repeats for 30 days. On explicit refusal, call `social_browser(action="decline", platform=..., business=...)` to restart that interval. Unlabeled closes are excluded.

### YouTube Studio in v2.15.0

Use `social_inspect` with `platform="youtube"` to identify the active channel. Pass its account ID to `social_posts(action="list")` for a read-only summary and per-video views, likes and comments across uploads, Shorts and live streams. The optional `limit` caps returned rows. The summary covers the last 28 days and separately totals views for videos currently listed in Studio. Missing counters are omitted. Use `social_analytics` with `creator` or `note` for the summary or an individual video. Existing browser profiles are reused. Remove `youtube` from `AI_SOCIAL_EXTRA_PLATFORMS` if configured manually and restart the server.

### Connect a platform in v2.16.0

Version 2.16.0 includes six built-in platforms. Use `social_connect` for additional platforms. The server sends tool selection and setup guidance during MCP initialization. Clients that skip server instructions can still use the `social_connect` description and input schema. Errors include guidance for invalid parameters and conflicting homepage bindings.

For routine setup, follow the tool description directly. Skip the playbook and terminal, and skip search when the homepage is known. Use `social_connect` for setup and `social_browser` for subsequent work on additional platforms with the default tool set.

1. **First connection** — Call `{"platform":"demo_site","url":"https://demo.example/"}` with the official HTTPS homepage. Sign in and close all Chrome windows opened for this connection. If already signed in, simply close the window.
2. **Returning platform** — Call `{"platform":"demo_site"}`. An existing registration and local Chrome profile return `data.reused=true` without launching Chrome. A missing profile reopens the site. The tool lists up to 12 identifiers. All registered platforms can omit the URL.
3. **Signed out during use** — Release the platform browser with `social_account` action `release`, then call `social_account` with `{"action":"connect","platform":"demo_site","relogin":true}`. Sign in on the stored homepage using the same profile, then close the window. Cancellation preserves the registration. Check the page and account when resuming. Never repeat a submission with an unknown outcome.

Success returns `state=ok` with `data.connected=true` or text starting with `ok connected=true`. Stop on success. Default success responses omit platform, version and timing details. Set `AI_SOCIAL_FULL_TEXT=1` for the full response. Existing clients can still use `social_account(action="connect")`. Session validity is assessed during use. Existing registrations remain usable. SQLite stores the registration and origin locally. Sign-in data stays in the isolated default Chrome profile. External CDP is unsupported for setup.

Closing the window early also completes setup. To abort, cancel the call in the client. Cancellation and the five-minute timeout do not count as success. Timings use milliseconds, with `active_ms = elapsed_ms - wait_ms`. Local `diagnostics.connect_timing` records `started_at_ms` (Unix milliseconds), wait and active time plus `open_ms` or `reused` when applicable.

---

## Quick Start

Requires local Chrome/Chromium (auto-detected on macOS / Linux / Windows, or override via `AI_SOCIAL_CHROME`).

The current release is **v2.16.0**.

### 1. Install Binary

- **Prebuilt Releases (recommended, no Go required)**: Download the archive for your OS/arch from [GitHub Releases](https://github.com/cht123456abc/ai-social-mcp/releases). On macOS, clear quarantine if prompted: `xattr -dr com.apple.quarantine /path/to/ai-social-mcp`.
- **`go install` (Go 1.27+)**:
  ```sh
  go install github.com/cht123456abc/ai-social-mcp@latest
  ```
- **Build from source**:
  ```sh
  git clone https://github.com/cht123456abc/ai-social-mcp.git
  cd ai-social-mcp
  git checkout v2.16.0
  go build -trimpath -ldflags='-s -w' -o bin/ai-social-mcp .
  ```

### 2. Configure Your MCP Client (stdio)

Add the binary absolute path to Claude Desktop, Cursor, Cherry Studio, Antigravity, or any MCP host:

```json
{
  "mcpServers": {
    "ai-social-mcp": {
      "command": "/path/to/ai-social-mcp",
      "env": {
        "AI_SOCIAL_XHS_MODE": "rod",
        "AI_SOCIAL_DOUYIN_MODE": "rod",
        "AI_SOCIAL_CHANNELS_MODE": "rod",
        "AI_SOCIAL_BILIBILI_MODE": "rod",
        "AI_SOCIAL_X_MODE": "rod",
        "AI_SOCIAL_YOUTUBE_MODE": "rod",
        "AI_SOCIAL_EXTRA_PLATFORMS": "weibo"
      }
    }
  }
}
```

Ask your agent to call `social_inspect`, then `social_account(platform, action="qr")` to scan the QR code directly inside chat.

### Key Environment Variables

| Variable | Description | Default |
|---|---|---|
| `AI_SOCIAL_TOOLS` | Set to `5` on the candidate binary to try the five-tool interface. Unset it to restore the compatibility tools. | 11 compatibility tools |
| `AI_SOCIAL_DATA_DIR` | Data directory for isolated Chrome profiles, `tasks.sqlite`, and `media/` (supports `~/`) | `.local/data` inside repo `bin/`; `~/.ai-social-mcp` for standalone binaries |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS,BILIBILI,X,YOUTUBE}_MODE` | Built-in platform toggle: `rod` (enabled, read-only) or `off` | `rod` |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS}_WRITES` | Set `1` to unlock deterministic write operations (still requires `confirm=true` and unique `key`) | Disabled |
| `AI_SOCIAL_<PREFIX>_PROFILES` | Comma-separated secondary account aliases (e.g. `work,brand` → `xiaohongshu:work`) with isolated profiles, ledgers, and read-only default | Unset |
| `AI_SOCIAL_CONNECTED_WRITES` | For compiled writes on extra platforms only. Comma-separated exact slots such as `demo:work`. Account verification and per-operation confirmation still apply. The slug `xhs` is reserved for the historical browser directory. | Disabled |
| `AI_SOCIAL_EXTRA_PLATFORMS` | Comma-separated slugs for zero-code extra platforms via `social_browser` | Unset |
| `AI_SOCIAL_CDP` | Set `1` to enable loopback-only (`127.0.0.1`) external CDP handoff for developer debugging (`cmd/platform-probe`) | Off |
| `AI_SOCIAL_TZ` | Default timezone for naive timestamps (IANA name, `Local`, or `+08:00`) | `CST (+08:00)` |
| `AI_SOCIAL_CHROME` | Custom Chrome/Chromium executable path | Auto-detected |

### Five-tool candidate

The capability refactor candidate retains all 11 v2.16.0 MCP tools and all legacy operations by default. The current release remains v2.16.0. The candidate is for isolated testing and has yet to ship.

Point an MCP client at the absolute path to `.local/ai-social-mcp-candidate` with `AI_SOCIAL_TOOLS=5` and a separate `AI_SOCIAL_DATA_DIR`. It exposes `social_connect`, `social_inspect`, `social_browser`, `social_run`, and `social_task`. Call `social_inspect` to list platforms, add `platform` to list capabilities, and add `action` to see arguments. Static discovery leaves Chrome stopped. When the arguments are known, call `social_run(platform="xiaohongshu", action="account.profile", args={})` directly. Put capability-specific parameters in `args`.

The candidate registers 43 platform and action pairs across eight sites. Use `post.own.list` and `post.own.search` for your own posts, or `post.list` and `post.search` for Xiaohongshu recommendations and site-wide search. Use `social_inspect(platform, live=true)` to check the current login and write settings on built-in platforms. Deletion, interactions, and notification lists that clear unread status remain on the compatibility interface. Never bypass write safeguards through the browser. See the [migration and live test matrix](docs/capability-audit.md).

`social_run` executes registered capabilities. Use the default compatibility tools for older operations without a corresponding capability. Publishing safeguards were tested with simulated submissions. Obtain explicit authorization for each live write and confirm the account, target, media, and visibility. Writes through built-in capabilities also require the platform write toggle, `confirm=true`, and a unique intent `key`. When an outcome is unknown, check `social_task` and verify using read-only checks. Never resubmit with a different key, account, tool, or channel.

Unset `AI_SOCIAL_TOOLS` and restart MCP to restore the 11 compatibility tools. When rolling back a binary, check compatibility first and keep using the environment's latest task ledger. See the [verification record](docs/capability-refactor.md).

---

## Security & Safety Boundaries

- **Read-only by default**: Every built-in platform and secondary profile starts read-only.
- **Sandboxed `social_browser`**: Disables arbitrary JS `eval`; enforces official domain allowlists on built-in platforms; blocks `file://`, embedded credentials, and private/loopback SSRF on extra platforms (re-verified after redirects); restricts `upload` to regular non-symlink files inside `<data_dir>/media` with `confirm=true`.
- **External CDP off by default**: Only exposed on `127.0.0.1` when `AI_SOCIAL_CDP=1` is explicitly enabled.

---

## Developing capabilities

Each platform declares `Platform()` and its capabilities. `internal/platforms/registry.go` registers all compiled platforms. `internal/creator` provides reusable functions for creator-center sessions, sign-in, reads, publishing, and verification. Keep site-specific identity, post lookup, and receipt helpers in the platform package. `internal/platforms/legacyconfig` preserves historical environment variables, domains, and verification URLs for the original six platforms. Ordinary additions leave it alone. See the [capability development guide](docs/add-capability.md).

Build into the ignored `.local` directory for testing.

```sh
mkdir -p .local
go build -trimpath -ldflags='-s -w' -o .local/ai-social-mcp-candidate .
go test ./internal/app -run 'Test(Stdio|OfflineActions|ResolveDataDir)' -count=1
```

Record simulated and live verification separately. Offline fixtures and simulated submissions cover regressions. Live read-only checks verify real identities and data. Live writes require separate authorization.

---

## License & Disclaimer

- Licensed under the [Apache License 2.0](LICENSE).
- **Disclaimer**: This project is intended solely for personal learning and assisting authorized accounts. It defaults to read-only mode and does not bypass CAPTCHAs, verification challenges, or platform anti-abuse protections. Users are responsible for complying with each platform's Terms of Service and applicable laws.
