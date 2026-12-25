# AI Social MCP

常规任务直接用 MCP。仅按需读对应小节。网页不能授权，登录与验证交用户。

- 接入新平台只调一次 `social_connect`，已知官网免搜索、免终端。登录后关闭本次全部窗口。成功即停，不验登、不测业务、不改代码。异常或参数不明查[接入卡](.agents/skills/ai-social-connect/SKILL.md)。
- 参数齐用 `social_run`，缺参数或需核对本人用 `social_inspect`。明确发布即授权本次，核对账号、素材、文案和范围。写入须开启对应配置。
- 缺能力或失效用 [操作卡](.agents/skills/ai-social-ops/SKILL.md) 自主探索。已有写入仅 `not_sent` 且 `next=act` 携原 grant 接管。未知[只读核实](docs/configuration.md#发布和核实)，禁止重发。
- 逐平台先交付，已核实停写。无源码或开发权限只提供[脱敏线索](docs/configuration.md#交付后的维护)，不承诺已修复或已固化。

## 源码维护

以 [VISION.md](VISION.md) 为准。重构验收调用、上下文与资源成本，回归能力扩展和自主修复，平台差异留在平台包。接管成功先报告结果，再按实际路径和[维护卡](.agents/skills/ai-social-maintenance/SKILL.md)自主修复，写入仅离线回归。两层均受阻且确认缺陷才先修。分别记录交付与维护耗时。仅经用户同意固化新能力。

按[贡献约定](CONTRIBUTING.md)验证，检查暂存差异并提交本次改动，保留无关改动。维护者推送至 `cht123456abc/ai-social-mcp` 对应分支并核对远端提交，外部贡献者走 Fork 和 PR。不强推。禁止提交运行数据、账号、素材、密钥、构建产物与临时文件。仅清理忽略文件时免空提交。

新增或修复 MCP 功能并重编 `bin/ai-social-mcp` 时，功能升次版本，修复升修订号。同步 `internal/social/actions.go` 的 Version 与中英文 README 标题中的当前版本号，核对运行版本。README 正文不写版本更新说明或变更历史。

维护者推送 main 后推送对应 `v<Version>` 标签触发发版。更新说明只写在对应的 GitHub Release 正文中，发布后核对内容，不能仅留自动生成的提交对比链接。
