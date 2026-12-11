---
name: simone-auth
description: "管理 SimOne CLI 浏览器授权、登录状态和退出；处理会话与鉴权问题。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# 登录认证

先读 [共享规则](../simone-shared/SKILL.md)。

| 任务 | 命令 |
| --- | --- |
| 检查当前登录 | `simone-cli auth status` |
| 登录并在浏览器确认 | `simone-cli auth login` |
| 退出当前 CLI 会话 | `simone-cli auth logout` |

首次配置先走 `config init`。浏览器确认需要用户配合，不要自行替用户授权。`auth status` 成功只说明用户会话可查询，不保证 DataServer 或其他上游接受该 token。`test task session-*` 指仿真任务会话，与这里无关。
