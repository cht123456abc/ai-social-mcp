---
name: ai-social-ops
description: 使用 AI Social MCP v3 发布或只读探索。
---

常规接入一次 social_connect，成功即停。已知参数直接 social_run，否则 social_inspect 按平台、动作查参数，live=true 核对本人。副账号用 platform:profile。

仅预置三站 post.publish。先核对账号、素材、文案和可见范围，素材放在数据根目录的 v3/media/，须在 AI_SOCIAL_CONNECTED_WRITES 开启该槽位写入并取得当次明确授权。传 account、confirm=true、稳定 key 和 args。verified 即停。未知、中断或回执矛盾只用 social_task 核实，查无记录也禁重发。

未覆盖的只读需求用 social_browser，禁止替代写入。成功时最后一次 close 传点分 business 和 key，失败或部分完成不上报。仅出现 evolution.suggest 时询问固化，明确拒绝用 decline，同意后转维护卡。
