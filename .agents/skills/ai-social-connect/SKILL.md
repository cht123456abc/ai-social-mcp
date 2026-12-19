---
name: ai-social-connect
description: 接入、添加或适配新平台，保存并复验独立登录态。
---

确认官方 HTTPS 首页。提示用户「已有登录会自动检查。如需登录，完成后切回『登录后点这里』确认。重启后如出现『复核登录状态』，请核对。」

仅调用一次 social_account(action="connect", platform="<slug>", url="<官方首页>")，已登记可省 url。优先读 structuredContent，state=ok 且 data.login=verified 才成功。仅有文本时认 `ok login=verified`，单独 ok 不算。报告结果即停止，不轮询、重试、读源码或测业务。内置平台和后续操作见[运营卡](../ai-social-ops/SKILL.md)。
