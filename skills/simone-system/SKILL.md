---
name: simone-system
description: "查询 SimOne 健康状态、系统信息、环境预设、Agent 节点与 Worker。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# 系统

先读 [共享规则](../simone-shared/SKILL.md)。

- `simone-cli system health`、`system info`、`system env-presets`：健康检查、系统信息、环境预设。
- `simone-cli system agent list`；用 `get` 查节点详情、`status` 查状态。
- `simone-cli system worker list`；用 `get` 查 Worker 详情、`metadata` 查其元数据。

`agent` 和 `worker` 是 `system` 的二级组，不是顶层命令；服务端部署参数另见 [服务端配置](../simone-server-config/SKILL.md)。
