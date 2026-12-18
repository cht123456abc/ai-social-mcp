# 脱敏验证记录

## 2026-12-18 · v2.3.2 修复 `go test` 下 `startWarmReaper` 递归拉起测试进程缺陷

- **改动**：[capture.go](../internal/onboard/capture.go) 的 `startWarmReaper` 增加 `testing.Testing()` 与 `.test` 后缀守卫，彻底禁止测试二进制自我递归启动 `_reap`；[e2e_test.go](../internal/onboard/e2e_test.go) 为各热会话子测试补齐 `t.Cleanup` 强制回收，确保失败路径同样 0 进程残留。
- **验证**：`go vet ./...`、`go test -race -count=1 ./internal/onboard` 全绿，测试结束后实测 `ps` 确认 `ai-social-mcp/.local/tmp/` 下残留测试 Chrome 与 `onboard.test` 均为 0。

## 2026-12-18 · v2.3.1 新平台适配 Agent 行为硬约束与 `NEXT_ACTION` 状态机

- **改动**：在最高优先级 [AGENTS.md](../AGENTS.md) 与 [SKILL.md](../.agents/skills/ai-social-maintenance/SKILL.md) 确立新平台适配 4 条硬约束（首轮零探索、禁改 `.go`/`.js` 围栏、异常走轻量 `flash` 子 Agent 生成配置、`promote -release` 免二次核查）；[capture.go](../internal/onboard/capture.go)、[verify.go](../internal/onboard/verify.go)、[promote.go](../internal/onboard/promote.go) 增加显式 `NEXT_ACTION` 状态机指令；[spec.go](../sites/spec.go) 为 `home` 补齐 `omitempty` 并清理 [sites/instagram/site.json](../sites/instagram/site.json) 空字段。
- **验证**：`go vet ./...`、`go test -race -count=1 ./sites ./internal/sites ./internal/social ./internal/browser ./internal/onboard`（含 `TestComputeCaptureNextAction` 与 5 原型 E2E）与 `./bin/ai-social-mcp onboard verify -platform instagram -builtin -extra weibo -version 2.3.1` 全项通过。

## 2026-12-18 Instagram 内置只读声明式站点接入（v2.3.0）

- **改动**：新增声明式站点包 `sites/instagram/site.json`，自动联动内置注册、域名白名单、`docs/instagram.md` 与能力表，核心引擎 0 侵入。
- **验证**：`go vet ./...`、`go test -race ./internal/sites ./internal/social ./internal/browser` 与 `ai-social-mcp onboard verify -platform instagram -builtin` 通过；热固化实机：`instagram.inspect` 1.75s、`instagram.list` 6.28s (count=0)、`instagram.unread` 2.22s

## 2026-12-18 · v2.2.0 极速适配闭环升级（Schema 瘦身 5 倍、`capture/verify` 自诊断闭环、热会话/环境硬修与 5 原型 E2E）

- **改动**：
  - **约定大于配置与能力门控**：[sites/spec.go](../sites/spec.go) 新增 `Spec.WithDefaults()`（引擎自动补全通用 `/recover`/`/checkpoint`/`/two_step_verification` 验证拦截、captcha iframe、登录/空态正则、默认 `home`/`allowed_domains`/`docs`，新站点 JSON 由 ~155 行压至 ~25–40 行）与纯数据 `posts.api` 列表模式；[internal/creator/driver.go](../internal/creator/driver.go) 与 [internal/sites/compile.go](../internal/sites/compile.go) 按 `HasMetrics()` 自动门控 `get_note_stats`；[internal/sites/runtime.js](../internal/sites/runtime.js) 修复骨架卡片无有效 ID 时提前返回空数组 `[]` 截断轮询的缺陷，并修复 `check_shadow` 仅查 `badge_selector` 漏查 `container` 的问题。
  - **`capture` / `verify` / `promote` 全链路硬修与自诊断**：[capture.js](../internal/onboard/capture.js) 与 [capture.go](../internal/onboard/capture.go) 升级卡片深度解剖（`text_blocks` / `buttons` / `aria_shape` / `httponly_cookie_names` / 骨架过滤与延迟水合等待）、多标签页登录自动接管、内联 `draft` 与 0.5s 现场 `draft_dry_run` 试跑；[verify.go](../internal/onboard/verify.go) 修复 `closeWarmChrome` / `_reap` 的 `go-rod` 浅拷贝空指针 `SIGSEGV`（改为 PID 追踪 + 等待进程完全退出，杜绝 `SingletonLock` 残留）、新增脱敏字段回显与失败页 `diag` 快照；[promote.go](../internal/onboard/promote.go) 修复 `goEnv()` 与 `env.sh` 对齐（`GOCACHE=.local/cache` + `TMPDIR`/`GOTMPDIR=.local/tmp`），macOS 免前置 `. ./env.sh` 一次通过 `-race`；[SKILL.md](../.agents/skills/ai-social-maintenance/SKILL.md) 内联 25 行极简 Schema 速查卡与零读源码/零写探针铁律。
