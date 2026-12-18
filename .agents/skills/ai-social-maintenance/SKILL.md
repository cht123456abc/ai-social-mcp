---
name: ai-social-maintenance
description: 排查、优化、验收或回滚 ai-social-mcp。
---

先查 diagnostics 的版本、渠道、失败阶段、提交状态和错误码。账号、验证及未知回执按[运营卡](../ai-social-ops/SKILL.md)处理。保留账本，禁止绕过去重。

若为页面改版或选择器失效（page_changed / delete_unavailable 等），优先用内置 `social_browser`（open/snapshot/screenshot）检查真实页面的路由、`iframe`、弹窗与控件选择器（仅需深度抓包时设 `AI_SOCIAL_CDP=1` 开启 `action=cdp`），直接定位并自动修复对应驱动，补充最小离线回归测试，无需中途询问。只读相关代码和必要章节，故障模拟隔离真实环境。真实写入测试仍须当次授权，只用私密笔记并核实恢复。

固化经智能层探索成功的新功能路径或将 `AI_SOCIAL_EXTRA_PLATFORMS` 探索态新平台升级为正式驱动时，先用 `go run ./cmd/platform-probe probe -platform <slug> -home <url> [-list <url>] [-upload <url>] [-headed]`（自动开启 `AI_SOCIAL_CDP=1`）一次性采集脱敏结构线索，优先收进现有确定层工具（创作者后台类复用 `internal/creator` 的 `LoginOrigin`/`Identity`/按能力渐进声明），保持精简与读写开关边界；写入类须补齐幂等去重、失败 `unknown` 冻结与只读回读核实，并补最小离线回归测试。

开发期先定向跑新用例，通过后跑单次 `-race` 回归，再重编切换本机正式入口并用 `go run ./cmd/platform-probe verify -platform <slug> [-extra <slug>]` 一次性复验版本、10 工具、只读写拦截、内置 `social_browser`、CDP 默认关闭与 `AI_SOCIAL_CDP=1` 按需开启（`AI_SOCIAL_{XHS,DOUYIN,CHANNELS,BILIBILI,X}_MODE` 未设或 `rod` 开启、`off` 禁用、非法值报错，`*_WRITES=1` 开写入），不重复全量测试或再次询问。回滚从 Git 重建，验证兼容性并沿用最新账本。仅记录可复用的[脱敏证据](../../../docs/operations.md)。
