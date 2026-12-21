# 新增平台能力

## 普通只读

阅读 internal/social/capability.go 的 Platform、View、Read 和 internal/platforms/github/platform.go 公开读取示例，或 internal/platforms/reddit/platform.go 本人示例。已有接入记录继续使用同一环境。

1. 在 internal/platforms/站点名 的 Platform() 声明 Name、官方 HTTPS 首页 Home 和 Capabilities。首次固化在 internal/platforms/registry.go 增加导入与一次 Platform() 调用。后续只改站点包。
2. 用 social.Read("领域.动作", 简述, social.Public 或 social.Self, 校验函数, 执行函数) 注册。参数为带 json 标签的具体结构体。校验 func(T) error。执行 func(context.Context, social.View, T) social.Result。公开数据可用 Public。Self 必须提供 Identify，独立核实稳定账号并返回 social.DataResult(id,nil)。
3. v.Page 是已独占的 Rod 页。使用固定来源、受限参数与受审脚本。核对最终路由、页面归属、字段唯一性和加载状态。返回 social.DataResult(v.Account, 数据) 或 social.Fail(错误码, 阶段, 建议)。不返回原始页面、凭证或推测值。不得借只读能力执行写入。
4. 补合成页面和反例，运行站点测试、编译候选。设置 AI_SOCIAL_TOOLS=5，用 social_inspect(platform,action) 查参数，social_run(platform,action,args) 执行。重启后复读并核对。已有 11 工具为默认，禁止替换正式入口。

新平台由已有接入记录建立会话。`Platform.Open` 仅用于历史内置平台。迁移 v2 读取时在同一个 `social.Read` 上声明 `LegacyRead`，由兼容层转换旧参数、保留节流策略，并移除旧读取回调。新增能力无需旧别名。

## 涉及写入时

- 新的按内容防重业务用 `social.Write(action, summary, validate, prepare)`，参见 [TestConnectedWrite](../internal/app/write_test.go)。必须提供 `Identify`。平台负责核实目标、范围和素材。`prepare` 只读，不得提前提交。返回 `social.Intent`，其中 `Target` 是稳定目标，`Parameters` 是完整规范化参数，包含实际素材摘要。失败返回明确错误。
- 核心持有独占会话，核对来源、写入开关、账号、确认和 key，计算防重指纹并先写入账本。`Execute` 重新检查当前账号、目标、范围及控件，将唯一不可逆操作包在 `submit` 内。只有独立核对提交结果后才返回回执。未知时冻结，凭原任务号只读核实，禁止换账号、换渠道或换键重发。
- 新接入平台的写入默认关闭。`AI_SOCIAL_CONNECTED_WRITES` 按完整配置名逐项开启，`demo:work` 不包含 `demo` 或 `demo_work`。三站旧发布继续使用原开关和 `social.Publication`，保留原动作、指纹、任务号和复核逻辑。不得另注册相同发布路径绕过旧保护。
- 补离线错号、目标切换、未授权、重复、回执缺失和重启恢复用例。改公共保护时跑 `scripts/check_ledger.sh` 及全仓竞态测试。真实写入另需当次明确授权。
