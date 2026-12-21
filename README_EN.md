<div align="center">

<img src="assets/logo.png" alt="AI Social MCP" width="88" />

# AI Social MCP

**Ask your AI assistant to research topics, compare posts and manage your social accounts.**

Xiaohongshu · Douyin · WeChat Channels · Bilibili · X · YouTube · Reddit · GitHub

[![Release](https://img.shields.io/github/v/release/cht123456abc/ai-social-mcp)](https://github.com/cht123456abc/ai-social-mcp/releases/latest)
[![CI](https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache_2.0-blue)](LICENSE)

[Download](https://github.com/cht123456abc/ai-social-mcp/releases/latest) · [Quick start](#quick-start) · [Platforms](#platforms) · [Configuration](docs/configuration-en.md) · [中文](README.md)

</div>

> Compare my five most recent posts on Douyin and Bilibili. Group titles and engagement metrics by platform, mark missing data as unavailable, and suggest topics worth revisiting.

**AI Social MCP** is a local MCP server that gives your assistant access to social sites through dedicated Chrome profiles on your computer. It can verify the signed-in account, read visible metrics and bring the results back into your conversation. You can also ask it to check media and visibility before you approve a post.

- **One download.** A single Go executable for macOS, Linux or Windows. Bring Chrome or Chromium. No Python, Node.js or separate database server required.
- **Five tools, 43 platform actions.** Your assistant can look up parameters as needed or call a known action directly. In [simulated tasks](docs/capability-audit.md), the v2.17.0 five-tool interface transferred about 31–38% fewer protocol bytes on first use than v2.16.0. Billing depends on your client and model.
- **You control publishing.** Browser profiles, media and task records live on your machine. Built-in publishing starts disabled. If a submission is uncertain, you can check its status by task ID.
- **Connect another site without writing code.** Register its homepage with `social_connect` and use the browser for queries. Frequent tasks can later become reusable actions.

## Quick start

### 1. Download the executable

Pick an archive from [GitHub Releases](https://github.com/cht123456abc/ai-social-mcp/releases/latest) and extract it. You can verify the archive against `SHA256SUMS.txt` on the same release page.

| System | Look for |
|---|---|
| macOS · Apple silicon / Intel | `darwin_arm64` / `darwin_amd64` |
| Linux · x86-64 | `linux_amd64` |
| Windows · x86-64 | `windows_amd64` |

<details>
<summary>Install from source · Go 1.27.5+</summary>

```sh
go install github.com/cht123456abc/ai-social-mcp@v2.17.0
```

</details>

### 2. Connect your MCP client

Add this server to a client that supports local stdio. Replace `command` with the **absolute path** to the extracted executable, including `.exe` on Windows. This example enables five-tool mode.

```json
{
  "mcpServers": {
    "ai-social-mcp": {
      "command": "/absolute/path/to/ai-social-mcp",
      "env": { "AI_SOCIAL_TOOLS": "5" }
    }
  }
}
```

<details>
<summary>Using Codex with config.toml</summary>

```toml
[mcp_servers.ai-social-mcp]
command = "/absolute/path/to/ai-social-mcp"
env = { AI_SOCIAL_TOOLS = "5" }
```

If the server already exists, update its entry and keep your other environment variables.

</details>

### 3. Try a query without signing in

Restart the MCP server and try this prompt.

> Use social_inspect to list the actions available for Xiaohongshu without opening a browser.

Look for `account.profile`, `post.search` and `post.publish`. This lists supported actions. The service checks login and permissions when you use them.

Then try your own account.

> Check my Xiaohongshu account. If sign-in is required, show me the QR code. Once I’m signed in, read my display name and follower count without making any changes.

## Platforms

v2.17.0 registers **43 platform and action pairs across eight sites**. The first six are preconfigured. Connect Reddit and GitHub before first use. Available data depends on permissions, page layout and loaded content.

| Platform | What you can ask for | Built-in publishing |
|---|---|---|
| [Xiaohongshu / RedNote](docs/xiaohongshu.md) | Profile, recommendations, site-wide search, post details, account and post analytics, unread counts | Image posts and video |
| [Douyin](docs/douyin.md) | Your posts, title search on the current page, details, post metrics, unread indicator | Public or private video |
| [WeChat Channels](docs/wechat_channels.md) | Your posts, current-page search, details, post metrics, unread indicator | Public video |
| [Bilibili](docs/bilibili.md) · [X](docs/x.md) | Profile, your posts, current-page search, post metrics, unread indicator | — |
| [YouTube](docs/youtube.md) | Channel profile, videos, Shorts, live streams, video metrics and 28-day overview | — |
| Reddit | Your display name and follower count | — |
| GitHub | Public repository description and topics | — |

**Two more prompts to try**

> Search Xiaohongshu for “周末轻徒步” (weekend hikes). Suggest three story ideas based on the results and cite the titles that inspired each idea. Don’t like or save anything.

> Review the last 28 days on my YouTube channel. Group videos, Shorts and live streams separately. Flag metrics that aren’t directly comparable.

### Connect another site

Ask your assistant to “Connect GitHub using `https://github.com/`”. It calls `social_connect` once. Sign in if needed, then close all windows opened for this connection. A successful connection records the site. The actual task checks your login when needed.

Next ask, “Read the description and topics for golang/go.” On sites without dedicated actions, `social_browser` can explore public pages and pages you authorize. Site challenges, permissions and layout changes can limit results.

### The five tools

| Tool | Purpose |
|---|---|
| `social_connect` | Register a site or sign in again |
| `social_inspect` | Discover actions and parameters, check an account or release a session |
| `social_run` | Run an action such as `account.profile` or `post.own.list` |
| `social_browser` | Explore other queries in a dedicated tab |
| `social_task` | Check a submission or verify a supported task without resubmitting |

**Upgrading?** Without `AI_SOCIAL_TOOLS`, the server exposes 11 compatibility tools. Use that mode for deletion, Xiaohongshu interactions and notification lists that mark items as read. Remove the variable and restart with the same data directory. Platform guides use compatibility tools such as `social_posts`.

## Data and publishing

- Standalone downloads use `~/.ai-social-mcp` by default. Builds in the repository’s `bin/` directory use `.local/data`. Override with `AI_SOCIAL_DATA_DIR`. Accounts have separate browser profiles. Tool results go to your MCP client, so check how your client and model provider handle data.
- Verify the account, target, media and visibility before publishing. Built-in writes require the appropriate switch, authorization for that action, `confirm=true` and a unique `key`. Browser interactions can also change account state. Never use them to bypass write protections.
- **Do not resubmit** after an interruption, `unknown` or `verify_first`. Check the original task ID with `social_task`. Keep the latest ledger through upgrades and rollbacks. Use only authorized accounts and follow each platform’s rules.

[Accounts and configuration](docs/configuration-en.md) · [Security policy](SECURITY.md) · [Live and simulated test coverage](docs/capability-audit.md)

## Turn frequent tasks into reusable actions

When your assistant reports three successful browser tasks of the same kind on one profile within 30 days, the server prompts it to ask whether you want a dedicated action. With your approval, a coding agent with source access can implement, test and rebuild it. The running server never rewrites itself.

For example, adding GitHub’s `repository.topics` took changes to just three files in the platform directory. Start with the [development guide](docs/add-capability.md) and [GitHub example](internal/platforms/github/platform.go).

[Contribute](CONTRIBUTING.md) · [Vision](VISION.md) · [Roadmap](ROADMAP.md) · [Report an issue](https://github.com/cht123456abc/ai-social-mcp/issues) · [Apache 2.0](LICENSE)
