---
name: simone-schema
description: "发现 SimOne CLI 的 API 分类、命令路径、必填参数和输出结构。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# 命令发现

先读 [共享规则](../simone-shared/SKILL.md)。

| 目的 | 命令 |
| --- | --- |
| 查看总览 | `simone-cli schema` |
| 查看一级组 | `simone-cli schema asset` |
| 查看二级组 | `simone-cli schema asset map` |
| 查看单个 API | `simone-cli schema asset map list` 或 `simone-cli schema asset.map.list` |

总览列分组和数量，不等于所有 CLI 命令。应用配置、网页登录等手写命令用 `--help`；部分运维组要直接按名称查。`asset map list` 没有必填业务 flag；`asset map get` 需要 `--id`。不要把接口的 `--schema` 参数和 `schema` 命令混淆。
