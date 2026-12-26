<p align="center"><img src="assets/logo.png" alt="AI Social MCP" width="88"></p>
<h1 align="center">AI Social MCP · v3.12.0</h1>

<p align="center">
  <strong>AI-native social media automation across accounts and platforms</strong><br>
  Give your AI agent a campaign brief. It can tailor content to each audience,<br>
  publish across channels and explore new sites as your network grows.
</p>

<p align="center">
  <a href="https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml"><img src="https://github.com/cht123456abc/ai-social-mcp/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0-2563eb" alt="Apache 2.0"></a>
</p>

<p align="center">
  <a href="https://github.com/cht123456abc/ai-social-mcp/releases/latest">Download</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#connect-platforms-and-accounts">Platforms and accounts</a> ·
  <a href="VISION.md">Project vision (中文)</a> ·
  <a href="README.md">中文</a>
</p>

## One campaign, a different job for each account

Imagine launching a seasonal latte across a chain of coffee shops. Share the product description, tasting schedule and media with your AI agent, then explain what each account should cover.

> We’re launching the osmanthus latte this week. Use the product photos on our brand accounts and explain why we chose osmanthus. For each participating shop, use its own video and include the tasting time and address. Show me the drafts by account first.

Once you’ve reviewed the copy, follow up in the same conversation.

> Publish the versions I edited. Hold the Hangzhou post until the video is ready. Tell me which assets we still need.

**You set the goal and decide what each account is for.** Your AI client uses the material you share to select media and write copy for each audience. AI Social MCP runs locally and gives your agent access to the right accounts so it can navigate sites, upload media and publish.

## Day-to-day work and new channels

- **Review recent content.** “Group this week’s posts by shop. Which locations haven’t mentioned the tasting yet?”
- **Try a new channel.** “Here’s the homepage of a local community site. Help me connect.” Once signed in, ask “Can businesses promote tastings here? Find the rules and adapt our invitation.”
- **Follow up on submissions.** “Check our last submission in the community dashboard. What do we need to add based on the editor’s feedback?”

**Automate the weekly review.** If your AI client supports scheduled tasks, ask it to start the review every Monday. The client handles scheduling. Your agent uses AI Social MCP on your computer to access each account.

## Connect platforms and accounts

**Multiple accounts on one platform.** Ask your agent to “Connect the Douyin brand account as `douyin:brand`.” Then connect the Hangzhou shop as `douyin:hangzhou`. Each profile has its own login and publishing permissions.

**Add a platform.** Share the official homepage and sign in. Your agent can explore the site without a custom integration. Tasks such as looking up posts or submitting content depend on the site, the current page and your account permissions.

<details>
<summary><strong>Built-in publishing workflows and supported formats</strong></summary>

For these common tasks, the server runs the workflow directly so your agent can skip figuring out the page each time.

| Platform | Built-in publishing |
| --- | --- |
| Xiaohongshu `xiaohongshu` | 1–18 images or one video. Supports topics, originality and AI disclosures. Public, only me or mutual followers. |
| Douyin `douyin` | MP4 video. Public or only me. |
| WeChat Channels `wechat_channels` | MP4 video, posted immediately to the public with location hidden. |
| X `x` | One text post, published immediately to the account’s default audience. Up to 280 characters, subject to the editor’s limit. |

</details>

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

Writes are off by default. Replace the `env` object above, update the path and profiles, then reconnect. This example enables writes for your default Xiaohongshu account and the Hangzhou shop on Douyin. The Douyin brand account stays read-only.

```json
{
  "AI_SOCIAL_DATA_DIR": "/absolute/path/social-data",
  "AI_SOCIAL_CONNECTED_WRITES": "xiaohongshu,douyin:hangzhou"
}
```

An explicit request to publish authorizes that post. For a preview, say **“Draft the caption only. Don’t upload or publish anything.”** See [account settings (Chinese)](docs/configuration.md#账号和配置) for the scope of standing authorization and how to revoke it.

## How workflows grow with your accounts

On a new community site, your agent can explore the dashboard to find the status of a submission. If you check often, you can turn that task into a built-in workflow so the agent can skip searching for the right page next time.

```mermaid
flowchart TD
    A[Campaign brief and media] --> B[Agent plans by channel and account]
    B -->|Routine task| C[Run built-in workflow]
    B -->|New site or task| D[Explore the site]
    C -->|Page changed and handoff allowed| D
    C --> E[Summarize progress and next steps]
    D --> E
    D -.->|With your consent| F[Develop a reusable workflow]
```

**Keep routine work lightweight.** One Go executable provides five MCP tools and starts Chrome on demand. In [offline tests](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/operations.md) with all inputs supplied, each publishing task took one tool call. The tests covered image and video posts on Xiaohongshu and video posts on Douyin and WeChat Channels.

**Turn recurring work into a built-in workflow.** For example, if your agent successfully checks three different submissions by exploring the site on the same profile within 30 days, the server suggests making that task a built-in workflow. You decide whether to develop it.

**Adapt to site changes.** If a workflow breaks, your agent can try to take over on the current page. For a post, it must first confirm that nothing was submitted, the original authorization is valid and the tool allows the handoff. After reporting the outcome, the agent can use the steps that worked to repair the workflow and test it offline.

Both installation options support exploration and handoff. Adding or repairing a built-in workflow requires source access and development permissions.

## Security and privacy

- Each profile has its own browser session and write permissions. You handle sign-in, verification challenges and permission prompts.
- Keep the local data directory private. It holds your browser profiles and task history. Your AI client receives tool results and any screenshots it requests.
- Filling out a form can upload media or trigger autosave. If the connection drops after submission, your agent checks for the post without resubmitting it. See [security guidance (Chinese)](SECURITY.md).

## Development and contributions

Install Go 1.27.5+ and build from source, then point your client’s `command` at the executable.

```sh
git clone https://github.com/cht123456abc/ai-social-mcp.git
cd ai-social-mcp
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/ai-social-mcp .
```

[Add a capability (Chinese)](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/add-capability.md) · [Contributing (Chinese)](https://github.com/cht123456abc/ai-social-mcp/blob/main/CONTRIBUTING.md) · [Report an issue or suggest a platform](https://github.com/cht123456abc/ai-social-mcp/issues/new/choose) · [Release notes](https://github.com/cht123456abc/ai-social-mcp/releases) · [Apache 2.0](LICENSE)
