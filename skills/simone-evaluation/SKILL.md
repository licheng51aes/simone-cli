---
name: simone-evaluation
description: "只读查询 SimOne 评测预设、评测算子及镜像、评测用例集。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# 评测

先读 [共享规则](../simone-shared/SKILL.md)，用 `simone-cli schema evaluation` 查看接口。

| 子组 | 动作 |
| --- | --- |
| `evaluation preset` | `list`、`get`：评测配置，感知预设可查看 `list` 的 `--type` |
| `evaluation operator` | `list`、`images`：评测算子和镜像 |
| `evaluation suite` | `get`：按评测用例集 ID 查询 |

例如 `simone-cli evaluation preset list --type perception`。评测算子不是仿真 `algorithm`；评测用例集也不是 `case` 目录。当前分组只提供只读查询，不猜测发起评测或删除命令。
