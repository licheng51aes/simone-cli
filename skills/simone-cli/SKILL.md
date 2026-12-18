---
name: simone-cli
description: 安装、配置和使用 SimOne CLI，查询或操作用例、资源、测试计划、仿真任务、评测和系统；在在线页面导航或操作主车编辑器；根据实时帮助与 schema 核对参数。
---

# 使用 SimOne CLI

先运行 `simone --help` 确认可执行文件可用。目标命令需要登录时，用 `simone auth status --format json` 检查会话。如果找不到 CLI、未配置或需要重新登录，按下方步骤准备环境。以下分类以当前版本为参考，实际能力以 `--help` 和 `schema` 为准。

**Agent 调用默认使用 JSON 输出。** 支持 `--format json` 的命令必须显式传入该参数，目前包括 `config init`、`auth login`、`auth status` 和 `ui vehicleedit` 各子命令；省略时仍走普通终端模式。`ui page` 和其他业务 API 命令成功时默认输出服务端 JSON，不要给不支持该参数的命令传入 `--format json`。

## 准备 CLI

1. 在 Agent 运行环境中检查 `simone --help`；若未安装，让用户从可信来源安装 CLI，例如 `npm install -g simone-cli`。
2. 用 `simone auth status --format json` 检查会话；退出码为 0 且 stdout 的 `ok` 为 `true` 时复用会话。失败时读取 stderr 最后一行 JSON 的 `error.type` / `error.subtype`，不要匹配 `message`。`config/not_configured` 时执行 `simone config init --format json`，把 `selection_required` 返回的可用选项展示给用户。收到选择后，用 `simone config init --format json --env local`（或 `--env cloud`、`--server-url <地址>`）保存配置并登录，不要替用户默认选择。
3. 已配置但出现 `authentication/token_missing`、`token_expired`、`session_invalid` 或 `session_missing` 时，用 `simone auth login --format json` 登录。显式提交环境选择或直接登录都可能发起浏览器授权。只有能及时把 stderr 的链接交给用户时才在 Agent 中等待授权；否则在使用同一份 CLI 配置的交互终端执行相应命令。用户在浏览器确认，Agent 不代替用户授权。
4. `data.type: selection_required` 表示已取得选项，不是登录成功；`authenticated` 才表示该登录步骤已完成。遇到 `authentication/device_authorization_denied` 就停止，不要自动重试。`device_authorization_expired` 或 `device_authorization_timeout` 时告知用户这次授权已结束，在用户需要时再发起授权。`network/*` 或 `api/service_unavailable` 不应触发重新登录。
5. 登录后重新检查会话并执行一条相关的只读命令；认证成功不代表业务请求成功。

切换环境前须确认，切换会清除旧服务的登录凭据。远程 HTTP 会明文传输认证信息。不要运行 `simone config show`，也不要索要 token、设备码或完整配置。

## 管理 Skill

npm 包附带此 Skill，但不会自动安装到 Agent。用 `simone skills show` 查看本 CLI 已安装的 Agent、Skill、作用域和路径。用户要求安装或更新时，选择 `simone skills install --global`（默认）或在目标项目目录运行 `simone skills install --local`，再选择 Copilot、Claude Code、Codex 或 ZCode Agent。非交互时加 `--all` 安装给全部支持的 Agent，或重复使用 `--agent` 指定部分 Agent。需保留 npm 包内的 Skill 文件。

安装器只更新自己管理且未被修改的文件；冲突时不要手动覆盖。`simone skills uninstall`（别名 `remove`）会清理全局和所有已登记项目中的受管 Skill，只在用户明确要求完整卸载时运行。卸载 npm 包本身不会清理 Agent 目录。

## 命令分类

| 入口 | 用途 |
| --- | --- |
| `simone case` | 用例、分类及相关查询 |
| `simone asset` | 地图、静态场景、Replay、模型、主车列表和新建、主车模型、传感器、动力学和资源同步 |
| `simone test` | 测试计划、仿真任务及任务会话；分别查看 `test plan` 和 `test task` |
| `simone evaluation` | 评测预设、评测算子及用例集 |
| `simone algorithm` | 仿真算法，区别于 `evaluation operator` |
| `simone asset-instance` / `simone worker-binding` | 资产实例和 Worker 绑定 |
| `simone system` / `simone server-config` | 系统信息、计算节点、Worker 及服务端配置 |
| `simone hil` | HIL 状态和设备操作 |
| `simone juicefs` / `simone sog-cache` | 存储预热和场景缓存 |
| `simone ui` | 操作在线网页；先按下方 UI 分类查阅对应文档 |
| `simone config` / `simone auth` | 本地配置、登录、会话状态和退出 |
| `simone schema` / `simone skills` | 查询 API Schema；查看、安装、更新或卸载本 CLI 管理的 Skills |

### 用例列表范围

