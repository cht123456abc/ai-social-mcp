<div align="center">

<img src="assets/logo.png" alt="AI Social MCP Logo" width="96" height="96" />

# AI Social MCP

**Lightweight, self-evolving, highly extensible AI-native social media MCP server**

A single Go binary (~18 MB, 3 direct dependencies, 10 shared MCP tools) driving **<!-- SITE_LIST_EN:START -->Xiaohongshu (RedNote) · Douyin · WeChat Channels · Bilibili · X · YouTube · Reddit · Facebook · Instagram<!-- SITE_LIST_EN:END -->**, plus **zero-code onboarding & zero-compile hot-solidification** (`<data_dir>/sites/<slug>.json`) for any additional platform via a built-in sandboxed browser smart layer (`social_browser`) and integrated `onboard` engine.

![Version](https://img.shields.io/badge/version-v2.3.2-0f172a)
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

Instead of juggling fragile per-platform scripts or heavy Python/Node browser runtimes, AI Social MCP packages built-in multi-platform drivers (including a declarative site engine) into a single ~18 MB Go binary exposing **10 shared MCP tools**, plus a built-in sandboxed browser smart layer (`social_browser`) and single-binary `onboard` CLI that unlocks **zero-code exploration**, **zero-compile hot-solidification** (`<data_dir>/sites/<slug>.json`), and instant self-healing when pages change. All browser profiles, SQLite idempotency ledgers, and media stay strictly local on your machine, running read-only by default.

---

## Why AI Social MCP?

- **Lightweight in both runtime & AI tokens**: Single pure-Go binary (`rod`, `modelcontextprotocol/go-sdk`, `modernc.org/sqlite`), zero Python/Node runtime, Chrome launched on demand and released when idle. All platforms share **10 MCP tools**; QR codes and screenshots are attached via standard `ImageContent` (stripped of raw Base64 from `structuredContent` by default) to keep AI context minimal.
- **Two-layer architecture (Deterministic + Built-in Smart Layer)**:
  - **9 deterministic tools** (`social_inspect`, `social_account`, `social_posts`, `social_search`, `social_interact`, `social_notifications`, `social_analytics`, `social_publish`, `social_task`) with default read-only switches, idempotency keys, SQLite task ledger, persistent cross-process risk cooldowns, and post-publish read-back verification.
  - **1 built-in smart layer (`social_browser`)**: Reuses each platform's isolated logged-in Chrome session in a dedicated tab (`open` / `snapshot` / `screenshot` / `act` / `wait` / `close`). No external Node/Playwright/DevTools MCP required — works out of the box in any stdio MCP client.
- **Three-state extensibility for new platforms**:
  - **State 1 (Zero-code exploration, ≤ 10s)**: Set `AI_SOCIAL_EXTRA_PLATFORMS=weibo,threads` to mount isolated browser sessions usable immediately via `social_browser`.
  - **State 2 (Hot-solidified deterministic read-only, ≤ 30s pure engineering, zero Go/compile required)**: Run `ai-social-mcp onboard capture` + write 1 declarative ~45-line `<data_dir>/sites/<slug>.json` + `ai-social-mcp onboard verify` to hot-load full deterministic read-only tools immediately (no arbitrary JS, strictly read-only, domain-allowlisted, live hot-reloaded without restarting MCP).
  - **State 3 (One-command built-in promotion, ≤ 60s)**: Run `ai-social-mcp onboard promote -platform <slug> -release` to embed `sites/<slug>/site.json`, auto-generate docs/tables/version, run shared-Chrome `-race` tests, rebuild, and release.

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
        "AI_SOCIAL_REDDIT_MODE": "rod",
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
| `AI_SOCIAL_<PREFIX>_MODE` | Platform toggle (built-in & hot-loaded sites): `rod` (enabled, read-only) or `off` | `rod` |
| `AI_SOCIAL_{XHS,DOUYIN,CHANNELS}_WRITES` | Set `1` to unlock deterministic write operations (still requires `confirm=true` and unique `key`) | Disabled |
| `AI_SOCIAL_<PREFIX>_PROFILES` | Comma-separated secondary account aliases (e.g. `work,brand` → `xiaohongshu:work`) with isolated profiles, ledgers, and read-only default | Unset |
| `AI_SOCIAL_EXTRA_PLATFORMS` | Comma-separated slugs for zero-code extra platforms via `social_browser` (auto-upgraded if `<data_dir>/sites/<slug>.json` is added) | Unset |
| `AI_SOCIAL_CDP` | Set `1` to enable loopback-only (`127.0.0.1`) external CDP handoff for developer debugging | Off |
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