- **离线 5 原型 E2E、失忆子 Agent 盲测与线上实机复验**（`bin/ai-social-mcp` `v2.2.0`，21 MB，3 直接依赖，10 工具）：
  - 离线：`go vet ./...` 与全仓 `go test -race -count=1 ./...` 全部通过（54s），含 [e2e_test.go](../internal/onboard/e2e_test.go) 5 大真实平台原型（混淆 SPA 懒加载+骨架+`aria-label` 热会话复用、Shadow DOM、HttpOnly Cookie、纯 `posts.api`、无指标与空账号）、`TestCloseWarmChromeClosesWithoutPanic`、`TestCaptureMultiTabLoginDetection`、`TestCaptureVerifyPathsRejectsRecoverAnd2FA` 及 `TestPromoteGoEnvStandaloneWithoutEnvSh`。
  - 失忆子 Agent 盲测（隔离陌生 Mock 站 `mockpulse`，含混淆类名、HttpOnly Cookie、骨架屏与中文 `aria-label` 指标）：**3 轮工具调用 / 46 秒跑通 `HOT_VERIFY PASS`**（`capture 1.68s` + 热复用 `verify 1.84s`），0 读源码、0 写 Python 脚本、峰值上下文 25.8k tokens。
  - 线上实机（`./bin/ai-social-mcp onboard verify -platform facebook -builtin -extra weibo -version 2.2.0`，37s）：`collision_guard (facebook): PASS`、`version=2.2.0`、`tools=10`、`weibo.inspect`（0s）、`facebook.inspect`（6.88s）、`facebook.me`（1.23s）、`facebook.list`（5.03s，count=1）、`facebook.unread`（1.04s）、`write_guard`、`cdp_default_off`、`social_browser` 截图与 `AI_SOCIAL_CDP=1` 全部通过。

## 2026-12-18 Facebook 内置只读声明式站点接入（v2.1.0）

- **改动**：新增声明式站点包 `sites/facebook/site.json`，自动联动内置注册、域名白名单、`docs/facebook.md` 与能力表，核心引擎 0 侵入。
- **验证**：`go vet ./...`、`go test -race ./internal/sites ./internal/social ./internal/browser` 与 `ai-social-mcp onboard verify -platform facebook -builtin` 通过；热固化实机：`facebook.inspect` 2.11s、`facebook.list` 4.93s (count=1)、`facebook.unread` 1.59s

只保留可复用结论、适用版本和限制。历史实现查 Git。

## 2026-12-18 · v2.0.0 20x 新平台适配重构（声明式站点引擎、免编译热固化与单二进制 `onboard` CLI）

- **架构重构（强化轻量化 · 自我进化 · 高扩展性）**：
  - **声明式站点引擎与单一注册表**：新增零内部依赖根包 [sites/](../sites/)（`//go:embed */site.json`）与通用编译运行时 [internal/sites/runtime.js](../internal/sites/runtime.js) / [compile.go](../internal/sites/compile.go)；将 B站、X、YouTube、Reddit 全部迁为纯声明式 `sites/<slug>/site.json` 并删除 4 个重复 Go 驱动包；[types.go](../internal/social/types.go) `BuiltinPlatforms`、[app.go](../internal/app/app.go) `platformOpeners` 与 [smart_test.go](../internal/browser/smart_test.go) 域名守卫自动从嵌入式 `sites/` 派生，新增声明式内置平台零手改 Go 注册代码。
  - **安全热加载与运行时热刷新**：[loader.go](../internal/sites/loader.go) 与 [dispatch.go](../internal/social/dispatch.go) 支持扫描并运行时热加载 `<data_dir>/sites/<slug>.json`（`DisallowUnknownFields` 严禁任意 JS、禁止覆盖内置平台、强制 `https://` 与域名白名单、永远只读），无需重编二进制或重启 MCP 即可将新平台热固化为确定层只读驱动。
  - **单二进制 `ai-social-mcp onboard`（`capture` / `verify` / `promote` / `sitegen`）**：零新增第三方依赖（仍为 3 直接依赖、10 个共享 MCP 工具、21 MB 单二进制），`capture` 支持登录页与首页解耦、单趟 Shadow DOM 与通用重复卡片脱敏采样、自动生成 `draft_spec.json` 并保持热 Chrome 会话供 `verify` 复用（含自动 `_reap` 兜底释放）；`promote` 单条命令完成入仓、`sitegen` 确定性文档/能力表/版本同步、共享 Chrome `-race`、增量重编、实机复验与 Git 发版。
  - **共享无头 Chrome 测试池与 3 轮维护卡**：[testpool.go](../internal/browser/testpool.go) 为并行离线契约测试提供单 Chrome 进程 + 隐身 `BrowserContext` 隔离（`internal/sites` `-race` 仅 **2.2s**、`internal/onboard` `-race` 仅 **2.1s**）；[VISION.md](../VISION.md) 与 [维护卡](../.agents/skills/ai-social-maintenance/SKILL.md) 升级为三态极速目标（热固化纯工程 ≤30s / 内置发版纯工程 ≤60s / ≤3 轮 / ≤100k tokens）。
