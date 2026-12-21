# 参与贡献 / Contributing

欢迎通过 Issue 或 Pull Request 参与改进 `ai-social-mcp`。开始前建议先阅读 [VISION.md](VISION.md) 了解项目的核心取舍：**轻量化、极低 Token 成本、默认只读护栏与渐进演进**。

## 两条扩展路径（先判断需不需要写代码）

- **只需日常使用 / 低频拓展新平台**：调用一次 `social_connect`，成功即停。后续业务用 `social_browser`，无需修改源码。
- **修复内置平台改版或将高频新平台固化进确定层**：请走下面的开发与 PR 流程。

## 开发与提交流程

1. **Fork 并克隆仓库**（需要 Go 1.27.5 或更高版本 与本机 Chrome/Chromium）：
   ```sh
   go vet ./...
   go test -race -count=1 ./...
   ```
2. **定位页面改版 / 采集新平台脱敏线索**：
   - 使用 Coding Agent 协作时，可直接遵循仓库内置的 [维护卡](.agents/skills/ai-social-maintenance/SKILL.md)。
   - 用户同意固化后，可按需采集脱敏页面线索：
     ```sh
     go run ./cmd/platform-probe probe -platform <slug> -home <url> [-list <url> | -list-selector <css>] [-upload <url>] [-headed]
     ```
   - 按[能力开发卡](docs/add-capability.md)在 `internal/platforms/<slug>` 定义普通 Go 函数。首次固化在 `internal/platforms/registry.go` 组装一次。后续普通能力只改站点包。可复用 `internal/creator` 的创作者后台辅助函数。
3. **补齐离线回归测试与边界校验**：
   - 任何选择器或页面逻辑改动，须在本地离线 fixture 单测中覆盖。
   - 涉及写入能力时，必须遵守默认只读开关（`*_WRITES=1`）、`confirm=true`、唯一幂等 `key`、`unknown` 冻结与只读回读核实。
   - 重编正式入口时，按语义化版本同步更新 `internal/social/actions.go` 的 `Version` 及中英文 README 版本说明。独立验收构建不替换正式程序。
4. **验收**：
   ```sh
   mkdir -p .local
   go build -trimpath -ldflags='-s -w' -o .local/ai-social-mcp-candidate .
   go vet ./...
   go test -race -count=1 ./...
   # 涉及具体内置平台改动时可跑只读实机复验：
   # go run ./cmd/platform-probe verify -bin .local/ai-social-mcp-candidate -platform <slug>
   ```

## 隐私与安全红线

- **严禁提交** `.local/` 运行数据、本地 Chrome Profile、SQLite 账本、Cookie、真实账号 ID/昵称、作品原文、素材文件或密钥。
- **严禁**绕过平台验证码/风控、移除默认只读护栏或向 `social_browser` 开放任意 JS `eval`。

## 协议

向本项目提交的代码默认以 [Apache License 2.0](LICENSE) 发布。
