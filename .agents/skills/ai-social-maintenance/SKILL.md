---
name: ai-social-maintenance
description: 排查、优化、验收或回滚 ai-social-mcp。
---

本仓隔离 Go 工具链前置 `. ./env.sh`（`onboard promote` 已内置该环境）。排查故障先查 diagnostics 的版本、渠道、阶段与错误码；账号/验证/未知回执按[运营卡](../ai-social-ops/SKILL.md)处理，保留账本禁绕去重。

### 页面改版修复（5 秒热愈合）
- 声明式只读站点（`sites/<slug>/site.json` 或 `<data_dir>/sites/<slug>.json`）：直接用 `./bin/ai-social-mcp onboard verify -platform <slug>` 拿脱敏 `diag`，修改 `site.json` 对应选择器并重跑 `verify`（本地热载免编译生效；内置站点改完跑 `go test -race ./internal/sites` 并重编）。
- 专用 Go 驱动（小红书/抖音/视频号）：只读相关文件最小修改并补离线回归；真实写入测试须当次授权、只用私密笔记并核实恢复。

### 新平台适配 3 轮极速剧本（目标纯工程 ≤30s 热固化 / ≤60s 内置发版）
默认直接按只读声明式路径推进。**四条硬约束（见 `AGENTS.md`）**：
- **零读源码**：严禁前置 `find`/`ls`/`git` 或读取 `.go`、`runtime.js`、其他 `site.json`（下方速查卡已包含全部合法字段）。
- **禁改源码**：适配对话内**严禁编辑任何 `.go` / `.js` 文件或执行 `go build`**；若 `capture` 漏采或提前退出，只允许用 `-cookie`/`-list`/`-api` 重连或调用 `social_browser(snapshot)` 1 轮补看，工具改进留待交付后单提。
- **零写探针脚本**：严禁手写 Python/Go/Node 脚本调 MCP 或探 DOM（`capture` 已内置深度解剖与 0.5s 现场试跑，`verify` 已内置脱敏抽检与失败 `diag`）。
- **严格服从 `NEXT_ACTION` 与异步静等**：`capture`/`verify`/`promote` 转后台 `RUNNING` 后立刻停手等唤醒，严禁中途 `manage_task(status)` 轮询；`promote -release` 返回 `NEXT_ACTION: done_stop` 后立刻结束汇报，严禁再读生成文档、再 `grep` 版本或手跑 `go test`/`git`。

1. **Turn 1（t=0s 立刻弹窗）**：
   - 直接异步执行：`./bin/ai-social-mcp onboard capture -platform <slug> -home <https://...> [-login-url <https://...>] [-list <https://...>] [-list-selector <css>] [-api <urls>] -headed -keep-warm 3m`（自动解耦登录页/首页、多标签页检测登录、识别验证页、深度解剖卡片并现场试跑生成 `<data_dir>/sites/<slug>.draft.json`）。
   - 用一句白话告知用户“已为你打开独立登录窗口，登录完成后我会自动继续”，然后立刻停手等通知。
2. **Turn 2（1 轮极简出稿 + 原子验收/晋升）**：
   - `capture` 输出已内联精简版 `draft`、脱敏蓝图、`draft_dry_run` 与 `next_action`（无需额外 `read_file` 草稿或任何源码）。
   - **直通快路径（`next_action` 为 `cp_and_verify`）**：直接用单条命令 `cp <draft_spec> <final_spec> && ./bin/ai-social-mcp onboard verify -platform <slug>` 一次验收！
   - **需微调时（`next_action` 为 `write_minimal_spec_then_verify`）**：优先派发 1 个轻量 `flash` 子 Agent（仅传下方速查卡与 `capture` 脱敏输出，禁读源码）在 2–3 秒内产出约 25–45 行精简版 JSON，写入 `<data_dir>/sites/<slug>.json`（先写文件再跑 `verify`，严禁并发同轮）。
   - **热固化交付（默认）**：执行 `./bin/ai-social-mcp onboard verify -platform <slug>`（复用热 Chrome 完成全链路校验与脱敏抽检回显，约 8–12s）。
   - **晋升仓库内置并发版（维护主仓或用户要求内置时）**：直接执行单条原子命令 `./bin/ai-social-mcp onboard promote -platform <slug> -release`（自动迁入 `sites/<slug>/site.json`、生成文档/能力表/版本号、跑共享 Chrome `-race`、重编、实机复验并 `commit/tag/push`，约 35–40s；看到 `NEXT_ACTION: done_stop` 立刻汇报）。
3. **Turn 3**：返回简明结构化交付结论。

### 声明式 `site.json` 极简速查卡（引擎自动补全默认值，只需写平台差异）
- **自动默认（无需重复写）**：`home`（默认 `/`）、`display_name_en`、`env_prefix`、`login_advice`、`allowed_domains`（默认从 `origin`/`login_origin` 派生，仅需追加 CDN/SSO 域名）、`docs`、通用 `verify_paths`（含 `/recover`/`/checkpoint`/`/two_step_verification`）、captcha iframe、`verify_text_regex`、`login_paths`、`posts.path_match`（`exact`）、`busy_selector`、`empty_selector`、`empty_text_regex`、`title_max_len`（`200`）。
- **必填顶层**：`platform`（小写字母数字下划线）、`origin`（`https://...`）、`list`（如 `/u/{handle}/posts` 或 `/profile.php`）、`identity`、`posts`；按需填 `display_name`、`login_origin`、`login_url`、`allowed_domains`。
- **`identity`**：`id_sources`（必填数组）、`nickname_sources`、`cookie_name`（**只能填 `home.cookie_names` 里 JS 可读项，严禁填 `httponly_cookie_names`**）、`login_selectors`、`login_text_regex`、`check_login_before_id`。
- **`ValueSource.type`**：`url_regex` | `attr`（`selector`,`attr`）| `href_regex`（`selector`,`regex`）| `text`（`selector`,`first_line`）| `text_regex` | `text_line_regex` | `text_line_not_prefix`（`skip_prefix`）| `window_path`（`path`）| `json_api`（`api_url`,`path`,`logged_in_path`,`logged_out_code`）。通用修饰：`strip_prefix`、`add_prefix`、`validate_regex`、`require_attr:{selector,attr,equals}`、`prefer_with`、`ignore_dash`。
- **`notice`（可选）**：`{container_selector, badge_selector, check_shadow, check_aria, check_visible_children, max_badge_width}`。
- **`posts`（二选一）**：
  - **DOM 模式**：`{path_match, container_selector, item_selector, exclude_attr, id:[...], title:[...], title_fallbacks:[{selector,label}], title_fallback_prefix, published:[...], metrics:[{name, selector, attr, mode, fallback_zero}]}`。
  - **JSON API 模式**：`{api:{api_url, prod_api_origin, items_path, id_path, title_path, published_path, visibility_path, status_path, metric_paths:{likes:"..."}}}`。
- **`metrics.mode`**：`text`（默认）| `first_line` | `first_token_or_aria` | `attr` | `percent_ratio` | `positive_int`。若站点无单篇互动数，省略 `metrics` 即可（引擎自动隐藏 `get_note_stats`）。
