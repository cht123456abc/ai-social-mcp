# v3.0 三平台发布重构计划

> 历史方案，止于提交 `85744df`。独立版取消跨版本兼容和迁移，当前使用和验收以[配置指南](../../configuration.md)与[核心验收](../../operations.md)为准。


> **执行方式**　实施时用 `superpowers:executing-plans` 逐项执行，或用 `superpowers:subagent-driven-development` 分任务实施和复审。按复选框记录进度。

**目标**　默认发行包只预置小红书、微信视频号和抖音的发布能力。三个平台共用一个动作名 `post.publish`，按平台计三项。本文是实施计划，当前正式版仍为 v2.17.0。

**架构**　五个 MCP 工具共用一套接入、会话、能力注册与任务保护机制。三站使用与今后新增平台相同的接口。核心在空注册表下也能启动、接入和探索网站。

**技术栈**　Go 1.27.5+、MCP Go SDK、Rod、SQLite，单个 stdio 程序，沿用现有依赖。

**依据**　[项目宗旨](../../../VISION.md)和 [v2.17.0 验收记录](https://github.com/cht123456abc/ai-social-mcp/blob/v2.17.0/docs/capability-audit.md)。

## 分支执行记录

基线标签 `8e83b14`，从仅追加文档的 `8e62934` 开始开发。勾选表示该步骤的离线目标已完成，实际命令、样本、未达标项与风险以[验收记录](../../operations.md)为准。正式入口、主线与标签不在本次变更范围内。

| 阶段 | 提交 | 实际取舍 |
|---|---|---|
| 1 | `7ecaf24` | 冻结旧版测试，在临时源码和同一合成库中对照，避免保留生产兼容入口。 |
| 2 | `d29c6f7` | 增加可见控件、身份与加载状态反例。 |
| 3 | `287eb75` | 移除旧工具和其他业务。通用浏览器不提供页面点击、输入或任意脚本，避免绕过专用授权。 |
| 4 | `c6a39f2` | 会话接口和写入授权同步切换，避免为可编译性引入临时双轨。复核需区分旧任务，版本常量一并更新。 |
| 5 | `6798bed` | 共用会话缓存，限制探索页请求。旧目录和权限只保留映射，防止登录状态被错误复用。 |
| 6 | `6b6cb2d` | 用物理移除站点源码的临时构建验证空核心与扩展，再用模拟浏览器测试接入和撤销。 |
| 7 | `15cf479` 和本次文档提交 | 独立复审后修复换键、跨配置重放和同文案误认。新增修改能力的回归，压缩发现与回执，更新中英文迁移说明和离线验收。 |

## 三个宗旨如何验收

| 宗旨 | 实施取舍 | 验收证据 |
|---|---|---|
| 轻量化 | 同时降低 AI 完成任务的成本与程序开销。只保留一套工具和业务执行路径。 | 与 v2.17.0 五工具模式同机比较发现、首次发布、重复发布和未知复核。已知账号及参数时一次调用，日常额外读文档 0。记录字节、Token、调用数、耗时、失败率及资源占用。 |
| 自我进化 | 未覆盖的只读需求先探索。高频任务经同意才固化，低价值能力可独立移除。 | 同一隔离数据目录跑通接入、探索、提示、拒绝、固化、重启、移除与再注册。无需重建账号，没有后台扫描、自动改码或自动删业务。 |
| 高扩展性 | 平台自行声明来源、身份、参数、页面操作和回执。核心无需识别平台名或媒体类型。 | 用一个临时陌生站点验证。首次只加站点包和一处组装，第二项能力只改站点包。核心改动 0，普通只读固化改动文件 ≤8 个。 |

沿用项目目标。程序 ≤30 MB，空闲主进程 ≤20 MB，冷启动 ≤200 ms，空闲 CPU 接近零。单工具说明争取 ≤150 Token，普通结构化结果平均 ≤100 Token，完整普通回执 ≤200 Token。单次新站接入只调一次工具，扣除人工等待 ≤30 秒。普通只读固化总耗时 ≤5 分钟，扣除人工登录 ≤3 分钟。资源或成本未达标时列出差距和原因，代码行数只作参考。

## 交付范围与全局约束

| 预置平台 | 唯一业务 | 沿用的发布范围 |
|---|---|---|
| 小红书 `xiaohongshu` | `post.publish` | 图文或视频，保留已有可见范围、话题、原创与 AI 声明 |
| 微信视频号 `wechat_channels` | `post.publish` | 公开 MP4，立即发表，不显示位置 |
| 抖音 `douyin` | `post.publish` | 公开或仅自己可见的 MP4 |

- **工具只留五个**。`social_connect` 接入和重登，`social_inspect` 查参数、核验账号和管理会话，`social_browser` 探索，`social_run` 执行已注册能力，`social_task` 按任务号查状态或执行受支持的只读复核。
- **不提供本人作品查看**。从注册表、参数、返回结果和文档移除作品列表、详情、统计及个人资料业务。发布内部仅提取核对身份、区分新旧作品和证明回执所需的信息。禁止借 `inspect` 或 `task` 返回作品列表。
- **移除其他预置业务**。删除 X、B 站、YouTube、Reddit、GitHub 的专用实现，以及推荐、搜索、通知、互动、删除等路径。保留用户已有的浏览器目录、接入记录、风险状态和任务历史。停用的能力不得通过浏览器绕过写入保护。
- **允许接口破坏性变化**。移除十一工具及 `AI_SOCIAL_TOOLS` 切换。账号绑定、写入权限、防重和未知冻结须连续有效。三站写入默认关闭，真实写入另需当次授权，计划本身不授予权限。

## 复审重点

1. 旧客户端或模型按记忆调用作品查询、删除或 X 发布时，应明确拒绝，零页面操作。见任务 3。
2. 视频号隐藏控件与可见位置、定时状态冲突时不得提交。见任务 2。
3. 首次发布确实没有历史作品时，须区分空列表和加载未完成。见任务 2。
4. 换键、改名、跨版本或回退后，未知任务仍能找回且不会二次提交。见任务 1、4。
5. 额外平台与历史目录同名、副账号写入开关相似或重新登记官网冲突时，不能借用登录状态或继承权限。见任务 5。

---

## 执行顺序

实施时从已核对的主线新建 `codex/v3-publish-only`。先执行 `. ./env.sh`，候选只构建到 `.local/`，使用独立临时数据目录、合成素材和离线页面。每项先跑新增反例，记录预期失败，再做最小改动并复测。每项通过后检查 `git diff --cached --check` 和暂存差异，单独提交。保留可编译、可回退的检查点。

### 任务 1　冻结可比较的基线和旧账本

**文件**　`scripts/measure_task_cost.sh`、`scripts/check_ledger.sh`、`internal/app/cost_test.go`、`internal/social/baseline_test.go`。复用 `scripts/measure_mcp.py`。

**输入与产物**　以标签 `v2.17.0` 的五工具程序为主基线，另保留原 v2.16 账本样本。生成独立的旧版测试程序和脱敏指标，避免旧测试依赖未来删除的类型。

- [x] 新增 `TestPublishCostMatrix`，要求两个版本都完成同一组合成图文、视频、未知复核任务。先运行 `bash scripts/measure_task_cost.sh 3`，确认现脚本仍比较旧版三组工具并包含将删除的读任务。
- [x] 改为分别从标签归档和候选工作树构建，旧版测试适配只存在于测试目录。统一输入、等待、轮次和成功判据，分开统计首次发现和参数已知的请求。重复发布成本用不同意图测量，重放单独测。
- [x] 用旧版构造已核实、未知、明确未发送和历史已删除业务的合成任务。保存固定期望 ID、状态、回执与提交计数。运行 `bash scripts/check_ledger.sh` 和新成本脚本，确认基线可重放，数据不入库。
- [x] 提交 `test: freeze publication costs and v2 ledger fixtures`。

### 任务 2　保护三站发布，收窄内部读取

**文件**　`internal/creator/{posts.go,publish.go,publish_guard.js,publish_regression_test.go}`、`internal/platforms/wechat_channels/{publish.js,posts.js}`、`internal/platforms/douyin/{publish.js,posts.js}`、`internal/platforms/xiaohongshu/{profile.go,rod_session.go,publish_guard.js,publish_safety_test.go}`。

**接口**　保留小红书包内 `publishProfile`、`newPostID` 和创作者公共包内 `list`、`match` 的回执用途。只保留核验必需的字段。公开列表和指标入口在任务 3 一并移除。

- [x] 为视频号补 `TestWeChatEditorConflict`。隐藏的“不显示位置、不定时”与可见的地点或定时控件并存，要求模拟提交计数为 0。运行 `go test -count=1 ./internal/creator -run TestWeChatEditorConflict` 复现错误放行。
- [x] 视频号核验控件可见、唯一、选中状态一致，绑定位置和定时节点并在提交事件再次核对。外层与 iframe 账号冲突、多个列表、目标替换均停止。保留抖音私密回跳和小红书有序预览保护。
- [x] 补 `TestPublishEmptyBaseline`，已加载且确认空列表允许继续，未加载或归属冲突禁止提交。保留小红书独立创作者身份核验，图文与视频分别验证。提交后证据不足一律 `unknown`。
- [x] 运行 `go test -count=1 ./internal/creator ./internal/platforms/xiaohongshu -run 'Publish|WeChat|RodOfflineCreator'`，确认正例只提交一次，冲突反例零提交。提交 `fix: verify publication controls and ownership before submit`。

### 任务 3　一次切到五工具、三平台、三项发布

**文件**　`internal/app/{tools.go,app.go,smoke_test.go,migration_test.go,independent_test.go}`、`internal/platforms/registry.go`、三站的 `platform.go`、`internal/platforms/legacyconfig/profiles.go`、`cmd/platform-probe/verify.go`。

**接口**　沿用 `platforms.Registry() []social.Platform`、`Service.Discover(slot, action string) Result` 和 `Service.Run(context.Context, RunArgs) Result`。默认发行包在空库的发现结果严格等于上表。用户后续添加的能力不受硬编码白名单限制。

- [x] 新增 `TestV3Surface`。分别在未设和设置旧模式变量时断言工具名称集合相同。三站各只发现 `post.publish`，效果为写入。拒绝 `post.own.list`、`post.list`、`post.detail`、`account.profile`、删除、互动和 X 发布。运行 `go test ./internal/app -run TestV3Surface`，确认 v2 多出的工具和动作会使断言失败。
- [x] 去掉双模式注册、旧参数入口和多余平台注册。保留身份、登录、二维码、释放、冷却恢复及按任务核实。静态发现不开 Chrome。将探针改为只核对发现、会话和只读身份，移除旧业务调用。
- [x] 删除五个退出平台包和无引用的业务实现，包括 `internal/browser/delete.go`、`delete.js` 及小红书搜索、统计、互动、通知模块。删除各站旧回调和仅供公开查询的解析字段。将混合测试中的发布与复核断言先拆出，保留错号、断线、并发和回执反例。
- [x] 执行 `go test -count=1 ./...`，核对五个工具及三个发布契约，旧工具调用不得启动浏览器。提交 `refactor!: ship five tools and only three publication capabilities`。

### 任务 4　合并写入路径，隔离历史指纹

**文件**　`internal/social/{capability.go,write.go,submit.go,ledger.go,review.go,guard.go,actions.go,types.go}`、`internal/app/publication_test.go`、`internal/creator/publication.go`、三站发布实现。新增 `internal/social/v2_fingerprint.go` 隔离历史编码。

**接口**　统一使用 `social.Write[T]`、`social.Intent`、`social.Submit`。沿用 `prepare(context.Context, social.View, T) (social.Intent, social.Result)`，平台提交与独立核验置于 `Intent.Execute`。保留普通扩展的 `social.Read[T]`，默认不注册业务读取。

- [x] 增加 `TestV3PublicationRoundTrip`，覆盖三站四种媒体路径、同键改内容、同内容换键、并发、取消、点击异常和伪回执。先用 `go test ./internal/app -run TestV3PublicationRoundTrip` 验证现有普通写入尚不能复用历史发布任务。
- [x] 增加 `TestPublicationOrigin`。小红书在 `www.xiaohongshu.com` 识别本人，在 `creator.xiaohongshu.com` 上传和提交。当前 `withPage` 只接受单一首页来源。将允许的发布来源随能力声明，逐阶段精确核对来源和身份，未声明的子域、跳转或换号必须拒绝。其他能力默认仍限登记来源。
- [x] 将三站输入及素材处理留在平台包和 `internal/media`。在独占会话中先核验来源、账号、授权、写入开关和实际素材快照。按稳定意图预留账本后仅授予一次提交权。明确未发送才可释放，提交后的异常保持冻结。释放会话时清理快照。
- [x] 旧发布专用编码只计算历史任务、键、等价写法与冻结指纹，保留原任务号、来源及复核记录。三站沿用旧程序可识别的预留格式。普通新增写入无需理解 v2。只读复核沿用抖音、视频号已有支持范围，小红书证据不足时保留未知状态。
- [x] 用同一最新合成库依次跑 v2 → v3 → v2 和 v3 → v2 → v3。执行 `bash scripts/check_ledger.sh` 及 `go test -race -count=1 ./internal/social ./internal/app ./internal/creator ./internal/platforms/xiaohongshu`。已核实任务正确复用，未决任务零重发，历史任务仍能查。提交 `refactor!: unify write grants, profile ownership and v2 task protection`。

### 任务 5　消除旧分发和平台特例

**文件**　`internal/app/app.go`、`internal/social/{connect.go,service.go,dispatch.go,legacy.go,publication.go,usage.go}`、`internal/browser/{profile.go,session.go,smart.go,smart_url.go}`、`internal/creator/session.go`、`internal/platforms/registry.go`、`internal/app/{app_test.go,connect_test.go}`。

**接口**　会话用 `platform[:profile]` 定位。浏览器入口改为 `RunBrowser(context.Context, social.BrowserArgs) social.Result`。平台声明官网、允许域名和身份函数，组装层传给通用会话。旧目录和开关仅作配置映射。

- [x] 新增 `TestEmptyRegistry`、`TestProfileUpgrade`。空注册表仍可接入、探索和释放。原三站主副账号路径不变，保留 `xhs-profile` 防冲突，显式授权不跨配置继承。先运行 `go test ./internal/app -run 'EmptyRegistry|ProfileUpgrade'`，确认旧启动依赖预置站点。
- [x] 统一接入和会话创建，删除 `Platform.Open` 的历史专用分支及 `legacyconfig` 集中站点表。迁移旧路径配置时不复制账号数据。原官网冲突明确拒绝。保留域名校验、受限素材路径、节流、验证冷却和默认关闭的 CDP。
- [x] 将浏览器、会话和任务操作直接交给各自入口。删除业务 `Invoke`、`LegacyRead`、`LegacyOperations`、`legacyArgs`、`Publication` 双轨分发、旧 `Command` 及其专用校验。旧账本编码不得参与业务路由。
- [x] 执行 `go test -race -count=1 ./...`、`bash scripts/check_ledger.sh`。确认空注册表不依赖任何特定平台，三站账号与账本回归通过。提交 `refactor: share one session model and restrict the exploration tab`。

### 任务 6　验证自我进化和扩展成本

**文件**　`internal/social/usage.go`、`internal/app/{evolution_test.go,write_test.go}`、`docs/add-capability.md`。陌生站点仅用临时测试包，禁止随正式包注册。

**接口**　沿用 `social_browser(close, business, key)` 上报与 `decline` 反馈。精确匹配当前注册能力。只保存受限业务名、时间和去重摘要。

- [x] 扩展 `TestUnlistedBusinessLifecycle`。同一配置 30 天内第三次不同任务成功才提示。重复键、失败、部分完成、未上报、已覆盖、拒绝静默均不得误计。移除后跨过静默窗口重新计数。运行 `go test ./internal/app -run TestUnlistedBusinessLifecycle` 检查旧动作映射残留。
- [x] 删除旧业务枚举和别名映射，按点分业务名判定覆盖。接入成功即停。后续独立任务再探索，用户同意才开发、测试和重编。低频能力由维护时评估退出，保留账号与历史任务。
- [x] 在隔离构建接入陌生站点，新增一项只读能力，再在同站新增第二项。记录改动文件、用时、按需发现和直接调用成本。移除后重启仍能探索，恢复后无需重新接入。用 `TestConnectedWrite` 验证通用写入仍可独立扩展。
- [x] 运行 `go test -race -count=1 ./internal/app -run 'UnlistedBusinessLifecycle|ConnectedWrite|EmptyRegistry|V3Surface'`。正式构建仍只有三项预置发布。提交 `test: verify capability addition removal and rediscovery`。

### 任务 7　衡量收益、迁移与发布

**文件**　`README.md`、`README_EN.md`、`VISION.md`、`ROADMAP.md`、`CONTRIBUTING.md`、`SECURITY.md`、`docs/`、`.agents/skills/ai-social-*/SKILL.md`、`internal/social/actions.go`、`.github/workflows/ci.yml`。

- [x] 用 `TestStdio` 固定版本 `3.0.0` 与五个工具，先确认旧版本失败。更新版本、配置、操作卡和迁移指南。列出已移除的客户端调用、旧配置处理、数据目录和回退步骤。清理过时使用指南，历史验收注明对应版本。
- [x] 运行 `go vet ./...`、`go test -race -count=1 -p 2 ./...`、`bash scripts/check_ledger.sh` 和 CI 的跨平台构建。记录跳过项。三站合成发布、实站只读检查、真实写入分别报告，禁止将模拟结果写成实站通过。
- [x] 执行 `go build -trimpath -buildvcs=false -ldflags='-s -w' -o .local/ai-social-mcp-v3 .`，再执行 `python3 scripts/measure_mcp.py .local/ai-social-mcp-v3 --tools 5 --runs 10` 和 `bash scripts/measure_task_cost.sh 3`。旧版同机同参数复测。记录首轮、中位、最大值、空闲 RSS、CPU 和二进制体积。协议字节与 Token、模型费用分开，未测项明确标记。
- [x] 在 `docs/operations.md` 按三个宗旨逐项对照。若发生错号、错范围、重复提交、伪回执或冻结失效，停止切换。若成本回升，定位到工具说明、调用轮次或回执大小再决定取舍。不得削弱保护换取指标。
- [x] 提交 `release: prepare v3.0.0 with three publishing platforms`。

## 待维护者决定

正式切换时按项目交付规则核对入口、主线提交与 `v3.0.0` 标签。回退时先停止新进程，切回已验证的 v2.17.0 程序及客户端配置，沿用最新账本，绝不恢复旧库快照或重发未决任务。
