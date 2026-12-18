# `simone ui page`：页面跳转

使用 `simone ui page --action pageTestPlan` 切到测试计划页面。命令在现有的在线网页中导航，不打开新标签页。`--action` 使用原有动作名，`--params` 可省略；当前页面动作不接收额外参数。

| 页面 | `--action` |
| --- | --- |
| 项目用例 / 个人用例 | `pageCase` / `pageMyCase`（个人用例仅在 Web 提供该入口时可用） |
| 车辆管理 / 算法 | `pageVehicle` / `pageAlgorithm` |
| 场景资源 / 车辆资源 | `pageAsset` / `pageVehicleAsset` |
| 测试计划 / 任务 | `pageTestPlan` / `pageTask` |

用 `simone schema ui page` 的 `inputSchema.properties.action.oneOf` 查看页面动作名和用途，用 `simone schema ui page <action>` 查看单个动作的参数。优先使用 `simone ui page`；旧入口 `simone ui --action <action>` 仍兼容。

命令直接输出服务端 JSON，不传 `--format json`。`data.delivered` 只表示已投递，执行结果看 `data.succeeded`、`data.failed` 和 `data.unconfirmed`。`data.status` 为 `no-online-page` 时，核对环境、账号，并确认有在线网页。
