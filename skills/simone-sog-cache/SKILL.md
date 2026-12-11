---
name: simone-sog-cache
description: "查询或准备 SimOne 3D 静态场景使用的 SOG 缓存。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# SOG 场景缓存

先读 [共享规则](../simone-shared/SKILL.md)。

用 `simone-cli schema sog-cache` 查看 `status` 和 `ensure`。查询缓存状况用 `status`；`ensure` 可能准备缓存，不用于只读探测。查静态场景资产本身用 `asset static-scene`。这组不在无参数 `schema` 里，但可直接查询。
