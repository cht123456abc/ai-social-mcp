<p align="center"><img src="assets/logo.png" alt="AI Social MCP" width="88"></p>

# AI Social MCP · v3.11.2

**Publish to Xiaohongshu, Douyin and WeChat Channels in one conversation. Get a separate result for each account.**

[Download](https://github.com/cht123456abc/ai-social-mcp/releases/latest) · [Source](https://github.com/cht123456abc/ai-social-mcp) · [Project vision (Chinese)](VISION.md) · [中文](README.md)

> “Post this video on all three platforms. Write a Xiaohongshu title and add the weekend hiking topic. Keep Douyin private for now and publish publicly on WeChat Channels. Tell me which posts you could verify.”

You choose the content and audience. Your AI uses a dedicated Chrome profile on your computer to fill in each editor, submit the post and check the result. If one account needs a QR sign-in, you can get the other results first. When a receipt is delayed, a local task record helps prevent duplicate posts.

## What you can publish

| Platform | Content | Audience |
| --- | --- | --- |
| Xiaohongshu | 1–18 images or one video, with topics, originality and AI disclosures | Public, private or mutual followers |
| Douyin | MP4 video | Public or private |
| WeChat Channels | MP4 video, published immediately with location hidden | Public |

**Keep accounts separate.** Give work and personal accounts separate browser profiles. Enable posting for work while keeping your personal account read-only.

**Try another site.** Share its official homepage, sign in and ask “What are this community’s latest submission rules?” Results depend on what the page exposes, your permissions and what the AI can verify.

**Adapt to page changes.** Common publishing flows are built in. When a page changes, your AI can try to finish within the original authorization. With source access and development permissions, an agent can also repair the adapter or turn a recurring task into a built-in feature with your consent.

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

**Enable writes when ready.** Writes are off by default. Add `"AI_SOCIAL_CONNECTED_WRITES": "xiaohongshu,douyin,wechat_channels"` to `env`, keep only the profiles you need and reconnect. Use the full name for a secondary profile, such as `douyin:work`. Asking to publish authorizes that post. Ask for a draft if you only want a preview.

**v3.11.2 includes the complete agent operating guide.** Keep the hidden `.agents` directory and the `docs` directory when unpacking. If your client supports local instructions, point it to `AGENTS.md` in the unpacked folder. The MCP server also sends built-in guidance when connected.

## Run it locally

One Go executable starts Chrome on demand. Keep the local data directory private. It holds your browser profiles and task history. Your AI client receives tool results and requested screenshots. Publishing uploads media to the destination platform.

Want to add a platform or improve an existing workflow? Install Go 1.27.5+ and build from source, then point the client at the resulting binary.

```sh
git clone https://github.com/cht123456abc/ai-social-mcp.git
cd ai-social-mcp
go build -trimpath -buildvcs=false -ldflags="-s -w" -o bin/ai-social-mcp .
```

[Release notes](https://github.com/cht123456abc/ai-social-mcp/releases) · [Report an issue or suggest a platform](https://github.com/cht123456abc/ai-social-mcp/issues/new/choose) · [Apache 2.0](LICENSE)
