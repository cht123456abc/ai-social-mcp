# Facebook（内置只读驱动）

Facebook 内置只读驱动，基于声明式站点引擎与独立隔离会话，默认严格只读。

## 能力范围

- `social_inspect` / `social_account(status / me / release)`：结合 `c_user` 登录态与主页链接核验不可变账号 ID 及昵称，自动识别登录页与安全验证/双重验证拦截；无扫码能力明确返回 `unsupported`。
- `social_posts(list / detail)`、`social_search`、`social_analytics(note)`：动态读取 `/profile.php` 个人主页帖子列表，提取 `pfbid`/帖子 ID、正文或媒体标题、发布时间及心情/评论/分享互动计数。
- `social_notifications(unread)`：识别顶栏通知按钮未读指示。
- **默认严格只读**：写入类操作自动拦截返回 `unsupported`。

## 登录与环境变量

- **登录方式**：Facebook 不支持扫码登录，请用 social_browser(platform="facebook", action="open", url="https://www.facebook.com/login", headed=true) 在独立窗口完成登录，或通过 AI_SOCIAL_FACEBOOK_CDP_URL 附着已登录的本地 Chrome。
- **开关与多账号**：`AI_SOCIAL_FACEBOOK_MODE=rod|off`（默认 `rod`）、`AI_SOCIAL_FACEBOOK_PROFILES=work,alt`、`AI_SOCIAL_FACEBOOK_CDP_URL=http://127.0.0.1:<port>`。
- **域名白名单**：`facebook.com`, `fbcdn.net`, `fbsbx.com`, `messenger.com`, `meta.com`。

## 低频与写入兜底

如需发帖、评论、点赞、删帖、浏览动态或管理公共主页，直接使用 `social_browser`（`open`/`snapshot`/`screenshot`/`act`/`wait`/`close`），无需安装外部浏览器 MCP。
