# 项目交付

每次修改本项目后，按改动范围验证，检查 Git 暂存内容并提交本次改动；维护者在 `cht123456abc/ai-social-mcp` 对应分支推送并核对远端提交与本地一致，外部贡献者按 Fork 与 Pull Request 流程提交。保留用户无关改动，不强推。

涉及 MCP 代码功能新增或修复并重编本机入口 `bin/ai-social-mcp` 时，同步按语义化版本递增 `internal/social/actions.go` 的 `Version` 与 `README.md`/`README_EN.md` 版本说明（功能变更升次版本，修复/小适配升修订号），核对运行入口返回的版本号一致；维护者推送主分支后同步打上对应 `v<Version>` Git 标签并推送至远端，自动触发 GitHub Release 发版。

不要提交本地运行数据、账号信息、素材、密钥、构建产物或临时文件。仅清理忽略文件且没有版本化改动时无需空提交。

## 新平台适配硬约束（快车道，覆盖上述常规开发流程）

当用户请求“适配/接入某新平台”时，按**纯配置交付**推进，强制遵守以下 4 条红线：
1. **首轮零探索**：第 1 轮严禁执行 `find`/`ls`/`git` 或读取 `.go`/`.js`/其他 `site.json`，直接启动 `./bin/ai-social-mcp onboard capture -platform <slug> -home <https://...> [-login-url <https://...>] -headed -keep-warm 3m` 弹窗登录，随后静等完成通知。
2. **禁改源码围栏**：新平台适配对话内**严禁修改任何 `.go` / `.js` 源码或执行 `go build`**。若遇到验证页误判或线索不足，只允许用 `capture` 参数（`-cookie`/`-list`/`-api`）重连或调用 `social_browser(snapshot)` 补看 1 次页面后直接写 `site.json`；任何工具链优化想法只记在最终结论里，绝不在适配中途改工具代码。
3. **配置生成与状态机**：严格遵循 `onboard` CLI 返回的 `NEXT_ACTION`；若 `draft_dry_run` 未全绿需手写或修订 `<data_dir>/sites/<slug>.json`，优先派发 1 个轻量 `flash` 子 Agent（仅传入 `SKILL.md` 速查卡与 `capture` 脱敏输出，禁止读仓库源码）快速产出 ~30 行精简声明式 JSON，绝不写 Python/Go 探针脚本。
4. **一键发版免二次核查**：维护内置发版时直接运行 `./bin/ai-social-mcp onboard promote -platform <slug> -release`；该命令已完整履行本文件全部测试、文档/版本同步、暂存核对、提交、打标与推送义务，返回 `NEXT_ACTION: done_stop` 后**严禁再读生成文件、再 `grep` 版本号、再补跑 `go test` 或任何 `git` 命令**，直接向用户汇报结果。
