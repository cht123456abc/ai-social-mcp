---
name: ai-social-connect
description: 仅用于接入异常或参数不明。
---

一次 social_connect 传 platform 和官方 HTTPS 首页 url。账号槽位为 platform 或 platform:profile。预置或已登记可省网址，官网不明才核实。提醒用户登录后关闭本次所有窗口，放弃请取消调用。成功即停，不验登、不测业务。

官网冲突或未登记的旧目录被拒时停止并核对。掉线先用 social_inspect 的 session=release，再 social_connect 传原槽位和 relogin=true，省略 url。超时和中断不自动重试。
