---
name: ai-social-connect
description: 仅用于新平台接入异常或参数不明。常规接入直接调用 social_connect。
---

首次用平台小写标识和官方 HTTPS 首页（仅域名）。已登记只传 platform，列表最多提示 12 个。官网不明才查证，绑定冲突时停止并核对平台。内置平台见[运营卡](../ai-social-ops/SKILL.md)。

登录后关闭本次全部登录窗口，放弃请取消调用。connected=true 仅表示接入完成，不验登。使用时掉线，默认模式先 release 再调 social_account(action="connect", platform=原平台, relogin=true)，不传 url。五工具候选先用 social_inspect(platform=原平台, session="release")，再用 social_connect(platform=原平台, relogin=true)。超时或中断不自动重试。
