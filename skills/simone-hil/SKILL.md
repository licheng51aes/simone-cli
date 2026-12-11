---
name: simone-hil
description: "查看 SimOne V2X-HIL 设备状态，或按明确授权启停设备。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# V2X-HIL 设备

先读 [共享规则](../simone-shared/SKILL.md)。

查状态用 `simone-cli hil status`。`hil start`、`hil stop` 会控制设备，先确认目标环境、设备和用户意图，再以 `schema` 为准。不要把 HIL 设备启停当作普通仿真任务启停。
