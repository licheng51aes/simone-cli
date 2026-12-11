---
name: simone-test
description: "查询 SimOne 测试计划、仿真任务、运行会话与队列，或执行明确授权的测试操作。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# 测试管理

先读 [共享规则](../simone-shared/SKILL.md)。

| 需求 | 入口 |
| --- | --- |
| 查测试计划 | `simone-cli test plan list`，已知 ID 时看 `test plan get` |
| 查具体仿真任务 | `simone-cli test task list`，详情看 `test task get` |
| 查任务会话或排队 | `test task session-get` / `test task session-queue` |
| 创建、执行或控制运行 | 先用 `schema` 核对 `test plan create`、`test plan execute` 或 `test task` 下对应操作 |

测试计划、任务 ID、任务会话 ID 是不同对象。执行计划后需要查进度时，用响应里实际返回的会话标识查 `session-get`，不要把计划 ID 当会话 ID。停止或暂停前确认是单任务还是整批会话。评测用例集另见 [评测](../simone-evaluation/SKILL.md)。