- **全仓离线回归与线上双平台实机复验**（`bin/ai-social-mcp` `v2.0.0`，21 MB，10 工具）：
  - 离线：`go vet ./...` 与全量 `go test -race -count=1 ./...` 全部通过（32s，含 `internal/sites` 热加载/热刷新/安全守卫测试、`internal/onboard` Shadow DOM 与 PII 脱敏测试、4 个声明式内置平台全量工作流回归）。
  - 线上（`./bin/ai-social-mcp onboard verify -platform reddit -builtin -extra weibo -version 2.0.0`，18s）：`collision_guard (reddit): PASS`、`version=2.0.0`、`tools=10`、`weibo.inspect`（0s）、`reddit.inspect`（3.48s，`logged_in=true`、`writes=false`、`caps=14`）、`reddit.me`（1.08s）、`reddit.list`（3.97s）、`reddit.unread`（5.16s）、`write_guard`、`cdp_default_off`、`social_browser` 截图与 `AI_SOCIAL_CDP=1` 全部通过。
  - 线上热验证（`./bin/ai-social-mcp onboard verify -platform youtube`，22s）：`youtube.inspect`、`youtube.me`、`youtube.list`、`youtube.unread`、`write_guard`、`cdp_default_off` 与 `social_browser` 全部通过。

## 2026-12-18 · v1.8.0 Reddit 只读驱动接入

- **基于单一注册表与共享只读契约的端到端接入**：
  - **阶段一探路与线索采样**：`platform-probe probe -platform reddit -home https://www.reddit.com/settings/ -api https://www.reddit.com/api/me.json -headed` 完成独立窗口登录并保存至 `<data_dir>/reddit-profile`（30s），验证页面常规内嵌不可见 `reCAPTCHA`（`size=invisible`）需排除于验证码拦截判定之外；随后无头采样首页 Shreddit Web Components（`shreddit-app[user-logged-in][logged-in-username]`、`#notifications-inbox-button` / `dynamic-badge[data-id="notification-count-element"]`）与 `/user/{handle}/submitted/` 发帖列表（`shreddit-post` 各项属性及空列表提示）。
  - **阶段二（内置 `reddit-rod` 驱动）**：零修改 `internal/creator`、`internal/browser`、`internal/app/app_test.go`、`internal/app/smoke_test.go` 与 `cmd/platform-probe`，仅新建 `internal/platforms/reddit`（[driver.go](../internal/platforms/reddit/driver.go) 79 行 + [posts.js](../internal/platforms/reddit/posts.js) 78 行，共 **157 行**），并在 [types.go](../internal/social/types.go) `BuiltinPlatforms` 登记元数据与 [app.go](../internal/app/app.go) `platformOpeners` 加 1 行注册即自动联动官方域名白名单（`reddit.com`/`redd.it`/`redditmedia.com`/`redditstatic.com`/`accounts.google.com`）、多模式/多账号测试与 `verify`。保持 **10 个共享工具、3 个直接依赖、18 MB 单二进制**不变。
- **离线回归与线上只读复验**（`bin/ai-social-mcp` `v1.8.0`，18 MB，10 工具）：
  - 离线：`go vet ./...` 与 `go test -race -count=1 ./internal/creator ./internal/app ./internal/browser ./internal/social ./cmd/platform-probe` 全部通过（含复用 `runReadOnlySiteContract` 的并行用例 `TestRedditReadOnlyWorkflow` 1.42s 与 `TestValidateSmartURL` 白名单测试）。
  - 线上（`go run ./cmd/platform-probe verify -platform reddit -extra weibo`）：`collision_guard (reddit): PASS`、`version=1.8.0`、`tools=10`、`weibo.inspect`（0s）、`reddit.inspect`（2.10s，`source=reddit-rod`、`logged_in=true`、`writes=false`、`has_handle=true`、`has_nickname=true`、`caps=14`）、`reddit.me`（1.84s）、`reddit.list`（6.47s，0 帖空主页正常返回 `count=0`）、`reddit.unread`（1.76s）、`reddit.write_guard`（`unsupported`/`not_sent`）、`reddit.cdp_default_off`（`permission`）、`social_browser` 实机 `open`（6.56s）/`screenshot`（60ms，`attached=true`、`bytes=109119`）/`close`（40ms）、`reddit.release`（500ms）与 `AI_SOCIAL_CDP=1` 借出校验（420ms）全部通过。

## 2026-12-18 · v1.7.1 新平台适配极致提速（单趟 Web Components 探路、契约测试复用与并行回归）

- **适配速度量化与五项提速改造**：
  - [VISION.md](../VISION.md) 正式将“新平台适配速度”纳入量化目标（阶段一 ≤1 分钟零代码；阶段二固化只读驱动总耗时 ≤5 分钟、纯工程 ≤3 分钟、单次 `probe` 采全、引擎 0 侵入、改动 ≤8 文件）。
  - [probe.js](../cmd/platform-probe/probe.js) 与 [probe.go](../cmd/platform-probe/probe.go) 过滤不可见进度条并在列表页等待可见进度条结束（上限 8s），新增 Web Components 自定义元素分布、`table_headers` 表头、空状态与 `global_flags` 脱敏采样，全阶段 `pathname`/`href` 统一脱敏 `/channel/UC_MASKED` 与 `/video/VID_MASKED`（单趟采全 YouTube Studio，零二次补采）。
  - [driver_test.go](../internal/creator/driver_test.go) 抽取共享 `runReadOnlySiteContract`，重构 X 与 YouTube 只读工作流用例（后续新只读平台仅补 HTML fixture 与期望值，测试样板减约 75%）。
  - [tools.go](../internal/app/tools.go) 与两份 `SKILL.md` 去平台枚举化，[维护卡](../.agents/skills/ai-social-maintenance/SKILL.md) 固化 `. ./env.sh` 提示、“先弹窗登录再并行读最小参考”人机流水线与按改动范围分层 `-race` 策略。
  - `internal/platforms/xiaohongshu` 4 个隔离浏览器离线用例与 `cmd/platform-probe` 用例补齐 `t.Parallel()`：`xiaohongshu` `-race` 由 47.87s 降至 **28.79s**（-40%），`cmd/platform-probe` `-race` 由 8.20s 降至 **2.95s**（-64%），全仓 `-race` 由 51s 降至 **33s**（-35%）。
