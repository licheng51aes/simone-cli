---
name: simone-algorithm
description: "查询 SimOne 仿真算法容器镜像，或检查仿真算法脚本是否存在。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# 仿真算法

先读 [共享规则](../simone-shared/SKILL.md)。

`simone-cli algorithm list` 查询算法容器镜像；`simone-cli schema algorithm exists` 查看如何检查脚本是否存在。这里不是算法版本管理，也不是评测算子；后者使用 `evaluation operator`。
