---
name: ai-social-maintenance
description: 维护、固化、验收和回退 AI Social MCP v3。
---

保留账号、Chrome 配置和最新 SQLite。只查看脱敏 diagnostics。登录、授权或验证问题交用户，未知提交只读核实，禁止补发。

修复阻塞点前写离线反例。仅经用户同意按[开发卡](../../../docs/add-capability.md)固化。使用隔离入口、临时目录和模拟页面。运行 go vet、全量竞态测试和 scripts 下的 check_ledger.sh、check_extension.sh。检查差异，按 AGENTS.md 提交。真实写入须单独授权。

[配置与回退](../../../docs/configuration.md)要求先停服务并沿用最新账本，禁止回灌旧库。