- **离线回归与线上复验**（`bin/ai-social-mcp` `v1.7.1`，18 MB，10 工具）：
  - 离线：`go vet ./...` 与全量 `go test -race -count=1 ./...`（含新增 `TestProbeWebComponentsAndHiddenProgressbar` 与 `runReadOnlySiteContract`）全部通过。
  - 线上：单次 `platform-probe probe -platform youtube -builtin -home https://studio.youtube.com/ -list-selector 'a[href*="/videos"]'` 一次采全 `ytcp-inbox-trigger`、`global_flags`、`ytcp-video-section-content`、`table_headers`（6 列）与 `has_empty_state=true`、`has_progressbar=false` 且零 PII 泄漏；`platform-probe verify -platform youtube -extra weibo`（`version=1.7.1`、`tools=10`、`youtube.inspect` 2.87s、`youtube.list` 4.68s、`youtube.unread` 1.30s、内置 `social_browser` 与 `AI_SOCIAL_CDP=1`）全部通过。

## 2026-12-18 · v1.7.0 YouTube (YouTube Studio) 只读驱动接入与新架构首次实证

- **基于 `v1.6.1` 单一注册表架构的端到端接入**：
  - **阶段一探路与补充线索**：单条 `platform-probe probe -platform youtube -home https://studio.youtube.com/ -list-selector 'a[href*="/videos"]' -headed` 完成 Google 跨域登录（`accounts.google.com`）与隔离目录保存（47s），一次提取首页 `ytcp-navigation-drawer` 导航、`/channel/<UC...>/videos/upload` 动态路由与 `ytcp-inbox-trigger` 通知入口；因 YouTube Studio 采用 Polymer Web Components（`ytcp-video-section-content` / `ytcp-video-row` / `.no-content`）且页面内存在隐藏 `tp-yt-paper-progress`，补充 12s 无头 DOM 采样核实空列表与表头列结构。
  - **阶段二（内置 `youtube-rod` 驱动）**：零修改 `internal/creator`、`internal/browser`、`internal/app/app_test.go`、`internal/app/smoke_test.go` 与 `cmd/platform-probe`，仅新建 `internal/platforms/youtube`（[driver.go](../internal/platforms/youtube/driver.go) 88 行 + [posts.js](../internal/platforms/youtube/posts.js) 74 行，共 **162 行**），并在 [types.go](../internal/social/types.go) `BuiltinPlatforms` 登记元数据与 [app.go](../internal/app/app.go) `platformOpeners` 加 1 行注册即自动联动官方域名白名单（`youtube.com`/`youtu.be`/`accounts.google.com`）、多模式/多账号测试与 `verify`。保持 **10 个共享工具、3 个直接依赖、18 MB 单二进制**不变。
- **离线回归与线上只读复验**（`bin/ai-social-mcp` `v1.7.0`，18 MB，10 工具）：
  - 离线：`go vet ./...` 与全量 `go test -race ./...` 全部通过（含新增并行用例 `TestYouTubeReadOnlyWorkflow` 1.48s 与 `TestValidateSmartURL` 白名单测试，`internal/creator` 总耗时 19.96s）。
  - 线上（`go run ./cmd/platform-probe verify -platform youtube -extra weibo`）：`collision_guard (youtube): PASS`、`version=1.7.0`、`tools=10`、`weibo.inspect`（0s）、`youtube.inspect`（2.42s，`source=youtube-rod`、`logged_in=true`、`writes=false`、`has_handle=true`、`has_nickname=true`、`caps=14`）、`youtube.me`（1.77s）、`youtube.list`（6.57s，0 视频空频道正常返回 `count=0`）、`youtube.unread`（1.96s）、`youtube.write_guard`（`unsupported`/`not_sent`）、`youtube.cdp_default_off`（`permission`）、`social_browser` 实机 `open`（2.91s）/`screenshot`（100ms，`attached=true`、`bytes=32582`）/`close`（60ms）、`youtube.release`（130ms）与 `AI_SOCIAL_CDP=1` 借出校验（390ms）全部通过。

## 2026-12-18 · v1.6.1 新平台适配流程提速与单一元数据注册表

- **架构与工具链收口**：
  - [types.go](../internal/social/types.go) 新增 `BuiltinPlatforms` 单一元数据注册表（`Name`/`EnvPrefix`/`Source`/`VerifyHome`/`AllowedDomains`/`HasWrites`），[app.go](../internal/app/app.go)、[smart_url.go](../internal/browser/smart_url.go)、[verify.go](../cmd/platform-probe/verify.go) 与多模式/冒烟测试统一自动派生，新增内置平台不再需要散改多处列表。
  - [probe.go](../cmd/platform-probe/probe.go) 与 [probe.js](../cmd/platform-probe/probe.js) 新增 `-list-selector`（自动解析同源动态个人主页并脱敏路径）、首页 `feed_cards` 脱敏采样与空列表 `empty_diagnostics`（同步脱敏 `UserAvatar-Container-*` 与长数字 ID），单条命令一次采齐首页与动态主页线索。
  - [driver_test.go](../internal/creator/driver_test.go) 与 [publish_regression_test.go](../internal/creator/publish_regression_test.go) 隔离浏览器用例启用 `t.Parallel()`，`internal/creator` `-race` 回归由 48.35s 降至 **18.52s**（全套 `-race` + 编译总耗时 30s）。
  - [维护卡](../.agents/skills/ai-social-maintenance/SKILL.md) 固化“零技术术语默认路径”：新平台默认按只读确定层 + 内置 `social_browser` 推进，未登录时直接弹窗并以通俗白话引导，不再向用户抛出晦涩架构选择题。
