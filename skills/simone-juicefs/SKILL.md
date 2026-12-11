---
name: simone-juicefs
description: "查询 SimOne 的 JuiceFS 预热状态，或按明确授权请求路径预热。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# JuiceFS 预热

先读 [共享规则](../simone-shared/SKILL.md)。

用 `simone-cli schema juicefs` 查看 `status` 和 `warmup`。只查进度用 `status`；`warmup` 会启动预热，不用于探测状态。资源同步则用 `asset sync`。这组不在无参数 `schema` 里，但可直接查询。
