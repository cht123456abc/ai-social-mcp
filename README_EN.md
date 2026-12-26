<p align="center"><img src="assets/logo.png" alt="AI Social MCP" width="88"></p>
<h1 align="center">AI Social MCP · v3.13.0</h1>

<p align="center">
  <strong>AI-native social media automation across accounts and platforms</strong><br>
  Manage your accounts in natural language. Let AI distribute content, gather information and handle routine tasks in workflows you design.
</p>

<p align="center"><strong>AI-native · Lightweight · Self-improving · Extensible</strong></p>

<p align="center">
  <a href="https://github.com/cht123456abc/ai-social-mcp/releases/latest">Download</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="VISION.md">Project vision (中文)</a> ·
  <a href="README.md">中文</a>
</p>

## Key features

### AI-native

Run your social media accounts from the AI client you already use. Describe your goal and your agent plans the work, chooses the tools and carries out each task.

Combine AI agents, scheduled tasks, knowledge bases and other MCP tools to automate your workflow from content creation to publishing across platforms.

### Lightweight

One Go executable provides five MCP tools. It runs locally and starts the browser on demand.

Built-in workflows handle routine operations directly, reducing context usage, reasoning costs and tool calls.

### Self-improving

- **Explore new tasks.** Your agent inspects the current page to find a way to complete an unfamiliar task.
- **Repair workflows.** If a site redesign breaks a workflow, your agent can take over and use the steps that worked to repair it.
- **Reuse what works.** With your consent, your agent can turn recurring tasks into built-in workflows.

Adding or repairing built-in workflows requires source access and development permissions.

### Extensible

Share a site’s official homepage and sign in to connect a new platform. You can start exploring without writing an integration.

Manage accounts independently across platforms and add new sites and capabilities as your needs change.

## Use cases

| Task | What you can do |
| --- | --- |
| Content distribution | Tailor image, video and text posts to each platform and audience |
| Multi-account management | Run different content strategies across accounts and platforms |
| Research | Look up posts, browse content and gather public information |
| Performance analysis | Collect data your accounts can access and use AI to organize and analyze it |
| Recurring tasks | Schedule routine work through your AI client |
| Custom workflows | Connect local files, knowledge bases and other tools |

Some tasks rely on your agent exploring the site or using external tools. What it can do depends on the page and your account permissions.

## How it works

```mermaid
flowchart TD
    A[Describe your goal] --> B[AI agent]
    B --> C[AI Social MCP]
    C --> D[Built-in workflows]
    C --> E[Agent explores the site]
    D --> F[Multiple platforms and accounts]
    E --> F
    E -.->|Extend and repair| D
```

Built-in workflows handle routine tasks efficiently. Your agent adapts to changes and explores unfamiliar tasks.

## Platform support

You can connect new platforms through their official websites. The following publishing workflows are built in.

| Platform | Image posts | Video | Text only |
| --- | :---: | :---: | :---: |
| Xiaohongshu | ✓ | ✓ | — |
| Douyin | — | ✓ | — |
| WeChat Channels | — | ✓ | — |
| X | — | — | ✓ |

Your agent can also explore other platforms and tasks. You can add built-in support as needed.

## Quick start

### 1. Download and install

You need Chrome or Chromium and an MCP client that supports local stdio servers and structured results.

Download the archive for your system from [GitHub Releases](https://github.com/cht123456abc/ai-social-mcp/releases/latest). Keep the extracted folder intact.

Available for macOS (Apple silicon and Intel), Windows x64 and Linux x64.

### 2. Configure MCP

If your client supports `mcpServers`, add the following configuration and replace both paths with absolute paths on your computer.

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

On Windows, add `.exe` to the executable name. Keep the data directory outside the extracted folder for easier upgrades.

### 3. Connect an account

Reconnect the MCP server and ask your agent to connect an account.

> Connect my Xiaohongshu account.

You can also provide the homepage of a new platform.

> Help me connect to this site. Its official homepage is https://example.com/

Sign in through the browser, then close all windows opened for this connection.

### 4. Enable writes

Writes are off by default. To publish, add the profiles you need to `env`.

```json
{
  "AI_SOCIAL_DATA_DIR": "/absolute/path/social-data",
  "AI_SOCIAL_CONNECTED_WRITES": "xiaohongshu,douyin,wechat_channels,x"
}
```

Keep only the profiles that need write access. For additional accounts, use the full profile name, such as `douyin:work`. Reconnect the server after making changes.

See the [configuration guide (Chinese)](docs/configuration.md) for more options.

## Security and privacy

- Login sessions and task history stay on your computer.
- Each account has a separate browser profile and its own write permissions.
- You control sign-in, verification and authorization.
- If the outcome of a submission is unclear, your agent checks without resubmitting.

Your AI client receives tool results and any screenshots it requests. See the [security guide (Chinese)](SECURITY.md) for details.

## Development and contributions

Install Go 1.27.5+ and build from source.

```sh
git clone https://github.com/cht123456abc/ai-social-mcp.git
cd ai-social-mcp
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/ai-social-mcp .
```

Contributions are welcome, including new platforms, capabilities and examples of automation workflows.

[Extension guide (Chinese)](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/add-capability.md) · [Contributing (Chinese)](https://github.com/cht123456abc/ai-social-mcp/blob/main/CONTRIBUTING.md) · [Report an issue](https://github.com/cht123456abc/ai-social-mcp/issues) · [Apache 2.0](LICENSE)
