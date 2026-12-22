# 参与贡献

常规接入只调一次 `social_connect`。需要开发时先看[项目宗旨](VISION.md)和[能力开发卡](docs/add-capability.md)。首次固化新增站点包和一处注册，后续普通能力只改站点包。未经明确同意不固化。

外部贡献者从 Fork 建独立分支，提交 Pull Request。使用 Go 1.27.5+、Chrome 或 Chromium。完整迁移测试需要包含历史提交与标签的克隆。仓库已配置本地工具链时先执行 `. ./env.sh`。

```sh
go vet ./...
go test -race -count=1 -p 2 ./...
bash scripts/check_ledger.sh
bash scripts/check_extension.sh
```

使用合成素材、临时 SQLite 和离线模拟页面。提交前检查暂存差异，说明复现步骤、修复与测试范围。不得提交个人目录、真实素材、浏览器状态、身份、密钥或构建产物。真实平台写入另需明确授权。

成本测量见[验收记录](docs/operations.md)。如确需诊断页面结构，开发者可在独立试验目录显式启用本机 CDP，使用 `go run ./cmd/platform-probe help` 查看参数。审阅并脱敏输出，完成后释放会话并关闭 CDP。