- **离线回归与线上复验**（`bin/ai-social-mcp` `v1.6.1`，18 MB，10 工具）：
  - 离线：`go vet ./...` 与 `go test -race -count=1 ./internal/creator ./internal/app ./internal/browser ./internal/social ./cmd/platform-probe`（含 `TestProbeDynamicListSelectorAndEmptyDiagnostics`）全部通过。
  - 线上：单次 `platform-probe probe -platform x -builtin -home https://x.com/home -list-selector 'a[data-testid="AppTabBar_Profile_Link"]' -cookie twid` 一次采全首页卡片与动态空主页诊断且零 PII 泄漏；`platform-probe verify -platform x -extra weibo`（`version=1.6.1`、`tools=10`、`x.inspect` 1.62s、`x.list` 4.33s、`x.unread` 0.83s、内置 `social_browser` 与 `AI_SOCIAL_CDP=1`）全部通过。

## 2026-12-18 · v1.6.0 X (Twitter) 平台两阶段接入与探路工具国际化修复

- **两阶段平滑接入实证**：
  - **阶段一探路与工具修复**：首次用 `platform-probe` 探路 `https://x.com/home` 暴露出无头模式未剥离 `HeadlessChrome/` UA 导致 Cloudflare 403，以及中文限定登录正则/根路径重定向误判；同步修复 [probe.go](../cmd/platform-probe/probe.go) 与 [probe.js](../cmd/platform-probe/probe.js)（自动清洗无头 UA、支持根路径跳回与 `data-testid` 脱敏采集），随后以 `-headed` 完成隔离目录登录并提取脱敏 DOM 线索。
  - **引擎通用扩展（`internal/creator` + `internal/browser`）**：新增可选 `LoginAdvice` 与按 `QRSelector` 决定是否声明 `get_login_qrcode`（无扫码登录平台明确返回 `unsupported`）；支持 `List: "/{handle}"` 动态主页路径解析；[process_unix.go](../internal/browser/process_unix.go) 透传标准代理环境变量以兼容 Linux 代理环境；[smart_url.go](../internal/browser/smart_url.go) 为 `x` 配置官方域名白名单（`x.com`/`twitter.com`/`twimg.com`/`t.co`）。
  - **阶段二（内置 `x-rod` 驱动）**：新建 `internal/platforms/x`（[driver.go](../internal/platforms/x/driver.go) 76 行 + [posts.js](../internal/platforms/x/posts.js) 59 行，共 135 行），保持 **10 个共享工具、3 个直接依赖、18 MB 单二进制**不变；覆盖身份核验（`twid` + `AppTabBar_Profile_Link` + `SideNav_AccountSwitcher_Button`）、空主页与发帖主页解析（置顶重复 ID 去重、纯媒体帖兜底标题、滚动计数首值提取、跳过无状态链接推广卡）与侧栏未读标，登录与写入动作统一交内置 `social_browser`。
- **离线回归与线上只读复验**（`bin/ai-social-mcp` `v1.6.0`，18 MB，10 工具）：
  - 离线：`go vet ./...` 与 `go test -race -count=1 ./internal/creator ./internal/app ./internal/browser ./internal/social ./cmd/platform-probe`（含 `TestXWorkflow`、域名白名单、多模式与冲突拦截）全部通过。
  - 线上（`go run ./cmd/platform-probe verify -platform x -extra weibo`）：`collision_guard (x): PASS`、`version=1.6.0`、`tools=10`、`weibo.inspect`（0s）、`x.inspect`（3.17s，`source=x-rod`、`logged_in=true`、`writes=false`、`has_handle=true`、`has_nickname=true`、`caps=14`）、`x.me`（0.61s）、`x.list`（5.53s，0 帖空主页正常返回 `count=0`）、`x.unread`（1.21s）、`x.write_guard`（`unsupported`/`not_sent`）、`x.cdp_default_off`（`permission`）、`social_browser` 实机 `open`（2.37s）/`screenshot`（0.08s，`attached=true`、`bytes=48325`）/`close`（0.01s）、`x.release`（0.11s）与 `AI_SOCIAL_CDP=1` 借出校验（0.40s）全部通过。

## 2026-12-18 · v1.5.1 修复 Linux 深路径下 Chrome `SingletonSocket` 超过 108 字节限制

- **根因与修复**：[process_unix.go](../internal/browser/process_unix.go) 原将 `TMPDIR` 指向隔离 Profile 目录，在 Linux 上当 Profile 路径超过 ~60 字符时，Chromium 创建的 `$TMPDIR/.org.chromium.Chromium.XXXXXX/SingletonSocket` 超过 Unix `sun_path`（108 字节）上限导致启动失败；改为保持短 `TMPDIR`（超 40 字节回落 `/tmp`），`HOME`/`XDG_*` 仍保持目录隔离，并在 [session_test.go](../internal/browser/session_test.go) 补回归断言。
- **验证**：`go vet ./...`、`go test -race -count=1 ./internal/browser ./internal/app` 与 `go run ./cmd/platform-probe verify -platform bilibili -extra weibo`（`version=1.5.1`、`tools=10`）全部通过。

