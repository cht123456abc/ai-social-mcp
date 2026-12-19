---
name: ai-social-connect
description: 接入、添加或适配新平台，登录后关窗完成接入并保留独立浏览器环境。
---

仅调一次 social_account。工具说明或上下文表明已登记时，直接传 action="connect", platform="<slug>"，不传 url、不搜索、不预查。首次才加官方 HTTPS 首页 url。内置平台见[运营卡](../ai-social-ops/SKILL.md)。

提示用户「若打开官网，请登录后关闭本次打开的所有登录窗口。已登录可直接关窗。若要放弃，请取消调用。」以 state=ok 且 data.connected=true 为准，纯文本认 `ok connected=true`。接入成功后报告并停止，不复验登录、不测业务。实际使用发现掉线时按[运营卡](../ai-social-ops/SKILL.md)重新引导登录。
