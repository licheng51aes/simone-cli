---
name: simone-worker-binding
description: "查看和创建资产到执行 Worker 的绑定，不用于查询 Worker 节点本身。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# Worker 绑定

先读 [共享规则](../simone-shared/SKILL.md)。

用 `simone-cli schema worker-binding` 查看 `list` 和 `create`。查看资产与执行节点的关系用 `list`，查看节点本身用 `system worker`。创建绑定前确认资产归属和目标节点。这组不在无参数 `schema` 里，但可直接查询。
