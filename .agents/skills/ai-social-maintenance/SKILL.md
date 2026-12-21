---
name: ai-social-maintenance
description: 排查、优化、验收或回滚 ai-social-mcp。
---

本仓使用隔离 Go 工具链时先执行 `. ./env.sh`。先查 diagnostics 的版本、渠道、失败阶段、提交状态和错误码。账号、验证及未知回执按[运营卡](../ai-social-ops/SKILL.md)处理。保留账本，禁止绕过去重。

业务任务中，仅当程序故障阻塞必要结果，且已有路径无法完整、可靠交付时，才自主修复。能用替代路径完成就直接交付，跳过无关故障。用户明确要求维修时按指定范围处理。

对阻塞任务的页面改版、选择器失效等，复用已收集的脱敏线索，必要时用 `social_browser` 检查路由、`iframe`、弹窗和控件（仅需深度抓包时设 `AI_SOCIAL_CDP=1` 开启 `action=cdp`）。只读相关代码和必要章节，定位并修复阻塞点，补最小离线回归测试，无需中途询问。按下文验证并重编后，用新进程复验原只读请求，逐项核对用户所需结果。故障模拟隔离真实环境。真实写入测试仍须当次授权，只用私密笔记并核实恢复。提交状态不明时只读核实，禁止重发。

常规接入直接调用 `social_connect`，成功即停。仅异常或参数不明时查[接入卡](../ai-social-connect/SKILL.md)。用户明确要求或同意固化才开发具体能力。按需用 `. ./env.sh && go run ./cmd/platform-probe probe -platform <slug> -home <url>` 采集脱敏线索。只实现请求的能力及必要身份核验，按[能力开发卡](../../../docs/add-capability.md)执行。

预置及新固化平台均由 `internal/platforms/registry.go` 汇总各包的 `Platform()`。新增普通能力只改平台包，可复用内部身份、页面、作品及回执辅助函数。创作者后台共用函数在 `internal/creator`，旧业务由兼容层调用。原六平台的历史环境参数、域名和验收网址保存在 `internal/platforms/legacyconfig`，普通新增无需改动。写入沿用账号与目标核验、幂等去重、未知冻结及只读复核。

先跑定向测试，共享层改动跑 `go test -race ./...`。将候选构建到 `.local/`，使用独立数据目录。默认模式检查 v2.16.0 的 11 个兼容工具及旧操作。五工具模式设 `AI_SOCIAL_TOOLS=5`，用 `social_inspect` 查能力契约，`social_run` 复验已注册能力，移除此变量并重启恢复兼容入口。旧客户端操作和已有账本须跑兼容和回退检查，回退沿用最新账本。

`AI_SOCIAL_TOOLS= go run ./cmd/platform-probe verify -bin <候选路径> -platform <slug>` 用于默认兼容模式的实站只读验收，运行时使用验收目录及已登录账号。分别记录实站、离线页面和模拟提交结果。真实写入须另获当次授权。正式入口切换和发版另行决定。只记录可复用的[脱敏证据](../../../docs/operations.md)。
