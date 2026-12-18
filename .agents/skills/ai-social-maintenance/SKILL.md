---
name: ai-social-maintenance
description: 排查、优化、验收或回滚 ai-social-mcp。
---

先查 diagnostics 的版本、渠道、失败阶段、提交状态和错误码。账号、验证及未知回执按[运营卡](../ai-social-ops/SKILL.md)处理。保留账本，禁止绕过去重。

若为页面改版或选择器失效（page_changed / delete_unavailable 等），优先用内置 `social_browser`（open/snapshot/screenshot）检查真实页面的路由、`iframe`、弹窗与控件选择器（仅需深度抓包时设 `AI_SOCIAL_CDP=1` 开启 `action=cdp`），直接定位并自动修复对应驱动，补充最小离线回归测试，无需中途询问。只读相关代码和必要章节，故障模拟隔离真实环境。真实写入测试仍须当次授权，只用私密笔记并核实恢复。

适配新平台或固化探索态新平台时，默认直接按一条安全路径推进，**不要向用户抛出“DOM 线索 / 确定层 / 智能层 / 只读 vs 读写 / 护栏”等技术术语选择题**：首版默认固化只读确定层（登录、发帖、互动、删除交由内置 `social_browser` 兜底，仅当用户明确要求自动发布/删帖时再评估写入）。本地尚无该平台登录态时，直接执行 `go run ./cmd/platform-probe probe -platform <slug> -home <url> [-list <url> | -list-selector <css>] [-upload <url>] [-cookie <name>] [-headed]`（自动开启 `AI_SOCIAL_CDP=1`、走浏览器代理并清洗无头 UA，无需先跑无代理 `curl`），只用一句通俗白话告诉用户“已为你打开独立登录窗口，登录完成后我会自动继续”，隐藏 Profile、DOM、CDP 等底层细节。

写只读新平台驱动时仅读 `internal/creator`、`internal/social/types.go` 与一个最小同构样例（如 `bilibili` 或 `x`），优先复用 `internal/creator`（支持跨域 `LoginOrigin`、自定义 `Identity`、动态 `List: "/{handle}"`、无扫码 `LoginAdvice` 与按能力渐进声明），新平台元数据统一登记在 `internal/social/types.go` 的 `BuiltinPlatforms` 并在 `internal/app/app.go` 的 `platformOpeners` 加一行注册即可自动联动域名白名单、`verify` 与多模式测试；写入类须补齐幂等去重、失败 `unknown` 冻结与只读回读核实，并补最小离线回归测试。

开发期先定向跑新用例，通过后跑单次 `-race` 回归，再重编切换本机正式入口并用 `go run ./cmd/platform-probe verify -platform <slug> [-extra <slug>]` 一次性复验版本、10 工具、只读写拦截、内置 `social_browser`、CDP 默认关闭与 `AI_SOCIAL_CDP=1` 按需开启（`AI_SOCIAL_{XHS,DOUYIN,CHANNELS,BILIBILI,X,YOUTUBE}_MODE` 未设或 `rod` 开启、`off` 禁用、非法值报错，`*_WRITES=1` 开写入），不重复全量测试或再次询问。回滚从 Git 重建，验证兼容性并沿用最新账本。仅记录可复用的[脱敏证据](../../../docs/operations.md)。
