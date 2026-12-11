---
name: simone-asset
description: "查找和管理 SimOne 的地图、静态场景、Replay、场景模型、主车资源及同步状态。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# 资源管理

先读 [共享规则](../simone-shared/SKILL.md)，用 `simone-cli schema asset` 查看当前资源接口。

| 子组 | 已接入的主要能力 |
| --- | --- |
| `asset static-scene` | `list`、`get`：静态场景 |
| `asset replay` | `list`、`get`：Replay 场景 |
| `asset map` | 列表、搜索、详情、计数、名称检查、目录和编辑操作 |
| `asset model` | `list`、`get`：场景模型，非主车模型 |
| `asset vehicle-model` | `list`：主车模型 |
| `asset sensor` | `list`：主车传感器 |
| `asset dynamics` | `list`：主车动力学资源 |
| `asset sync` | `status`、`start`：查状态或触发资源同步 |

查地图先用 `simone-cli asset map list` 或 `asset map search --help` 确认搜索用法；已知 ID 时用 `simone-cli asset map get --id <地图ID>`。查同步进度用 `simone-cli asset sync status --path <资源路径>`，不要为查询触发 `start`。三个主车资源列表会自动发送所属类型，不要为它们拼 `--schema`。具体主车资产实例归 `asset-instance`，不是资源模板。
