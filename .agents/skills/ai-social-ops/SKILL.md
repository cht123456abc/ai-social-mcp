---
name: ai-social-ops
description: 通过 ai-social-mcp 查询、编辑、互动、处理通知或发布。
---

同一任务复用已核验的渠道与稳定账号 ID，缺失、offline 或变化时用 social_inspect（多账号副配置以 `platform:profile` 访问，如 `xiaohongshu:work`）。六平台默认开启只读（`*_MODE` 未设或 `rod` 开启，`off` 禁用，`*_WRITES=1` 开写入；B站/X/YouTube 写入走 `social_browser`）；身份、登录或权限问题交用户。只读正文用 detail 加 brief=true。

扫码登录用 social_account 的 qr，直接在当前 Agent 会话展示返回的二维码图片，不弹浏览器（X 与 YouTube 不支持扫码，未登录用 `social_browser` 传 `headed=true` 分别打开 `https://x.com/i/flow/login` 或 `https://studio.youtube.com/` 完成登录）。用户确认后再查 status。过期重取，不记录或转发。

变更须当次明确授权，核对目标、素材和可见范围，传 confirm=true 和唯一意图 key。通知 list 清未读。禁止用发布代替草稿。

检查结构化结果的账号、动作、提交状态和回执。verified 无需再查。unknown、verify_first、中断或不符时停止，按 task_id 查 social_task，仅只读核实。查无记录也禁止换键、账号或渠道重发。

遇到 page_changed 或 delete_unavailable（且非登录、验证、权限或 unknown 回执）时，优先用内置 `social_browser`（open/snapshot/screenshot）查看真实页面、收集脱敏线索，再转入[维护卡](../ai-social-maintenance/SKILL.md)修复驱动并复验（用完调 `close` 或 `release`）。

临时、低频操作（如编辑已发布作品、B站投稿/删稿、X 发帖/互动/删帖、YouTube 上传/编辑/删稿）、未覆盖新功能或经 `AI_SOCIAL_EXTRA_PLATFORMS` 挂载的新平台（`mode=browser_only`），直接使用内置 `social_browser`（`open`/`snapshot`/`screenshot`/`act`/`wait`/`close`，默认无头，需人工过验证传 `headed=true`）复用登录态，无需外部浏览器工具；`upload` 必传 `confirm=true` 且限 `.local/data/media`，任何会修改/发布/删除平台内容的交互前须先获用户当次明确授权，用完调 `close` 或 `release`（对外 `action=cdp` 默认关闭，仅开发者设 `AI_SOCIAL_CDP=1` 时使用）。跑通高频路径后主动询问是否固化进确定层，确认后整理脱敏线索转入[维护卡](../ai-social-maintenance/SKILL.md)。

参数不明时查[小红书](../../../docs/xiaohongshu.md)、[抖音](../../../docs/douyin.md)、[微信视频号](../../../docs/wechat_channels.md)、[B站](../../../docs/bilibili.md)、[X](../../../docs/x.md)或[YouTube](../../../docs/youtube.md)。
