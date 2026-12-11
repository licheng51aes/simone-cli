---
name: simone-cli
description: 用 SimOne CLI 查询或操作用例、地图和资源、测试计划与仿真任务、评测和系统。根据实时帮助与 schema 发现命令、核对参数并处理结果。
---

# 使用 SimOne CLI

先运行 `simone --help` 确认可执行文件可用。目标命令需要登录时，用 `simone auth status` 检查会话。如果找不到 CLI、未配置或需要重新登录，先按 `simone-setup` 准备环境；只安装了本 Skill 时，让用户在交互终端完成配置或登录，再继续。

## 找到命令并核对参数

1. 用 `simone --help` 和组级 `--help` 找命令；`simone schema` 是 API 分类速览，不是完整命令列表。部分运维组不在速览中，仍可按组名直接查；`config` 和登录等手写命令看 `--help`。
2. 执行 API 前，用 `simone schema <命令路径>` 查看 `inputSchema.required`、参数的 flag 映射和 `outputSchema`。再用目标命令的 `--help` 核对实际 flags。出现在 `properties` 不等于必填；`schema` 子命令也不等于业务参数 `--schema`。
3. 只传任务需要且已确认的参数。数组和 JSON 对象按实际 schema 和当前 shell 的引号规则传入；目标 ID 或路径不明确时先查找或请用户确认，不猜测。

| 想做什么 | 示例入口 |
| --- | --- |
| 查地图 | `simone asset map list` |
| 查资源同步进度 | `simone asset sync status --help`，不要为查询触发 `start` |
| 查测试计划 | `simone test plan list`，不要把计划 ID 当任务或运行会话 ID |
| 找评测接口 | `simone schema evaluation`，评测算子不在仿真 `algorithm` 组 |

## 操作边界与结果

- 未获得明确授权时只做只读查询。发起、停止、同步、创建、修改或删除之前，确认目标环境、资源和变更范围；不要假设支持 `--dry-run`，也不要自动重试有副作用的命令。
- 先看退出状态，再按命令的实际输出契约解析。API 成功时输出服务 JSON，不保证有统一的 `code` 或 `data` 外层。附带 `Usage` 的错误也可能来自服务端；不要把失败当成空列表。
- 本地参数错误先核对 `--help` 和 `schema`；HTTP 401 先区分会话和上游鉴权，HTTP 504 先检查网关和上游。不要擅自切换服务或账号。
- 只报告任务所需字段。不运行 `simone config show`，不读取、回显或索要 token、设备凭据或完整配置。
