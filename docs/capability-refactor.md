# 能力重构验收记录

## 阶段 0　v2.16.0

本地与 GitHub main 同为 59ee35a2cf5cba6c69fc2dae5bfa0fc84f395a36。从该提交创建独立 worktree。保留原 v3 工作区、正式入口、账号目录和账本。候选只在忽略目录构建，禁止替换正式入口、合并主线或发版。

macOS 27.2.1 arm64，Go 1.27.5。用以下命令在基线运行。每轮是新进程和空目录，保留操作系统缓存。耗时从创建进程前至取得完整工具列表，空闲主进程采样 1 秒，无 Chrome、人工等待或业务调用。字节含 UTF-8 JSON-RPC 换行，不代表计费 token。

```sh
mkdir -p .local
go build -trimpath -buildvcs=false -ldflags='-s -w' -o .local/base .
python3 scripts/measure_mcp.py .local/base
go test -race -count=1 ./...
```

- 完整程序 18,546,610 B，SHA-256 为 ecfb4c458d9d9a7680de96ef66aabd9bd36bbd3305fe4ac9fa9d52e7f5485b66。
- 三次启动 15.222、18.267、36.087 ms。预跑首轮 738.702 ms 超出 200 ms，未定位原因。三次 RSS 21,921,792、21,905,408、23,642,112 B，均超 20 MB。CPU 中位 0.0019%。三轮零失败。
- 初始化含通知收发 827 B，工具列表请求 59 B、响应 9,390 B，发现合计 10,276 B。11 个入口共用 social_ 前缀，依次为 account、analytics、browser、connect、inspect、interact、notifications、posts、publish、search、task。
- 全仓竞态测试通过。沙箱禁止回环监听时，浏览器测试无法启动，需允许本机临时端口与隔离 Chrome。

### 现有范围与保护

按基线实现及 README 矩阵分类。六站保留身份、资料和已有查询路径。优先迁移小红书图文与视频、抖音和视频号视频发布。本人作品、上传及回执比对即使取消公开入口也需保留。小红书互动与清未读、三站删除涉及副作用，继续沿用旧保护。搜索、分析、列表、通知等保留原范围，等待实际使用成本和替代证据。B 站、X 和 YouTube 保持确定层只读。通用平台使用接入记录与智能浏览器。

TestLegacyActionsV216 固定旧动作，TestHistoricalProfilePath 固定默认及副账号路径。TestLedgerV216 在合成数据上用原素材指纹与模拟提交，固定任务 ID、未知冻结、只读复核、改名、换键及回退预期。跨构建复测时用 go test -c 各编译一份 internal/social 测试程序，设置 AI_SOCIAL_TEST_LEDGER_DIR 为同一个全新临时目录，用 -test.run '^TestLedgerV216$/^seed$' 在基线写入，再按 candidate、rollback 分别在候选与基线执行。始终复用最新库，不能还原旧快照。

后续按小红书资料、独立陌生平台、未知业务、两类发布、工具对照、逐站迁移的顺序验收。任一错号、静默误报、重复提交、冻结失效、回滚丢账立即停止相应迁移。实站与离线结论分列。

## 阶段 1　小红书本人资料

冻结候选 SHA-256 为 97b558b60681ed88226e9e02f7d9c43c22f12505d55cb21d8c915cd9d31d8ba1。默认 11 工具。AI_SOCIAL_TOOLS=5 仅用于隔离候选，尚未覆盖全部业务。直接使用 SDK 已依赖的 jsonschema-go，无新增模块。按[能力开发卡](add-capability.md)注册。旧入口的 me 经同一执行路径保留旧动作、资料、互动字段、笔记与临时引用。未装配的历史实现仍留作迁移对照。

- 本人证据包括新提交的登录页状态、唯一可见本人入口、当前路由、页面登录 ID 与主页归属。实站 basicInfo 没有内部 ID 时，独立比对登录资料和主页的小红书号。昵称只取主页。粉丝同时要求语义类型和唯一标签，保留页面显示字符串。
- TestXHSProfileMCPStdioOffline 使用真实 stdio 子进程和禁网 Chrome，拦截文档提供合成页面。通过 0、重启后 147、昵称变化、同名他人、显式错号、重复与缺失标签、延迟、掉线、浏览器断开和旧客户端回归。TestReadContract 检查缺策略、重复、参数、静态发现、官网冲突。TestOwnerAndDisplayCount 补充不同账号标识和缩写。
- 用户指定日常账号环境只读验收。两个新进程各直接调用一次 social_run，均成功，业务请求与结果分别 144 B 和 315 B，用时 4052、5980 ms。第三进程旧 me 返回相同身份、昵称和粉丝显示值，保留作品。实站值未发生变化。不同返回范围不作成本胜负结论。
- 基线 seed → 候选 candidate → 基线 rollback 跨测试程序验证通过。首次并行竞态回归发现接入租约查询超时被误报为存储失败，已按上下文区分超时与取消。go test -race -count=1 -p 2 ./... 和 go vet ./... 通过。无真实发布、删除或互动。
