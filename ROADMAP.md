# 按需开发路线

按[宗旨](VISION.md)解决真实需求，无固定排期。清单不授予账号操作权限。

## 当前边界

- 10 个共享工具，确立“确定层（9 个业务工具）+ 内置极简智能层（`social_browser`）”双层边界，对外 CDP 借出默认关闭（`AI_SOCIAL_CDP=1` 按需开启给开发者调试）。七平台均已验登录（含展示用 `nickname`）、高频只读与内置智能层，小红书/抖音/微信视频号另已验发布与单条实删，详情见[实测范围](docs/operations.md)及各平台文档（[小红书](docs/xiaohongshu.md)、[抖音](docs/douyin.md)、[微信视频号](docs/wechat_channels.md)、[B站](docs/bilibili.md)、[X](docs/x.md)、[YouTube](docs/youtube.md)、[Reddit](docs/reddit.md)）。新平台可通过 `social_account(connect)` 或原有 `AI_SOCIAL_EXTRA_PLATFORMS` 零代码开箱使用 `social_browser`，验证高频路径后再渐进固化为确定层驱动（如 B站、X、YouTube 与 Reddit 均已完成阶段一到阶段二平滑升级）。
- 每个平台使用一个网页驱动，内置共享节流、验证冷却与受信任点击。
- 优先降低每项任务的上下文和调用次数。重复查询、超长结果或反复查文档时，先修工具接口。

## 按实际需求启动

- 调研超出五条时评估分页。定时发布需区分排期、发布和未知。页面变更先修网页驱动。
- 多账号已支持经 `AI_SOCIAL_<PREFIX>_PROFILES` 以 `<platform>:<profile>` 隔离会话、引用、风控与账本；新平台先用 `social_account(connect)` 接入，日常操作走 `social_browser`，高频稳定后按具体动作固化进 `internal/creator` 或独立驱动。
- 出现未知回执时补只读证据和恢复路径，保留原记录。视频发布可经 `social_task` 只读复核，详见[回执](docs/xiaohongshu.md#降级与回执)。
