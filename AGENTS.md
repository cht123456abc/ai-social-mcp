# 项目交付

每次修改本项目后，按改动范围验证，检查 Git 暂存内容并提交本次改动；维护者在 `cht123456abc/ai-social-mcp` 对应分支推送并核对远端提交与本地一致，外部贡献者按 Fork 与 Pull Request 流程提交。保留用户无关改动，不强推。

涉及 MCP 代码功能新增或修复并重编本机入口 `bin/ai-social-mcp` 时，同步按语义化版本递增 `internal/social/actions.go` 的 `Version` 与 `README.md`/`README_EN.md` 版本说明（功能变更升次版本，修复/小适配升修订号），核对运行入口返回的版本号一致；维护者推送主分支后同步打上对应 `v<Version>` Git 标签并推送至远端，自动触发 GitHub Release 发版。

不要提交本地运行数据、账号信息、素材、密钥、构建产物或临时文件。仅清理忽略文件且没有版本化改动时无需空提交。

## 新平台接入

适配、添加或接入新平台直接按 `social_account` 说明调用一次 `connect`。常规免读卡、免终端，已知官网不搜索。成功即停，不验登、不测业务、不改代码。仅异常或参数不明时查[接入卡](.agents/skills/ai-social-connect/SKILL.md)。明确要求内置能力才开发驱动。