## 2026-12-18 · v1.5.0 开源发布基线（独立数据目录、标准模块路径、Apache-2.0 与 CI/Release）

- **数据目录三档解析与启动诊断**：新增 `AI_SOCIAL_DATA_DIR`（支持 `~/` 展开），未设时仓库内 `bin/ai-social-mcp` 继续沿用 `.local/data`（向后兼容本机登录态），独立预编译二进制自动回落至 `~/.ai-social-mcp`；[main.go](../main.go) 输出具体启动失败原因。
- **开源工程与合规基线**：`go.mod` 模块路径切换为 `github.com/cht123456abc/ai-social-mcp`（支持 `go install`）；新增根目录 Apache-2.0 `LICENSE` 并清理历史遗留协议文件；新增 CI / 四端 Release 自动构建工作流、Issue 模板、`CONTRIBUTING.md`、`SECURITY.md` 与 `README_EN.md`，保持 `.agents/skills/*` 与平台参数文档零干扰。
- **离线回归与线上只读复验**（`bin/ai-social-mcp` `v1.5.0`，18 MB，10 工具）：
  - 离线：`go vet ./...`、四端 `CGO_ENABLED=0` 交叉编译（`darwin/arm64`、`darwin/amd64`、`linux/amd64`、`windows/amd64`）与全量 `go test -race -count=1 ./...`（含 `TestResolveDataDir` 与 `TestStdio` `AI_SOCIAL_DATA_DIR` 隔离）全部通过。
  - 线上（`go run ./cmd/platform-probe verify -platform bilibili -extra weibo`）：`version=1.5.0`、`tools=10`、`weibo.inspect`（0s）、B站只读/分析/写保护、`cdp_default_off`、`social_browser` 实机 `open`（0.69s）/`screenshot`（0.08s，`attached=true`、`bytes=76583`）/`close`（0.01s）、`release`（0.11s）与 `AI_SOCIAL_CDP=1` 借出校验（0.43s）全部通过。

## 2026-12-18 · v1.4.0 图片 Base64 去冗余、跨平台/多账号隔离与风控状态持久化

- **图片附件 Token 轻量化**：[tools.go](../internal/app/tools.go) 在默认模式（`AI_SOCIAL_FULL_TEXT!=1`）提取 `ImageContent` 后，从 `structuredContent` 剔除原始 `data:image/...;base64,...` 仅保留 `image_attached`/`image_mime`/`image_bytes`；`AI_SOCIAL_FULL_TEXT=1` 仍保留完整 Data URI 兼容纯文本客户端。
- **跨平台、多账号与持久风控**：
  - `RiskGuard` 冷却与分档节流状态持久化至 `tasks.sqlite`（`risk_states` 表），stdio 进程重启后自动继承，且按 `platform[:profile]` 槽位隔离。
  - 移除 macOS/POSIX 硬编码：新增 macOS / Linux / Windows Chrome 自动探测与按平台构建标签隔离的进程存活检查及浏览器环境变量（`GOOS=linux`/`GOOS=windows` 交叉编译通过）。
  - 统一 `social.ParsePublishedTime`（支持 RFC3339/ISO/中英文格式与 `AI_SOCIAL_TZ` 默认时区，默认仍为 `CST +08:00`）。
  - 新增多账号隔离（`AI_SOCIAL_<PREFIX>_PROFILES` 与额外平台 `AI_SOCIAL_<PLATFORM>_PROFILES`），以 `<platform>:<profile>` 挂载独立 Chrome 数据目录、会话引用、写开关（副账号默认只读，需 `AI_SOCIAL_<PREFIX>_<PROFILE>_WRITES=1` 单独开启）、风控冷却与任务账本，并继承内置平台官方域名白名单。
- **离线回归与线上只读复验**（`bin/ai-social-mcp` `v1.4.0`，18 MB，10 工具）：
  - 离线：`go vet ./...`、`GOOS=linux GOARCH=amd64 go build ./...`、`GOOS=windows GOARCH=amd64 go build ./...` 与全量 `go test -race -count=1 ./...` 全部通过。
  - 线上（`go run ./cmd/platform-probe verify -platform bilibili -extra weibo`）：`version=1.4.0`、`tools=10`、`weibo.inspect`（0s）、B站全套只读/分析/写保护、`cdp_default_off`、`social_browser` 实机 `open`（0.69s）/`screenshot`（0.07s，`attached=true`、`bytes=77236`、无 Base64 泄漏）/`close`（0.01s）、`release`（0.11s）与 `AI_SOCIAL_CDP=1` 借出校验（0.40s）全部通过。

## 2026-12-18 · v1.3.0 内置极简智能层 `social_browser` 与 CDP 一键开关

