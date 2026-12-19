---
name: ai-social-connect
description: 接入、添加或适配新平台，保存并复验独立登录态。
---

仅调一次 social_account。工具说明或上下文表明已登记时，直接传 action="connect", platform="<slug>"，不传 url、不搜索、不预查。首次才加官方 HTTPS 首页 url。内置平台见[运营卡](../ai-social-ops/SKILL.md)。

提示用户「已有登录会静默检查。请在官网窗口登录，程序会自动检查。若没有反应，请在引导窗口点『我已登录』。」优先读 structuredContent，state=ok 且 data.login=verified 才成功。仅有文本时认 `ok login=verified`。data.silent=true 表示本次无需交互。报告后停止，不轮询、重试、读源码或测业务。
