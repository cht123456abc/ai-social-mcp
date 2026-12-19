<div align="center">

<img src="assets/logo.png" alt="AI Social MCP Logo" width="96" height="96" />

# AI Social MCP

**Lightweight, self-evolving, highly extensible AI-native social media MCP server**

A single Go binary (~18 MB, 3 direct dependencies, 10 shared MCP tools) driving **Xiaohongshu (RedNote) · Douyin · WeChat Channels · Bilibili · X · YouTube**, plus **zero-code onboarding for any additional platform** via a built-in sandboxed browser smart layer (`social_browser`).

![Version](https://img.shields.io/badge/version-v2.8.0-0f172a)
![License](https://img.shields.io/badge/license-Apache--2.0-0284c7)
![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)
![Binary](https://img.shields.io/badge/binary-~18%20MB-16a34a)
![Deps](https://img.shields.io/badge/direct%20deps-3-2563eb)
![Tools](https://img.shields.io/badge/MCP%20tools-10-7c3aed)
![Safety](https://img.shields.io/badge/default-read--only-f59e0b)

[简体中文](README.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [License](LICENSE)

</div>

---

## Overview

**AI Social MCP** is a **local-first, cross-platform social media MCP server** built for AI agents (Claude Desktop, Cursor, Cherry Studio, Antigravity, and any stdio MCP host). It gives agents a unified, token-efficient, and safety-guarded interface to inspect accounts, research feeds, read creator analytics, and perform explicitly authorized publishing across platforms.

Instead of juggling fragile per-platform scripts or heavy Python/Node browser runtimes, AI Social MCP packages **Xiaohongshu (RedNote), Douyin, WeChat Channels, Bilibili, X, and YouTube** into a single ~18 MB Go binary exposing **10 shared MCP tools**, plus a built-in sandboxed browser smart layer (`social_browser`) that unlocks **zero-code onboarding for any additional platform** and resilient fallback when pages change. All browser profiles, SQLite idempotency ledgers, and media stay strictly local on your machine, running read-only by default.

---

## Why AI Social MCP?

- **Lightweight in both runtime & AI tokens**: Single pure-Go binary (`rod`, `modelcontextprotocol/go-sdk`, `modernc.org/sqlite`), zero Python/Node runtime, Chrome launched on demand and released when idle. All platforms share **10 MCP tools**; QR codes and screenshots are attached via standard `ImageContent` (stripped of raw Base64 from `structuredContent` by default) to keep AI context minimal.
- **Two-layer architecture (Deterministic + Built-in Smart Layer)**:
  - **9 deterministic tools** (`social_inspect`, `social_account`, `social_posts`, `social_search`, `social_interact`, `social_notifications`, `social_analytics`, `social_publish`, `social_task`) with default read-only switches, idempotency keys, SQLite task ledger, persistent cross-process risk cooldowns, and post-publish read-back verification.
  - **1 built-in smart layer (`social_browser`)**: Reuses each platform's isolated logged-in Chrome session in a dedicated tab (`open` / `snapshot` / `screenshot` / `act` / `wait` / `close`). No external Node/Playwright/DevTools MCP required — works out of the box in any stdio MCP client.
- **Two-stage extensibility for new platforms**:
  - **Stage 1** uses one `social_account` call to connect a new platform. Use `social_browser` for subsequent tasks. Existing `AI_SOCIAL_EXTRA_PLATFORMS` settings still work.
  - **Stage 2 (Optional deterministic codification)**: Once high-frequency flows stabilize, developers can run `cmd/platform-probe` to collect PII-sanitized DOM/API clues and reuse `internal/creator` (~80 lines per creator-studio platform) without adding new MCP tools.

### Connect a platform in v2.8.0

Starting with v2.8.0, Reddit uses the standard connection flow and `social_browser` for subsequent operations.

For a registered site, call `social_account` with `{"action":"connect","platform":"demo_site"}`. Tool discovery lists up to 12 registered platform identifiers without URLs or account details. The stored homepage works for all registered sites, including those omitted from the list. A new headless Chrome process checks the saved profile. Two consistent positive observations complete the call with `data.silent=true`. Inconclusive checks fall back to the visible flow.

For a first connection, supply the official HTTPS origin.

```json
{"action":"connect","platform":"demo_site","url":"https://demo.example/"}
```

If the guide asks whether you were already signed in when the site opened, choose **打开时已登录** only if your account was visible immediately. This option requires an existing Chrome profile and an inconclusive check on the official site. The guide rechecks the site before accepting your answer.

Choose **需要登录** to sign in, or **我刚刚登录，重新检查** if you just signed in. If automatic detection stalls on the sign-in screen, select **我已登录**. New sign-ins always restart Chrome with the same profile. If asked, choose **仍已登录** only if your account remains visible without signing in again. Otherwise select **无法确认**. The windows close automatically.

Success requires `state=ok` and `data.login=verified`. Text-only clients receive `ok login=verified` on success. The result identifies automatic or human confirmation. The existing local SQLite database stores the platform and origin. Login data stays in the default isolated Chrome profile. Subsequent checks can omit `url`. External CDP is unsupported for connect. The guide counts down the remaining connection time (up to five minutes). Clients may interrupt earlier. Transient window read errors get up to two retries. Diagnostics distinguish cancellation, interruption, timeout and window errors by phase. Failed checks keep the profile and do not restart the workflow. No post inspection, new driver or MCP restart is needed.

Server time in milliseconds is reported as `elapsed_ms`, with `active_ms` excluding the combined login and review wait `wait_ms`. Local `diagnostics.connect_timing` also records initial navigation, login wait (including automatic detection), restart and verification excluding waits, and manual review. From v2.7.0, `login_method` distinguishes silent checks, existing login confirmation, automatic detection and manual continuation. The `verification` field identifies the final evidence.

---

## Quick Start

Requires local Chrome/Chromium (auto-detected on macOS / Linux / Windows, or override via `AI_SOCIAL_CHROME`).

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
| `AI_SOCIAL_DATA_DIR` | Data directory for isolated Chrome profiles, `tasks.sqlite`, and `media/` (supports `~/`) | `.local/data` inside repo `bin/`; `~/.ai-social-mcp` for standalone binaries |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS,BILIBILI,X,YOUTUBE}_MODE` | Built-in platform toggle: `rod` (enabled, read-only) or `off` | `rod` |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS}_WRITES` | Set `1` to unlock deterministic write operations (still requires `confirm=true` and unique `key`) | Disabled |
| `AI_SOCIAL_<PREFIX>_PROFILES` | Comma-separated secondary account aliases (e.g. `work,brand` → `xiaohongshu:work`) with isolated profiles, ledgers, and read-only default | Unset |
| `AI_SOCIAL_EXTRA_PLATFORMS` | Comma-separated slugs for zero-code extra platforms via `social_browser` | Unset |
| `AI_SOCIAL_CDP` | Set `1` to enable loopback-only (`127.0.0.1`) external CDP handoff for developer debugging (`cmd/platform-probe`) | Off |
| `AI_SOCIAL_TZ` | Default timezone for naive timestamps (IANA name, `Local`, or `+08:00`) | `CST (+08:00)` |
| `AI_SOCIAL_CHROME` | Custom Chrome/Chromium executable path | Auto-detected |

---

## Security & Safety Boundaries

- **Read-only by default**: Every built-in platform and secondary profile starts read-only.
- **Sandboxed `social_browser`**: Disables arbitrary JS `eval`; enforces official domain allowlists on built-in platforms; blocks `file://`, embedded credentials, and private/loopback SSRF on extra platforms (re-verified after redirects); restricts `upload` to regular non-symlink files inside `<data_dir>/media` with `confirm=true`.
- **External CDP off by default**: Only exposed on `127.0.0.1` when `AI_SOCIAL_CDP=1` is explicitly enabled.

---

## License & Disclaimer

- Licensed under the [Apache License 2.0](LICENSE).
- **Disclaimer**: This project is intended solely for personal learning and assisting authorized accounts. It defaults to read-only mode and does not bypass CAPTCHAs, verification challenges, or platform anti-abuse protections. Users are responsible for complying with each platform's Terms of Service and applicable laws.