- **单二进制开箱即用智能层**：新增第 10 个共享工具 `social_browser`（`open`/`snapshot`/`screenshot`/`act`/`wait`/`close`），直接复用各平台独立隔离 Chrome（专用临时标签页，不污染确定层主页面，零新增外部依赖、单文件约 18 MB）。支持去噪快照（同源 `iframe` 穿透、编号 `[e1..eN]`、密码自动脱敏）、会话内 JPEG 截图、拟人化交互（`click`/`type`/`press`/`scroll`/`select`/`upload`）；不开放任意 JS `eval`；内置四平台强制官方域名白名单，额外平台屏蔽 `file://`、凭据与私网/回环 SSRF（跳转后二次校验）；`upload` 强制 `confirm=true` 且限 `.local/data/media`。
- **外部 CDP 借出改为默认关闭一键开关**：`AI_SOCIAL_CDP` 未设或非 `1` 时，`social_inspect` 不声明 `browser_cdp`、`social_account(action=cdp)` 返回 `permission`，默认不对外暴露调试端口；开发者设 `AI_SOCIAL_CDP=1` 一键开启（`cmd/platform-probe` 自动注入）。新平台探索态（`AI_SOCIAL_EXTRA_PLATFORMS`）升级为 `source=<slug>-browser`、`mode=browser_only`，默认开箱可用 `social_browser`。
- **离线回归与线上只读复验**（`bin/ai-social-mcp` `v1.3.0`，`AI_SOCIAL_*_WRITES=0`，10 工具）：
  - 离线：`go vet ./...` 与全量 `-race` 回归（`internal/social`、`internal/browser`、`internal/app`、`internal/creator`、`internal/media`、`internal/platforms/xiaohongshu`、`cmd/platform-probe`）全部通过，含 `TestValidateSmartURL`（域名白名单/SSRF）、`TestSmartBrowserOfflineWorkflow`（主文档+同源 `iframe` 快照/密码脱敏/输入/下拉/点击/等待/滚动/按键/上传护栏/截图/关闭不干扰主标签页）。
  - 线上（`go run ./cmd/platform-probe verify -platform bilibili -extra weibo`）：`version=1.3.0`、`tools=10`、`weibo.inspect`（0s，`weibo-browser`/`browser_only`）、B站全套只读与写入拦截、`cdp_default_off`（`code=permission`）、`social_browser` 实机 `open`（0.67s）/`screenshot`（0.08s）/`close`（0.01s）、`release`（0.11s）以及 `AI_SOCIAL_CDP=1` 按需借出 `127.0.0.1` `/json/version`（0.43s）全部通过。

## 2026-12-18 · v1.2.0 B站两阶段接入与高扩展性端到端验收

- **两阶段平滑升级闭环实证**：
  - **阶段一（零代码 CDP 探索态）**：以 `AI_SOCIAL_EXTRA_PLATFORMS=bilibili` 启动现网 `v1.1.0`，`social_inspect` 不启 Chrome 返回 `bilibili-cdp`（`mode=cdp_only`）、非 CDP 动作拦截为 `unsupported`、`social_account(action=cdp, headed=true)` 分配隔离目录 `.local/data/bilibili-profile` 完成扫码登录并只读提取 `member.bilibili.com` 与 `passport.bilibili.com` 页面脱敏线索。
  - **引擎通用扩展升级（`internal/creator`）**：依据实测发现的 4 类跨平台共性需求，补充可选 `LoginOrigin`（兼容独立 `passport.*` 跨域登录与二维码捕获）、可选 `Identity` 自定义异步身份探针、按 `Site` 配置渐进声明 `publish_with_video`/`delete_post` 能力（`writes_enabled` 与实际支持写入对齐），以及多格式中文/标准时间戳解析（支持秒级 `2006年1月2日 15:04:05`）。
  - **阶段二（内置 `bilibili-rod` 驱动）**：新建 `internal/platforms/bilibili`（`driver.go` 56 行 + `posts.js` 29 行，共 **85 行**）与 2 行注册接入，保持 **9 个共享工具、3 个直接依赖、17 MB 单二进制**不变；已毕业平台在 `AI_SOCIAL_EXTRA_PLATFORMS` 重名启动即报错，同时保留 `AI_SOCIAL_EXTRA_PLATFORMS=weibo` 零代码接入能力。
- **离线回归与线上只读抽检**（`bin/ai-social-mcp` `v1.2.0`，`AI_SOCIAL_*_WRITES=0`，9 工具）：
  - 离线：`go vet ./...` 与 `go test -race -count=1 ./internal/creator ./internal/app ./internal/social ./internal/browser` 全部通过（含 `TestBilibiliWorkflow` 跨域登录/扫码/只读/写入拦截与 `TestParsePublishedFormats`）。
  - 线上 B站（`bilibili-rod`）：`inspect`（0.82s，`logged_in=true`、`writes_enabled=false`、`caps=10`）、`me`（0.22s）、`list`（2.91s，5 条 BV 稿件）、`detail`（1.20s，含发布时间与可见范围）、`analytics.note`（1.13s，播放/点赞/弹幕/评论/硬币/收藏/分享 7 项指标）、`search`（2.40s，`scope=own_page`）、`unread`（0.68s）、`delete` 能力拦截（`unsupported`）、`cdp`（0.0s 复用并核验 `127.0.0.1` `/json/version`）、`release`（0.10s）。另抽检 `AI_SOCIAL_EXTRA_PLATFORMS=weibo` 的 `inspect`（0.0s）与 `bilibili` 重名启动拦截均通过。

## 2026-12-17 · v1.1.0 高扩展性与 CDP 探索态平台接入验证

