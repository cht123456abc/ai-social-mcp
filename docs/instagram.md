# Instagram（内置只读驱动）

Instagram 内置只读驱动，基于声明式站点引擎（`sites/instagram/site.json`），默认严格只读。

## 能力范围

- `social_inspect` / `social_account(status / me / release)`：核验登录态与不可变账号标识。
- `social_posts(list / detail)`、`social_search`：读取本人作品列表（`/{handle}/`）与详情。
- `social_notifications(unread)`：识别未读通知指示。
- **默认严格只读**：写入类操作自动拦截返回 `unsupported`。

## 登录与环境变量

- **登录方式**：Instagram 不支持扫码登录，请用 social_browser(platform="instagram", action="open", url="https://www.instagram.com/accounts/login/", headed=true) 在独立窗口完成登录，或通过 AI_SOCIAL_INSTAGRAM_CDP_URL 附着已登录的本地 Chrome。
- **开关与多账号**：`AI_SOCIAL_INSTAGRAM_MODE=rod|off`（默认 `rod`）、`AI_SOCIAL_INSTAGRAM_PROFILES=work,alt`、`AI_SOCIAL_INSTAGRAM_CDP_URL=http://127.0.0.1:<port>`。
- **域名白名单**：`instagram.com`, `cdninstagram.com`, `fbcdn.net`。

## 低频与写入兜底

如需发帖、回复、互动或删除，直接使用内置 `social_browser`（`open`/`snapshot`/`screenshot`/`act`/`wait`/`close`），无需安装额外浏览器 MCP。
