---
name: ai-social-ops
description: 发布、只读探索与阻塞故障分流。
---

接入调一次 social_connect，成功即停。参数齐直接 social_run。否则 social_inspect 传 platform、action、live=true 一次查运行版本、参数、本人和写入开关。副账号用 platform:profile。

用户明确要求发布即授权本次，不再确认。按上下文核对账号、文案、素材、范围，只问缺项或冲突。可受托选材拟稿。已启用写入时直接调 post.publish，传 account、confirm=true 和 args，素材填绝对路径。verified 即停。仅 not_sent 可修复后按原指令重试。未知按 task_id 或原账号管理页只读核实，禁止重发。

未覆盖的只读需求用 social_browser，禁止替代写入。完整成功才在最后 close 传点分 business 和 key。仅 evolution.suggest 时询问固化，拒绝用 decline，同意后转维护卡。

diagnose 或故障线索触发只读排查。未知本身不证明故障。无可靠替代且证据确认程序缺陷阻塞交付时，主动转[维护卡](../ai-social-maintenance/SKILL.md)，无需等待固化提示。登录、验证、权限交用户。
