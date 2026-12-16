---
name: simone-cli
description: 安装、配置和使用 SimOne CLI，查询或操作用例、资源、测试计划、仿真任务、评测和系统；根据实时帮助与 schema 核对参数。
---

# 使用 SimOne CLI

先运行 `simone --help` 确认可执行文件可用。目标命令需要登录时，用 `simone auth status` 检查会话。如果找不到 CLI、未配置或需要重新登录，按下方步骤准备环境；需要交互时让用户在自己的终端操作。以下分类以当前版本为参考，实际能力以 `--help` 和 `schema` 为准。

## 准备 CLI

1. 在 Agent 运行环境中检查 `simone --help`；若未安装，让用户从可信来源安装 CLI，例如 `npm install -g simone-cli`。
2. 用 `simone auth status` 检查会话；已登录则复用。首次配置让用户在交互终端运行 `simone config init`，需要重新登录时运行 `simone auth login`；不要在用户看不到提示的环境阻塞等待。网络错误不等于会话失效。
3. 配置或登录后，重新检查会话并执行一条相关的只读命令；认证成功不代表业务请求成功。

切换环境前须确认，切换会清除旧服务的登录凭据。远程 HTTP 会明文传输认证信息。不要运行 `simone config show`，也不要索要 token、设备码或完整配置。

## 管理 Skill

npm 包附带此 Skill，但不会自动安装到 Agent。用 `simone skills show` 查看本 CLI 已安装的 Agent、Skill、作用域和路径。用户要求安装或更新时，选择 `simone skills install --global`（默认）或在目标项目目录运行 `simone skills install --local`，再选择 Copilot、Claude Code、Codex 或 ZCode Agent；非交互时用 `--agent` 指定。需保留 npm 包内的 Skill 文件。

安装器只更新自己管理且未被修改的文件；冲突时不要手动覆盖。`simone skills uninstall`（别名 `remove`）会清理全局和所有已登记项目中的受管 Skill，只在用户明确要求完整卸载时运行。卸载 npm 包本身不会清理 Agent 目录。

## 命令分类

| 入口 | 用途 |
| --- | --- |
| `simone case` | 用例、分类及相关查询 |
| `simone asset` | 地图、静态场景、Replay、模型、主车模型、传感器、动力学和资源同步 |
| `simone test` | 测试计划、仿真任务及任务会话；分别查看 `test plan` 和 `test task` |
| `simone evaluation` | 评测预设、评测算子及用例集 |
| `simone algorithm` | 仿真算法，区别于 `evaluation operator` |
| `simone asset-instance` / `simone worker-binding` | 资产实例和 Worker 绑定 |
| `simone system` / `simone server-config` | 系统信息、计算节点、Worker 及服务端配置 |
| `simone hil` | HIL 状态和设备操作 |
| `simone juicefs` / `simone sog-cache` | 存储预热和场景缓存 |
| `simone ui` | 向当前环境中同账号的在线 SimOne 界面派发实时动作 |
| `simone config` / `simone auth` | 本地配置、登录、会话状态和退出 |
| `simone schema` / `simone skills` | 查询 API Schema；查看、安装、更新或卸载本 CLI 管理的 Skills |

`simone init` 目前是占位命令；初始化服务与登录请使用 `simone config init`。Shell 补全用 `simone completion --help` 查看。

## 找到命令并核对参数

1. 用 `simone --help` 和组级 `--help` 找命令；`simone schema` 是 API 分类速览，不是完整命令列表。部分运维组不在速览中，仍可按组名直接查；`config` 和登录等手写命令看 `--help`。
2. 执行 API 前，用 `simone schema <命令路径>` 查看 `inputSchema.required`、参数的 flag 映射和 `outputSchema`。再用目标命令的 `--help` 核对实际 flags。出现在 `properties` 不等于必填；`schema` 子命令也不等于业务参数 `--schema`。
3. 只传任务需要且已确认的参数。数组和 JSON 对象按实际 schema 和当前 shell 的引号规则传入；目标 ID 或路径不明确时先查找或请用户确认，不猜测。
4. 列表可能分页，页码起点和默认值因接口而异，不要把第一页一律当作 1。`test plan list` 未传分页时由 CLI 补充默认值；结合响应中的总数判断是否还有后续页面，不要把第一页当作全部数据。

| 想做什么 | 示例入口 |
| --- | --- |
| 查地图 | `simone asset map list` |
| 查资源同步进度 | `simone asset sync status --help`，不要为查询触发 `start` |
| 查测试计划 | `simone test plan list`，不要把计划 ID 当任务或运行会话 ID |
| 找评测接口 | `simone schema evaluation`，评测算子不在仿真 `algorithm` 组 |

## SimOne 界面实时交互

当用户任务需要实时操作 SimOne 界面时，可用 `simone ui` 向当前 TaskServer 下同账号的在线页面派发动作。先查询实际支持的动作及参数，不要假设所有界面操作都已支持；获取业务数据优先使用对应的 API 命令。涉及创建、修改、删除或其他有副作用的动作时，先确认操作范围和授权。

例如，`simone ui --action pageTestPlan` 会请求切换到测试计划页面。当前 Schema 中的导航动作包括：

| 页面 | `--action` |
| --- | --- |
| 项目用例 / 个人用例 | `pageCase` / `pageMyCase`（个人用例仅在 Web 提供该入口时可用） |
| 车辆管理 / 算法 | `pageVehicle` / `pageAlgorithm` |
| 场景资源 / 车辆资源 | `pageAsset` / `pageVehicleAsset` |
| 测试计划 / 任务 | `pageTestPlan` / `pageTask` |

用 `simone schema ui` 的 `inputSchema.properties.action.oneOf` 查看动作名和用途，再用 `simone schema ui <action>` 查看完整参数定义。以上导航动作不接收额外参数，可以省略 `--params`；其他动作按各自 Schema 传参。只按网页回执报告结果，不把已投递视为已执行。

## 操作边界与结果

- 未获得明确授权时只做只读查询。发起、停止、同步、创建、修改或删除之前，确认目标环境、资源和变更范围；不要假设支持 `--dry-run`，也不要自动重试有副作用的命令。
- 先看退出状态，再按命令的实际输出契约解析。API 成功时输出服务 JSON，不保证有统一的 `code` 或 `data` 外层。附带 `Usage` 的错误也可能来自服务端；不要把失败当成空列表。
- 成功请求可能在 stderr 输出 `WARN`，例如提示使用了默认分页；警告本身不等于请求失败，结合退出状态和 stdout 判断。
- 本地参数错误先核对 `--help` 和 `schema`；HTTP 401 先区分会话和上游鉴权，HTTP 504 先检查网关和上游。不要擅自切换服务或账号。
- 只报告任务所需字段。不运行 `simone config show`，不读取、回显或索要 token、设备凭据或完整配置。
