# 平台包开发

接入和探索无需开发。新能力先获同意，旧能力按[维护卡](../.agents/skills/ai-social-maintenance/SKILL.md)修复。保留探索时的业务名。先用真实成功路径构造隔离反例。

## 注册

1. 在 `internal/platforms/<name>/platform.go` 定义 `Platform() social.Platform`。Name 和 Home 匹配接入记录，DisplayName 供公共指引检查。首次在 `internal/platforms/registry.go` 加一次注册。后续能力和测试只改站点包。
2. 以 `internal/social/capability.go` 和 `write.go` 为接口依据。输入结构 JSON 标签同时用于参数发现和校验。用 `social.Read(action, summary, access, validate, run)`。公开查询用 Public，本人业务用 Self 并实现 Identify。核对页面、来源、唯一目标和账号再返回最少字段。
3. 用 ReadPages 声明额外只读 HTTPS 页，精确到路径，无查询和片段。受保护写入逐项声明 BrowserActions，绑定唯一 Business、精确 URL、Summary、有序 Values、Verify、PagePolicy 和 PageRequest。仅可核对同一准备任务时同时声明 AllowResume 和 Resume。浏览器业务不注册为 social_run。提交或上传来源不授予导航权限。

## 写入和复核

- `social.Write` 的 prepare 返回 `social.Intent`。prepare 用 media.Freeze 冻结素材，Files、Values 和 Cleanup 交框架接管或回收。Execute 只有在 Submit 回调里才可点击最终按钮，首次尝试即消耗权限，错误和异常禁止再试。点击前复核文档、本人、范围和唯一控件。独立来源显式声明 WithSubmitOrigin 和 WithUploadOrigins。审查平台回调的实际行为。
- 仅确定未发送时才报预检失败。页面变化或超时按原故障返回，保留原文档，释放事件监听。框架判定是否交接。禁止为智能层预设替代步骤。未知先核实，修复不改变原提交状态。
- 已取得关联证据时，在提交成功后、离开编辑器前用 Execute 的上下文调用 `social.Observe(ctx, evidence)`。仅首份稳定可序列化证据的摘要和时间入账。用 social.WithReview[T] 声明复核参数和证据要求，实现 Platform.Review 独立重算。证据充分才返回 `social.Verified`，同标题不足以确认。

## 验收和移除

执行[离线验收](operations.md)。新进程用 social_inspect 查参数，social_run 直接调用。覆盖跳转、换号、控件变化、响应丢失、并发独立任务、重启复核和重复提交。删除声明、实现和测试，最后一项可撤包及注册。保留账号目录、官网记录与账本，重编后仍能探索和同源再注册。
