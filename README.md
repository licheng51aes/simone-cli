# SimOne CLI

通过命令行查询和操作 SimOne 的用例、资源、测试任务、评测和系统。以下示例使用 `simone`；在 Windows PowerShell 中，如果程序未加入 PATH，请用 `.\build\win32-x64\simone.exe`。

## 快速开始

从源码构建需要 Go 1.26.0 或更新版本和 Node.js。在仓库根目录运行 `npm run build`，可执行文件生成在 `build` 的平台目录下；运行 `npm run pack` 会在 `build` 目录生成 npm 包。

`npm run publish` 先检查 npm 登录，再查询官方仓库的已发布版本。本地版本未发布时直接复用；已发布时才选下一个 patch 版本。构建和打包在临时目录进行，安装包保留在 `build`；只有发布成功才更新本地 `package.json`。构建或发布失败后重试不会自动跳过未发布的版本。

```text
simone config init
simone auth status
simone schema
simone schema asset map list
simone asset map list
```

`config init` 引导选择服务地址、保存配置并登录。已在所选服务登录且会话仍有效时，不会重复打开浏览器。已有配置但需要重新登录时，用 `simone auth login`。

## CLI 用法总表

| 想做什么 | 命令示例 |
| --- | --- |
| 查看 CLI 的 npm 包版本 | `simone version` |
| 查看支持的命令 | `simone --help` |
| 初始化配置 | `simone config init` |
| 登录、检查状态、退出 | `simone auth login` / `simone auth status` / `simone auth logout` |
| 看 API 分类与数量 | `simone schema` |
| 看某个业务组或子组 | `simone schema asset` / `simone schema asset map` |
| 看单条接口的输入与输出 | `simone schema asset map list` |
| 列出个人或团队用例 | `simone case person-list` / `simone case team-list` |
| 列出 UI 动作及用途 | `simone schema ui`（看 `inputSchema.properties.action.oneOf`） |
| 查看页面跳转动作及参数 | `simone schema ui page` / `simone schema ui page pageTestPlan` |
| 看命令的实际 flag | `simone asset map list --help` |
| 执行第一条查询 | `simone asset map list` |
| 在当前环境的在线网页打开测试计划 | `simone ui page --action pageTestPlan` |
| 查主车管理列表及主车 ID | `simone asset vehicle list --search "主车名称"` |
| 操作主车编辑器 | `simone ui vehicleedit --help` |
| 查看 shell 补全用法 | `simone completion --help` |

`schema` 的无参数总览不包含所有命令组；完整命令树以 `--help` 为准。初始化请用 `config init`，不要用根级占位命令 `init`。

个人用例由 `person-list` 按当前登录用户筛选；团队用例由 `team-list` 按项目筛选。CLI 从 TaskServer 配置取得 `clientId` 作为 `terminal`，未提供时回退为 `cloud`。`owner` 和 `terminal` 由 CLI 注入，不要放进 `--filter`。其他筛选字段见 `simone schema case person-list`。

两条命令都直接在 `data.caseDefs` 返回与 Web 表格对齐的列表字段，例如 `id`、`name`、用例类型、地图、主车和场景资产；不再有行级 `data` 包装。字段名称与含义见 `simone schema case person-list` 或 `simone schema case team-list` 的 `outputSchema`。`data.total` 仍是服务端分页总数，隐藏本页内置用例不会改变该值。

### 算法管理

`simone algorithm list` 查询 Web 算法管理的算法资产。默认使用当前部署的客户端、平台和构建目标范围，查询第 1 页、每页 20 条。可用 `--keyword` 搜索，`--algorithmTypes` 和 `--contentTypes` 接收逗号分隔的筛选值。算法 ID、名称、接入方式和当前启用版本等摘要在 `data.algorithms`；字段说明见 `simone schema algorithm list`。

原 `simone algorithm list` 的 TaskServer 容器镜像查询移到 `simone algorithm image-list`，返回格式不变。TaskServer 返回 HTTP 204 时，CLI 仍提示无内容，不会返回算法资产或合成镜像列表。

### 场景资源库和主车资源库