- 个人用例使用 `simone case person-list`；CLI 从当前登录会话取得 userId 并设置 `filter.owner`。
- 团队用例使用 `simone case team-list`；CLI 设置 `filter.owner=project`。
- 两个命令的 `filter.terminal` 对齐 Web：取 TaskServer 配置的 `clientId`，未设置时回退为 `cloud`。不要在 `--filter` 中设置 `owner` 或 `terminal`；其他字段按 `simone schema case person-list` 的 `filter` 描述传入 JSON 对象。
- 两个命令都从 `data.caseDefs` 直接读取列表项（如 `data.caseDefs[0].name`），无需再取行内的 `data`。按各命令 `outputSchema` 的 `title` 和 `description` 理解字段含义；可选名称未返回时不要用 ID 冒充名称。查询完整定义使用 `simone case get --id <用例 ID>`。

`simone init` 目前是占位命令；初始化服务与登录请使用 `simone config init`。Shell 补全用 `simone completion --help` 查看。

## 找到命令并核对参数

1. 用 `simone --help` 和组级 `--help` 找命令；`simone schema` 是 API 分类速览，不是完整命令列表。部分运维组不在速览中，仍可按组名直接查；`config` 和登录等手写命令看 `--help`。
2. 执行 API 前，用 `simone schema <命令路径>` 查看 `inputSchema.required`、参数的 flag 映射和 `outputSchema`。再用目标命令的 `--help` 核对实际 flags。出现在 `properties` 不等于必填；`schema` 子命令也不等于业务参数 `--schema`。
3. 只传任务需要且已确认的参数。数组和 JSON 对象按实际 schema 和当前 shell 的引号规则传入；目标 ID 或路径不明确时先查找或请用户确认，不猜测。
4. 列表可能分页，不要把第一页一律当作 1。`test task list` 从 0 开始，默认每页 12 个任务组；`test plan list` 从 1 开始，默认每页 20 条。结合 `data.total` 判断是否还有后续页面。

| 想做什么 | 示例入口 |
| --- | --- |
| 查场景资源库地图及关联静态场景 | `simone asset map search`；从 `data.maps` 读取 `id`、`name` 和 `sceneAssetId`/`sceneAssetName` |
| 查静态场景、场景模型或回放 | `simone asset static-scene list` / `simone asset model list` / `simone asset replay list`；摘要在 `data.list`，`sync.status` 是当前 TaskServer 的同步状态，不是发布 `status` |
| 查主车模型、传感器或动力学预设 | `simone asset vehicle-model list` / `simone asset sensor list` / `simone asset dynamics list`；摘要分别在 `data.vehicleModel`、`data.sensor`、`data.dynamics`，不是已安装的实例 |
| 查主车及其 ID | `simone asset vehicle list --search "主车名称"`；从 `data.vehicles` 读取 `id` 和 `name`，字段说明见 `simone schema asset vehicle list` |
| 新建主车 | `simone schema asset vehicle create`；确认项目、名称与所用模型再提交，成功后使用返回的 `data.id` |
| 查算法资产及启用版本 | `simone algorithm list --keyword "算法名称"`；从 `data.algorithms` 读取算法 ID 和版本，不要用镜像名代替 |
| 查算法容器镜像 | `simone algorithm image-list`；这不是 Web 算法管理的资产列表 |
| 查资源同步进度 | `simone asset sync status --help`，不要为查询触发 `start` |
| 查任务管理列表 | `simone test task list`；加 `--finished true` 查已完成任务，加 `--expandedIds <任务组ID>` 展开。`data.list` 中仅 `parentId: null` 是任务组，`data.total` 只统计任务组 |
| 查测试计划 | `simone test plan list`；从 `data.list` 读取计划、关联对象的 ID/名称和触发条件，不要把计划 ID 当任务或任务组 ID |
| 找评测接口 | `simone schema evaluation`，评测算子不在仿真 `algorithm` 组 |

## SimOne 界面实时交互

`simone ui` 向当前环境中同一账号的在线网页派发动作。获取业务数据优先使用对应的 API 命令。只有任务需要操作界面时，才在执行前读取对应分类的文档，核对实际支持的动作及参数。

| 入口 | 何时读取 |
| --- | --- |
| [`simone ui page`](references/ui/page.md) | 在在线网页切换到测试计划、用例、任务或其他业务页面 |
| [`simone ui vehicleedit`](references/ui/vehicleedit.md) | 打开主车编辑器，读取草稿和可选资源，操作镜头、截图、设置传感器、替换动力学、改名、保存或退出 |

## 操作边界与结果

- 未获得明确授权时只做只读查询。发起、停止、同步、创建、修改或删除之前，确认目标环境、资源和变更范围；不要假设支持 `--dry-run`，也不要自动重试有副作用的命令。
- 先看退出状态，再按命令的实际输出契约解析。API 成功时输出服务 JSON，不保证有统一的 `code` 或 `data` 外层。附带 `Usage` 的错误也可能来自服务端；不要把失败当成空列表。
- 成功请求可能在 stderr 输出 `WARN`，例如提示使用了默认分页；警告本身不等于请求失败，结合退出状态和 stdout 判断。
- 本地参数错误先核对 `--help` 和 `schema`；HTTP 401 先区分会话和上游鉴权，HTTP 504 先检查网关和上游。不要擅自切换服务或账号。
- 只报告任务所需字段。不运行 `simone config show`，不读取、回显或索要 token、设备凭据或完整配置。
