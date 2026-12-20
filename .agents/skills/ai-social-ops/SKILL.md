---
name: ai-social-ops
description: 通过 ai-social-mcp 查询、编辑、互动、处理通知或发布。
---

常规接入直接调用 `social_connect`，成功即停。仅异常或参数不明时查[接入卡](../ai-social-connect/SKILL.md)。通用平台实际使用时若页面明确要求登录，先 release，再调 social_account(action="connect", platform=原平台, relogin=true)，不传 url。用户完成后重新打开任务页核对账号。取消或仍未登录时停止，不自动重提写入。

同一任务复用已核验的渠道与稳定账号 ID，缺失、offline 或变化时用 social_inspect（多账号副配置以 `platform:profile` 访问，如 `xiaohongshu:work`）。内置平台默认开启只读（`*_MODE` 未设或 `rod` 开启，`off` 禁用，`*_WRITES=1` 开写入；未开放确定层写入的平台走 `social_browser`）；身份、登录或权限问题交用户。只读正文用 detail 加 brief=true。

支持扫码的平台用 social_account 的 qr，直接在当前 Agent 会话展示返回的二维码图片，不弹浏览器；无扫码平台（`qr` 返回 `unsupported`）按 `inspect` 返回的引导用 `social_browser` 传 `headed=true` 在独立窗口完成登录。用户确认后再查 status。过期重取，不记录或转发。

变更须当次明确授权，核对目标、素材和可见范围，传 confirm=true 和唯一意图 key。通知 list 清未读。禁止用发布代替草稿。

检查结构化结果的账号、动作、提交状态和回执。verified 无需再查。unknown、verify_first、中断或不符时停止，按 task_id 查 social_task，仅只读核实。查无记录也禁止换键、账号或渠道重发。

遇到 `page_changed`、`delete_unavailable` 等异常，先判断用户要求的结果还缺什么。忽略不影响本次任务的故障。遵守上述账号、授权和回执限制，优先用已有工具（包括 `social_browser`）补齐并核实结果，用完调 `close` 或 `release`。能完整、可靠交付就结束，不改代码。

若仍缺必要结果（如漏掉一类视频或某项指标），且原因是可修复的程序故障，主动转入[维护卡](../ai-social-maintenance/SKILL.md)，仅修复阻塞点并复验原任务。不要把部分结果当作完成，也不要把登录、验证、权限或提交状态不明当作驱动故障。

临时、低频操作、未覆盖功能或 `mode=browser_only` 平台，直接用 `social_browser` 复用登录态（默认无头，需人工验证时传 `headed=true`）。`upload` 必传 `confirm=true` 且限 `.local/data/media`，任何写入前须获用户当次明确授权。对外 CDP 默认关闭，仅开发者按需开启。

未内置业务完整成功后，最后一次 `social_browser(action="close")` 必带 `business`，按用户目标归类。查频道表现、作品数据或多条视频播放互动统一用 `channel_analytics`，只列作品用 `list_feeds`，单条指标用 `get_note_stats`。其余选工具列出的对应类别。一次任务只报一次，重试复用同一 key。中途关闭、失败、结果不全、已有内置能力或无匹配类别时直接 close，不传 business。

仅当回执有 `data.evolution.suggest=true` 时，在业务答复末尾说明近 30 天次数，主动询问是否固化。用户明确拒绝时调 `social_browser(action="decline", platform=原平台, business=原类别)`。仅明确同意后转入[维护卡](../ai-social-maintenance/SKILL.md)，沉默不代表同意。

参数不明时查 `docs/<platform>.md`（各内置平台文档均位于 `docs/`）。
