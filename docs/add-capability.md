# 新增只读能力

阅读 internal/social/capability.go 的 Platform、View、Read 和 internal/platforms/xiaohongshu/platform.go 示例。已有接入记录继续使用同一环境。

1. 在 internal/platforms/站点名 的 Platform() 声明 Name、官方 HTTPS 首页 Home 和 Capabilities。首次固化在 internal/platforms/registry.go 增加导入与一次 Platform() 调用。后续只改站点包。
2. 用 social.Read("领域.动作", 简述, social.Public 或 social.Self, 校验函数, 执行函数) 注册。参数为带 json 标签的具体结构体。校验 func(T) error。执行 func(context.Context, social.View, T) social.Result。公开数据可用 Public。Self 必须提供 Identify，独立核实稳定账号并返回 social.DataResult(id,nil)。
3. v.Page 是已独占的 Rod 页。使用固定来源、受限参数与受审脚本。核对最终路由、页面归属、字段唯一性和加载状态。返回 social.DataResult(v.Account, 数据) 或 social.Fail(错误码, 阶段, 建议)。不返回原始页面、凭证或推测值。不得借只读能力执行写入。
4. 补合成页面和反例，运行站点测试、编译候选。设置 AI_SOCIAL_TOOLS=5，用 social_inspect(platform,action) 查参数，social_run(platform,action,args) 执行。重启后复读并核对。已有 11 工具为默认，禁止替换正式入口。
