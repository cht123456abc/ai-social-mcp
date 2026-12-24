---
name: ai-social-ops
description: 发布、只读探索与阻塞故障分流。
---

接入调一次 social_connect，成功即停。参数齐直接 social_run。否则 social_inspect 传 platform、action、live=true 一次查运行版本、参数、本人和写入开关。副账号用 platform:profile。

post.publish 须启用 AI_SOCIAL_CONNECTED_WRITES 对应槽位，当次明确授权账号、文案、素材和可见范围。缺项一次分栏问齐，明确委托可选材拟稿，填绝对路径。传 account、confirm=true 和 args。verified 即停。未知用 social_task 按 task_id 查，证据不足只读核对原账号管理页。已获重试授权沿用原范围。

未覆盖的只读需求用 social_browser，禁止替代写入。完整成功才在最后 close 传点分 business 和 key。仅 evolution.suggest 时询问固化，拒绝用 decline，同意后转维护卡。

diagnose 或故障线索触发只读排查。未知本身不证明故障。无可靠替代且证据确认程序缺陷阻塞交付时，主动转[维护卡](../ai-social-maintenance/SKILL.md)，无需等待固化提示。登录、验证、权限交用户。