| Web 分类 | CLI 查询 | 当前页数据 |
| --- | --- | --- |
| 静态场景 | `simone asset static-scene list` | `data.list` |
| 地图 | `simone asset map search` | `data.maps` |
| 场景模型 | `simone asset model list` | `data.list` |
| 回放 | `simone asset replay list` | `data.list` |
| 主车模型 | `simone asset vehicle-model list` | `data.vehicleModel` |
| 主车传感器 | `simone asset sensor list` | `data.sensor` |
| 主车动力学 | `simone asset dynamics list` | `data.dynamics` |

这七条命令都直接返回 `id`、`name` 和分类相关的列表字段。用 `simone schema <命令路径>` 查每个字段的名称、单位和含义。所有列表从第 1 页开始；场景资源默认每页 20 条，主车资源从 AssetServer 取回所选分类后在 CLI 内筛选和分页，默认每页 10 条，内置资源排在前面。主车资源可用 `--keywordField name --keyword "名称"` 按名称查询，传感器子类可用 `--category camera` 等限定。动力学返回服务端可见资源，页面可能另外按 Web 的构建版本和平台隐藏部分预设。

场景资源列表保留资源本身的 `status`（发布状态）。CLI 另外按当前页路径调用 TaskServer `/api-task/rclone/status/batch` 查询 `sync.status`（文件同步状态）及 `sync.percentage`，每批最多 100 条；不会触发同步。主车资源不查询 Rclone。批量状态请求失败时会报错，不把失败当成“未同步”。

地图资源库用 `asset map search`，默认查 `customized`，并在有绑定时批量补齐关联静态场景名称和类型。原 `asset map list` 仍查通用地图接口，返回格式不变。

### 任务管理和测试计划

`simone test task list` 默认查自己的测试中任务，从第 0 页开始，每页 12 个任务组，覆盖 `worldsim`、`logsim` 和 `logreplay`。用 `--finished true` 查已完成任务，用 `--own false` 查项目内可见任务，用 `--expandedIds "任务组ID1,任务组ID2"` 展开指定任务组；`all` 不展开任务组。`data.list` 中 `parentId: null` 是任务组，其余是子任务，`data.total` 只统计任务组。CLI 每批最多 50 个 ID 查询占位子任务的详情，保留父子关系；只有当前页有排队的任务组时才查队列快照。

`simone test plan list` 从第 1 页开始，默认每页 20 条。`data.list` 包含计划、用例目录/用例集、主车、算法和版本、触发和通知配置。CLI 按需补齐本页的关联名称；查不到名称时不会把 ID 当成名称。用 `--options` 传筛选 JSON，例如 `{"categoryList":["logsim"],"search":"回归"}`。网页的“关联任务”是按需打开的列表，不是计划列表中的统计字段。

两份列表的字段名称和含义见 `simone schema test task list` 和 `simone schema test plan list`。对应的 `get` 命令仍返回原始详情。

### 页面跳转

`simone ui page --action pageTestPlan` 向 CLI 当前环境中同一账号的在线网页发送导航请求。`--action` 的动作名不变，`--params` 可省略，当前页面动作不接收额外参数。命令直接输出服务端 JSON，无需传 `--format json`。旧入口 `simone ui --action pageTestPlan` 继续兼容。

`simone schema ui page` 离线列出页面动作，`simone schema ui page <action>` 显示指定页面动作的参数。通用的 `simone schema ui [<action>]` 仍可查看全部动作。动作和执行逻辑由 Web 前端的 `WebPages/src/services/ws/uiActionRegistry.ts` 定义；CLI 内置清单只包含动作名、说明和显式参数定义。维护时在 `simone-web` 根目录运行以下命令重新生成清单，再构建 CLI（加 `--check` 可检查清单是否过期）：

```powershell
node Scripts/export-ui-action-schema.js ..\simone-cli\cmd\schema\uiActionSchema.json
```

返回的 `data` 包含 `delivered`、`succeeded`、`failed` 和 `unconfirmed`；`no-online-page` 表示没有可接收指令的页面。

### 主车管理

