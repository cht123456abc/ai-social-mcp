---
name: ai-social-ops
description: 发布、智能层接管和交付。
---

接入一次 social_connect，成功即停。参数齐直接 social_run，否则 social_inspect 传 platform、action、live=true。副账号用 platform:profile。

明确发布即授权本次。核对本人、素材绝对路径、文案、范围，按委托选材拟稿，只问缺项或冲突。post.publish 传 account、confirm=true 和 args。

各平台独立交付。未知按 task_id 或原账号管理页只读核实，禁止重发。仅 not_sent 且 next=act 时立即用 social_browser 传原 platform、action=act 和 data 的 op、ref，可能直接提交。verified 停止写入。

查询缺失或 explore 用探索页，按快照 ref、ops 操作。完整成功才 close 传 business、key。suggest 再问固化，拒绝用 decline。

deliver_then_repair 先交付再按 repair_path 转[维护卡](../ai-social-maintenance/SKILL.md)。两层均阻塞才先诊断修复。登录、验证、权限交用户。