- **零代码新平台接入**：新增 `browser.CDPDriver` 与 `AI_SOCIAL_EXTRA_PLATFORMS`（支持 `AI_SOCIAL_<PLATFORM>_CDP_URL` 外部回环附着），为未固化驱动的新平台按需创建独立隔离目录并开放 `social_inspect`（不启 Chrome）、`social_account(action=cdp)` 与 `action=release`，非 CDP 动作统一返回 `unsupported`；非法平台名、内置平台重名或非回环 CDP 地址启动即报错。
- **验证**：`go vet ./...`、`go test -race -count=1 ./internal/app ./internal/browser ./internal/social` 全部通过（覆盖 `TestLoadDriversModesAndWrites/extra_cdp_platforms`、`TestStdio/extra_cdp_platform`、`TestCDPDriverLifecycle`）。重编 `bin/ai-social-mcp`（`v1.1.0`，17 MB，9 工具），经 stdio 实测 `AI_SOCIAL_EXTRA_PLATFORMS=demo_site` 的 `inspect`、`cdp`（校验 `127.0.0.1` `/json/version`）、`unsupported` 拦截与 `release` 全部通过。

## 2026-12-17 · v1.0.1 轻量化与小红书首屏复用核验

- **上下文与代码轻量化**：精简 `internal/platforms/xiaohongshu/types.go`（视频详情仅保留 `duration/url/width/height/format/subtitles`，去除 29 项编解码遥测与重复图片/头像 URL 字段）；复用 `internal/browser` 的 `ClassifyPath`/`CheckRoute`/`Sleep`；精简删除预检与参数结构体。
- **小红书消除 `/explore` 二次导航**：`list_feeds`、`get_unread_count`、`get_my_profile`、`get_login_qrcode` 直接复用 `Prepare` 阶段刚提交的 `/explore` 文档，离线单测断言 `Page.navigate == 1`；通过 `go vet ./...` 与全量 `go test -race -count=1 ./...`。
- **线上只读抽检**（`bin/ai-social-mcp` v1.0.1，`AI_SOCIAL_*_WRITES=0`，9 工具）：小红书 `inspect`（3.72s，`caps=11`、`writes_enabled=false`）、`list`（2.94s，对比 v1.0.0 的 5.1s）、`unread`（2.87s，对比 6.1s）、`me(note)`（4.47s，对比 6.3s，资料无头像噪声）、`detail`（视频笔记 4.67s，`video` 仅含 6 项摘要字段、零编解码/重复 URL 噪声）、`release`（0.10s）。

## 2026-12-17 · v1.0.0 三平台线上只读基线核验

确定层能力收口至 19 项，直接依赖仅保留 `rod`、`modelcontextprotocol/go-sdk`、`modernc.org/sqlite`，低频边缘路径统一交由 `action=cdp` 智能层。

在严格只读模式（`AI_SOCIAL_*_WRITES=0`）下完成 `bin/ai-social-mcp`（`v1.0.0`）三平台 22 项真实线上抽检，全部一次通过、零风控拦截、结束均正常 `release`：

- **小红书（`xhs-rod`）**：`inspect`（3.3s，`caps=11`、`writes_enabled=false`）、`status`（2.3s）、`me(note)`（6.3s，4 条作品 + 资料与互动概览）、`list`（5.1s，5 条）、`detail(brief)`（5.0s）与 `detail(full, limit=5)`（8.2s，含首屏评论与媒体信息）、`search` 带 `note_type=图文` 面板筛选（11.0s，5 条）、`unread`（6.1s）、`analytics.creator(7d)`（6.0s，15 项概览 + 4 篇笔记 + 粉丝概览）、`analytics.note`（3.3s，14 项核心指标 + 4 日趋势）、`cdp` 借出并核验 `127.0.0.1` `/json/version`（0.0s 复用）。
- **抖音（`douyin-rod`）**：`inspect`（2.5s，`caps=10`）、`me`（1.3s）、`list`（5.7s，3 条）、`unread`（1.4s）、`release`。
- **微信视频号（`wechat_channels-rod`）**：`inspect`（3.1s，`caps=10`）、`me`（2.0s）、`list`（7.8s，3 条）、`unread`（3.0s）、`release`。

## 真实写入与平台结构已知结论（来自 v0.5–v0.9 实测）

- **小红书**：私密图文与私密视频发布、单条实删全链路已验证；创作者管理页 `.note-card` 操作栏悬停显现，含 `.note-card__action-btn--del` 图标删除入口。
- **抖音**：私密视频发布与单条实删已验证；发布后若遇设备扫码验证会保留原页并返回可用二维码；管理页列表可能拼接「标题 + 正文」，卡片操作栏悬停显示 `div.op-btn-*` 与确认弹窗。
- **微信视频号**：公开视频发布与单条实删已验证；本机运行微信桌面端时登录框可能默认展示快捷登录，`qr` 仅自动点击官方切换二维码按钮 `button.js_switchToNormal`；管理页运行在 `wujie-app` 微前端（0×0 iframe）中，悬停作品行显示 `.opr-item-wrap` 操作栏，确认删除后无常驻 toast，按弹窗关闭且当前列表目标消失后整页重载复核。
- **账本与复核**：抖音/视频号 `unknown` 回执经 `social_task(verify)` 只读复核追加结果，保留原占位；新任务仅核对发起后 25 分钟内发表的作品。并发去重与崩溃占位由 `TestConcurrentDedup`、`TestCrashReservation` 回归保护。
