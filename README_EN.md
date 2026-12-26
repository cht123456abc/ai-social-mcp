<p align="center"><img src="assets/logo.png" alt="AI Social MCP" width="88"></p>

# AI Social MCP · v3.12.0

**Publish to Xiaohongshu, Douyin, WeChat Channels and X in one conversation. See which posts your AI could verify on each platform.**

[Download](https://github.com/cht123456abc/ai-social-mcp/releases/latest) · [Quick start](https://github.com/cht123456abc/ai-social-mcp/blob/main/README_EN.md#quick-start) · [Project vision (Chinese)](VISION.md) · [中文](README.md)

> “Post this hiking video on all three platforms. Write a title for Xiaohongshu, add the weekend hiking topic and make it public. Keep the Douyin post private and publish publicly on WeChat Channels.”

AI Social MCP runs on your computer. Describe the post once. Your AI uses the right account on each platform to upload the media, fill in the caption, set the audience and check the resulting post.

**What if the connection drops after submission?** Suppose Xiaohongshu and Douyin are verified but WeChat Channels never returns a receipt. You get the first two results while the third stays unverified. Ask “Check that WeChat Channels post again.” Your AI uses the local task record to check without resubmitting.

## Choosing an MCP server

| What you want to do | Where to start |
| --- | --- |
| Publish the same media across platforms with different accounts and audiences | **AI Social MCP** runs locally and tracks each post through verification. Your AI can take over if a page changes. |
| Schedule posts across channels on a shared calendar | [Postiz](https://docs.postiz.com/general/introduction) provides scheduling and content management. |
| Search Xiaohongshu notes, read comments and join discussions | [xiaohongshu-mcp](https://github.com/xpzouying/xiaohongshu-mcp) offers tools specific to Xiaohongshu. |
| Navigate websites, inspect page snapshots and fill in forms | [Playwright MCP](https://github.com/microsoft/playwright-mcp) provides general browser controls. |

## Three design principles

### Lightweight

One Go executable exposes five MCP tools and starts Chrome on demand. Built-in workflows spare your AI from reading and reasoning through each page. In [offline tests](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/operations.md), each of four workflows took **one tool call** to publish and verify with all inputs supplied. These covered image and video posts on Xiaohongshu and video posts on Douyin and WeChat Channels.

### Self-improving

**Repair existing workflows.** If a redesign breaks a workflow, your AI can take over once it confirms that nothing was submitted and the original authorization still holds. After reporting the result, an agent with source access and development permissions can repair the workflow using the steps that worked and test the fix on an isolated page.

**Turn recurring tasks into features.** Say you often ask your AI to check the status of a submission. After three successful checks on different submissions within 30 days on the same account, the server suggests building in that workflow. An agent needs your consent, source access and development permissions to add it.

### Extensible

Share a new site's official homepage, sign in and ask “What are this community’s latest submission rules?” You can connect and explore without writing code. What works depends on the page and your account permissions. Developers can [add a platform package](https://github.com/cht123456abc/ai-social-mcp/blob/main/docs/add-capability.md) and reuse the existing account, authorization and task history features.

## Built-in publishing support

| Platform | Content | Audience |
| --- | --- | --- |
| Xiaohongshu | 1–18 images or one video, with topics, originality and AI disclosures | Public, private or mutual followers |
| Douyin | MP4 video | Public or private |
| WeChat Channels | MP4 video, published immediately with location hidden | Public |
| X | One text post, published immediately | Default account audience |

**Keep accounts separate.** Give work and personal accounts separate browser profiles. Enable posting for work while keeping your personal account read-only.

## Quick start

Install Chrome or Chromium and use an MCP client that supports local stdio servers and structured results.

1. [Download and unpack](https://github.com/cht123456abc/ai-social-mcp/releases/latest) the archive for macOS (Apple silicon or Intel), Linux x64 or Windows x64. Keep the directory together.
2. Add the JSON below to your client’s MCP configuration. Replace both paths with absolute paths. Use `.exe` on Windows. Keep the data directory outside the unpacked folder and reuse it across upgrades.
3. Reconnect MCP and ask **“Connect my Xiaohongshu account.”** Sign in and close all windows opened for this connection. Try “Show me my recent notes.”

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

**Enable writes when ready.** Writes are off by default. Add `"AI_SOCIAL_CONNECTED_WRITES": "xiaohongshu,douyin,wechat_channels,x"` to `env`, keep only the profiles you need and reconnect. Use the full name for a secondary profile, such as `douyin:work`. Asking to publish authorizes that post. Ask for a draft if you only want a preview.

For standing authorization, set `AI_SOCIAL_AUTO_CONFIRM` to `1` for the enabled profiles. Using `*` alone for `AI_SOCIAL_CONNECTED_WRITES` includes every current and future profile. Only enable these settings for trusted clients.

If your client supports local instructions, point it to `AGENTS.md` in the unpacked folder.

## Run it locally

Keep the local data directory private. It holds your browser profiles and task history. Your AI client receives tool results and requested screenshots. Publishing uploads media to the destination platform.

Want to add a platform or improve an existing workflow? Install Go 1.27.5+ and build from source, then point the client at the resulting binary.

```sh
git clone https://github.com/cht123456abc/ai-social-mcp.git
cd ai-social-mcp
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/ai-social-mcp .
```

[Release notes](https://github.com/cht123456abc/ai-social-mcp/releases) · [Report an issue or suggest a platform](https://github.com/cht123456abc/ai-social-mcp/issues/new/choose) · [Apache 2.0](LICENSE)
