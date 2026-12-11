---
name: simone-shared
description: "SimOne CLI 共享规则：命令发现、登录检查、输出判定、凭据保护和副作用。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# SimOne CLI 共享规则

1. 从 `simone-cli --help` 或 `simone-cli schema` 找业务入口，再逐级用 `--help` 确认命令。遇到未知命令不要猜变体。
2. 调用 API 前用 `simone-cli schema <命令路径>` 查看 `inputSchema.required`、`properties` 中的 `flag` 和 `outputSchema`。显示在 `properties` 不等于必填；数组、JSON 对象按实际 schema 和 shell 的引号规则传入。
3. 需要登录时先用 `simone-cli auth status` 检查。不在未确认的情况下切换服务或退出登录，也不要把 token、设备凭据或完整配置复制到日志和聊天。
4. 先看进程退出状态。API 命令成功时输出服务 JSON，不保证所有服务都带 `code` 或 `data`。登录与配置命令不是同一套输出契约。附带 `Usage` 的错误也可能来自服务端。
5. 参数校验错误在本地修正；HTTP 401 先区分登录是否有效和目标服务是否接受该会话；HTTP 504 先检查网关和上游。不要把错误当成空列表，也不要自动重试有副作用的命令。
6. 发起、停止、同步、创建、修改或删除前，确认用户意图与目标 ID/路径。没有明确授权时只做只读查询；不要假设存在 `--dry-run`。

业务入口见 [README 总表](../../README.md)。
