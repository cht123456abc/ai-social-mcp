<p align="center"><img src="assets/logo.png" alt="AI Social MCP" width="88"></p>
<h1 align="center">AI Social MCP · v3.12.0</h1>

<p align="center">
  <strong>Turn your AI agent into a social media assistant.</strong><br>
  Manage multiple accounts, publish across platforms and verify each post with a local MCP server.<br>
  To connect a new site, share its homepage and sign in.
</p>

<p align="center">
  <a href="https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml"><img src="https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0-2563eb" alt="Apache 2.0"></a>
</p>

<p align="center">
  <a href="https://github.com/cht123456abc/ai-social-mcp/releases/latest">Download</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#built-in-publishing">Platforms</a> ·
  <a href="VISION.md">Project vision (中文)</a> ·
  <a href="README.md">中文</a>
</p>

## One video, three platforms

> Post this hiking video on Xiaohongshu, Douyin and WeChat Channels. Write a title for Xiaohongshu and add the #WeekendHike topic. Keep the Douyin post private and make the other two public.

Your agent checks each account, uploads the video, sets the audience and checks the resulting posts. If the connection drops just after submission on WeChat Channels, the reply might look like this.

| Platform | Post settings | Example result |
| --- | --- | --- |
| Xiaohongshu | Public · “A weekend hike above the clouds” · #WeekendHike | **Verified** |
| Douyin | Only me | **Verified** |
| WeChat Channels | Public · Location hidden | **Unverified**. Connection lost after submission. |

Ask **“Check that WeChat Channels post again.”** Your agent uses the local task record to run a read-only check. If the evidence is still inconclusive, the post stays unverified and the agent won’t submit it again.

## Why AI Social MCP?

- **Lightweight.** One Go executable exposes five MCP tools and launches Chrome on demand. In [offline tests](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/operations.md) with all inputs supplied, each task took **one tool call** to publish and verify. The tests covered image and video posts on Xiaohongshu and video posts on Douyin and WeChat Channels.
- **Workflows that improve over time.** When a site changes, your agent can pick up the task from the current page. The steps that worked can guide a repair. You can also choose to turn recurring tasks into built-in workflows.
- **Extensible.** Connect a site without writing an integration. Your agent can try to find a submission form, check the rules or look up a submission. What it can do depends on the page and your account permissions.

## More ways to use it

| Task | Try asking |
| --- | --- |
| Separate work and personal accounts | “Connect my work account on Douyin under the profile `douyin:work`.” |
| Review your posts | “List the titles of my recent Xiaohongshu posts, newest first.” |
| Publish a text post on X | “Post ‘See you at the trailhead at 8 on Saturday!’ from my work account on X.” |
| Explore a new community | “Here’s the community homepage. Help me connect.” After signing in, ask “What are the photo requirements for submitting a trip report?” |

## Built-in publishing

These workflows ship with the server. For other tasks, such as listing posts or exploring a new site, your agent can try working directly with the page.

| Platform | Content | Audience |
| --- | --- | --- |
| Xiaohongshu `xiaohongshu` | 1–18 images or one video. Supports topics, originality and AI disclosures. | Public, only me or mutual followers |
| Douyin `douyin` | MP4 video | Public or only me |
| WeChat Channels `wechat_channels` | MP4 video, posted immediately with location hidden | Public |
| X `x` | One text post, published immediately. Up to 280 characters, subject to the editor’s limit. | Default account audience |

## Quick start

You need Chrome or Chromium and an MCP client that supports local stdio servers and structured results.

### 1. Download and unpack

Choose the archive for your system from [GitHub Releases](https://github.com/cht123456abc/ai-social-mcp/releases/latest). Keep the extracted folder intact.

| macOS (Apple silicon) | macOS (Intel) | Linux x64 | Windows x64 |
| --- | --- | --- | --- |
| `darwin_arm64` | `darwin_amd64` | `linux_amd64` | `windows_amd64` |

### 2. Configure your MCP client

If your client uses `mcpServers`, merge the following entry into its configuration. Replace both paths with absolute paths and add `.exe` to the executable name on Windows. Keep the data directory outside the extracted folder and reuse it across upgrades.

```json
{
  "mcpServers": {
    "ai-social-mcp": {
      "command": "/absolute/path/ai-social-mcp",
      "env": {
        "AI_SOCIAL_DATA_DIR": "/absolute/path/social-data"
      }
    }
  }
}
```

If your client supports local project instructions, point it to [AGENTS.md](AGENTS.md) in the extracted folder.

### 3. Sign in and try a read-only task

Reconnect the server and ask **“Connect my Xiaohongshu account.”** Sign in yourself, then close all browser windows opened for this connection. Once connected, try **“Show me my recent Xiaohongshu posts.”**

### 4. Enable publishing when ready

Writes are off by default. Replace the `env` object above, update the path and profiles, then reconnect. This example enables writes for your default Xiaohongshu account and your Douyin work account. Your default Douyin account stays read-only.

```json
{
  "AI_SOCIAL_DATA_DIR": "/absolute/path/social-data",
  "AI_SOCIAL_CONNECTED_WRITES": "xiaohongshu,douyin:work"
}
```

An explicit request to publish authorizes that post. For a preview, say **“Draft the caption only. Don’t upload or publish anything.”** See [account settings (Chinese)](docs/configuration.md#账号和配置) for the scope of standing authorization and how to revoke it.

## How it works

```mermaid
flowchart TD
    A[Check account, target and permissions] --> B{Built-in workflow?}
    B -->|Yes| C[Run workflow]
    B -->|No| D[Agent explores the page]
    C -->|Interrupted and handoff allowed| D
    C --> E[Verify the outcome]
    D --> E
    E --> F[Report results and open items by platform]
    F -.->|Successful handoff with developer access| G[Repair and test offline]
```

**Can the agent finish a post after a site redesign?**

An agent can take over an interrupted post only if nothing was submitted, the original authorization is still valid and the tool allows the handoff. The agent reports the outcome first. With source access and development permissions, it can then repair the workflow and test the fix on an isolated page.

**Can a recurring task become a built-in workflow?**

If one profile completes three distinct tasks of the same kind through exploration in a rolling 30-day period, the server suggests a built-in workflow. For example, checking three different submissions counts. Checking one submission three times counts only once. Adding the workflow requires your consent, source access and development permissions.

## Security and privacy

- Each profile has its own browser session and write permissions. You handle sign-in, verification challenges and permission prompts.
- Keep the local data directory private. It holds your browser profiles and task history. Your AI client receives tool results and any screenshots it requests.
- Filling out a form can upload media or trigger autosave. The agent submits once and uses read-only checks if the outcome is unclear. See [security guidance (Chinese)](SECURITY.md).

## Development and contributions

Install Go 1.27.5+ and build from source, then point your client’s `command` at the executable.

```sh
git clone https://github.com/cht123456abc/ai-social-mcp.git
cd ai-social-mcp
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/ai-social-mcp .
```

[Add a capability (Chinese)](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/add-capability.md) · [Contributing (Chinese)](https://github.com/cht123456abc/ai-social-mcp/blob/main/CONTRIBUTING.md) · [Report an issue or suggest a platform](https://github.com/cht123456abc/ai-social-mcp/issues/new/choose) · [Release notes](https://github.com/cht123456abc/ai-social-mcp/releases) · [Apache 2.0](LICENSE)
