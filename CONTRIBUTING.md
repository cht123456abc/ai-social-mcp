# 源码交付

- 外部贡献走 Fork、独立分支和 PR。遵循 [AGENTS.md](AGENTS.md) 和[安全边界](SECURITY.md)。首次注册、修改和移除见[开发卡](docs/add-capability.md)。
- 准备 Go 1.27.5+、Chrome 或 Chromium、Python 3。本仓库已有本地工具链时先 `. ./env.sh`。只用临时 SQLite、合成素材和隔离页面。真实写入须另获明确授权。
- 按改动范围运行[验收](docs/operations.md)，说明复现、修复、测试和未覆盖项。确需结构诊断时，在独立试验目录显式启用 `AI_SOCIAL_CDP=1` 和 `session=cdp`，用 `go run ./cmd/platform-probe help` 查参数，脱敏后释放会话并关闭 CDP。
