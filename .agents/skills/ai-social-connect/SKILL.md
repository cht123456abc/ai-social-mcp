---
name: ai-social-connect
description: 接入、添加或适配新平台，保存并复验独立登录态。
---

仅调一次 social_account。工具说明或上下文表明已登记时，直接传 action="connect", platform="<slug>"，不传 url、不搜索、不预查。首次才加官方 HTTPS 首页 url。内置平台见[运营卡](../ai-social-ops/SKILL.md)。

提示用户「已有登录会自动检查。若弹出引导，请按官网刚打开时的状态选择。刚刚登录的，请选『我刚刚登录，重新检查』或『我已登录』。」优先读 structuredContent，state=ok 且 data.login=verified 才成功。仅有文本时认 `ok login=verified`。data.silent=true 表示本次无需交互。报告后停止，不轮询、重试、读源码或测业务。
