---
name: ai-social-maintenance
description: 排查、优化、验收或回滚 ai-social-mcp。
---

本仓隔离 Go 工具链前置 `. ./env.sh`。排查故障先查 diagnostics 的版本、渠道、阶段与错误码；账号/验证/未知回执按[运营卡](../ai-social-ops/SKILL.md)处理，保留账本禁绕去重。

### 页面改版修复（5 秒热愈合）
- 声明式只读站点（`sites/<slug>/site.json` 或 `<data_dir>/sites/<slug>.json`）：优先用内置 `social_browser`（open/snapshot/screenshot）核查变化选择器，直接改 `site.json` 对应字段并跑 `./bin/ai-social-mcp onboard verify -platform <slug>`（本地热载免编译生效；内置站点改完跑 `go test -race ./internal/sites` 并重编）。
- 专用 Go 驱动（小红书/抖音/视频号）：只读相关文件最小修改并补离线回归；真实写入测试须当次授权、只用私密笔记并核实恢复。

### 新平台适配 3 轮极速剧本（目标纯工程 ≤30s 热固化 / ≤60s 内置发版）
默认直接按只读声明式路径推进，**禁止向用户抛出技术术语选择题，且第 1 轮严禁前置 `read_file` / `find` / `ls` 通读仓库**：

1. **Turn 1（t=0s 立刻弹窗 + 登录空窗并行）**：
   - 直接异步执行预编译原生命令：`./bin/ai-social-mcp onboard capture -platform <slug> -home <https://...> [-login-url <https://...>] [-list <https://...>] [-list-selector <css>] [-api <urls>] -headed -keep-warm 90s`（0.5s 弹窗，自动解耦登录页与首页、单趟采集 Shadow DOM / 重复卡片、生成 `<data_dir>/sites/<slug>.draft.json` 并保持热会话）。
   - 用一句白话告知用户“已为你打开独立登录窗口，登录完成后我会自动继续”。
   - 若需补齐官方域名白名单或展示名，可利用用户登录等待窗口并行派发 1 个 `flash` 子 Agent 核实静态元信息（0 额外净耗时）。
2. **Turn 2（登录后 1 轮出稿 + 原子验收/晋升）**：
   - 仅读 `capture` 返回的 ≤2KB 脱敏蓝图与 `draft_spec.json`（不读 Go 源码），将最终 ~45 行纯声明式只读 JSON 写入 `<data_dir>/sites/<slug>.json`（禁止任意 JS 字段，严格只读）。
   - **热固化交付（默认，免编译立即可用）**：同轮直接执行 `./bin/ai-social-mcp onboard verify -platform <slug>`（复用热 Chrome 完成 Schema/安全校验 + 实机只读全链路验证，约 5–6s；运行中的 MCP 自动热加载生效）。
   - **晋升仓库内置并发版（当维护主仓或用户要求内置时）**：直接执行单条原子命令 `./bin/ai-social-mcp onboard promote -platform <slug> -release`（自动迁入 `sites/<slug>/site.json`、生成 `docs/<slug>.md`/能力表/版本号/`operations.md`、跑共享 Chrome `-race`、增量重编 `bin/ai-social-mcp`、实机复验并 `commit/tag/push`）。
3. **Turn 3**：返回简明结构化交付结论。禁止手写临时 Go/Rod 补采脚本或拆轮串行跑零碎 git 命令。
