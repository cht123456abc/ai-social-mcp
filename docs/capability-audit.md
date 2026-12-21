# 能力重构复审与验收

从 [前六阶段](capability-refactor.md) 的 7fb8e2b 开始，两份独立审查分别检查架构与账本。下列修复由主线集成测试复核。候选版本字段保持 2.16.0，默认 11 工具，五工具仍需显式启用。保留正式入口与 main。

## 复审结论

- 普通新增平台沿用接入会话，禁止为其配置仅供历史站点使用的 Open。兼容入口从实际注册取能力，内置平台实时发现检查账号和写入开关。旧发布缺少开关实现时拒绝安装，未启用时在准备前停止。
- 模拟中发现编辑页地址变化、预览图片替换或顺序变化可能导致误提交。现核对完整地址及连续的有序预览。页面重绘可能导致保守拒绝。视频号对外层及内页账号冲突、多份列表停止读取与发放回执，增加内页延迟加载反例。
- 修复等价任务引用返回旧状态的问题。兼容显式或默认公开、统一带或不带井号的标签、LF、CRLF、CR 及组合。历史摘要无法还原任意混用的标签前缀、换行或空白。回退沿用最新账本，未知任务只读核实，禁止重发。
- 五工具对未迁移的删除、互动和清未读操作指向兼容入口。扫码提示使用本工具集的会话入口。未授权真实写入，未验证线上提交。

## 历史业务去向

本次迁移 30 项读取，合计 43 个平台与动作组合。旧调用复用注册实现与原节流策略。统计口径按每站每个动作一次计算。

| 平台 | 当前已注册 | 本轮实站只读抽查 |
|---|---|---|
| 小红书 | account.profile、post.list、post.search、post.detail、post.stats、account.stats、notification.unread、post.publish | 本人资料、推荐列表通过 |
| 抖音、视频号 | account.profile、post.own.list、post.own.search、post.detail、post.stats、notification.unread、post.publish | 抖音本人资料、列表与单条标题一致。视频号前测要求登录，停止 |
| B 站、X | 同抖音，去掉 post.publish | 两站本人资料、列表与单条标题一致 |
| YouTube | account.profile、post.own.list、post.own.search、post.detail、post.stats、account.stats | 前测登记首页与 Studio 来源冲突，未更改绑定 |
| Reddit | account.profile | 本人资料通过 |
| GitHub | repository.summary、repository.topics | 公开仓库简介和主题分别重启复读一致 |

登录状态与扫码仍由会话处理。三站删除、小红书通知列表、点赞、收藏、评论和回复共八项有副作用的操作继续使用旧入口，保留防重和回执语义。未移除原有业务。TestReadMigration 检查旧回调中没有其他业务读取。

## 最终候选

SHA-256 为 `e33af029ed7df62e163da3f22311d2d9bd4cd4d02b0f66e63385955b13ef76d1`。最终构建在五站日常环境和 GitHub 隔离环境共 16 次只读调用成功。前测受阻的两站未重试。没有复制登录资料、上传、提交或清未读。此抽查未覆盖所有动作。

- `go vet ./...`、`go test -race -count=1 -p 2 ./...` 通过。首次全量回归捕获外层空列表提前返回，修复后含延迟用例复测通过。
- `scripts/check_ledger.sh` 共 28 次通过，包括与 59ee35a 双向复用合成账本。
- `scripts/measure_task_cost.sh` 三组共 72 个模拟任务，失败 0。五工具首次请求与响应合计中位字节相对基线降低约 31% 至 38%。已知参数时，资料、列表、模拟发布、未知复核的协议 Token 中位数依次为 152、187、202、489，基线为 172、185、195、489。沿用前阶段 o200k_base 测法。空闲内存和启动长尾未重新验收。
