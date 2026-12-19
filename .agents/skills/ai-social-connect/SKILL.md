---
name: ai-social-connect
description: 接入、添加或适配新平台，保存并复验独立登录态。
---

确认平台标识和官方 HTTPS 首页。向用户说明「请在独立窗口登录，切回『登录后点这里』确认。重启后如出现『复核登录状态』，请按页面提示核对。」

仅调用一次 social_account(action="connect", platform="<slug>", url="<官方首页>")。已登记可省 url。由程序等待、重启复验、释放。仅 state=ok 且 data.login=verified 时汇报成功。其他结果说明原因并停止，不轮询、不自行重试、不读取源码或测试业务功能。内置平台登录及接入后的操作见[运营卡](../ai-social-ops/SKILL.md)。
