---
name: simone-case
description: "查询 SimOne 用例、目录、标签、版本、数据和引用，或操作明确指定的用例。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# 用例管理

先读 [共享规则](../simone-shared/SKILL.md)，用 `simone-cli schema case` 查看命令。

- 找用例：`case list`；需要统计或只查标识时分别看 `count`、`ids`；已知 ID 用 `case get`。
- 查内容与历史：`data`、`revisions`、`revision`；多个已知 ID 可看 `batch-get` 和 `data-batch-get`。
- 查目录：`category-list` 或 `category-get`；目录 ID 和用例 ID 不要混用。

写入、目录变更和移入回收站前确认目标；不要从同名结果里自动选择第一条。
