---
name: ai-social-ops
description: 发布、只读探索与阻塞故障分流。
---

接入调一次 social_connect，成功即停。已知参数直接 social_run，否则 social_inspect 查参数，live=true 核对本人。副账号用 platform:profile。

post.publish 须启用 AI_SOCIAL_CONNECTED_WRITES 对应槽位，当次明确授权账号、文案、素材和可见范围。用户可委托选材或拟稿，沿用已定范围，由 Agent 填素材绝对路径。传 account、confirm=true、稳定 key 和 args。verified 即停。预检明确 not_sent 且故障已修复验证，同一次授权仍有效时沿用原账号、素材、文案、范围和 key 继续。未知、中断或回执冲突先用 social_task 只读核实，查无记录也禁重发。

未覆盖的只读需求用 social_browser，禁止替代写入。完整成功才在最后 close 传点分 business 和 key。仅 evolution.suggest 时询问固化，拒绝用 decline，同意后转维护卡。

diagnose 或故障线索触发只读排查。未知本身不证明故障。无可靠替代且证据确认程序缺陷阻塞交付时，主动转[维护卡](../ai-social-maintenance/SKILL.md)，无需等待固化提示。登录、验证、权限交用户。