`simone asset vehicle list` 查询与 Web 主车管理页面相同的列表，不需要浏览器在线。默认使用当前 TaskServer 的 `clientId`，查询第 1 页、每页 50 条摘要；可用 `--page`、`--pageSize` 分页，`--search` 按名称搜索，`--classIds`、`--dynamicsTypes` 接收逗号分隔的筛选值。

主车摘要直接在 `data.vehicles` 中，包括主车 `id`、`name`、车型 ID `classId`、能查到的 `modelName`、动力学和时间等字段。用 `data.total` 判断是否还有后续页面，用 `simone schema asset vehicle list` 查看字段名称和说明。`simone asset vehicle-model list` 查询的是模型资源，不是主车管理列表。

`simone asset vehicle create --data '{"name":"新主车","classId":"模型资源 ID"}'` 从指定模型的默认配置新建主车。用 `simone asset vehicle-model list` 查模型 ID；不要传已创建的主车 ID。新建会写入当前项目，不支持覆盖或导入；服务端处理重名，成功时 `data.id` 是新主车 ID。用 `simone schema asset vehicle create` 核对请求和响应。

### 主车编辑器

`simone ui vehicleedit open --vehicle-id <ID> --format json` 在运行 CLI 的机器上用默认浏览器新开主车编辑页，不需要先打开主车管理，也不会切换已有标签页。`editor_opening` 只表示已向浏览器发出打开请求，`data.url` 是编辑页地址；用 `get-state` 确认编辑器就绪，不要重复运行 `open` 来检查状态。浏览器需登录与 CLI 相同的账号，后续操作才能找到该编辑页。

| `simone ui vehicleedit` 子命令 | 所需或可选参数（另加 `--vehicle-id`） |
| --- | --- |
| `open`、`get-camera`、`capture-viewport` | 无 |
| `get-state` | `--offset`（可选，默认 0，读取草稿及已加载的候选资源） |
| `set-camera` | `--view perspective\|top\|left\|right\|front\|back`；透视支持 `--alpha-deg`、`--beta-deg`、`--radius`，正交支持 `--ortho-height` |
| `set-sensor` | `--preset-id`；同类不存在就新增，只有一个就替换，多个时用 `--sensor-id` 指定 |
| `replace-dynamics` | `--preset-id`（兼容且无需外部配置的预设） |
| `rename` | `--name` |
| `save` | 无 |
| `exit` | `--discard`（仅在用户明确选择丢弃未保存改动时使用） |

`simone ui vehicleedit get-state --vehicle-id <ID> --format json` 只读当前编辑草稿。每个页面的 `data.results` 条目分别包含 `installed`（当前模型、传感器实例及预设、动力学）和 `available`（已加载的模型及传感器、动力学预设摘要）。若该条目的 `pagination.nextOffset < pagination.total`，用 `--offset` 传回 `nextOffset` 继续读取；`pagination.counts` 给出各组总数。已加载不代表兼容或已挂载。

`capture-viewport --format json` 截取当前主 3D 画布一帧，不截列表、参数面板或整个浏览器。CLI 将服务端返回的单张 PNG 存到本机临时目录，返回 `data.results[0].path` 和图像尺寸。如果多个编辑页都回图，先只保留目标页再重试。`get-camera` 则只返回实时镜头参数，不是车载摄像头传感器。

`rename`、`save`、`exit` 在执行前确认只有一个匹配的编辑页，不弹通用网页确认框。只在返回 `renamed`、`saved` 或 `exited` 时报告完成；`changed: false` 表示没有改动需要写入。有未保存改动时，`exit` 返回 `selection_required`：用户选择保存时先执行 `save`，完成后再退出；明确选择丢弃时才传 `--discard`。版本冲突不会自动覆盖或另存。

其他动作可能到达同一账号打开的多个同 ID 页面，不要合并不同页面的结果。`set-sensor` 新增走网页原有添加流程，替换保留实例和绑定；只改草稿。旧 `replace-sensor` 仍支持指定已有实例，不会自动新增。网页和服务端都需支持这些动作及回执。

## 给 Agent

SimOne 提供一个 [simone-cli Skill](skills/simone-cli/SKILL.md)，涵盖 CLI 的安装、配置、命令发现和使用。操作界面时按需读取[页面跳转](skills/simone-cli/references/ui/page.md)或[主车编辑器](skills/simone-cli/references/ui/vehicleedit.md)指南；两份参考文档随同一个 Skill 安装。

`simone config init`、`simone auth login`、`simone auth status` 和 `simone ui vehicleedit` 子命令的 `--format json` 模式共用一套输出：成功时退出码为 0，stdout 输出一条 `{"ok":true,"data":{...}}`；失败时退出码为 1，stderr 最后一行输出 `{"ok":false,"error":{"type":"authentication","subtype":"token_missing","message":"..."}}`。`auth status` 成功时 `data` 只包含会话身份信息。用 `error.type` 和 `error.subtype` 判断原因，不要匹配 `message` 文案。`error.code` 只在有非零的上游业务码时出现，不是 HTTP 状态，也不是进程退出码。

| `error.type` | `error.subtype` | 含义 |
| --- | --- | --- |
| `config` | `not_configured` | 本地配置不存在，先获取环境选项 |
| `validation` | `invalid_argument`、`invalid_server_url` | 参数或服务地址无效 |
| `authentication` | `token_missing`、`token_expired`、`session_missing`、`session_invalid` | 已保存的会话不可用，需要登录 |
| `authentication` | `device_authorization_denied`、`device_authorization_expired`、`device_authorization_timeout` | 本次浏览器授权被拒绝、已过期或等待超时，不是旧 token 过期 |
| `network` | `request_failed`、`timeout` | 传输失败或请求超时，不应触发重新登录 |
| `api` | `service_unavailable` | 上游或网关返回 502、503、504，不应触发重新登录 |
| `api` | `invalid_ui_response` | 回执数据不完整或无效，先检查 Web 和服务端版本 |
| `ui` | `no_online_page`、`action_not_handled` | 无在线页面，或没有页面处理该动作 |
| `ui` | `action_unconfirmed`、`action_in_progress` | 尚未确认执行，或已有动作在等待回执；不要自动重试写操作 |
| `command` | `failed` | 未单独分类的命令错误 |

`simone config init --format json` 不读取输入、不保存配置，直接输出 `data.type: "selection_required"` 和本地、云端、自定义地址三个选项。`selection_required` 表示成功取得选项、等待用户选择，不是错误，也不是配置完成。预设地址不可用时，该选项带有 `unavailable_reason`。确认选择后，用 `simone config init --format json --env local`（或 `--env cloud`、`--server-url <地址>`）保存配置并登录。切换服务仍会清除旧服务的登录凭据。

显式选择环境后，如果没有有效会话，CLI 会尝试打开浏览器并等用户确认授权，也会把提示和链接写入 stderr。授权完成或已有有效会话时，stdout 返回 `data.type: "authenticated"`。登录失败时配置仍保留，可用 `simone auth login --format json` 重试；结构化错误位于 stderr 最后一行。普通 `simone config init` 仍在终端选环境并登录。

安装 npm 包后可用以下命令管理 SimOne Skills：

| 命令 | 用途 |
| --- | --- |
| `simone skills install --all` | 不弹出选择界面，给全部支持的 Agent 安装；可加 `--local` 改为安装到当前项目 |
| `simone skills install --global` | 安装到用户目录；省略作用域时仍默认全局安装 |
| `simone skills install --local` | 安装到当前项目；请在目标项目目录运行 |
| `simone skills show` | 查看本 CLI 已安装的 Agent、Skill、作用域和路径 |
| `simone skills uninstall` | 卸载全局及清单记录的所有项目级安装；`remove` 仍可用 |

安装时可在交互终端选择 Agent，使用 `--all` 全选，或通过可重复的 `--agent` 指定部分 Agent。`--all` 与 `--agent` 不能同时使用。安装信息记录在用户目录下的 `.simone-cli\skills-manifest.json`；卸载只移除未被修改的受管 Skill，不清理手动安装的文件。

安装 Skill **不会安装 `simone` 或完成登录**。如果 Agent 环境还不能执行 `simone`，按 Skill 中的准备步骤操作。业务分类由 CLI 提供，不需要另外安装分类 Skill。
